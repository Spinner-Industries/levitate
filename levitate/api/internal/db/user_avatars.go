package db

import (
	"context"
	"time"
)

// AvatarMaxBytes caps an uploaded avatar; clients resize before upload (ADR 060).
const AvatarMaxBytes = 200 * 1024

// AvatarContentTypes are the accepted avatar image types.
var AvatarContentTypes = []string{"image/jpeg", "image/png"}

type Avatar struct {
	ContentType string
	Data        []byte
	// ETag is the md5 of Data, quoted for the ETag header.
	ETag      string
	UpdatedAt time.Time
}

// SetAvatar stores or replaces the user's avatar.
func (s *UserProfileStore) SetAvatar(ctx context.Context, userID, contentType string, data []byte) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO user_avatars (user_id, content_type, data)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (user_id) DO UPDATE
		   SET content_type = EXCLUDED.content_type,
		       data         = EXCLUDED.data,
		       updated_at   = now()`,
		userID, contentType, data,
	)
	return err
}

// DeleteAvatar removes the user's avatar; deleting none is not an error.
func (s *UserProfileStore) DeleteAvatar(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM user_avatars WHERE user_id = $1`, userID)
	return err
}

// GetAvatar returns userID's avatar as viewerID sees it, or pgx.ErrNoRows when
// there is none or GetPublic would hide the profile.
func (s *UserProfileStore) GetAvatar(ctx context.Context, viewerID, userID string) (Avatar, error) {
	var a Avatar
	err := s.pool.QueryRow(ctx,
		`SELECT a.content_type, a.data, '"' || md5(a.data) || '"', a.updated_at
		 FROM user_avatars a
		 JOIN user_profiles p ON p.id = a.user_id
		 WHERE a.user_id = $2 AND `+visibleToViewer,
		viewerID, userID,
	).Scan(&a.ContentType, &a.Data, &a.ETag, &a.UpdatedAt)
	return a, err
}
