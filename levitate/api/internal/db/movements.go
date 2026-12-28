package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// querier is satisfied by both *pgxpool.Pool and pgx.Tx, allowing MovementStore
// to be used in transaction-isolated tests via testutil.WithTx.
type querier interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Begin(context.Context) (pgx.Tx, error)
}

var (
	slugNonAlpha = regexp.MustCompile(`[^a-z0-9]+`)
	slugTrimDash = regexp.MustCompile(`^-+|-+$`)
)

// toSlug converts a movement name to a URL-safe slug: lowercase, runs of
// non-alphanumeric characters collapsed to a single hyphen, leading/trailing
// hyphens stripped.
func toSlug(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = slugNonAlpha.ReplaceAllString(s, "-")
	s = slugTrimDash.ReplaceAllString(s, "")
	return s
}

// reserveSlug returns the first available slug derived from base. It tries base,
// then base-2, base-3, … querying within the supplied transaction so the check
// is consistent with the subsequent INSERT.
func reserveSlug(ctx context.Context, tx pgx.Tx, base string) (string, error) {
	candidate := base
	for counter := 2; ; counter++ {
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM movements WHERE slug = $1)`,
			candidate,
		).Scan(&exists); err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
		candidate = fmt.Sprintf("%s-%d", base, counter)
	}
}

type Muscle struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	MuscleGroup string `json:"muscle_group"`
	BodyRegion  string `json:"body_region"`
}

type MuscleLink struct {
	Name      string `json:"name"`
	IsPrimary bool   `json:"is_primary"`
	// BodyRegion is output only: the muscle's region, set on reads.
	BodyRegion string `json:"body_region"`
}

type Movement struct {
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	Category          string          `json:"category"`
	MuscleTargeted    []string        `json:"muscle_targeted"`
	MuscleLinks       []MuscleLink    `json:"muscle_links"`
	Icon              string          `json:"icon"`
	VideoURL          *string         `json:"video_url"`
	Notes             *string         `json:"notes"`
	IsCustom          bool            `json:"is_custom"`
	CatalogStatus     string          `json:"catalog_status"`
	CatalogNote       *string         `json:"catalog_note"`
	CreatedBy         *string         `json:"created_by"`
	CreatedAt         time.Time       `json:"created_at"`
	HasPhoto          bool            `json:"has_photo"`
	Slug              *string         `json:"slug"`
	Instructions      json.RawMessage `json:"instructions"`
	SecondaryMuscles  json.RawMessage `json:"secondary_muscles"`
	CommonMistakes    *string         `json:"common_mistakes"`
	Cues              *string         `json:"cues"`
	CurrentRevisionID *string         `json:"current_revision_id"`
	Pose              *Pose           `json:"pose"`
	PoseSource        *string         `json:"pose_source"`
}

// movementSelect selects all movement fields. MuscleTargeted is assembled via
// a correlated subquery so GROUP BY is not required and the query composes freely.
const movementSelect = `
	SELECT m.id, m.name, m.category,
	       ARRAY(
	           SELECT mu.name
	           FROM movement_muscles mm
	           JOIN muscles mu ON mu.id = mm.muscle_id
	           WHERE mm.movement_id = m.id
	           ORDER BY mu.name
	       ) AS muscle_targeted,
	       COALESCE(
	           (SELECT json_agg(
	               json_build_object('name', mu.name, 'is_primary', mm.is_primary, 'body_region', mu.body_region)
	               ORDER BY mm.is_primary DESC, mu.name
	           )
	           FROM movement_muscles mm
	           JOIN muscles mu ON mu.id = mm.muscle_id
	           WHERE mm.movement_id = m.id),
	           '[]'::json
	       ) AS muscle_links,
	       m.icon, CASE WHEN media_verified('movement', m.id, 'video', convert_to(m.video_url, 'UTF8')) THEN m.video_url END, m.notes,
	       m.is_custom, m.catalog_status, m.catalog_note,
	       m.created_by, m.created_at,
	       (m.photo IS NOT NULL AND media_verified('movement', m.id, 'photo', m.photo)) AS has_photo,
	       m.slug,
	       m.instructions,
	       m.secondary_muscles,
	       m.common_mistakes, m.cues,
	       m.current_revision_id,
	       m.pose, CASE WHEN m.pose IS NOT NULL THEN 'movement' END
	FROM movements m`

func scanMovement(ctx context.Context, row interface{ Scan(...any) error }, m *Movement) error {
	var muscleLinksJSON []byte
	if err := row.Scan(
		&m.ID, &m.Name, &m.Category, &m.MuscleTargeted, &muscleLinksJSON,
		&m.Icon, &m.VideoURL, &m.Notes, &m.IsCustom, &m.CatalogStatus,
		&m.CatalogNote, &m.CreatedBy, &m.CreatedAt, &m.HasPhoto, &m.Slug,
		&m.Instructions,
		&m.SecondaryMuscles,
		&m.CommonMistakes, &m.Cues,
		&m.CurrentRevisionID,
		&m.Pose, &m.PoseSource,
	); err != nil {
		return err
	}
	servePose(ctx, m.Pose)
	if err := json.Unmarshal(muscleLinksJSON, &m.MuscleLinks); err != nil {
		m.MuscleLinks = []MuscleLink{}
	}
	return nil
}

// setMuscles replaces all muscle associations for a movement within a transaction.
// Muscles are looked up by name and linked with their is_primary flag. Every
// name must already exist in muscles (a muscle needs a body_region, which a
// link can't supply), or it fails with *UnknownMusclesError.
func setMuscles(ctx context.Context, tx pgx.Tx, movementID string, muscles []MuscleLink) error {
	names := make([]string, len(muscles))
	for i, ml := range muscles {
		names[i] = ml.Name
	}
	var unknown []string
	if err := tx.QueryRow(ctx,
		`SELECT COALESCE(array_agg(DISTINCT n ORDER BY n), '{}')
		 FROM unnest($1::text[]) AS n
		 WHERE NOT EXISTS (SELECT 1 FROM muscles WHERE name = n)`, names,
	).Scan(&unknown); err != nil {
		return err
	}
	if len(unknown) > 0 {
		return &UnknownMusclesError{Names: unknown}
	}
	if _, err := tx.Exec(ctx,
		`DELETE FROM movement_muscles WHERE movement_id = $1`, movementID,
	); err != nil {
		return err
	}
	for _, ml := range muscles {
		if _, err := tx.Exec(ctx,
			`INSERT INTO movement_muscles (movement_id, muscle_id, is_primary)
			 SELECT $1, id, $2 FROM muscles WHERE name = $3`,
			movementID, ml.IsPrimary, ml.Name,
		); err != nil {
			return err
		}
	}
	return nil
}

// fetchByID returns a single movement with muscles populated (used after write ops).
func (s *MovementStore) fetchByID(ctx context.Context, id string) (Movement, error) {
	var m Movement
	err := scanMovement(ctx, s.pool.QueryRow(ctx,
		movementSelect+` WHERE m.id = $1 AND m.deleted_at IS NULL`, id,
	), &m)
	return m, err
}

// GetBySlug returns the approved movement with the given slug.
// Returns pgx.ErrNoRows if no approved movement has that slug.
func (s *MovementStore) GetBySlug(ctx context.Context, slug string) (Movement, error) {
	var m Movement
	err := scanMovement(ctx, s.pool.QueryRow(ctx,
		movementSelect+` WHERE m.slug = $1 AND m.catalog_status = 'approved' AND m.deleted_at IS NULL`, slug,
	), &m)
	return m, err
}

// GetApproved returns the approved movement with the given ID.
// Returns pgx.ErrNoRows if there is none.
func (s *MovementStore) GetApproved(ctx context.Context, id string) (Movement, error) {
	var m Movement
	err := scanMovement(ctx, s.pool.QueryRow(ctx,
		movementSelect+` WHERE m.id = $1 AND m.catalog_status = 'approved' AND m.deleted_at IS NULL`, id,
	), &m)
	return m, err
}

// GetByID returns a single movement by ID. Used by admin handlers.
func (s *MovementStore) GetByID(ctx context.Context, id string) (Movement, error) {
	return s.fetchByID(ctx, id)
}

// ─── Store ────────────────────────────────────────────────────────────────────

type MovementStore struct {
	pool querier
}

type MovementReferenceConflict struct {
	ActiveExercises           int `json:"active_exercises"`
	ActiveWorkoutExercises    int `json:"active_workout_exercises"`
	ActiveWorkoutAlternatives int `json:"active_workout_alternatives"`
}

type MovementDeleteReferenceCounts struct {
	Total       int `json:"total"`
	Active      int `json:"active"`
	SoftDeleted int `json:"soft_deleted"`
	Catalog     int `json:"catalog"`
	UserOwned   int `json:"user_owned"`
}

type MovementDeletePreview struct {
	Exercises                   MovementDeleteReferenceCounts `json:"exercises"`
	WorkoutExercises            MovementDeleteReferenceCounts `json:"workout_exercises"`
	WorkoutExerciseAlternatives MovementDeleteReferenceCounts `json:"workout_exercise_alternatives"`
}

type MovementDeleteResolution struct {
	ReassignTo *string `json:"reassign_to"`
	Cascade    bool    `json:"cascade"`
}

type InvalidMovementResolutionError struct{ Reason string }

func (e *InvalidMovementResolutionError) Error() string { return "invalid movement resolution: " + e.Reason }

func (e *MovementReferenceConflict) Error() string { return "movement has active references" }

// UnknownMusclesError reports muscle_links names that match no row in muscles.
type UnknownMusclesError struct{ Names []string }

func (e *UnknownMusclesError) Error() string {
	return "unknown muscles: " + strings.Join(e.Names, ", ")
}

func NewMovementStore(pool querier) *MovementStore {
	return &MovementStore{pool: pool}
}

func (s *MovementStore) DeletePreview(ctx context.Context, id string) (MovementDeletePreview, error) {
	return movementDeletePreview(ctx, s.pool, id)
}

func movementDeletePreview(ctx context.Context, q queryRower, id string) (MovementDeletePreview, error) {
	var preview MovementDeletePreview
	err := q.QueryRow(ctx, `
		SELECT
			e.total, e.active, e.soft_deleted, e.catalog, e.user_owned,
			we.total, we.active, we.soft_deleted, we.catalog, we.user_owned,
			wea.total, wea.active, wea.soft_deleted, wea.catalog, wea.user_owned
		FROM movements m
		CROSS JOIN LATERAL (
			SELECT count(*) AS total,
			       count(*) FILTER (WHERE deleted_at IS NULL) AS active,
			       count(*) FILTER (WHERE deleted_at IS NOT NULL) AS soft_deleted,
			       count(*) FILTER (WHERE NOT is_custom) AS catalog,
			       count(*) FILTER (WHERE is_custom) AS user_owned
			FROM exercises WHERE movement_id = m.id
		) e
		CROSS JOIN LATERAL (
			SELECT count(*) AS total,
			       count(*) FILTER (WHERE w.deleted_at IS NULL) AS active,
			       count(*) FILTER (WHERE w.deleted_at IS NOT NULL) AS soft_deleted,
			       count(*) FILTER (WHERE w.workout_type = 'professional') AS catalog,
			       count(*) FILTER (WHERE w.workout_type = 'personalized') AS user_owned
			FROM workout_exercises wx
			JOIN workouts w ON w.id = wx.workout_id
			WHERE wx.movement_id = m.id
		) we
		CROSS JOIN LATERAL (
			SELECT count(*) AS total,
			       count(*) FILTER (WHERE w.deleted_at IS NULL) AS active,
			       count(*) FILTER (WHERE w.deleted_at IS NOT NULL) AS soft_deleted,
			       count(*) FILTER (WHERE w.workout_type = 'professional') AS catalog,
			       count(*) FILTER (WHERE w.workout_type = 'personalized') AS user_owned
			FROM workout_exercise_alternatives wa
			JOIN workout_exercises parent ON parent.id = wa.workout_exercise_id
			JOIN workouts w ON w.id = parent.workout_id
			WHERE wa.movement_id = m.id
		) wea
		WHERE m.id = $1`, id).Scan(
		&preview.Exercises.Total, &preview.Exercises.Active, &preview.Exercises.SoftDeleted,
		&preview.Exercises.Catalog, &preview.Exercises.UserOwned,
		&preview.WorkoutExercises.Total, &preview.WorkoutExercises.Active, &preview.WorkoutExercises.SoftDeleted,
		&preview.WorkoutExercises.Catalog, &preview.WorkoutExercises.UserOwned,
		&preview.WorkoutExerciseAlternatives.Total, &preview.WorkoutExerciseAlternatives.Active,
		&preview.WorkoutExerciseAlternatives.SoftDeleted, &preview.WorkoutExerciseAlternatives.Catalog,
		&preview.WorkoutExerciseAlternatives.UserOwned,
	)
	return preview, err
}

// ListMuscles returns all muscles ordered by group then name.
func (s *MovementStore) ListMuscles(ctx context.Context) ([]Muscle, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, name, muscle_group, body_region FROM muscles ORDER BY muscle_group, name`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Muscle
	for rows.Next() {
		var m Muscle
		if err := rows.Scan(&m.ID, &m.Name, &m.MuscleGroup, &m.BodyRegion); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if out == nil {
		out = []Muscle{}
	}
	return out, rows.Err()
}

// ─── Admin / catalog reads ────────────────────────────────────────────────────

// ListApproved returns all approved movements ordered by name.
func (s *MovementStore) ListApproved(ctx context.Context) ([]Movement, error) {
	rows, err := s.pool.Query(ctx,
		movementSelect+` WHERE m.catalog_status = 'approved' AND m.deleted_at IS NULL ORDER BY m.name`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Movement
	for rows.Next() {
		var m Movement
		if err := scanMovement(ctx, rows, &m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListPending returns movements awaiting catalog review.
func (s *MovementStore) ListPending(ctx context.Context) ([]Movement, error) {
	rows, err := s.pool.Query(ctx,
		movementSelect+` WHERE m.catalog_status = 'pending' AND m.deleted_at IS NULL ORDER BY m.created_at`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Movement
	for rows.Next() {
		var m Movement
		if err := scanMovement(ctx, rows, &m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if out == nil {
		out = []Movement{}
	}
	return out, rows.Err()
}

// ListCatalog returns all catalog movements (is_custom = false) ordered by name.
func (s *MovementStore) ListCatalog(ctx context.Context) ([]Movement, error) {
	rows, err := s.pool.Query(ctx,
		movementSelect+` WHERE m.is_custom = false AND m.deleted_at IS NULL ORDER BY m.name`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Movement
	for rows.Next() {
		var m Movement
		if err := scanMovement(ctx, rows, &m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// escapeLike escapes LIKE/ILIKE metacharacters (using Postgres's default
// backslash escape) so a search for "%" or "_" matches those characters
// literally instead of every name.
func escapeLike(s string) string {
	return likeEscaper.Replace(s)
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// ListCatalogByName returns catalog movements (is_custom = false) whose name
// contains q (case-insensitive), ordered by name.
func (s *MovementStore) ListCatalogByName(ctx context.Context, q string) ([]Movement, error) {
	rows, err := s.pool.Query(ctx,
		movementSelect+` WHERE m.is_custom = false AND m.deleted_at IS NULL AND m.name ILIKE '%' || $1 || '%' ORDER BY m.name LIMIT 20`,
		escapeLike(q),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Movement
	for rows.Next() {
		var m Movement
		if err := scanMovement(ctx, rows, &m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if out == nil {
		out = []Movement{}
	}
	return out, rows.Err()
}

// AdminList returns all movements filtered by optional name substring (q),
// catalog_status, created_by, and/or created_after.
func (s *MovementStore) AdminList(ctx context.Context, q, catalogStatus, createdBy string, createdAfter *time.Time, deletedOnly bool) ([]Movement, error) {
	conditions := []string{"m.deleted_at IS NULL"}
	if deletedOnly {
		conditions = []string{"m.deleted_at IS NOT NULL"}
	}
	args := []any{}
	n := 1

	// Match each whitespace-separated token of q independently (AND) so word
	// order and gaps don't matter: "bench press" matches "Barbell Bench Press",
	// and "FilterTest 123" matches "FilterTest Approved 123".
	for _, tok := range strings.Fields(q) {
		conditions = append(conditions, fmt.Sprintf("m.name ILIKE '%%' || $%d || '%%'", n))
		args = append(args, escapeLike(tok))
		n++
	}
	if catalogStatus != "" {
		conditions = append(conditions, fmt.Sprintf("m.catalog_status = $%d", n))
		args = append(args, catalogStatus)
		n++
	}
	if createdBy != "" {
		conditions = append(conditions, fmt.Sprintf("m.created_by = $%d", n))
		args = append(args, createdBy)
		n++
	}
	if createdAfter != nil {
		conditions = append(conditions, fmt.Sprintf("m.created_at >= $%d", n))
		args = append(args, *createdAfter)
		n++
	}

	query := movementSelect
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY m.name"

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Movement
	for rows.Next() {
		var m Movement
		if err := scanMovement(ctx, rows, &m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if out == nil {
		out = []Movement{}
	}
	return out, rows.Err()
}

// SoftDelete marks a movement deleted while preserving its relationships.
func (s *MovementStore) SoftDelete(ctx context.Context, id string) (Movement, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Movement{}, err
	}
	defer tx.Rollback(ctx)
	var refs MovementReferenceConflict
	if err := tx.QueryRow(ctx, `
		SELECT
		  (SELECT count(*) FROM exercises e WHERE e.movement_id=$1 AND e.deleted_at IS NULL),
		  (SELECT count(*) FROM workout_exercises we JOIN workouts w ON w.id=we.workout_id WHERE we.movement_id=$1 AND w.deleted_at IS NULL),
		  (SELECT count(*) FROM workout_exercise_alternatives wea JOIN workout_exercises we ON we.id=wea.workout_exercise_id JOIN workouts w ON w.id=we.workout_id WHERE wea.movement_id=$1 AND w.deleted_at IS NULL)`, id).Scan(&refs.ActiveExercises, &refs.ActiveWorkoutExercises, &refs.ActiveWorkoutAlternatives); err != nil {
		return Movement{}, err
	}
	if refs.ActiveExercises+refs.ActiveWorkoutExercises+refs.ActiveWorkoutAlternatives > 0 {
		return Movement{}, &refs
	}
	var m Movement
	err = scanMovement(ctx, tx.QueryRow(ctx,
		`WITH updated AS (UPDATE movements SET deleted_at=now() WHERE id=$1 RETURNING id) `+
			movementSelect+` WHERE m.id IN (SELECT id FROM updated)`, id,
	), &m)
	if err != nil {
		return Movement{}, err
	}
	if err := rejectCatalogSuggestionsFor(ctx, tx, id, nil, fmt.Sprintf("Movement %q was moved to the trash", m.Name)); err != nil {
		return Movement{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Movement{}, err
	}
	return m, nil
}

// Restore takes a movement out of the trash. Suggestions rejected when it went
// in stay rejected.
func (s *MovementStore) Restore(ctx context.Context, id string) (Movement, error) {
	var m Movement
	err := scanMovement(ctx, s.pool.QueryRow(ctx,
		`WITH updated AS (UPDATE movements SET deleted_at=NULL WHERE id=$1 AND deleted_at IS NOT NULL RETURNING id) `+
			movementSelect+` WHERE m.id IN (SELECT id FROM updated)`, id,
	), &m)
	return m, err
}

// ─── Admin writes ─────────────────────────────────────────────────────────────

// Create inserts a new movement. Admin-created movements start at pending status.
func (s *MovementStore) Create(ctx context.Context, createdBy, name, category string,
	muscleLinks []MuscleLink, icon string, videoURL, notes *string, photo []byte,
	instructions json.RawMessage, catalogStatus string, catalogNote *string,
) (Movement, error) {
	if icon == "" {
		icon = "figure.strengthtraining.traditional"
	}
	if catalogStatus == "" {
		catalogStatus = "pending"
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Movement{}, err
	}
	defer tx.Rollback(ctx)

	slug, err := reserveSlug(ctx, tx, toSlug(name))
	if err != nil {
		return Movement{}, err
	}

	var id string
	err = tx.QueryRow(ctx,
		`INSERT INTO movements (name, category, icon, video_url, notes, catalog_status, catalog_note, created_by, photo, slug, instructions)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		 RETURNING id`,
		name, category, icon, videoURL, notes, catalogStatus, catalogNote, createdBy, photo, slug, instructions,
	).Scan(&id)
	if err != nil {
		return Movement{}, err
	}

	if err = setMuscles(ctx, tx, id, muscleLinks); err != nil {
		return Movement{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Movement{}, err
	}
	return s.fetchByID(ctx, id)
}

// Update modifies an existing movement. If updatePhoto is true, photo is set to
// the provided value (nil clears it).
func (s *MovementStore) Update(ctx context.Context, id, name, category string,
	muscleLinks []MuscleLink, icon string, videoURL, notes *string, photo []byte, updatePhoto bool,
	instructions, secondaryMuscles json.RawMessage,
	commonMistakes, cues, catalogNote *string,
) (Movement, error) {
	if icon == "" {
		icon = "figure.strengthtraining.traditional"
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Movement{}, err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx,
		`UPDATE movements SET name=$1, category=$2, icon=$3, video_url=$4, notes=$5,
		 photo=CASE WHEN $6 THEN $7 ELSE photo END, instructions=COALESCE($8, instructions),
		 secondary_muscles=COALESCE($9, secondary_muscles),
		 common_mistakes=COALESCE($10, common_mistakes), cues=COALESCE($11, cues),
		 catalog_note=COALESCE($12, catalog_note), updated_at=now() WHERE id=$13`,
		name, category, icon, videoURL, notes, updatePhoto, photo, instructions,
		secondaryMuscles, commonMistakes, cues, catalogNote, id,
	)
	if err != nil {
		return Movement{}, err
	}

	if err = setMuscles(ctx, tx, id, muscleLinks); err != nil {
		return Movement{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Movement{}, err
	}
	return s.fetchByID(ctx, id)
}

// AdminPatch performs a partial update on a movement. Only non-nil fields are changed.
// Editable fields: name, category, video_url, notes, instructions, muscle links.
// A non-nil muscleLinks replaces the movement's links; every name must already
// exist in muscles, or the patch fails with *UnknownMusclesError.
func (s *MovementStore) AdminPatch(ctx context.Context, id string, name, category, videoURL, notes *string, instructions json.RawMessage, muscleLinks *[]MuscleLink) (Movement, error) {
	setClauses := []string{}
	args := []any{id}
	n := 1

	if name != nil {
		n++
		setClauses = append(setClauses, fmt.Sprintf("name = $%d", n))
		args = append(args, *name)
	}
	if category != nil {
		n++
		setClauses = append(setClauses, fmt.Sprintf("category = $%d", n))
		args = append(args, *category)
	}
	if videoURL != nil {
		n++
		setClauses = append(setClauses, fmt.Sprintf("video_url = $%d", n))
		args = append(args, *videoURL)
	}
	if notes != nil {
		n++
		setClauses = append(setClauses, fmt.Sprintf("notes = $%d", n))
		args = append(args, *notes)
	}
	if instructions != nil {
		n++
		setClauses = append(setClauses, fmt.Sprintf("instructions = $%d", n))
		args = append(args, instructions)
	}

	if len(setClauses) == 0 && muscleLinks == nil {
		return s.AdminGetByID(ctx, id)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Movement{}, err
	}
	defer tx.Rollback(ctx)

	setClauses = append(setClauses, "updated_at = now()")
	q := `UPDATE movements SET ` + strings.Join(setClauses, ", ") + ` WHERE id = $1`
	tag, err := tx.Exec(ctx, q, args...)
	if err != nil {
		return Movement{}, err
	}
	if tag.RowsAffected() == 0 {
		return Movement{}, pgx.ErrNoRows
	}

	if muscleLinks != nil {
		if err := setMuscles(ctx, tx, id, *muscleLinks); err != nil {
			return Movement{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Movement{}, err
	}

	// Re-read through the shared select so the returned Movement reflects the
	// updated row. A single data-modifying CTE can't be used here: movementSelect
	// reads FROM movements (including correlated muscle subqueries), which in
	// Postgres sees the pre-UPDATE snapshot when combined in one statement.
	return s.AdminGetByID(ctx, id)
}

type serializableBeginner interface {
	BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
}

// Delete permanently deletes a movement, active or soft-deleted, with guarded
// resolution. Active movements skip the soft-delete step so a referenced
// movement can be removed in one operation.
func (s *MovementStore) Delete(ctx context.Context, id, deletedBy string, expected MovementDeletePreview, resolution *MovementDeleteResolution) error {
	err := s.deleteOnce(ctx, id, deletedBy, expected, resolution)
	if !isSerializationFailure(err) {
		return err
	}
	preview, previewErr := s.DeletePreview(ctx, id)
	if previewErr != nil {
		return err
	}
	return &StaleDeletePreviewError{Preview: preview}
}

func (s *MovementStore) deleteOnce(ctx context.Context, id, deletedBy string, expected MovementDeletePreview, resolution *MovementDeleteResolution) error {
	beginner, ok := s.pool.(serializableBeginner)
	if !ok {
		return errors.New("movement store does not support transactions")
	}
	tx, err := beginner.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil { return err }
	defer tx.Rollback(ctx)

	var operationID string
	if err := tx.QueryRow(ctx, `SELECT gen_random_uuid()`).Scan(&operationID); err != nil { return err }
	var sourceName string
	if err := tx.QueryRow(ctx, `SELECT name FROM movements WHERE id=$1 FOR UPDATE`, id).Scan(&sourceName); err != nil { return err }
	actual, err := movementDeletePreview(ctx, tx, id)
	if err != nil { return err }
	if actual != expected { return &StaleDeletePreviewError{Preview: actual} }

	hasReferences := actual.Exercises.Total+actual.WorkoutExercises.Total+actual.WorkoutExerciseAlternatives.Total > 0
	if hasReferences && (resolution == nil || (resolution.ReassignTo == nil && !resolution.Cascade)) {
		return &InvalidMovementResolutionError{Reason: "resolution_required"}
	}
	if resolution != nil && resolution.ReassignTo != nil && resolution.Cascade {
		return &InvalidMovementResolutionError{Reason: "choose_reassign_or_cascade"}
	}
	var replacementName string
	if resolution != nil && resolution.ReassignTo != nil {
		if *resolution.ReassignTo == id { return &InvalidMovementResolutionError{Reason: "replacement_is_source"} }
		if err := tx.QueryRow(ctx, `SELECT name FROM movements WHERE id=$1 AND deleted_at IS NULL FOR SHARE`, *resolution.ReassignTo).Scan(&replacementName); err != nil {
			if errors.Is(err, pgx.ErrNoRows) { return &InvalidMovementResolutionError{Reason: "replacement_not_active"} }
			return err
		}
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO deleted_movements (
			movement_id,name,category,icon,video_url,notes,photo,is_custom,catalog_status,catalog_note,
			slug,instructions,secondary_muscles,common_mistakes,cues,
			status,current_revision_id,created_by,created_at,updated_at,soft_deleted_at,deleted_by,deletion_operation_id)
		SELECT id,name,category,icon,video_url,notes,photo,is_custom,catalog_status,catalog_note,
		       slug,instructions,secondary_muscles,common_mistakes,cues,
		       status,current_revision_id,created_by,created_at,updated_at,COALESCE(deleted_at, now()),$2,$3
		FROM movements WHERE id=$1`, id, deletedBy, operationID)
	if err != nil { return err }

	if resolution != nil && resolution.ReassignTo != nil {
		// Exercise families move with their exercises; a catalog
		// family that would collide with one already on the replacement
		// merges into it.
		if err := retireFamilies(ctx, tx, sourceName, deletedBy, `
			WITH merged AS (
			  SELECT f.id AS from_id, t.id AS to_id
			  FROM exercise_families f
			  JOIN exercise_families t ON t.movement_id = $2 AND t.is_custom = false AND t.deleted_at IS NULL
			                          AND LOWER(t.name) = LOWER(f.name)
			  WHERE f.movement_id = $1 AND f.is_custom = false AND f.deleted_at IS NULL
			), moved_exercises AS (
			  UPDATE exercises e SET family_id = m.to_id FROM merged m WHERE e.family_id = m.from_id
			), moved_slots AS (
			  UPDATE workout_exercises we SET family_id = m.to_id FROM merged m WHERE we.family_id = m.from_id
			)
			UPDATE exercise_families f SET deleted_at = now(), updated_at = now() FROM merged m WHERE f.id = m.from_id
			RETURNING f.id, f.name`,
			id, *resolution.ReassignTo); err != nil { return err }
		// A moved family's figure verdict was for its old movement.
		rows, err := tx.Query(ctx,
			`UPDATE exercise_families SET movement_id=$2, updated_at=now() WHERE movement_id=$1 AND deleted_at IS NULL RETURNING id`,
			id, *resolution.ReassignTo)
		if err != nil { return err }
		var movedFamilies []string
		for rows.Next() {
			var familyID string
			if err := rows.Scan(&familyID); err != nil { rows.Close(); return err }
			movedFamilies = append(movedFamilies, familyID)
		}
		rows.Close()
		if err := rows.Err(); err != nil { return err }
		for _, familyID := range movedFamilies {
			if err := resetFamilyFigure(ctx, tx, familyID); err != nil { return err }
		}
		// An unlinked alternative already on the replacement makes the moved
		// one a duplicate, which nothing in the schema would refuse.
		if _, err := tx.Exec(ctx, `
			DELETE FROM workout_exercise_alternatives a
			WHERE a.movement_id=$1 AND a.exercise_id IS NULL
			  AND EXISTS (SELECT 1 FROM workout_exercise_alternatives b
			              WHERE b.workout_exercise_id=a.workout_exercise_id AND b.movement_id=$2 AND b.exercise_id IS NULL)`,
			id, *resolution.ReassignTo); err != nil { return err }
		for _, query := range []string{
			`UPDATE exercises SET movement_id=$2, movement_name=$3 WHERE movement_id=$1`,
			`UPDATE workout_exercises SET movement_id=$2, movement_name=$3 WHERE movement_id=$1`,
			// A linked alternative keeps its exercise's name.
			`UPDATE workout_exercise_alternatives SET movement_id=$2, movement_name=CASE WHEN exercise_id IS NULL THEN $3 ELSE movement_name END WHERE movement_id=$1`,
		} {
			if _, err := tx.Exec(ctx, query, id, *resolution.ReassignTo, replacementName); err != nil { return err }
		}
	} else if resolution != nil && resolution.Cascade {
		rows, err := tx.Query(ctx, `SELECT id FROM exercises WHERE movement_id=$1 ORDER BY id FOR UPDATE`, id)
		if err != nil { return err }
		var exerciseIDs []string
		for rows.Next() {
			var exerciseID string
			if err := rows.Scan(&exerciseID); err != nil { rows.Close(); return err }
			exerciseIDs = append(exerciseIDs, exerciseID)
		}
		if err := rows.Err(); err != nil { rows.Close(); return err }
		rows.Close()
		for _, exerciseID := range exerciseIDs {
			preview, err := exerciseDeletePreview(ctx, tx, exerciseID)
			if err != nil { return err }
			if err := archiveAndDeleteExercise(ctx, tx, exerciseID, deletedBy, operationID, preview, true); err != nil { return err }
		}
		if _, err := tx.Exec(ctx, `DELETE FROM workout_exercise_alternatives WHERE movement_id=$1`, id); err != nil { return err }
		if err := removeMovementWorkoutEntries(ctx, tx, id); err != nil { return err }
	}

	// Families left on the movement have no exercises; retire them so the
	// foreign key's SET NULL cannot collide with a movement-less catalog family.
	if err := retireFamilies(ctx, tx, sourceName, deletedBy,
		`UPDATE exercise_families SET deleted_at=now(), updated_at=now() WHERE movement_id=$1 AND deleted_at IS NULL RETURNING id, name`, id); err != nil { return err }
	tag, err := tx.Exec(ctx, `DELETE FROM movements WHERE id=$1`, id)
	if err != nil { return err }
	if tag.RowsAffected() == 0 { return pgx.ErrNoRows }
	if err := rejectCatalogSuggestionsFor(ctx, tx, id, &deletedBy, fmt.Sprintf("Movement %q was deleted", sourceName)); err != nil { return err }
	counts, err := json.Marshal(actual)
	if err != nil { return err }
	if _, err := tx.Exec(ctx, `INSERT INTO catalog_deletions (entity_type,entity_id,deleted_by,dependent_row_counts,deletion_operation_id) VALUES ('movement',$1,$2,$3,$4)`, id, deletedBy, string(counts), operationID); err != nil { return err }
	return tx.Commit(ctx)
}

// removeMovementWorkoutEntries deletes every workout entry that uses the
// movement, in catalog and user-owned workouts alike, leaving the workouts
// themselves in place. Session history survives: set and pain logs already
// SET NULL, and exercise_log_notes (a bare FK) is detached here first. A
// choice group left with fewer than two members is dissolved, since the app
// treats a one-option choice as invalid (see ensureChoiceCanLoseMember).
func removeMovementWorkoutEntries(ctx context.Context, tx pgx.Tx, movementID string) error {
	if _, err := tx.Exec(ctx, `
		UPDATE exercise_log_notes SET exercise_id=NULL
		WHERE exercise_id IN (SELECT id FROM workout_exercises WHERE movement_id=$1)`, movementID); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `
		DELETE FROM workout_exercises WHERE movement_id=$1
		RETURNING superset_id`, movementID)
	if err != nil {
		return err
	}
	groupIDs := []string{}
	for rows.Next() {
		var groupID *string
		if err := rows.Scan(&groupID); err != nil {
			rows.Close()
			return err
		}
		if groupID != nil {
			groupIDs = append(groupIDs, *groupID)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(groupIDs) == 0 {
		return nil
	}
	_, err = tx.Exec(ctx, `
		DELETE FROM workout_supersets s
		WHERE s.id = ANY($1::uuid[]) AND s.group_kind='choice'
		  AND (SELECT count(*) FROM workout_exercises we WHERE we.superset_id=s.id) < 2`, groupIDs)
	return err
}

// AdminGetByID preserves raw media for the existing admin editor. Ordinary
// reads use GetByID and must never call this method.
func (s *MovementStore) AdminGetByID(ctx context.Context, id string) (Movement, error) {
	m, err := s.GetByID(ctx, id)
	if err != nil {
		return m, err
	}
	err = s.pool.QueryRow(ctx, `SELECT video_url, photo IS NOT NULL FROM movements WHERE id=$1 AND deleted_at IS NULL`, id).Scan(&m.VideoURL, &m.HasPhoto)
	return m, err
}

// GetPhoto returns verified photo bytes for a movement, or nil if none.
func (s *MovementStore) GetPhoto(ctx context.Context, id string) ([]byte, error) {
	var photo []byte
	err := s.pool.QueryRow(ctx, `SELECT photo FROM movements WHERE id = $1 AND deleted_at IS NULL AND media_verified('movement', id, 'photo', photo)`, id).Scan(&photo)
	if err != nil {
		return nil, err
	}
	return photo, nil
}

// ─── User custom movement methods ─────────────────────────────────────────────

// ListMine returns all custom movements created by userID, newest first.
func (s *MovementStore) ListMine(ctx context.Context, userID string) ([]Movement, error) {
	rows, err := s.pool.Query(ctx,
		movementSelect+` WHERE m.is_custom = true AND m.created_by = $1 AND m.deleted_at IS NULL ORDER BY m.created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Movement
	for rows.Next() {
		var m Movement
		if err := scanMovement(ctx, rows, &m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// CreateMine inserts a user-created custom movement (private, is_custom=true).
func (s *MovementStore) CreateMine(ctx context.Context, userID, name, category string,
	muscleLinks []MuscleLink, icon string, videoURL, notes *string, photo []byte,
) (Movement, error) {
	if icon == "" {
		icon = "figure.strengthtraining.traditional"
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Movement{}, err
	}
	defer tx.Rollback(ctx)

	slug, err := reserveSlug(ctx, tx, toSlug(name))
	if err != nil {
		return Movement{}, err
	}

	var id string
	err = tx.QueryRow(ctx,
		`INSERT INTO movements (name, category, icon, video_url, notes, is_custom, catalog_status, created_by, photo, slug)
		 VALUES ($1, $2, $3, $4, $5, true, 'private', $6, $7, $8)
		 RETURNING id`,
		name, category, icon, videoURL, notes, userID, photo, slug,
	).Scan(&id)
	if err != nil {
		return Movement{}, err
	}

	if err = setMuscles(ctx, tx, id, muscleLinks); err != nil {
		return Movement{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Movement{}, err
	}
	return s.fetchByID(ctx, id)
}

// UpdateMine updates a user's own custom movement.
// Fails (no rows) if not owned by userID or already approved.
func (s *MovementStore) UpdateMine(ctx context.Context, id, userID, name, category string,
	muscleLinks []MuscleLink, icon string, videoURL, notes *string, photo []byte, updatePhoto bool,
) (Movement, error) {
	if icon == "" {
		icon = "figure.strengthtraining.traditional"
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Movement{}, err
	}
	defer tx.Rollback(ctx)

	var tag pgconn.CommandTag
	if updatePhoto {
		tag, err = tx.Exec(ctx,
			`UPDATE movements SET name=$1, category=$2, icon=$3, video_url=$4, notes=$5, photo=$6, updated_at=now()
			 WHERE id=$7 AND created_by=$8 AND is_custom=true AND catalog_status != 'approved'`,
			name, category, icon, videoURL, notes, photo, id, userID,
		)
	} else {
		tag, err = tx.Exec(ctx,
			`UPDATE movements SET name=$1, category=$2, icon=$3, video_url=$4, notes=$5, updated_at=now()
			 WHERE id=$6 AND created_by=$7 AND is_custom=true AND catalog_status != 'approved'`,
			name, category, icon, videoURL, notes, id, userID,
		)
	}
	if err != nil {
		return Movement{}, err
	}
	if tag.RowsAffected() == 0 {
		return Movement{}, pgx.ErrNoRows
	}

	if err = setMuscles(ctx, tx, id, muscleLinks); err != nil {
		return Movement{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Movement{}, err
	}
	return s.fetchByID(ctx, id)
}

// SubmitMine sets catalog_status to 'pending' for a movement owned by userID.
func (s *MovementStore) SubmitMine(ctx context.Context, id, userID string) (Movement, error) {
	_, err := s.pool.Exec(ctx,
		`UPDATE movements SET catalog_status='pending', updated_at=now()
		 WHERE id=$1 AND created_by=$2 AND is_custom=true AND catalog_status IN ('private','rejected')`,
		id, userID,
	)
	if err != nil {
		return Movement{}, err
	}
	var m Movement
	// Read back the caller's own row only: the update above is scoped to it,
	// and another user's private movement must read as not found.
	err = scanMovement(ctx, s.pool.QueryRow(ctx,
		movementSelect+` WHERE m.id = $1 AND m.created_by = $2 AND m.deleted_at IS NULL`, id, userID,
	), &m)
	return m, err
}

// AdminApprove promotes a movement to the approved catalog.
func (s *MovementStore) AdminApprove(ctx context.Context, id string) (Movement, error) {
	_, err := s.pool.Exec(ctx,
		`UPDATE movements
		 SET catalog_status='approved', is_custom=false, catalog_note=NULL, updated_at=now()
		 WHERE id=$1`,
		id,
	)
	if err != nil {
		return Movement{}, err
	}
	return s.fetchByID(ctx, id)
}

// AdminReject rejects a pending movement with a note.
func (s *MovementStore) AdminReject(ctx context.Context, id, note string) (Movement, error) {
	_, err := s.pool.Exec(ctx,
		`UPDATE movements
		 SET catalog_status='rejected', catalog_note=$2, updated_at=now()
		 WHERE id=$1`,
		id, note,
	)
	if err != nil {
		return Movement{}, err
	}
	return s.fetchByID(ctx, id)
}

// ListPublicFiltered returns approved catalog movements matching optional filters,
// paginated. Returns (movements, total, error).
func (s *MovementStore) ListPublicFiltered(ctx context.Context, search, category, muscle string, page, limit int) ([]Movement, int, error) {
	conditions := []string{"m.catalog_status = 'approved'", "m.deleted_at IS NULL"}
	args := []any{}
	n := 1

	if search != "" {
		conditions = append(conditions, fmt.Sprintf("m.name ILIKE '%%' || $%d || '%%'", n))
		args = append(args, escapeLike(search))
		n++
	}
	if category != "" {
		conditions = append(conditions, fmt.Sprintf("m.category = $%d", n))
		args = append(args, category)
		n++
	}
	if muscle != "" {
		conditions = append(conditions, fmt.Sprintf(
			`EXISTS (SELECT 1 FROM movement_muscles mm JOIN muscles mu ON mu.id = mm.muscle_id WHERE mm.movement_id = m.id AND lower(mu.name) = lower($%d))`,
			n,
		))
		args = append(args, muscle)
		n++
	}

	where := "WHERE " + strings.Join(conditions, " AND ")

	var total int
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM movements m "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	if limit <= 0 {
		limit = 20
	}
	if page <= 0 {
		page = 1
	}
	offset := (page - 1) * limit

	pageQuery := movementSelect + " " + where +
		fmt.Sprintf(" ORDER BY m.name LIMIT $%d OFFSET $%d", n, n+1)
	rows, err := s.pool.Query(ctx, pageQuery, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []Movement
	for rows.Next() {
		var m Movement
		if err := scanMovement(ctx, rows, &m); err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	if out == nil {
		out = []Movement{}
	}
	return out, total, rows.Err()
}

// ListDistinctCategories returns all distinct non-empty categories from approved movements.
func (s *MovementStore) ListDistinctCategories(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT category FROM movements WHERE catalog_status = 'approved' AND deleted_at IS NULL AND category != '' ORDER BY category`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if out == nil {
		out = []string{}
	}
	return out, rows.Err()
}

// DeleteMine removes a user's own custom movement. Approved movements cannot be deleted.
func (s *MovementStore) DeleteMine(ctx context.Context, id, userID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var name string
	if err := tx.QueryRow(ctx,
		`DELETE FROM movements WHERE id=$1 AND created_by=$2 AND is_custom=true AND catalog_status != 'approved' RETURNING name`,
		id, userID,
	).Scan(&name); err != nil {
		return err
	}
	if err := rejectCatalogSuggestionsFor(ctx, tx, id, nil, fmt.Sprintf("Movement %q was deleted", name)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// retireFamilies runs update, which retires exercise families and returns
// each one's id and name, and rejects the pending suggestions that target
// them: they went with the movement being deleted.
func retireFamilies(ctx context.Context, tx pgx.Tx, movementName, deletedBy, update string, args ...any) error {
	rows, err := tx.Query(ctx, update, args...)
	if err != nil {
		return err
	}
	type family struct{ id, name string }
	var retired []family
	for rows.Next() {
		var f family
		if err := rows.Scan(&f.id, &f.name); err != nil {
			rows.Close()
			return err
		}
		retired = append(retired, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, f := range retired {
		if err := rejectCatalogSuggestionsFor(ctx, tx, f.id, &deletedBy,
			fmt.Sprintf("Family %q was retired when movement %q was deleted", f.name, movementName)); err != nil {
			return err
		}
	}
	return nil
}
