package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CoachMessage struct {
	ID             string     `json:"id"`
	RelationshipID string     `json:"relationship_id"`
	SenderID       string     `json:"sender_id"`
	Body           string     `json:"body"`
	CreatedAt      time.Time  `json:"created_at"`
	ReadAt         *time.Time `json:"read_at"`
}

type coachMessageDB interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Begin(context.Context) (pgx.Tx, error)
}

type CoachMessageStore struct {
	db coachMessageDB
}

func NewCoachMessageStore(pool *pgxpool.Pool) *CoachMessageStore {
	return &CoachMessageStore{db: pool}
}

const coachMessageColumns = `id, relationship_id, sender_id, body, created_at, read_at`

func scanCoachMessage(row interface{ Scan(...any) error }, message *CoachMessage) error {
	return row.Scan(&message.ID, &message.RelationshipID, &message.SenderID, &message.Body, &message.CreatedAt, &message.ReadAt)
}

func (s *CoachMessageStore) authorize(ctx context.Context, relationshipID, userID string) error {
	var authorized bool
	err := s.db.QueryRow(ctx,
		`SELECT true FROM coach_client_relationships
		 WHERE id = $1 AND status = 'active' AND (coach_user_id = $2 OR client_user_id = $2)`,
		relationshipID, userID,
	).Scan(&authorized)
	return err
}

func (s *CoachMessageStore) List(ctx context.Context, relationshipID, userID string, limit, offset int) ([]CoachMessage, int, error) {
	if err := s.authorize(ctx, relationshipID, userID); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.Query(ctx,
		`SELECT `+coachMessageColumns+` FROM coach_messages
		 WHERE relationship_id = $1
		 ORDER BY created_at DESC, id DESC
		 LIMIT $2 OFFSET $3`, relationshipID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	messages := []CoachMessage{}
	for rows.Next() {
		var message CoachMessage
		if err := scanCoachMessage(rows, &message); err != nil {
			return nil, 0, err
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var unread int
	if err := s.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM coach_messages
		 WHERE relationship_id = $1 AND sender_id <> $2 AND read_at IS NULL`,
		relationshipID, userID,
	).Scan(&unread); err != nil {
		return nil, 0, err
	}
	return messages, unread, nil
}

func (s *CoachMessageStore) Send(ctx context.Context, relationshipID, senderID, body string) (CoachMessage, error) {
	var message CoachMessage
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return message, err
	}
	defer tx.Rollback(ctx)
	if err := scanCoachMessage(tx.QueryRow(ctx,
		`INSERT INTO coach_messages (relationship_id, sender_id, body)
		 SELECT id, $2, $3 FROM coach_client_relationships
		 WHERE id = $1 AND status = 'active' AND (coach_user_id = $2 OR client_user_id = $2)
		 RETURNING `+coachMessageColumns,
		relationshipID, senderID, body,
	), &message); err != nil {
		return CoachMessage{}, err
	}
	var recipientID string
	if err := tx.QueryRow(ctx,
		`SELECT CASE WHEN coach_user_id = $2 THEN client_user_id ELSE coach_user_id END
		 FROM coach_client_relationships WHERE id = $1`,
		relationshipID, senderID,
	).Scan(&recipientID); err != nil {
		return CoachMessage{}, err
	}
	if err := EnqueueNotification(ctx, tx, recipientID, senderID, NotificationCoachMessage,
		map[string]string{"relationship_id": relationshipID, "message_id": message.ID}); err != nil {
		return CoachMessage{}, err
	}
	return message, tx.Commit(ctx)
}

func (s *CoachMessageStore) MarkRead(ctx context.Context, relationshipID, userID string) (int64, error) {
	if err := s.authorize(ctx, relationshipID, userID); err != nil {
		return 0, err
	}
	tag, err := s.db.Exec(ctx,
		`UPDATE coach_messages SET read_at = now()
		 WHERE relationship_id = $1 AND sender_id <> $2 AND read_at IS NULL`,
		relationshipID, userID,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

