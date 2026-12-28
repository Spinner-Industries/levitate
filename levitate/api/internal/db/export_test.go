package db

import "context"

// ServePose is servePose, for the external tests.
var ServePose = servePose

// AssignOne is the queue half of AssignToDate on its own, for the external
// tests.
func (s *QueuedWorkoutStore) AssignOne(ctx context.Context, id, userID string) (*string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	workoutID, err := takeQueuedSession(ctx, tx, id, userID)
	if err != nil {
		return nil, err
	}
	return workoutID, tx.Commit(ctx)
}
