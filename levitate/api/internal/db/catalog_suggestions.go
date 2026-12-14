package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CatalogSuggestion struct {
	ID              string          `json:"id"`
	EntityType      *string         `json:"entity_type"`
	Operation       *string         `json:"operation"`
	EntityID        *string         `json:"entity_id"`
	RelatedEntityID *string         `json:"related_entity_id"`
	Payload         json.RawMessage `json:"payload"`
	Summary         *string         `json:"summary"`
	Rationale       string          `json:"rationale"`
	Confidence      *string         `json:"confidence"`
	Status          string          `json:"status"`
	CreatedBy       *string         `json:"created_by"`
	CreatedAt       time.Time       `json:"created_at"`
	ReviewedBy      *string         `json:"reviewed_by"`
	ReviewedAt      *time.Time      `json:"reviewed_at"`
	ReviewNote      *string         `json:"review_note"`
}

type CatalogSuggestionFilters struct {
	EntityType string
	Operation  string
	Status     string
	Confidence string
}

type CatalogSuggestionStore struct {
	pool *pgxpool.Pool
}

func NewCatalogSuggestionStore(pool *pgxpool.Pool) *CatalogSuggestionStore {
	return &CatalogSuggestionStore{pool: pool}
}

const catalogSuggestionSelect = `
	SELECT id, entity_type, operation, entity_id, related_entity_id, payload,
	       summary, rationale, confidence, status, created_by, created_at,
	       reviewed_by, reviewed_at, review_note
	FROM catalog_suggestions`

func scanCatalogSuggestion(row interface{ Scan(...any) error }, suggestion *CatalogSuggestion) error {
	return row.Scan(
		&suggestion.ID, &suggestion.EntityType, &suggestion.Operation,
		&suggestion.EntityID, &suggestion.RelatedEntityID, &suggestion.Payload,
		&suggestion.Summary, &suggestion.Rationale, &suggestion.Confidence, &suggestion.Status,
		&suggestion.CreatedBy, &suggestion.CreatedAt, &suggestion.ReviewedBy,
		&suggestion.ReviewedAt, &suggestion.ReviewNote,
	)
}

func (s *CatalogSuggestionStore) Create(ctx context.Context, suggestion CatalogSuggestion) (CatalogSuggestion, error) {
	var created CatalogSuggestion
	err := scanCatalogSuggestion(s.pool.QueryRow(ctx,
		`INSERT INTO catalog_suggestions
		     (entity_type, operation, entity_id, related_entity_id, payload, summary, rationale, confidence, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		 RETURNING id, entity_type, operation, entity_id, related_entity_id, payload,
		           summary, rationale, confidence, status, created_by, created_at,
		           reviewed_by, reviewed_at, review_note`,
		suggestion.EntityType, suggestion.Operation, suggestion.EntityID,
		suggestion.RelatedEntityID, suggestion.Payload, suggestion.Summary, suggestion.Rationale,
		suggestion.Confidence, suggestion.CreatedBy,
	), &created)
	return created, err
}

func (s *CatalogSuggestionStore) List(ctx context.Context, filters CatalogSuggestionFilters) ([]CatalogSuggestion, error) {
	rows, err := s.pool.Query(ctx, catalogSuggestionSelect+`
		WHERE ($1 = '' OR entity_type = $1)
		  AND ($2 = '' OR operation = $2)
		  AND ($3 = '' OR status = $3)
		  AND ($4 = '' OR confidence = $4)
		ORDER BY created_at DESC`,
		filters.EntityType, filters.Operation, filters.Status, filters.Confidence,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	suggestions := []CatalogSuggestion{}
	for rows.Next() {
		var suggestion CatalogSuggestion
		if err := scanCatalogSuggestion(rows, &suggestion); err != nil {
			return nil, err
		}
		suggestions = append(suggestions, suggestion)
	}
	return suggestions, rows.Err()
}

func (s *CatalogSuggestionStore) Get(ctx context.Context, id string) (CatalogSuggestion, error) {
	var suggestion CatalogSuggestion
	err := scanCatalogSuggestion(s.pool.QueryRow(ctx, catalogSuggestionSelect+` WHERE id = $1`, id), &suggestion)
	return suggestion, err
}

// Approve locks a pending suggestion before dispatching it so concurrent
// approvals cannot apply the same catalog mutation more than once. A failed
// dispatch rolls back the transaction and leaves the suggestion pending.
func (s *CatalogSuggestionStore) Approve(ctx context.Context, id, reviewerID string, reviewNote *string, dispatch func(CatalogSuggestion) error) (CatalogSuggestion, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CatalogSuggestion{}, err
	}
	defer tx.Rollback(ctx)

	var suggestion CatalogSuggestion
	err = scanCatalogSuggestion(tx.QueryRow(ctx,
		catalogSuggestionSelect+` WHERE id = $1 AND status = 'pending' FOR UPDATE`, id,
	), &suggestion)
	if err != nil {
		return CatalogSuggestion{}, err
	}
	if err := checkCatalogSuggestionReferences(ctx, tx, suggestion); err != nil {
		return CatalogSuggestion{}, err
	}
	if err := dispatch(suggestion); err != nil {
		return CatalogSuggestion{}, err
	}

	err = scanCatalogSuggestion(tx.QueryRow(ctx,
		`UPDATE catalog_suggestions
		 SET status = 'approved', reviewed_by = $1, reviewed_at = now(), review_note = $3
		 WHERE id = $2
		 RETURNING id, entity_type, operation, entity_id, related_entity_id, payload,
		           summary, rationale, confidence, status, created_by, created_at,
		           reviewed_by, reviewed_at, review_note`,
		reviewerID, id, reviewNote,
	), &suggestion)
	if err != nil {
		return CatalogSuggestion{}, err
	}
	// A merge or delete purges a row that other pending suggestions may still
	// name — the cleaner proposes overlapping pairs (A→B and B→A, or A→B and
	// A→C) for one group of duplicates. Those can never be approved now, so
	// close them rather than leave them failing with 404 in the queue.
	if _, err := tx.Exec(ctx, supersedeCatalogSuggestions, reviewerID, id); err != nil {
		return CatalogSuggestion{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CatalogSuggestion{}, err
	}
	return suggestion, nil
}

// Rejects pending suggestions that name a movement, exercise, workout or family that
// no longer exists. Soft-deleted rows still exist and are left alone: a delete
// suggestion for one is still approvable (it purges the row).
const supersedeCatalogSuggestions = `
	UPDATE catalog_suggestions s
	SET status = 'rejected', reviewed_by = $1, reviewed_at = now(),
	    review_note = 'Superseded: an approved suggestion removed a row this one names'
	WHERE s.status = 'pending' AND s.id <> $2
	  AND EXISTS (
	    SELECT 1 FROM unnest(ARRAY[s.entity_id, s.related_entity_id]) AS ref(id)
	    WHERE ref.id IS NOT NULL AND NOT EXISTS (
	      SELECT 1 FROM movements m WHERE s.entity_type = 'movement' AND m.id = ref.id
	      UNION ALL SELECT 1 FROM exercises e WHERE s.entity_type = 'exercise' AND e.id = ref.id
	      UNION ALL SELECT 1 FROM workouts w WHERE s.entity_type = 'workout' AND w.id = ref.id
	      UNION ALL SELECT 1 FROM exercise_families f WHERE s.entity_type = 'family' AND f.id = ref.id))`

// StaleCatalogSuggestionError refuses to approve a suggestion that names a
// row which has gone to the trash, or gone, since it was written (#3260).
type StaleCatalogSuggestionError struct {
	Message string
}

func (e *StaleCatalogSuggestionError) Error() string { return e.Message }

var catalogEntityTables = map[string]struct{ table, label string }{
	"movement": {"movements", "Movement"},
	"exercise": {"exercises", "Exercise"},
	"workout":  {"workouts", "Workout"},
	"family":   {"exercise_families", "Family"},
}

// checkCatalogSuggestionReferences returns *StaleCatalogSuggestionError when
// the suggestion's target, its merge loser, or its payload's movement_id or
// family_id is in the trash or gone. A delete's target and a merge's loser
// may be in the trash already: approving purges them.
func checkCatalogSuggestionReferences(ctx context.Context, tx pgx.Tx, suggestion CatalogSuggestion) error {
	type ref struct {
		entityType  string
		id          *string
		trashedOkay bool
	}
	operation := ""
	if suggestion.Operation != nil {
		operation = *suggestion.Operation
	}
	var refs []ref
	if suggestion.EntityType != nil {
		refs = append(refs,
			ref{*suggestion.EntityType, suggestion.EntityID, operation == "delete"},
			ref{*suggestion.EntityType, suggestion.RelatedEntityID, operation == "merge"})
	}
	var payload struct {
		MovementID *string `json:"movement_id"`
		FamilyID   *string `json:"family_id"`
	}
	if json.Unmarshal(suggestion.Payload, &payload) == nil {
		refs = append(refs, ref{"movement", payload.MovementID, false}, ref{"family", payload.FamilyID, false})
	}
	for _, r := range refs {
		entity, ok := catalogEntityTables[r.entityType]
		if !ok || r.id == nil || uuid.Validate(*r.id) != nil {
			continue
		}
		var name string
		var trashed bool
		err := tx.QueryRow(ctx,
			`SELECT name, deleted_at IS NOT NULL FROM `+entity.table+` WHERE id = $1`, *r.id,
		).Scan(&name, &trashed)
		if errors.Is(err, pgx.ErrNoRows) {
			return &StaleCatalogSuggestionError{Message: fmt.Sprintf("%s %s no longer exists", r.entityType, *r.id)}
		}
		if err != nil {
			return err
		}
		if trashed && !r.trashedOkay {
			return &StaleCatalogSuggestionError{Message: fmt.Sprintf("%s %q is in the trash", entity.label, name)}
		}
	}
	return nil
}

// rejectCatalogSuggestionsFor rejects, with note, every pending suggestion
// that targets row id — as its entity_id or related_entity_id, or as the
// movement_id or family_id in its payload — in the transaction that trashes,
// deletes or merges that row (#3260). SKIP LOCKED passes over a suggestion an
// approval holds: that is the one whose dispatch is making this change. That
// holds because dispatch writes in its own transactions; run it inside
// Approve's, and the suggestion being approved would reject itself.
func rejectCatalogSuggestionsFor(ctx context.Context, tx pgx.Tx, id string, reviewerID *string, note string) error {
	_, err := tx.Exec(ctx, `
		UPDATE catalog_suggestions
		SET status = 'rejected', reviewed_by = $2, reviewed_at = now(), review_note = $3
		WHERE id IN (
		  SELECT id FROM catalog_suggestions
		  WHERE status = 'pending'
		    AND (entity_id = $1 OR related_entity_id = $1
		         OR payload->>'movement_id' = $1::text OR payload->>'family_id' = $1::text)
		  FOR UPDATE SKIP LOCKED)`,
		id, reviewerID, note)
	return err
}

func (s *CatalogSuggestionStore) Decide(ctx context.Context, id, status, reviewerID string, reviewNote *string) (CatalogSuggestion, error) {
	var suggestion CatalogSuggestion
	err := scanCatalogSuggestion(s.pool.QueryRow(ctx,
		`UPDATE catalog_suggestions
		 SET status = $1, reviewed_by = $2, reviewed_at = now(), review_note = $3
		 WHERE id = $4 AND status = 'pending'
		 RETURNING id, entity_type, operation, entity_id, related_entity_id, payload,
		           summary, rationale, confidence, status, created_by, created_at,
		           reviewed_by, reviewed_at, review_note`,
		status, reviewerID, reviewNote, id,
	), &suggestion)
	return suggestion, err
}
