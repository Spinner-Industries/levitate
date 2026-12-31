package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Notification kinds. Each belongs to one preference group.
const (
	NotificationFollowRequest  = "follow_request"
	NotificationNewFollower    = "new_follower"
	NotificationFollowAccepted = "follow_accepted"
	NotificationFistBump       = "fist_bump"
	NotificationComment        = "comment"
	NotificationWorkoutShare   = "workout_share"
	NotificationCoachMessage   = "coach_message"
	NotificationTogetherInvite = "together_invite"
)

// Admin notification kinds: sent to every admin, not governed by
// notification preferences, which are a user's social settings.
const (
	NotificationUserReport  = "user_report"
	NotificationUserBlocked = "user_blocked"
)

var adminNotificationKinds = map[string]bool{
	NotificationUserReport:  true,
	NotificationUserBlocked: true,
}

// NotificationPrefGroups are the keys of a user's notification preferences.
var NotificationPrefGroups = []string{"follows", "fist_bumps", "comments", "shares", "coach_messages", "together"}

var notificationPrefGroup = map[string]string{
	NotificationFollowRequest:  "follows",
	NotificationNewFollower:    "follows",
	NotificationFollowAccepted: "follows",
	NotificationFistBump:       "fist_bumps",
	NotificationComment:        "comments",
	NotificationWorkoutShare:   "shares",
	NotificationCoachMessage:   "coach_messages",
	NotificationTogetherInvite: "together",
}

// ErrUnknownNotificationPref rejects a preference group that does not exist.
var ErrUnknownNotificationPref = errors.New("unknown notification preference")

const (
	DeviceEnvironmentProduction = "production"
	DeviceEnvironmentSandbox    = "sandbox"
)

type DeviceToken struct {
	Token       string `json:"token"`
	Environment string `json:"environment"`
	// BundleID is the app the token was registered from, as the client gave
	// it; nil when it gave none.
	BundleID  *string   `json:"bundle_id"`
	UpdatedAt time.Time `json:"updated_at"`
}

type notificationExecer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// EnqueueNotification writes a notification of kind for recipientID about
// actorID to the outbox through q, which should be the transaction that
// writes the event itself. Nothing is written when the recipient is the
// actor, has turned the kind's group off, or has no device to send it to.
func EnqueueNotification(ctx context.Context, q notificationExecer, recipientID, actorID, kind string, data map[string]string) error {
	group, ok := notificationPrefGroup[kind]
	if !ok {
		return fmt.Errorf("unknown notification kind %q", kind)
	}
	if data == nil {
		data = map[string]string{}
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx,
		`INSERT INTO notification_outbox (user_id, actor_id, kind, data)
		 SELECT p.id, $2::uuid, $3::text, $4::jsonb
		 FROM user_profiles p
		 WHERE p.id = $1 AND p.id <> $2::uuid
		   AND COALESCE((p.notification_prefs->>$5::text)::boolean, true)
		   AND EXISTS (SELECT 1 FROM device_tokens d WHERE d.user_id = p.id)`,
		recipientID, actorID, kind, payload, group,
	)
	return err
}

// EnqueueAdminNotification writes a notification of kind about actorID to
// every admin's outbox through q, the transaction that writes the event. An
// admin who is the actor, or has no device, gets nothing.
func EnqueueAdminNotification(ctx context.Context, q notificationExecer, actorID, kind string, data map[string]string) error {
	if !adminNotificationKinds[kind] {
		return fmt.Errorf("unknown admin notification kind %q", kind)
	}
	if data == nil {
		data = map[string]string{}
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx,
		`INSERT INTO notification_outbox (user_id, actor_id, kind, data)
		 SELECT p.id, $1::uuid, $2::text, $3::jsonb
		 FROM user_profiles p
		 WHERE p.role = 'admin' AND p.id <> $1::uuid
		   AND EXISTS (SELECT 1 FROM device_tokens d WHERE d.user_id = p.id)`,
		actorID, kind, payload,
	)
	return err
}

// PendingNotification is a claimed outbox row with what the worker needs to
// render it: the actor's public identity and, for coach messages, the name
// the coach and client already know each other by.
type PendingNotification struct {
	ID               string
	UserID           string
	ActorID          string
	Kind             string
	Data             map[string]string
	Attempts         int
	CreatedAt        time.Time
	ActorHandle      *string
	ActorDisplayName *string
	ActorName        *string
}

type NotificationStore struct {
	pool *pgxpool.Pool
}

func NewNotificationStore(pool *pgxpool.Pool) *NotificationStore {
	return &NotificationStore{pool: pool}
}

// RegisterDevice records token as userID's, moving it from whoever had it
// before and replacing its environment and bundle ID. A user without a
// profile is pgx.ErrNoRows.
func (s *NotificationStore) RegisterDevice(ctx context.Context, userID, token, environment string, bundleID *string) (DeviceToken, error) {
	var d DeviceToken
	err := s.pool.QueryRow(ctx,
		`INSERT INTO device_tokens (token, user_id, environment, bundle_id)
		 SELECT $1, p.id, $3, $4 FROM user_profiles p WHERE p.id = $2
		 ON CONFLICT (token) DO UPDATE
		   SET user_id = EXCLUDED.user_id, environment = EXCLUDED.environment,
		       bundle_id = EXCLUDED.bundle_id, updated_at = now()
		 RETURNING token, environment, bundle_id, updated_at`,
		token, userID, environment, bundleID,
	).Scan(&d.Token, &d.Environment, &d.BundleID, &d.UpdatedAt)
	return d, err
}

// UnregisterDevice removes token if it is userID's; removing none is not an
// error.
func (s *NotificationStore) UnregisterDevice(ctx context.Context, userID, token string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM device_tokens WHERE token = $1 AND user_id = $2`, token, userID)
	return err
}

// DeleteDevice removes token whoever holds it: APNs said it is no longer
// valid.
func (s *NotificationStore) DeleteDevice(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM device_tokens WHERE token = $1`, token)
	return err
}

// Devices lists userID's device tokens.
func (s *NotificationStore) Devices(ctx context.Context, userID string) ([]DeviceToken, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT token, environment, bundle_id, updated_at FROM device_tokens WHERE user_id = $1 ORDER BY updated_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	devices := []DeviceToken{}
	for rows.Next() {
		var d DeviceToken
		if err := rows.Scan(&d.Token, &d.Environment, &d.BundleID, &d.UpdatedAt); err != nil {
			return nil, err
		}
		devices = append(devices, d)
	}
	return devices, rows.Err()
}

// Prefs returns userID's notification preferences, every group present. A
// user without a profile is pgx.ErrNoRows.
func (s *NotificationStore) Prefs(ctx context.Context, userID string) (map[string]bool, error) {
	var stored map[string]bool
	if err := s.pool.QueryRow(ctx,
		`SELECT notification_prefs FROM user_profiles WHERE id = $1`, userID,
	).Scan(&stored); err != nil {
		return nil, err
	}
	return fillNotificationPrefs(stored), nil
}

// UpdatePrefs sets the groups in changes and returns the full preferences.
// An unknown group is ErrUnknownNotificationPref; a user without a profile
// is pgx.ErrNoRows.
func (s *NotificationStore) UpdatePrefs(ctx context.Context, userID string, changes map[string]bool) (map[string]bool, error) {
	for group := range changes {
		if _, ok := notificationGroupSet[group]; !ok {
			return nil, fmt.Errorf("%w: %s", ErrUnknownNotificationPref, group)
		}
	}
	if changes == nil {
		changes = map[string]bool{}
	}
	patch, err := json.Marshal(changes)
	if err != nil {
		return nil, err
	}
	var stored map[string]bool
	if err := s.pool.QueryRow(ctx,
		`UPDATE user_profiles SET notification_prefs = notification_prefs || $2::jsonb
		 WHERE id = $1 RETURNING notification_prefs`,
		userID, patch,
	).Scan(&stored); err != nil {
		return nil, err
	}
	return fillNotificationPrefs(stored), nil
}

var notificationGroupSet = func() map[string]struct{} {
	set := map[string]struct{}{}
	for _, group := range NotificationPrefGroups {
		set[group] = struct{}{}
	}
	return set
}()

func fillNotificationPrefs(stored map[string]bool) map[string]bool {
	prefs := make(map[string]bool, len(NotificationPrefGroups))
	for _, group := range NotificationPrefGroups {
		on, ok := stored[group]
		prefs[group] = !ok || on
	}
	return prefs
}

// ClaimNotifications takes up to limit due outbox rows, oldest due first,
// counting the attempt and holding each for lease so another worker (or a
// crash mid-send) leaves it to be retried rather than sent twice at once.
func (s *NotificationStore) ClaimNotifications(ctx context.Context, limit int, lease time.Duration) ([]PendingNotification, error) {
	rows, err := s.pool.Query(ctx,
		`WITH due AS (
		     SELECT id FROM notification_outbox
		     WHERE next_attempt_at <= now()
		     ORDER BY next_attempt_at, id
		     LIMIT $1
		     FOR UPDATE SKIP LOCKED)
		 UPDATE notification_outbox o
		 SET attempts = o.attempts + 1, next_attempt_at = now() + make_interval(secs => $2)
		 FROM due WHERE o.id = due.id
		 RETURNING o.id, o.user_id, o.actor_id, o.kind, o.data, o.attempts, o.created_at,
		     (SELECT a.handle FROM user_profiles a WHERE a.id = o.actor_id),
		     (SELECT a.display_name FROM user_profiles a WHERE a.id = o.actor_id),
		     (SELECT a.name FROM user_profiles a WHERE a.id = o.actor_id)`,
		limit, lease.Seconds(),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	claimed := []PendingNotification{}
	for rows.Next() {
		var n PendingNotification
		if err := rows.Scan(&n.ID, &n.UserID, &n.ActorID, &n.Kind, &n.Data, &n.Attempts, &n.CreatedAt,
			&n.ActorHandle, &n.ActorDisplayName, &n.ActorName); err != nil {
			return nil, err
		}
		claimed = append(claimed, n)
	}
	return claimed, rows.Err()
}

// CompleteNotification deletes a delivered or abandoned outbox row.
func (s *NotificationStore) CompleteNotification(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM notification_outbox WHERE id = $1`, id)
	return err
}

// RetryNotification schedules another attempt after delay, noting why this
// one failed.
func (s *NotificationStore) RetryNotification(ctx context.Context, id string, delay time.Duration, reason string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE notification_outbox SET next_attempt_at = now() + make_interval(secs => $2), last_error = $3
		 WHERE id = $1`,
		id, delay.Seconds(), reason,
	)
	return err
}

// PruneNotifications deletes outbox rows created more than maxAge ago: a
// push that late is noise, and with push disabled nothing else drains them.
func (s *NotificationStore) PruneNotifications(ctx context.Context, maxAge time.Duration) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM notification_outbox WHERE created_at < now() - make_interval(secs => $1)`,
		maxAge.Seconds(),
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
