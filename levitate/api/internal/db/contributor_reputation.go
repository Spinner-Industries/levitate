package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ContributorReputation struct {
	UserID         string `json:"userId"`
	Score          int    `json:"score"`
	AcceptedEdits  int    `json:"acceptedEdits"`
	RejectedEdits  int    `json:"rejectedEdits"`
	FlagsReceived  int    `json:"flagsReceived"`
}

type ContributorReputationStore struct {
	pool *pgxpool.Pool
}

func NewContributorReputationStore(pool *pgxpool.Pool) *ContributorReputationStore {
	return &ContributorReputationStore{pool: pool}
}

// Get retrieves the reputation for a user. Returns zero-value reputation if none exists yet.
func (s *ContributorReputationStore) Get(ctx context.Context, userID string) (ContributorReputation, error) {
	var rep ContributorReputation
	err := s.pool.QueryRow(ctx,
		`SELECT user_id, score, accepted_edits, rejected_edits, flags_received
		 FROM contributor_reputation
		 WHERE user_id = $1`,
		userID,
	).Scan(&rep.UserID, &rep.Score, &rep.AcceptedEdits, &rep.RejectedEdits, &rep.FlagsReceived)
	if errors.Is(err, pgx.ErrNoRows) {
		rep.UserID = userID
		return rep, nil
	}
	return rep, err
}

// RecordAcceptedEdit increments accepted_edits by 1 and score by +10 for the user.
func (s *ContributorReputationStore) RecordAcceptedEdit(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO contributor_reputation (user_id, score, accepted_edits)
		 VALUES ($1, 10, 1)
		 ON CONFLICT (user_id) DO UPDATE
		   SET score = contributor_reputation.score + 10,
		       accepted_edits = contributor_reputation.accepted_edits + 1,
		       updated_at = now()`,
		userID,
	)
	return err
}

// RecordRejectedEdit increments rejected_edits by 1 and score by -5 for the user.
func (s *ContributorReputationStore) RecordRejectedEdit(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO contributor_reputation (user_id, score, rejected_edits)
		 VALUES ($1, -5, 1)
		 ON CONFLICT (user_id) DO UPDATE
		   SET score = contributor_reputation.score - 5,
		       rejected_edits = contributor_reputation.rejected_edits + 1,
		       updated_at = now()`,
		userID,
	)
	return err
}

// RecordFlagReceived increments flags_received by 1 and score by -3 for the user.
func (s *ContributorReputationStore) RecordFlagReceived(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO contributor_reputation (user_id, score, flags_received)
		 VALUES ($1, -3, 1)
		 ON CONFLICT (user_id) DO UPDATE
		   SET score = contributor_reputation.score - 3,
		       flags_received = contributor_reputation.flags_received + 1,
		       updated_at = now()`,
		userID,
	)
	return err
}
