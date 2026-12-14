package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidBodyweight     = errors.New("weight must be greater than zero")
	ErrInvalidBodyweightUnit = errors.New("unit must be lb or kg")
)

// BodyweightEntry is one scale reading (ADR 031 Task 8). Weight is in Unit,
// the user's weight-unit preference when it was entered; nothing else in the
// API depends on a user having any entries.
type BodyweightEntry struct {
	ID         string    `json:"id"`
	UserID     string    `json:"user_id"`
	MeasuredAt time.Time `json:"measured_at"`
	Weight     float64   `json:"weight"`
	Unit       string    `json:"unit"`
	CreatedAt  time.Time `json:"created_at"`
}

type BodyweightStore struct {
	pool *pgxpool.Pool
}

func NewBodyweightStore(pool *pgxpool.Pool) *BodyweightStore {
	return &BodyweightStore{pool: pool}
}

const bodyweightCols = `id, user_id, measured_at, weight, unit, created_at`

func scanBodyweight(row interface{ Scan(...any) error }, e *BodyweightEntry) error {
	return row.Scan(&e.ID, &e.UserID, &e.MeasuredAt, &e.Weight, &e.Unit, &e.CreatedAt)
}

func validateBodyweight(weight float64, unit string) error {
	if weight <= 0 {
		return ErrInvalidBodyweight
	}
	if unit != "lb" && unit != "kg" {
		return ErrInvalidBodyweightUnit
	}
	return nil
}

func (s *BodyweightStore) List(ctx context.Context, userID string) ([]BodyweightEntry, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+bodyweightCols+` FROM bodyweight_entries WHERE user_id=$1 ORDER BY measured_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := []BodyweightEntry{}
	for rows.Next() {
		var e BodyweightEntry
		if err := scanBodyweight(rows, &e); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// Create records an entry; a nil measuredAt means now.
func (s *BodyweightStore) Create(ctx context.Context, userID string, measuredAt *time.Time, weight float64, unit string) (BodyweightEntry, error) {
	if err := validateBodyweight(weight, unit); err != nil {
		return BodyweightEntry{}, err
	}
	var e BodyweightEntry
	err := scanBodyweight(s.pool.QueryRow(ctx,
		`INSERT INTO bodyweight_entries (user_id, measured_at, weight, unit)
		 VALUES ($1, COALESCE($2, now()), $3, $4)
		 RETURNING `+bodyweightCols,
		userID, measuredAt, weight, unit,
	), &e)
	return e, err
}

// Update edits an entry; a nil measuredAt keeps the existing timestamp.
func (s *BodyweightStore) Update(ctx context.Context, id, userID string, measuredAt *time.Time, weight float64, unit string) (BodyweightEntry, error) {
	if err := validateBodyweight(weight, unit); err != nil {
		return BodyweightEntry{}, err
	}
	var e BodyweightEntry
	err := scanBodyweight(s.pool.QueryRow(ctx,
		`UPDATE bodyweight_entries SET measured_at=COALESCE($3, measured_at), weight=$4, unit=$5
		 WHERE id=$1 AND user_id=$2
		 RETURNING `+bodyweightCols,
		id, userID, measuredAt, weight, unit,
	), &e)
	return e, err
}

func (s *BodyweightStore) Delete(ctx context.Context, id, userID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM bodyweight_entries WHERE id=$1 AND user_id=$2`,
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
