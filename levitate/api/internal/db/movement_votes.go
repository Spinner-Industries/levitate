package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type VoteResult struct {
	Score int `json:"score"`
}

type MovementVoteStore struct {
	pool *pgxpool.Pool
}

func NewMovementVoteStore(pool *pgxpool.Pool) *MovementVoteStore {
	return &MovementVoteStore{pool: pool}
}

// GetScore returns the aggregate vote score for a movement (0 if no votes).
func (s *MovementVoteStore) GetScore(ctx context.Context, movementID string) (int, error) {
	var score int
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(value), 0) FROM movement_votes WHERE movement_id = $1`,
		movementID,
	).Scan(&score)
	return score, err
}

// Upsert inserts or updates the user's vote for a movement and returns the new aggregate score.
func (s *MovementVoteStore) Upsert(ctx context.Context, movementID, userID string, value int) (VoteResult, error) {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO movement_votes (movement_id, user_id, value)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (movement_id, user_id) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`,
		movementID, userID, value,
	)
	if err != nil {
		return VoteResult{}, err
	}

	var score int
	err = s.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(value), 0) FROM movement_votes WHERE movement_id = $1`,
		movementID,
	).Scan(&score)
	if err != nil {
		return VoteResult{}, err
	}
	return VoteResult{Score: score}, nil
}
