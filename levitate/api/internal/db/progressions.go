package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Progression struct {
	ID              string    `json:"id"`
	RootID          string    `json:"root_id"`
	Version         int       `json:"version"`
	Name            string    `json:"name"`
	Description     *string   `json:"description"`
	Goal            *string   `json:"goal"`
	Category        string    `json:"category"`
	Difficulty      string    `json:"difficulty"`
	TotalWeeks      int       `json:"total_weeks"`
	WorkoutsPerWeek int       `json:"workouts_per_week"`
	Source          string    `json:"source"`
	Structure       string    `json:"structure"`
	Icon            *string   `json:"icon"`
	IsMarketplace   bool      `json:"is_marketplace"`
	CreatedBy       *string   `json:"created_by"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type ProgressionStore struct {
	pool *pgxpool.Pool
}

func NewProgressionStore(pool *pgxpool.Pool) *ProgressionStore {
	return &ProgressionStore{pool: pool}
}

const progressionCols = `id, name, description, goal, category, difficulty,
	total_weeks, workouts_per_week, source, structure, icon, is_marketplace,
	created_by, root_id, version, created_at, updated_at`

func scanProgression(row interface{ Scan(...any) error }, p *Progression) error {
	return row.Scan(
		&p.ID, &p.Name, &p.Description, &p.Goal, &p.Category, &p.Difficulty,
		&p.TotalWeeks, &p.WorkoutsPerWeek, &p.Source, &p.Structure, &p.Icon,
		&p.IsMarketplace, &p.CreatedBy, &p.RootID, &p.Version, &p.CreatedAt, &p.UpdatedAt,
	)
}

// ListMine returns the latest version of each progression owned by userID plus any
// progressions the user is actively enrolled in via progression_enrollments.
// Owned progressions are returned first, then enrolled ones, each ordered by created_at DESC.
func (s *ProgressionStore) ListMine(ctx context.Context, userID string) ([]Progression, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+progressionCols+`
		 FROM (
		     SELECT `+progressionCols+`,
		            ROW_NUMBER() OVER (PARTITION BY root_id ORDER BY version DESC) AS rn
		     FROM progressions
		     WHERE created_by = $1
		       AND NOT EXISTS (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='progression' AND car.root_id=progressions.root_id AND car.owner_user_id <> $1::uuid)
		     UNION ALL
		     SELECT `+progressionCols+`,
		            ROW_NUMBER() OVER (PARTITION BY root_id ORDER BY version DESC) AS rn
		     FROM progressions p
		     WHERE created_by != $1
		       AND NOT EXISTS (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='progression' AND car.root_id=p.root_id AND car.owner_user_id <> $1::uuid)
		       AND EXISTS (
		           SELECT 1
		           FROM progression_enrollments e
		           JOIN progressions e_prog ON e_prog.id = e.progression_id
		           WHERE e.user_id = $1
		             AND e.status = 'active'
		             AND e_prog.root_id = p.root_id
		       )
		 ) combined
		 WHERE rn = 1
		 ORDER BY (CASE WHEN created_by = $1 THEN 0 ELSE 1 END) ASC, created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var progressions []Progression
	for rows.Next() {
		var p Progression
		if err := scanProgression(rows, &p); err != nil {
			return nil, err
		}
		progressions = append(progressions, p)
	}
	return progressions, rows.Err()
}

// Get returns the progression for the owner or any user with an active
// progression_enrollment whose enrolled progression shares the same root_id.
func (s *ProgressionStore) Get(ctx context.Context, id, userID string) (Progression, error) {
	var p Progression
	err := scanProgression(s.pool.QueryRow(ctx,
		`SELECT `+progressionCols+`
		 FROM progressions p
		 WHERE p.id = $1
		   AND NOT EXISTS (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='progression' AND car.root_id=p.root_id AND car.owner_user_id <> $2::uuid)
		   AND (p.created_by = $2
		        OR EXISTS (
		            SELECT 1
		            FROM progression_enrollments e
		            JOIN progressions e_prog ON e_prog.id = e.progression_id
		            WHERE e.user_id = $2
		              AND e.status = 'active'
		              AND e_prog.root_id = p.root_id
		        ))`,
		id, userID,
	), &p)
	return p, err
}

// GetByID returns the progression for the owner, for anyone when it is in the
// Marketplace, or for a user with an enrollment of any status in the same
// root_id: My Progressions fetches each enrollment's, finished ones included.
func (s *ProgressionStore) GetByID(ctx context.Context, id, userID string) (Progression, error) {
	var p Progression
	err := scanProgression(s.pool.QueryRow(ctx,
		`SELECT `+progressionCols+` FROM progressions p WHERE id=$1
		 AND NOT EXISTS (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='progression' AND car.root_id=p.root_id AND car.owner_user_id <> $2::uuid)
		 AND (p.created_by = $2
		      OR p.is_marketplace
		      OR EXISTS (
		          SELECT 1
		          FROM progression_enrollments e
		          JOIN progressions e_prog ON e_prog.id = e.progression_id
		          WHERE e.user_id = $2
		            AND e_prog.root_id = p.root_id
		      ))`, id, userID,
	), &p)
	return p, err
}

func (s *ProgressionStore) Create(ctx context.Context, userID, name string,
	description, goal *string, category, difficulty string,
	totalWeeks, workoutsPerWeek int, structure string, icon *string,
	source string,
) (Progression, error) {
	var p Progression
	err := scanProgression(s.pool.QueryRow(ctx,
		`INSERT INTO progressions
		 (name, description, goal, category, difficulty, total_weeks, workouts_per_week, structure, icon, created_by, source)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		 RETURNING `+progressionCols,
		name, description, goal, category, difficulty, totalWeeks, workoutsPerWeek, structure, icon, userID, source,
	), &p)
	return p, err
}

// Update creates a new version of the progression with the given metadata changes.
// Old versions are never mutated; enrollments referencing them remain historically accurate.
func (s *ProgressionStore) Update(ctx context.Context, id, userID, name string,
	description, goal *string, category, difficulty string,
	totalWeeks, workoutsPerWeek int, structure string, icon *string,
) (Progression, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Progression{}, err
	}
	defer tx.Rollback(ctx)

	// Verify ownership and fetch current version metadata.
	var rootID string
	var currentVersion int
	err = tx.QueryRow(ctx,
		`SELECT root_id, version FROM progressions WHERE id=$1 AND created_by=$2`,
		id, userID,
	).Scan(&rootID, &currentVersion)
	if err != nil {
		return Progression{}, err
	}

	// Insert new version, inheriting source, created_by, and is_marketplace from the current row.
	var p Progression
	err = scanProgression(tx.QueryRow(ctx,
		`INSERT INTO progressions
		   (name, description, goal, category, difficulty, total_weeks, workouts_per_week,
		    structure, icon, source, is_marketplace, created_by, root_id, version)
		 SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,source,is_marketplace,created_by,$10,$11
		 FROM progressions WHERE id=$12
		 RETURNING `+progressionCols,
		name, description, goal, category, difficulty, totalWeeks, workoutsPerWeek,
		structure, icon, rootID, currentVersion+1, id,
	), &p)
	if err != nil {
		return Progression{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Progression{}, err
	}
	return p, nil
}

// ListMarketplace returns the latest version of each marketplace progression,
// optionally filtered by category and/or a search string (ILIKE on name).
func (s *ProgressionStore) ListMarketplace(ctx context.Context, userID, search, category string) ([]Progression, error) {
	conditions := "is_marketplace = true"
	args := []any{userID}
	conditions += " AND NOT EXISTS (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='progression' AND car.root_id=progressions.root_id AND car.owner_user_id <> $1::uuid)"

	if category != "" {
		args = append(args, category)
		conditions += fmt.Sprintf(" AND category = $%d", len(args))
	}
	if search != "" {
		args = append(args, "%"+search+"%")
		conditions += fmt.Sprintf(" AND name ILIKE $%d", len(args))
	}

	q := `SELECT ` + progressionCols + `
	      FROM (
	          SELECT ` + progressionCols + `,
	                 ROW_NUMBER() OVER (PARTITION BY root_id ORDER BY version DESC) AS rn
	          FROM progressions
	          WHERE ` + conditions + `
	      ) ranked
	      WHERE rn = 1
	      ORDER BY name`

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var progressions []Progression
	for rows.Next() {
		var p Progression
		if err := scanProgression(rows, &p); err != nil {
			return nil, err
		}
		progressions = append(progressions, p)
	}
	return progressions, rows.Err()
}

// Delete removes all versions of the progression owned by userID (identified by root_id).
func (s *ProgressionStore) Delete(ctx context.Context, id, userID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM progressions
		 WHERE root_id = (SELECT root_id FROM progressions WHERE id=$1 AND created_by=$2)
		   AND created_by=$2`,
		id, userID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// ── Admin ────────────────────────────────────────────────────────────────

// progressionWorkoutRefs pulls the workoutRootId values out of a structure
// column with a regex rather than a JSON cast: structure is text and is not
// guaranteed to parse, and a review screen must still list the row if it
// doesn't.
const progressionWorkoutRefs = `regexp_matches(p.structure, '"workoutRootId"\s*:\s*"([0-9a-fA-F-]{36})"', 'g')`

// AdminProgression is the latest version of a progression with the counts an
// admin needs to decide whether it belongs in the Marketplace.
type AdminProgression struct {
	Progression
	CreatorName           *string `json:"creator_name"`
	EnrollmentCount       int     `json:"enrollment_count"`
	ActiveEnrollmentCount int     `json:"active_enrollment_count"`
	WorkoutRefCount       int     `json:"workout_ref_count"`
	MissingWorkoutCount   int     `json:"missing_workout_count"`
}

const adminProgressionCols = progressionCols + `,
	(SELECT u.name FROM user_profiles u WHERE u.id = p.created_by),
	(SELECT count(*) FROM progression_enrollments e JOIN progressions ep ON ep.id = e.progression_id
	  WHERE ep.root_id = p.root_id),
	(SELECT count(*) FROM progression_enrollments e JOIN progressions ep ON ep.id = e.progression_id
	  WHERE ep.root_id = p.root_id AND e.status = 'active'),
	(SELECT count(*) FROM ` + progressionWorkoutRefs + ` m),
	(SELECT count(*) FROM ` + progressionWorkoutRefs + ` m
	  WHERE NOT EXISTS (SELECT 1 FROM workouts w WHERE w.root_id = m[1]::uuid AND w.deleted_at IS NULL))`

func scanAdminProgression(row interface{ Scan(...any) error }, p *AdminProgression) error {
	return row.Scan(
		&p.ID, &p.Name, &p.Description, &p.Goal, &p.Category, &p.Difficulty,
		&p.TotalWeeks, &p.WorkoutsPerWeek, &p.Source, &p.Structure, &p.Icon,
		&p.IsMarketplace, &p.CreatedBy, &p.RootID, &p.Version, &p.CreatedAt, &p.UpdatedAt,
		&p.CreatorName, &p.EnrollmentCount, &p.ActiveEnrollmentCount,
		&p.WorkoutRefCount, &p.MissingWorkoutCount,
	)
}

// ListAdmin returns the latest version of every progression, from every owner.
// marketplace filters on is_marketplace when non-nil.
func (s *ProgressionStore) ListAdmin(ctx context.Context, marketplace *bool) ([]AdminProgression, error) {
	where := ""
	args := []any{}
	if marketplace != nil {
		args = append(args, *marketplace)
		where = " AND p.is_marketplace = $1"
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+adminProgressionCols+`
		 FROM progressions p
		 WHERE p.version = (SELECT max(v.version) FROM progressions v WHERE v.root_id = p.root_id)`+where+`
		 ORDER BY p.is_marketplace DESC, p.name, p.created_at DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminProgression
	for rows.Next() {
		var p AdminProgression
		if err := scanAdminProgression(rows, &p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetAdmin returns one progression version by id, regardless of owner.
func (s *ProgressionStore) GetAdmin(ctx context.Context, id string) (AdminProgression, error) {
	var p AdminProgression
	err := scanAdminProgression(s.pool.QueryRow(ctx,
		`SELECT `+adminProgressionCols+` FROM progressions p WHERE p.id = $1`, id), &p)
	return p, err
}

// ProgressionWorkoutStatus is the live state of one workout a progression
// references by root id.
type ProgressionWorkoutStatus struct {
	RootID        string  `json:"root_id"`
	WorkoutID     *string `json:"workout_id"`
	Name          *string `json:"name"`
	CatalogStatus *string `json:"catalog_status"`
	ExerciseCount int     `json:"exercise_count"`
	// State is "live", "deleted" (every version soft-deleted) or "missing"
	// (no workout with that root id at all).
	State string `json:"state"`
}

// WorkoutStatuses resolves workout root ids to their latest live version, or
// reports them deleted or missing.
func (s *ProgressionStore) WorkoutStatuses(ctx context.Context, rootIDs []string) (map[string]ProgressionWorkoutStatus, error) {
	out := make(map[string]ProgressionWorkoutStatus, len(rootIDs))
	if len(rootIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT r.root_id::text, w.id::text, w.name, w.catalog_status,
		        (SELECT count(*) FROM workout_exercises we WHERE we.workout_id = w.id),
		        EXISTS (SELECT 1 FROM workouts d WHERE d.root_id = r.root_id)
		 FROM unnest($1::uuid[]) AS r(root_id)
		 LEFT JOIN LATERAL (
		     SELECT * FROM workouts w WHERE w.root_id = r.root_id AND w.deleted_at IS NULL
		     ORDER BY w.version DESC LIMIT 1
		 ) w ON true`, rootIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var st ProgressionWorkoutStatus
		var anyVersion bool
		if err := rows.Scan(&st.RootID, &st.WorkoutID, &st.Name, &st.CatalogStatus, &st.ExerciseCount, &anyVersion); err != nil {
			return nil, err
		}
		switch {
		case st.WorkoutID != nil:
			st.State = "live"
		case anyVersion:
			st.State = "deleted"
		default:
			st.State = "missing"
		}
		out[st.RootID] = st
	}
	return out, rows.Err()
}

// SetMarketplace publishes or unpublishes every version of a progression.
// All versions move together because ListMarketplace filters on the flag
// before picking the latest version.
func (s *ProgressionStore) SetMarketplace(ctx context.Context, id string, marketplace bool) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE progressions SET is_marketplace = $2, updated_at = now()
		 WHERE root_id = (SELECT root_id FROM progressions WHERE id = $1)`, id, marketplace)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// DeleteAdmin removes every version of a progression regardless of owner.
// Enrollments and their scheduled workouts cascade.
func (s *ProgressionStore) DeleteAdmin(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM progressions WHERE root_id = (SELECT root_id FROM progressions WHERE id = $1)`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
