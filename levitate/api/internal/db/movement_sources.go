package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrForbidden is returned when a user lacks permission to perform an action.
var ErrForbidden = errors.New("forbidden")

type MovementSource struct {
	ID          string     `json:"id"`
	MovementID  string     `json:"movement_id"`
	Type        string     `json:"type"`
	Title       string     `json:"title"`
	Author      *string    `json:"author"`
	URL         *string    `json:"url"`
	Publisher   *string    `json:"publisher"`
	PublishedAt *time.Time `json:"published_at"`
	IsVerified  bool       `json:"is_verified"`
	AddedBy     string     `json:"added_by"`
	CreatedAt   time.Time  `json:"created_at"`
}

type MovementSourceStore struct {
	pool *pgxpool.Pool
}

func NewMovementSourceStore(pool *pgxpool.Pool) *MovementSourceStore {
	return &MovementSourceStore{pool: pool}
}

const sourceCols = `id, movement_id, type, title, author, url, publisher, published_at, is_verified, added_by, created_at`

func scanSource(row interface{ Scan(...any) error }, s *MovementSource) error {
	return row.Scan(
		&s.ID, &s.MovementID, &s.Type, &s.Title,
		&s.Author, &s.URL, &s.Publisher, &s.PublishedAt,
		&s.IsVerified, &s.AddedBy, &s.CreatedAt,
	)
}

// List returns all sources for a movement ordered by creation date.
func (s *MovementSourceStore) List(ctx context.Context, movementID string) ([]MovementSource, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+sourceCols+` FROM movement_sources WHERE movement_id=$1 ORDER BY created_at`,
		movementID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []MovementSource
	for rows.Next() {
		var src MovementSource
		if err := scanSource(rows, &src); err != nil {
			return nil, err
		}
		out = append(out, src)
	}
	if out == nil {
		out = []MovementSource{}
	}
	return out, rows.Err()
}

// Create inserts a new source for a movement.
func (s *MovementSourceStore) Create(ctx context.Context, movementID, userID, srcType, title string,
	author, url, publisher *string, publishedAt *time.Time,
) (MovementSource, error) {
	var src MovementSource
	err := scanSource(s.pool.QueryRow(ctx,
		`INSERT INTO movement_sources (movement_id, type, title, author, url, publisher, published_at, added_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		 RETURNING `+sourceCols,
		movementID, srcType, title, author, url, publisher, publishedAt, userID,
	), &src)
	return src, err
}

// Delete removes a source. The requester must be the original submitter or an admin.
// Returns ErrForbidden if the requester is neither; ErrNoRows if not found.
func (s *MovementSourceStore) Delete(ctx context.Context, sourceID, movementID, requesterID string) error {
	var addedBy string
	err := s.pool.QueryRow(ctx,
		`SELECT added_by FROM movement_sources WHERE id=$1 AND movement_id=$2`,
		sourceID, movementID,
	).Scan(&addedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return pgx.ErrNoRows
	}
	if err != nil {
		return err
	}

	if addedBy != requesterID {
		var userType string
		err = s.pool.QueryRow(ctx,
			`SELECT role FROM user_profiles WHERE id=$1`, requesterID,
		).Scan(&userType)
		if err != nil || userType != "admin" {
			return ErrForbidden
		}
	}

	_, err = s.pool.Exec(ctx, `DELETE FROM movement_sources WHERE id=$1`, sourceID)
	return err
}

// Verify sets is_verified = true for a source.
func (s *MovementSourceStore) Verify(ctx context.Context, sourceID, movementID string) (MovementSource, error) {
	var src MovementSource
	err := scanSource(s.pool.QueryRow(ctx,
		`UPDATE movement_sources SET is_verified=true
		 WHERE id=$1 AND movement_id=$2
		 RETURNING `+sourceCols,
		sourceID, movementID,
	), &src)
	if errors.Is(err, pgx.ErrNoRows) {
		return MovementSource{}, pgx.ErrNoRows
	}
	return src, err
}
