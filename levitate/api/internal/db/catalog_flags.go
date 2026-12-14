package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNoProfile reports that the flagging user has no user_profiles row.
//
// catalog_flags.flagged_by references user_profiles, so a user who has not
// completed profile creation cannot flag. Until flagging was opened to the free
// tier this was unreachable — the entitlement middleware rejected those users
// before the insert — so the FK violation surfaced as a blanket 500.
var ErrNoProfile = errors.New("flagging user has no profile")

// ErrRemoveExercise reports a "remove" resolution on an exercise flag.
//
// Remove flips is_custom on the flagged item, which for a catalog exercise
// would leave it owned by nobody; admin archive / delete cover that instead.
var ErrRemoveExercise = errors.New("remove is not supported for exercise flags")

// ExerciseFlagCategories are the categories an exercise flag may carry,
// matching catalog_flags_category_check.
var ExerciseFlagCategories = []string{
	"wrong_video", "wrong_muscles", "wrong_name", "wrong_equipment", "duplicate", "other",
}

type CatalogFlag struct {
	ID        string    `json:"id"`
	ItemType  string    `json:"item_type"`
	ItemID    string    `json:"item_id"`
	FlaggedBy string    `json:"flagged_by"`
	Category  *string   `json:"category,omitempty"`
	Reason    string    `json:"reason"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CatalogFlagDetail embeds a CatalogFlag with the display name of the flagged item.
//
// For an exercise, item_name is the raw exercise name; resistance_type and
// weight_type let the client add the implement as ExerciseNaming does.
type CatalogFlagDetail struct {
	CatalogFlag
	ItemName       string  `json:"item_name"`
	MovementName   *string `json:"movement_name,omitempty"`
	ResistanceType *string `json:"resistance_type,omitempty"`
	WeightType     *string `json:"weight_type,omitempty"`
	OpenFlagCount  *int    `json:"open_flag_count,omitempty"`
}

type CatalogFlagStore struct {
	pool *pgxpool.Pool
}

func NewCatalogFlagStore(pool *pgxpool.Pool) *CatalogFlagStore {
	return &CatalogFlagStore{pool: pool}
}

// Flag inserts a new catalog flag for the given item type and ID. category is
// nil for item types that do not use one.
// Returns (flag, true, nil) on a new insert and (zero, false, nil) when the
// same user already has an open flag on the same item (duplicate suppressed by
// the partial unique index on item_type, item_id, flagged_by WHERE open).
func (s *CatalogFlagStore) Flag(ctx context.Context, itemType, itemID, userID string, category *string, reason string) (CatalogFlag, bool, error) {
	var f CatalogFlag
	err := s.pool.QueryRow(ctx,
		`INSERT INTO catalog_flags (item_type, item_id, flagged_by, category, reason)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (item_type, item_id, flagged_by) WHERE status = 'open' DO NOTHING
		 RETURNING `+catalogFlagCols,
		itemType, itemID, userID, category, reason,
	).Scan(f.scanDest()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return CatalogFlag{}, false, nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) &&
		pgErr.Code == "23503" && // foreign_key_violation
		pgErr.ConstraintName == "catalog_flags_flagged_by_fkey" {
		return CatalogFlag{}, false, ErrNoProfile
	}
	if err != nil {
		return CatalogFlag{}, false, err
	}
	return f, true, nil
}

const catalogFlagCols = `id, item_type, item_id, flagged_by, category, reason, status, created_at, updated_at`

func (f *CatalogFlag) scanDest() []any {
	return []any{&f.ID, &f.ItemType, &f.ItemID, &f.FlaggedBy, &f.Category, &f.Reason, &f.Status, &f.CreatedAt, &f.UpdatedAt}
}

// IsCatalogExercise reports whether id names a live catalog (non-custom)
// exercise. A malformed id is reported as not found.
func (s *CatalogFlagStore) IsCatalogExercise(ctx context.Context, id string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM exercises WHERE id = $1 AND is_custom = false AND deleted_at IS NULL)`,
		id,
	).Scan(&ok)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "22P02" { // invalid_text_representation
		return false, nil
	}
	return ok, err
}

// ListOpen returns open flags with the display name of each flagged item.
// An empty itemType returns movement, band and machine flags only — shipped
// iOS admin builds would offer "remove" on an exercise flag. Pass "exercise"
// for exercise flags.
func (s *CatalogFlagStore) ListOpen(ctx context.Context, itemType string) ([]CatalogFlagDetail, error) {
	if itemType == "" {
		return s.listOpen(ctx, `f.item_type IN ('movement', 'band_type', 'machine_type')`)
	}
	return s.listOpen(ctx, `f.item_type = $1`, itemType)
}

// ListOpenForExercise returns the open flags on one exercise.
func (s *CatalogFlagStore) ListOpenForExercise(ctx context.Context, exerciseID string) ([]CatalogFlagDetail, error) {
	return s.listOpen(ctx, `f.item_type = 'exercise' AND f.item_id = $1`, exerciseID)
}

func (s *CatalogFlagStore) listOpen(ctx context.Context, where string, args ...any) ([]CatalogFlagDetail, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT f.id, f.item_type, f.item_id, f.flagged_by, f.category, f.reason, f.status,
		       f.created_at, f.updated_at,
		       COALESCE(m.name, bt.company || ' ' || bt.color, mt.name, e.name, '') AS item_name,
		       CASE WHEN e.id IS NOT NULL THEN COALESCE(em.name, e.movement_name) END AS movement_name,
		       e.resistance_type, e.weight_type,
		       CASE WHEN f.item_type = 'exercise' THEN
		           (SELECT COUNT(*)::int FROM catalog_flags o
		             WHERE o.item_type = 'exercise' AND o.item_id = f.item_id AND o.status = 'open')
		       END AS open_flag_count
		FROM catalog_flags f
		LEFT JOIN movements    m  ON f.item_type = 'movement'    AND m.id  = f.item_id
		LEFT JOIN band_types   bt ON f.item_type = 'band_type'   AND bt.id = f.item_id
		LEFT JOIN machine_types mt ON f.item_type = 'machine_type' AND mt.id = f.item_id
		LEFT JOIN exercises    e  ON f.item_type = 'exercise'    AND e.id  = f.item_id
		LEFT JOIN movements    em ON em.id = e.movement_id
		WHERE f.status = 'open' AND `+where+`
		  -- A flag on an exercise in the trash, or one that is gone, has no
		  -- page to open: the admin exercise endpoints return 404 for both.
		  -- A trashed exercise's flags show again when it is restored.
		  AND (f.item_type <> 'exercise' OR (e.id IS NOT NULL AND e.deleted_at IS NULL))
		ORDER BY f.created_at DESC
	`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CatalogFlagDetail
	for rows.Next() {
		var d CatalogFlagDetail
		if err := rows.Scan(append(d.scanDest(),
			&d.ItemName, &d.MovementName, &d.ResistanceType, &d.WeightType, &d.OpenFlagCount,
		)...); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func itemTypeTable(itemType string) string {
	switch itemType {
	case "movement":
		return "movements"
	case "band_type":
		return "band_types"
	case "machine_type":
		return "machine_types"
	case "exercise":
		return "exercises"
	default:
		return ""
	}
}

// GetItemCreator returns the created_by user ID for the given item type and ID.
// Returns an empty string if the item has no creator (e.g. seeded catalog data).
func (s *CatalogFlagStore) GetItemCreator(ctx context.Context, itemType, itemID string) (string, error) {
	table := itemTypeTable(itemType)
	if table == "" {
		return "", nil
	}

	var createdBy *string
	err := s.pool.QueryRow(ctx,
		`SELECT created_by FROM `+table+` WHERE id = $1`,
		itemID,
	).Scan(&createdBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if createdBy == nil {
		return "", nil
	}
	return *createdBy, nil
}

// Resolve marks a flag as resolved.
// action "remove" additionally sets is_custom=true on the flagged item so it
// leaves the public catalog. "none" and "edit" simply close the flag.
// "remove" on an exercise flag returns ErrRemoveExercise and changes nothing.
func (s *CatalogFlagStore) Resolve(ctx context.Context, id, action string) (CatalogFlag, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CatalogFlag{}, err
	}
	defer tx.Rollback(ctx)

	var f CatalogFlag
	err = tx.QueryRow(ctx,
		`UPDATE catalog_flags SET status='resolved', updated_at=NOW()
		 WHERE id=$1
		 RETURNING `+catalogFlagCols,
		id,
	).Scan(f.scanDest()...)
	if err != nil {
		return CatalogFlag{}, err
	}
	if action == "remove" && f.ItemType == "exercise" {
		return CatalogFlag{}, ErrRemoveExercise
	}

	if action == "remove" {
		if table := itemTypeTable(f.ItemType); table != "" {
			if _, err = tx.Exec(ctx,
				`UPDATE `+table+` SET is_custom=TRUE WHERE id=$1`, f.ItemID,
			); err != nil {
				return CatalogFlag{}, err
			}
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return CatalogFlag{}, err
	}
	return f, nil
}

// ResolveAllForExercise resolves every open flag on one exercise and returns
// how many it closed.
func (s *CatalogFlagStore) ResolveAllForExercise(ctx context.Context, exerciseID string) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE catalog_flags SET status='resolved', updated_at=NOW()
		 WHERE item_type='exercise' AND item_id=$1 AND status='open'`,
		exerciseID,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
