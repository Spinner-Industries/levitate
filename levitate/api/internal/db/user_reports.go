package db

import (
	"context"
	"errors"
	"time"

	authkitdb "github.com/Spinner-Industries/levitate/auth-kit/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrUnsupportedReportContentType = errors.New("unsupported report content type")

type UserReportContentTarget struct {
	Type string
	ID   string
}

type UserReport struct {
	ID                        string  `json:"id"`
	ReporterUserID            string  `json:"reporter_user_id"`
	ReportedUserID            string  `json:"reported_user_id"`
	CoachClientRelationshipID *string `json:"coach_client_relationship_id"`
	// Surface is where the report was made: profile, photo, post, comment
	// or coaching (#3404).
	Surface     string  `json:"surface"`
	ContentType *string `json:"content_type"`
	ContentID   *string `json:"content_id"`
	// ContentText is the reported comment's body or post's caption while it
	// exists, for admin review; nil for other targets.
	ContentText *string `json:"content_text"`
	// ReportedBio and ReportedAvatarUpdatedAt are the reported user's bio and
	// photo as they stand now, so the admin sees what a profile or photo
	// report is about.
	ReportedBio             *string    `json:"reported_bio"`
	ReportedAvatarUpdatedAt *time.Time `json:"reported_avatar_updated_at"`
	Reason                  string     `json:"reason"`
	Status                  string     `json:"status"`
	ResolutionAction        *string    `json:"resolution_action"`
	CreatedAt               time.Time  `json:"created_at"`
	ResolvedAt              *time.Time `json:"resolved_at"`
	// ReportedUserBlockCount is how many people have blocked the reported
	// account (#3403).
	ReportedUserBlockCount int `json:"reported_user_block_count"`
}

type UserReportStore struct {
	pool *pgxpool.Pool
}

func NewUserReportStore(pool *pgxpool.Pool) *UserReportStore {
	return &UserReportStore{pool: pool}
}

func scanUserReport(row interface{ Scan(...any) error }, report *UserReport) error {
	return row.Scan(
		&report.ID, &report.ReporterUserID, &report.ReportedUserID,
		&report.CoachClientRelationshipID, &report.Surface, &report.ContentType, &report.ContentID, &report.ContentText,
		&report.ReportedBio, &report.ReportedAvatarUpdatedAt, &report.Reason, &report.Status,
		&report.ResolutionAction, &report.CreatedAt, &report.ResolvedAt,
		&report.ReportedUserBlockCount,
	)
}

const userReportColumns = `id, reporter_user_id, reported_user_id,
	coach_client_relationship_id, surface, content_type, content_id,
	CASE user_reports.content_type
	  WHEN 'comment' THEN (SELECT c.body FROM activity_post_comments c WHERE c.id = user_reports.content_id)
	  WHEN 'post' THEN (SELECT ap.caption FROM activity_posts ap WHERE ap.id = user_reports.content_id)
	END,
	(SELECT p.bio FROM user_profiles p WHERE p.id = user_reports.reported_user_id),
	(SELECT a.updated_at FROM user_avatars a WHERE a.user_id = user_reports.reported_user_id),
	reason, status,
	resolution_action, created_at, resolved_at,
	(SELECT count(*) FROM user_blocks b WHERE b.blocked_user_id = user_reports.reported_user_id)`

func (s *UserReportStore) Create(ctx context.Context, reporterUserID, reportedUserID string, relationshipID *string, surface, reason string, targets ...*UserReportContentTarget) (UserReport, error) {
	var contentType, contentID *string
	if len(targets) > 0 && targets[0] != nil {
		contentType = &targets[0].Type
		contentID = &targets[0].ID
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return UserReport{}, err
	}
	defer tx.Rollback(ctx)

	var report UserReport
	if err := scanUserReport(tx.QueryRow(ctx,
		`INSERT INTO user_reports (reporter_user_id, reported_user_id, coach_client_relationship_id, surface, content_type, content_id, reason)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING `+userReportColumns,
		reporterUserID, reportedUserID, relationshipID, surface, contentType, contentID, reason,
	), &report); err != nil {
		return UserReport{}, err
	}
	// The push names only the kind of report; the reason stays on the admin
	// screen (#3403).
	reportType := surface
	if contentType != nil {
		reportType = *contentType
	}
	if err := EnqueueAdminNotification(ctx, tx, reporterUserID, NotificationUserReport,
		map[string]string{"report_id": report.ID, "report_type": reportType}); err != nil {
		return UserReport{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return UserReport{}, err
	}
	return report, nil
}

// OldestOpenAge is how long the oldest open report has waited, or 0 when
// none is open: the gauge the 24-hour alert watches (#3403).
func (s *UserReportStore) OldestOpenAge(ctx context.Context) (time.Duration, error) {
	var seconds float64
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(EXTRACT(EPOCH FROM now() - min(created_at)), 0)::float8
		 FROM user_reports WHERE status = 'open'`,
	).Scan(&seconds)
	return time.Duration(seconds * float64(time.Second)), err
}

func (s *UserReportStore) ContentTargetBelongsToUser(ctx context.Context, contentType, contentID, userID string) (bool, error) {
	var query string
	switch contentType {
	case "workout":
		query = `SELECT EXISTS (SELECT 1 FROM workouts WHERE id=$1 AND created_by=$2)`
	case "progression":
		query = `SELECT EXISTS (SELECT 1 FROM progressions WHERE id=$1 AND created_by=$2)`
	case "scheduled_workout":
		query = `SELECT EXISTS (SELECT 1 FROM scheduled_workouts WHERE id=$1 AND user_id=$2)`
	case "workout_log":
		query = `SELECT EXISTS (SELECT 1 FROM workout_logs WHERE id=$1 AND created_by=$2)`
	case "comment":
		query = `SELECT EXISTS (SELECT 1 FROM activity_post_comments WHERE id=$1 AND user_id=$2)`
	case "post":
		query = `SELECT EXISTS (SELECT 1 FROM activity_posts WHERE id=$1 AND user_id=$2)`
	default:
		return false, ErrUnsupportedReportContentType
	}
	var exists bool
	err := s.pool.QueryRow(ctx, query, contentID, userID).Scan(&exists)
	return exists, err
}

func (s *UserReportStore) ListOpen(ctx context.Context) ([]UserReport, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+userReportColumns+` FROM user_reports
		 WHERE status = 'open' ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var reports []UserReport
	for rows.Next() {
		var report UserReport
		if err := scanUserReport(rows, &report); err != nil {
			return nil, err
		}
		reports = append(reports, report)
	}
	return reports, rows.Err()
}

func (s *UserReportStore) Resolve(ctx context.Context, id, action string) (UserReport, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return UserReport{}, err
	}
	defer tx.Rollback(ctx)

	if action == "remove_content" {
		var contentType, contentID *string
		if err := tx.QueryRow(ctx,
			`SELECT content_type, content_id FROM user_reports WHERE id=$1 AND status='open' FOR UPDATE`, id,
		).Scan(&contentType, &contentID); err != nil {
			return UserReport{}, err
		}
		if contentType == nil || contentID == nil {
			return UserReport{}, ErrUnsupportedReportContentType
		}
	}

	var report UserReport
	err = scanUserReport(tx.QueryRow(ctx,
		`UPDATE user_reports
		 SET status = 'resolved', resolution_action = $2, resolved_at = now()
		 WHERE id = $1 AND status = 'open'
		 RETURNING `+userReportColumns,
		id, action,
	), &report)
	if err != nil {
		return UserReport{}, err
	}

	if action == "block" {
		if _, err := tx.Exec(ctx,
			`INSERT INTO user_blocks (blocker_user_id, blocked_user_id)
			 VALUES ($1, $2)
			 ON CONFLICT (blocker_user_id, blocked_user_id) DO NOTHING`,
			report.ReporterUserID, report.ReportedUserID,
		); err != nil {
			return UserReport{}, err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE coach_client_relationships
			 SET status = 'removed', updated_at = now()
			 WHERE (coach_user_id = $1 AND client_user_id = $2)
			    OR (coach_user_id = $2 AND client_user_id = $1)`,
			report.ReporterUserID, report.ReportedUserID,
		); err != nil {
			return UserReport{}, err
		}
	}
	if action == "suspend_user" {
		if _, err := tx.Exec(ctx,
			`UPDATE user_profiles
			 SET suspended_at = now(), suspension_reason = $2, updated_at = now()
			 WHERE id = $1`,
			report.ReportedUserID, report.Reason,
		); err != nil {
			return UserReport{}, err
		}
		if err := authkitdb.BumpTokenGeneration(ctx, tx, report.ReportedUserID); err != nil {
			return UserReport{}, err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE coach_client_relationships
			 SET status = 'removed', updated_at = now()
			 WHERE status = 'active'
			   AND (coach_user_id = $1 OR client_user_id = $1)`,
			report.ReportedUserID,
		); err != nil {
			return UserReport{}, err
		}
	}
	if action == "remove_photo" {
		if _, err := tx.Exec(ctx, `DELETE FROM user_avatars WHERE user_id = $1`, report.ReportedUserID); err != nil {
			return UserReport{}, err
		}
	}
	if action == "clear_bio" {
		if _, err := tx.Exec(ctx,
			`UPDATE user_profiles SET bio = NULL, updated_at = now() WHERE id = $1`,
			report.ReportedUserID,
		); err != nil {
			return UserReport{}, err
		}
	}
	if action == "remove_content" {
		if report.ContentType == nil || report.ContentID == nil {
			return UserReport{}, ErrUnsupportedReportContentType
		}
		var query string
		switch *report.ContentType {
		case "workout":
			query = `DELETE FROM workouts WHERE id=$1 AND created_by=$2`
		case "progression":
			query = `DELETE FROM progressions WHERE id=$1 AND created_by=$2`
		case "scheduled_workout":
			query = `DELETE FROM scheduled_workouts WHERE id=$1 AND user_id=$2`
		case "workout_log":
			query = `DELETE FROM workout_logs WHERE id=$1 AND created_by=$2`
		case "comment":
			query = `DELETE FROM activity_post_comments WHERE id=$1 AND user_id=$2`
		case "post":
			query = `DELETE FROM activity_posts WHERE id=$1 AND user_id=$2`
		default:
			return UserReport{}, ErrUnsupportedReportContentType
		}
		if _, err := tx.Exec(ctx, query, *report.ContentID, report.ReportedUserID); err != nil {
			return UserReport{}, err
		}
	}

	// Read it back so the reported bio, photo and content show the action.
	if err := scanUserReport(tx.QueryRow(ctx,
		`SELECT `+userReportColumns+` FROM user_reports WHERE id = $1`, id,
	), &report); err != nil {
		return UserReport{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return UserReport{}, err
	}
	return report, nil
}
