package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Each document is stored inline in the database, whose volume cannot grow,
// so a user's documents are capped in size, number and total bytes.
const (
	MaxUserDocumentBytes      = 5 << 20
	MaxUserDocuments          = 20
	MaxUserDocumentTotalBytes = 25 << 20
)

var ErrUserDocumentQuota = errors.New("document limit reached")

type UserDocument struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	Name        string    `json:"name"`
	FileName    string    `json:"file_name"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
	CreatedAt   time.Time `json:"created_at"`
}

// UserDocumentWithData includes the raw file bytes and cached extracted text for AI processing.
type UserDocumentWithData struct {
	UserDocument
	Data          []byte
	ExtractedText *string
}

type UserDocumentStore struct {
	pool *pgxpool.Pool
}

func NewUserDocumentStore(pool *pgxpool.Pool) *UserDocumentStore {
	return &UserDocumentStore{pool: pool}
}

func (s *UserDocumentStore) List(ctx context.Context, userID string) ([]UserDocument, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, name, file_name, content_type, size, created_at
		 FROM user_documents WHERE user_id = $1 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var docs []UserDocument
	for rows.Next() {
		var d UserDocument
		if err := rows.Scan(&d.ID, &d.UserID, &d.Name, &d.FileName, &d.ContentType, &d.Size, &d.CreatedAt); err != nil {
			return nil, err
		}
		docs = append(docs, d)
	}
	return docs, rows.Err()
}

// ListWithData returns all documents including their binary content and cached extracted text, used by the AI generator.
func (s *UserDocumentStore) ListWithData(ctx context.Context, userID string) ([]UserDocumentWithData, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, name, file_name, content_type, size, created_at, data, extracted_text
		 FROM user_documents WHERE user_id = $1 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var docs []UserDocumentWithData
	for rows.Next() {
		var d UserDocumentWithData
		if err := rows.Scan(&d.ID, &d.UserID, &d.Name, &d.FileName, &d.ContentType, &d.Size, &d.CreatedAt, &d.Data, &d.ExtractedText); err != nil {
			return nil, err
		}
		docs = append(docs, d)
	}
	return docs, rows.Err()
}

// SetExtractedText stores the extracted text for a document (empty string signals extraction was attempted but yielded no text).
func (s *UserDocumentStore) SetExtractedText(ctx context.Context, id, text string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE user_documents SET extracted_text = $1 WHERE id = $2`,
		text, id,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// Create stores a document, or returns ErrUserDocumentQuota if it would take the
// user past MaxUserDocuments or MaxUserDocumentTotalBytes.
func (s *UserDocumentStore) Create(ctx context.Context, userID, name, fileName, contentType string, data []byte) (UserDocument, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return UserDocument{}, err
	}
	defer tx.Rollback(ctx)

	// Serializes one user's uploads so concurrent requests cannot both pass
	// the quota check.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('user_documents:' || $1::text))`, userID); err != nil {
		return UserDocument{}, err
	}
	var count, total int64
	if err := tx.QueryRow(ctx,
		`SELECT count(*), COALESCE(sum(size), 0) FROM user_documents WHERE user_id = $1`, userID,
	).Scan(&count, &total); err != nil {
		return UserDocument{}, err
	}
	if count >= MaxUserDocuments || total+int64(len(data)) > MaxUserDocumentTotalBytes {
		return UserDocument{}, ErrUserDocumentQuota
	}

	var d UserDocument
	err = tx.QueryRow(ctx,
		`INSERT INTO user_documents (user_id, name, file_name, content_type, data, size)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING id, user_id, name, file_name, content_type, size, created_at`,
		userID, name, fileName, contentType, data, int64(len(data)),
	).Scan(&d.ID, &d.UserID, &d.Name, &d.FileName, &d.ContentType, &d.Size, &d.CreatedAt)
	if err != nil {
		return UserDocument{}, err
	}
	return d, tx.Commit(ctx)
}

func (s *UserDocumentStore) GetData(ctx context.Context, id, userID string) ([]byte, string, error) {
	var data []byte
	var contentType string
	err := s.pool.QueryRow(ctx,
		`SELECT data, content_type FROM user_documents WHERE id = $1 AND user_id = $2`,
		id, userID,
	).Scan(&data, &contentType)
	return data, contentType, err
}

func (s *UserDocumentStore) Delete(ctx context.Context, id, userID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM user_documents WHERE id = $1 AND user_id = $2`,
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
