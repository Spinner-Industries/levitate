package db

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Reference lists ----------------------------------------------------------------
//
// The small admin-curated lookup tables (equipment, muscles, sports, resistance
// and weight types) share one admin store. They differ only in which of label /
// sort_order / is_active they carry and in what references them, so each is a
// ReferenceListConfig rather than its own store.

// ReferenceListConfig describes one lookup table.
type ReferenceListConfig struct {
	// Key is the URL segment, e.g. "resistance-types".
	Key          string
	Table        string
	HasLabel     bool
	HasSortOrder bool
	HasActive    bool
	// HasBodyRegion marks muscles, whose required body_region is one of
	// MuscleMap's regions (enforced by a CHECK).
	HasBodyRegion bool
	// UsageSQL counts the rows that reference entry t, as a scalar subquery
	// correlated on the alias t.
	UsageSQL string
	// ReferencedByName is true when other tables store the entry's name rather
	// than its id (exercises.resistance_type, exercises.weight_type). Renaming a
	// referenced entry would orphan those rows, so it is refused.
	ReferencedByName bool
}

// ReferenceLists are the lookup tables the admin app manages, keyed by URL segment.
var ReferenceLists = map[string]ReferenceListConfig{
	"equipment": {
		Key: "equipment", Table: "equipment", HasSortOrder: true, HasActive: true,
		UsageSQL: `SELECT count(*) FROM exercises e WHERE e.equipment_id = t.id`,
	},
	"muscles": {
		Key: "muscles", Table: "muscles", HasBodyRegion: true,
		UsageSQL: `SELECT count(*) FROM movement_muscles mm WHERE mm.muscle_id = t.id`,
	},
	"sports": {
		Key: "sports", Table: "sports", HasLabel: true, HasSortOrder: true, HasActive: true,
		// Activities store the name; a rename cascades to them.
		UsageSQL: `SELECT (SELECT count(*) FROM workouts w WHERE w.sport_id = t.id) + (SELECT count(*) FROM activities a WHERE a.sport = t.name)`,
	},
	"resistance-types": {
		Key: "resistance-types", Table: "resistance_types", HasLabel: true, HasSortOrder: true, HasActive: true,
		UsageSQL:         `SELECT count(*) FROM exercises e WHERE e.resistance_type = t.name`,
		ReferencedByName: true,
	},
	"weight-types": {
		Key: "weight-types", Table: "weight_types", HasLabel: true, HasSortOrder: true, HasActive: true,
		UsageSQL:         `SELECT count(*) FROM exercises e WHERE e.weight_type = t.name`,
		ReferencedByName: true,
	},
}

// ReferenceItem is one lookup-table row as the admin app sees it. Fields a
// table lacks are omitted from the JSON.
type ReferenceItem struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Label      *string `json:"label,omitempty"`
	SortOrder  *int    `json:"sort_order,omitempty"`
	IsActive   *bool   `json:"is_active,omitempty"`
	BodyRegion *string `json:"body_region,omitempty"`
	UsageCount int     `json:"usage_count"`
}

// ReferenceItemInput is a create or update. Nil fields keep their current (or
// default) value; fields the table lacks are ignored.
type ReferenceItemInput struct {
	Name      string
	Label     *string
	SortOrder *int
	IsActive  *bool
	// BodyRegion is required on create for lists with HasBodyRegion.
	BodyRegion *string
}

var (
	ErrReferenceDuplicate  = errors.New("an entry with that name already exists")
	ErrReferenceNotFound   = errors.New("reference entry not found")
	ErrReferenceBodyRegion = errors.New("body_region must be one of MuscleMap's regions")
)

// ReferenceInUseError is returned when a delete or rename would break rows that
// reference the entry.
type ReferenceInUseError struct {
	Count int
}

func (e *ReferenceInUseError) Error() string {
	return fmt.Sprintf("in use by %d row(s)", e.Count)
}

type ReferenceListStore struct {
	pool *pgxpool.Pool
}

func NewReferenceListStore(pool *pgxpool.Pool) *ReferenceListStore {
	return &ReferenceListStore{pool: pool}
}

func (c ReferenceListConfig) selectCols() string {
	cols := []string{"t.id", "t.name"}
	if c.HasLabel {
		cols = append(cols, "t.label")
	}
	if c.HasSortOrder {
		cols = append(cols, "t.sort_order")
	}
	if c.HasActive {
		cols = append(cols, "t.is_active")
	}
	if c.HasBodyRegion {
		cols = append(cols, "t.body_region")
	}
	return strings.Join(cols, ", ") + ", (" + c.UsageSQL + ")::int"
}

func (c ReferenceListConfig) scan(row pgx.Row) (*ReferenceItem, error) {
	var item ReferenceItem
	dest := []any{&item.ID, &item.Name}
	if c.HasLabel {
		item.Label = new(string)
		dest = append(dest, item.Label)
	}
	if c.HasSortOrder {
		item.SortOrder = new(int)
		dest = append(dest, item.SortOrder)
	}
	if c.HasActive {
		item.IsActive = new(bool)
		dest = append(dest, item.IsActive)
	}
	if c.HasBodyRegion {
		item.BodyRegion = new(string)
		dest = append(dest, item.BodyRegion)
	}
	dest = append(dest, &item.UsageCount)
	if err := row.Scan(dest...); err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUID(err) {
			return nil, ErrReferenceNotFound
		}
		return nil, err
	}
	return &item, nil
}

func (c ReferenceListConfig) orderBy() string {
	if c.HasSortOrder {
		return "t.sort_order, t.name"
	}
	return "t.name"
}

// List returns every entry, inactive ones included, with its usage count.
func (s *ReferenceListStore) List(ctx context.Context, c ReferenceListConfig) ([]ReferenceItem, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+c.selectCols()+` FROM `+c.Table+` t ORDER BY `+c.orderBy())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ReferenceItem{}
	for rows.Next() {
		item, err := c.scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *item)
	}
	return out, rows.Err()
}

func (s *ReferenceListStore) get(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, c ReferenceListConfig, id string) (*ReferenceItem, error) {
	return c.scan(q.QueryRow(ctx, `SELECT `+c.selectCols()+` FROM `+c.Table+` t WHERE t.id = $1`, id))
}

// isInvalidUUID reports a malformed id in the URL (invalid_text_representation),
// which is a not-found rather than a server error.
func isInvalidUUID(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}

// missingReference turns the error of a write or lookup that names a row that
// does not exist, or an id that is not a UUID, into pgx.ErrNoRows. Not for a
// delete, where a foreign key violation means the row is still in use.
func missingReference(err error) error {
	var pgErr *pgconn.PgError
	if isInvalidUUID(err) || errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return pgx.ErrNoRows
	}
	return err
}

func translateReferenceErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505":
			return ErrReferenceDuplicate
		// not_null_violation or check_violation on muscles.body_region.
		case (pgErr.Code == "23502" || pgErr.Code == "23514") && strings.Contains(pgErr.ColumnName+pgErr.ConstraintName, "body_region"):
			return ErrReferenceBodyRegion
		}
	}
	return err
}

// Create inserts an entry. A missing label defaults to the name, a missing sort
// order to the end of the list, and entries start active.
func (s *ReferenceListStore) Create(ctx context.Context, c ReferenceListConfig, in ReferenceItemInput) (*ReferenceItem, error) {
	cols := []string{"name"}
	args := []any{in.Name}
	if c.HasLabel {
		label := in.Name
		if in.Label != nil && *in.Label != "" {
			label = *in.Label
		}
		cols = append(cols, "label")
		args = append(args, label)
	}
	if c.HasSortOrder {
		cols = append(cols, "sort_order")
		if in.SortOrder != nil {
			args = append(args, *in.SortOrder)
		} else {
			var next int
			if err := s.pool.QueryRow(ctx, `SELECT COALESCE(MAX(sort_order), 0) + 10 FROM `+c.Table).Scan(&next); err != nil {
				return nil, err
			}
			args = append(args, next)
		}
	}
	if c.HasActive && in.IsActive != nil {
		cols = append(cols, "is_active")
		args = append(args, *in.IsActive)
	}
	if c.HasBodyRegion {
		cols = append(cols, "body_region")
		args = append(args, in.BodyRegion)
	}
	placeholders := make([]string, len(args))
	for i := range args {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
	}
	var id string
	err := s.pool.QueryRow(ctx,
		`INSERT INTO `+c.Table+` (`+strings.Join(cols, ", ")+`) VALUES (`+strings.Join(placeholders, ", ")+`) RETURNING id`,
		args...).Scan(&id)
	if err != nil {
		return nil, translateReferenceErr(err)
	}
	return s.get(ctx, s.pool, c, id)
}

// Update changes an entry. Renaming an entry that other rows reference by name
// returns ReferenceInUseError.
func (s *ReferenceListStore) Update(ctx context.Context, c ReferenceListConfig, id string, in ReferenceItemInput) (*ReferenceItem, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	current, err := s.get(ctx, tx, c, id)
	if err != nil {
		return nil, err
	}
	if c.ReferencedByName && in.Name != current.Name && current.UsageCount > 0 {
		return nil, &ReferenceInUseError{Count: current.UsageCount}
	}

	sets := []string{"name = $2"}
	args := []any{id, in.Name}
	add := func(col string, value any) {
		args = append(args, value)
		sets = append(sets, fmt.Sprintf("%s = $%d", col, len(args)))
	}
	if c.HasLabel && in.Label != nil && *in.Label != "" {
		add("label", *in.Label)
	}
	if c.HasSortOrder && in.SortOrder != nil {
		add("sort_order", *in.SortOrder)
	}
	if c.HasActive && in.IsActive != nil {
		add("is_active", *in.IsActive)
	}
	if c.HasBodyRegion && in.BodyRegion != nil {
		add("body_region", *in.BodyRegion)
	}
	if _, err := tx.Exec(ctx, `UPDATE `+c.Table+` SET `+strings.Join(sets, ", ")+` WHERE id = $1`, args...); err != nil {
		return nil, translateReferenceErr(err)
	}
	item, err := s.get(ctx, tx, c, id)
	if err != nil {
		return nil, err
	}
	return item, tx.Commit(ctx)
}

// Delete removes an unused entry. An entry still in use returns
// ReferenceInUseError: deactivate it instead, so existing rows keep their value.
func (s *ReferenceListStore) Delete(ctx context.Context, c ReferenceListConfig, id string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var usage int
	err = tx.QueryRow(ctx, `SELECT (`+c.UsageSQL+`)::int FROM `+c.Table+` t WHERE t.id = $1 FOR UPDATE`, id).Scan(&usage)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidUUID(err) {
		return ErrReferenceNotFound
	}
	if err != nil {
		return err
	}
	if usage > 0 {
		return &ReferenceInUseError{Count: usage}
	}
	if c.Table == "equipment" {
		if _, err := tx.Exec(ctx, `DELETE FROM gym_inventory WHERE kind='equipment' AND item_id=$1`, id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM `+c.Table+` WHERE id = $1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
