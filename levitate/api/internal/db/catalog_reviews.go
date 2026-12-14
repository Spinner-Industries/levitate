package db

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CatalogReview struct {
	ID           string    `json:"id"`
	EntityType   string    `json:"entity_type"`
	EntityID     string    `json:"entity_id"`
	ReviewedAt   time.Time `json:"reviewed_at"`
	Model        string    `json:"model"`
	Outcome      string    `json:"outcome"`
	SuggestionID *string   `json:"suggestion_id"`
}

type CatalogReviewQueueItem struct {
	EntityType     string     `json:"entity_type"`
	ID             string     `json:"id"`
	LastReviewedAt *time.Time `json:"last_reviewed_at"`

	tier   int
	sortAt time.Time
}

var (
	ErrCatalogReviewEntityNotFound     = errors.New("entity not found")
	ErrCatalogReviewSuggestionMismatch = errors.New("suggestion does not belong to this entity")
)

type CatalogReviewStore struct {
	pool *pgxpool.Pool
}

func NewCatalogReviewStore(pool *pgxpool.Pool) *CatalogReviewStore {
	return &CatalogReviewStore{pool: pool}
}

// catalogReviewTypes lists the reviewable entity types; the order breaks ties
// in the queue mix and the final sort.
var catalogReviewTypes = []string{"exercise", "workout", "movement"}

// liveCatalogItems is every public catalog row the admin list endpoints show:
// not soft-deleted, an exercise only while its movement is live, and a workout
// only at its latest version and while none of its movements is soft-deleted.
// Public matches the user-facing catalog lists (ListCatalog, ListApproved, the
// Marketplace), so private rows are never reviewed. Approving one bumps its
// updated_at, so it enters the queue as never reviewed or changed since.
const liveCatalogItems = `
	live AS (
	    SELECT 'movement' AS entity_type, m.id, m.created_at, m.updated_at
	    FROM movements m
	    WHERE m.deleted_at IS NULL AND NOT m.is_custom
	    UNION ALL
	    SELECT 'exercise', e.id, e.created_at, e.updated_at
	    FROM exercises e
	    WHERE e.deleted_at IS NULL AND e.catalog_status = 'approved'
	      AND (e.movement_id IS NULL OR EXISTS (SELECT 1 FROM movements m WHERE m.id = e.movement_id AND m.deleted_at IS NULL))
	    UNION ALL
	    SELECT 'workout', w.id, w.created_at, w.updated_at
	    FROM (SELECT w.*, ` + latestVersionExpr + ` FROM workouts w) w
	    WHERE w.rn = 1 AND w.deleted_at IS NULL
	      AND w.workout_type = 'professional' AND w.catalog_status = 'approved'
	      AND NOT EXISTS (SELECT 1 FROM workout_exercises we JOIN movements m ON m.id = we.movement_id
	                      WHERE we.workout_id = w.id AND m.deleted_at IS NOT NULL)
	)`

// Queue returns up to limit live catalog items due for review, mixed across
// entity types by their share of the live catalog. Items are ordered: never
// reviewed (oldest created first), changed since their last review, then last
// reviewed more than reReviewAfterDays ago (oldest review first). Items
// reviewed within that window and unchanged since are not returned.
func (s *CatalogReviewStore) Queue(ctx context.Context, limit, reReviewAfterDays int) ([]CatalogReviewQueueItem, error) {
	live := map[string]int{}
	rows, err := s.pool.Query(ctx, `WITH `+liveCatalogItems+` SELECT entity_type, count(*) FROM live GROUP BY entity_type`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var entityType string
		var count int
		if err := rows.Scan(&entityType, &count); err != nil {
			rows.Close()
			return nil, err
		}
		live[entityType] = count
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Each type's candidates, best first, capped at limit since no type can
	// take more seats than that.
	rows, err = s.pool.Query(ctx, `
		WITH `+liveCatalogItems+`,
		reviewed AS (
		    SELECT entity_type, entity_id, max(reviewed_at) AS last_reviewed_at
		    FROM catalog_reviews
		    GROUP BY entity_type, entity_id
		),
		due AS (
		    SELECT l.entity_type, l.id, r.last_reviewed_at,
		           CASE
		               WHEN r.last_reviewed_at IS NULL THEN 1
		               WHEN l.updated_at > r.last_reviewed_at THEN 2
		               WHEN r.last_reviewed_at < now() - make_interval(days => $2) THEN 3
		           END AS tier,
		           COALESCE(r.last_reviewed_at, l.created_at) AS sort_at
		    FROM live l
		    LEFT JOIN reviewed r ON r.entity_type = l.entity_type AND r.entity_id = l.id
		)
		SELECT entity_type, id, last_reviewed_at, tier, sort_at, eligible
		FROM (
		    SELECT due.*,
		           count(*) OVER (PARTITION BY entity_type) AS eligible,
		           row_number() OVER (PARTITION BY entity_type ORDER BY tier, sort_at, id) AS rn
		    FROM due
		    WHERE tier IS NOT NULL
		) ranked
		WHERE rn <= $1
		ORDER BY entity_type, rn`,
		limit, reReviewAfterDays,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	candidates := map[string][]CatalogReviewQueueItem{}
	eligible := map[string]int{}
	for rows.Next() {
		var item CatalogReviewQueueItem
		var eligibleCount int
		if err := rows.Scan(&item.EntityType, &item.ID, &item.LastReviewedAt, &item.tier, &item.sortAt, &eligibleCount); err != nil {
			return nil, err
		}
		candidates[item.EntityType] = append(candidates[item.EntityType], item)
		eligible[item.EntityType] = eligibleCount
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	items := []CatalogReviewQueueItem{}
	for entityType, seats := range allocateCatalogReviewMix(limit, live, eligible) {
		items = append(items, candidates[entityType][:seats]...)
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.tier != b.tier {
			return a.tier < b.tier
		}
		if !a.sortAt.Equal(b.sortAt) {
			return a.sortAt.Before(b.sortAt)
		}
		if a.EntityType != b.EntityType {
			return a.EntityType < b.EntityType
		}
		return a.ID < b.ID
	})
	return items, nil
}

// allocateCatalogReviewMix splits limit seats across entity types in
// proportion to their live counts. Seats are handed out one at a time: first
// one to each type with eligible items (largest share first), then to the type
// furthest below its proportional share. A type never gets more seats than it
// has eligible items, so its unused share passes to the others.
func allocateCatalogReviewMix(limit int, live, eligible map[string]int) map[string]int {
	totalLive := 0
	for _, count := range live {
		totalLive += count
	}
	seats := map[string]int{}
	if totalLive == 0 {
		return seats
	}
	ideal := func(entityType string) float64 {
		return float64(limit) * float64(live[entityType]) / float64(totalLive)
	}
	for n := 0; n < limit; n++ {
		best := ""
		for _, entityType := range catalogReviewTypes {
			if seats[entityType] >= eligible[entityType] {
				continue
			}
			if best == "" {
				best = entityType
				continue
			}
			if (seats[entityType] == 0) != (seats[best] == 0) {
				if seats[entityType] == 0 {
					best = entityType
				}
				continue
			}
			deficit, bestDeficit := ideal(entityType)-float64(seats[entityType]), ideal(best)-float64(seats[best])
			if deficit > bestDeficit || (deficit == bestDeficit && live[entityType] > live[best]) {
				best = entityType
			}
		}
		if best == "" {
			break
		}
		seats[best]++
	}
	return seats
}

// CatalogReviewRecent is an entity's latest review.
type CatalogReviewRecent struct {
	EntityID       string    `json:"entity_id"`
	LastReviewedAt time.Time `json:"last_reviewed_at"`
}

// Recent returns the entities of entityType reviewed within the last
// withinDays days, each with its latest review. The alias pass (ADR 068) reads
// it to skip families it asked recently.
func (s *CatalogReviewStore) Recent(ctx context.Context, entityType string, withinDays int) ([]CatalogReviewRecent, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT entity_id, max(reviewed_at)
		 FROM catalog_reviews
		 WHERE entity_type = $1 AND reviewed_at > now() - make_interval(days => $2)
		 GROUP BY entity_id
		 ORDER BY entity_id`,
		entityType, withinDays)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	recent := []CatalogReviewRecent{}
	for rows.Next() {
		var r CatalogReviewRecent
		if err := rows.Scan(&r.EntityID, &r.LastReviewedAt); err != nil {
			return nil, err
		}
		recent = append(recent, r)
	}
	return recent, rows.Err()
}

// Create records a review after checking that the entity exists and that the
// suggestion, if any, was filed against the same entity.
func (s *CatalogReviewStore) Create(ctx context.Context, review CatalogReview) (CatalogReview, error) {
	var table string
	switch review.EntityType {
	case "movement", "movement_figure":
		table = "movements"
	case "exercise":
		table = "exercises"
	case "workout":
		table = "workouts"
	case "family", "family_figure":
		table = "exercise_families"
	}
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+table+` WHERE id = $1)`, review.EntityID).Scan(&exists); err != nil {
		return CatalogReview{}, err
	}
	if !exists {
		return CatalogReview{}, ErrCatalogReviewEntityNotFound
	}
	if review.SuggestionID != nil {
		var matches bool
		err := s.pool.QueryRow(ctx,
			`SELECT COALESCE(entity_type = $2 AND entity_id = $3, false) FROM catalog_suggestions WHERE id = $1`,
			*review.SuggestionID, review.EntityType, review.EntityID,
		).Scan(&matches)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !matches) {
			return CatalogReview{}, ErrCatalogReviewSuggestionMismatch
		}
		if err != nil {
			return CatalogReview{}, err
		}
	}

	var created CatalogReview
	err := s.pool.QueryRow(ctx,
		`INSERT INTO catalog_reviews (entity_type, entity_id, model, outcome, suggestion_id)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, entity_type, entity_id, reviewed_at, model, outcome, suggestion_id`,
		review.EntityType, review.EntityID, review.Model, review.Outcome, review.SuggestionID,
	).Scan(&created.ID, &created.EntityType, &created.EntityID, &created.ReviewedAt,
		&created.Model, &created.Outcome, &created.SuggestionID)
	return created, err
}
