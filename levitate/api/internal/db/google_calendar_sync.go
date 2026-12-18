package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// GoogleCalendarSyncStore is what writing scheduled workouts to a user's
// Levitate calendar keeps: the queue of users whose calendar needs writing
// (triggers on scheduled workouts, workouts and logs fill it) and the event
// written for each scheduled workout.
type GoogleCalendarSyncStore struct {
	pool *pgxpool.Pool
}

func NewGoogleCalendarSyncStore(pool *pgxpool.Pool) *GoogleCalendarSyncStore {
	return &GoogleCalendarSyncStore{pool: pool}
}

// Enqueue asks for userID's calendar to be written now, when they have a
// working Google Calendar connection.
func (s *GoogleCalendarSyncStore) Enqueue(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `SELECT google_calendar_enqueue(ARRAY[$1::uuid])`, userID)
	return err
}

// EnqueuePeriodic queues every working connection due a sync without a
// notification: after busy, when either side changed within the last day,
// and after idle otherwise. It covers a missed notification, and moves the
// window with the days.
func (s *GoogleCalendarSyncStore) EnqueuePeriodic(ctx context.Context, busy, idle time.Duration) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO google_calendar_sync_queue (user_id)
		 SELECT ic.user_id FROM integration_connections ic
		 LEFT JOIN google_calendar_watches gw ON gw.connection_id = ic.id
		 WHERE ic.provider = 'google_calendar' AND ic.status = 'connected'
		   AND (ic.last_sync_at IS NULL
		        OR ic.last_sync_at < now() - CASE WHEN gw.last_change_at > now() - interval '1 day'
		                                          THEN $1::interval ELSE $2::interval END)
		 ON CONFLICT (user_id) DO NOTHING`,
		busy, idle)
	return err
}

// SyncClaim is a queued user a worker holds for the lease.
type SyncClaim struct {
	UserID   string
	Version  int64
	Attempts int
}

// Claim takes up to limit due users for lease; another worker skips them
// until it runs out.
func (s *GoogleCalendarSyncStore) Claim(ctx context.Context, limit int, lease time.Duration) ([]SyncClaim, error) {
	rows, err := s.pool.Query(ctx,
		`UPDATE google_calendar_sync_queue q SET locked_until = now() + $2::interval
		 WHERE q.user_id IN (
		     SELECT user_id FROM google_calendar_sync_queue
		     WHERE due_at <= now() AND (locked_until IS NULL OR locked_until < now())
		     ORDER BY due_at LIMIT $1 FOR UPDATE SKIP LOCKED)
		 RETURNING q.user_id, q.version, q.attempts`,
		limit, lease)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var claims []SyncClaim
	for rows.Next() {
		var c SyncClaim
		if err := rows.Scan(&c.UserID, &c.Version, &c.Attempts); err != nil {
			return nil, err
		}
		claims = append(claims, c)
	}
	return claims, rows.Err()
}

// Done removes a synced user from the queue, unless something changed after
// the claim, which leaves them queued and due.
func (s *GoogleCalendarSyncStore) Done(ctx context.Context, c SyncClaim) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM google_calendar_sync_queue WHERE user_id = $1 AND version = $2`, c.UserID, c.Version)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	_, err = s.pool.Exec(ctx, `UPDATE google_calendar_sync_queue SET locked_until = NULL WHERE user_id = $1`, c.UserID)
	return err
}

// Retry puts a failed user back in the queue, due after wait.
func (s *GoogleCalendarSyncStore) Retry(ctx context.Context, c SyncClaim, wait time.Duration) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE google_calendar_sync_queue
		 SET attempts = attempts + 1, due_at = now() + $2::interval, locked_until = NULL
		 WHERE user_id = $1`,
		c.UserID, wait)
	return err
}

// CalendarEvent is the event written for a scheduled workout.
type CalendarEvent struct {
	ScheduledWorkoutID string
	CalendarID         string
	EventID            string
	ETag               *string
	ContentHash        string
	EventDate          string // "YYYY-MM-DD"
	// WrittenAt is when the record last changed: the last write to the
	// event, or the last change read back from it.
	WrittenAt time.Time
}

// Events are the events written on connectionID's calendars.
func (s *GoogleCalendarSyncStore) Events(ctx context.Context, connectionID string) ([]CalendarEvent, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT scheduled_workout_id, calendar_id, event_id, etag, content_hash, event_date::text, updated_at
		 FROM google_calendar_events WHERE connection_id = $1 ORDER BY event_date, scheduled_workout_id`,
		connectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []CalendarEvent{}
	for rows.Next() {
		var e CalendarEvent
		if err := rows.Scan(&e.ScheduledWorkoutID, &e.CalendarID, &e.EventID, &e.ETag, &e.ContentHash, &e.EventDate, &e.WrittenAt); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

// SaveEvent records the event written for e.ScheduledWorkoutID.
func (s *GoogleCalendarSyncStore) SaveEvent(ctx context.Context, connectionID string, e CalendarEvent) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO google_calendar_events (connection_id, scheduled_workout_id, calendar_id, event_id, etag, content_hash, event_date)
		 VALUES ($1, $2, $3, $4, $5, $6, $7::date)
		 ON CONFLICT (connection_id, scheduled_workout_id) DO UPDATE SET
		     calendar_id = EXCLUDED.calendar_id, event_id = EXCLUDED.event_id, etag = EXCLUDED.etag,
		     content_hash = EXCLUDED.content_hash, event_date = EXCLUDED.event_date, updated_at = now()`,
		connectionID, e.ScheduledWorkoutID, e.CalendarID, e.EventID, e.ETag, e.ContentHash, e.EventDate)
	return err
}

// ForgetEvent drops the record of scheduledWorkoutID's event.
func (s *GoogleCalendarSyncStore) ForgetEvent(ctx context.Context, connectionID, scheduledWorkoutID string) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM google_calendar_events WHERE connection_id = $1 AND scheduled_workout_id = $2`,
		connectionID, scheduledWorkoutID)
	return err
}

// CalendarWorkout is a scheduled workout as its calendar event shows it, its
// workout resolved to the version the user would do.
type CalendarWorkout struct {
	ScheduledWorkoutID string
	Date               string  // "YYYY-MM-DD"
	StartTime          *string // "HH:MM"
	WorkoutID          *string
	Completed          bool
}

// CalendarWorkouts are userID's scheduled workouts dated from through to,
// both included.
func (s *GoogleCalendarSyncStore) CalendarWorkouts(ctx context.Context, userID, from, to string) ([]CalendarWorkout, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT sw.id, sw.date::text, to_char(sw.start_time, 'HH24:MI'), COALESCE(lw.id, sw.workout_id),
		        EXISTS (SELECT 1 FROM workout_logs wl WHERE wl.scheduled_workout_id = sw.id AND wl.created_by = sw.user_id)
		 FROM scheduled_workouts sw
		 LEFT JOIN workouts w ON w.id = sw.workout_id`+latestOwnVersionJoin("sw.user_id")+`
		 WHERE sw.user_id = $1 AND sw.date >= $2::date AND sw.date <= $3::date
		 ORDER BY sw.date, sw.start_time NULLS FIRST, sw.created_at`,
		userID, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (CalendarWorkout, error) {
		var c CalendarWorkout
		err := row.Scan(&c.ScheduledWorkoutID, &c.Date, &c.StartTime, &c.WorkoutID, &c.Completed)
		return c, err
	})
}

// ScheduledState is a scheduled workout as a change read back from the
// calendar needs it.
type ScheduledState struct {
	Date      string  // "YYYY-MM-DD"
	StartTime *string // "HH:MM"
	Notes     *string
	UpdatedAt time.Time
}

// ScheduledStates are userID's scheduled workouts among ids, by id; one
// unscheduled since is missing.
func (s *GoogleCalendarSyncStore) ScheduledStates(ctx context.Context, userID string, ids []string) (map[string]ScheduledState, error) {
	out := map[string]ScheduledState{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, date::text, to_char(start_time, 'HH24:MI'), notes, updated_at
		 FROM scheduled_workouts WHERE user_id = $1 AND id = ANY($2::uuid[])`,
		userID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var st ScheduledState
		if err := rows.Scan(&id, &st.Date, &st.StartTime, &st.Notes, &st.UpdatedAt); err != nil {
			return nil, err
		}
		out[id] = st
	}
	return out, rows.Err()
}

// CalendarWatch is how a connection reads changes back from its calendar.
type CalendarWatch struct {
	ConnectionID      string
	UserID            string
	CalendarID        string
	SyncToken         *string
	ChannelID         *string
	ChannelTokenHash  *string
	ChannelResourceID *string
	ChannelExpiresAt  *time.Time
	LastChangeAt      *time.Time
}

const calendarWatchSelect = `
	SELECT gw.connection_id, ic.user_id, gw.calendar_id, gw.sync_token, gw.channel_id, gw.channel_token_hash,
	       gw.channel_resource_id, gw.channel_expires_at, gw.last_change_at
	FROM google_calendar_watches gw JOIN integration_connections ic ON ic.id = gw.connection_id`

func scanCalendarWatch(row pgx.Row) (CalendarWatch, error) {
	var w CalendarWatch
	err := row.Scan(&w.ConnectionID, &w.UserID, &w.CalendarID, &w.SyncToken, &w.ChannelID, &w.ChannelTokenHash,
		&w.ChannelResourceID, &w.ChannelExpiresAt, &w.LastChangeAt)
	return w, err
}

// Watch is connectionID's watch; pgx.ErrNoRows before its first sync.
func (s *GoogleCalendarSyncStore) Watch(ctx context.Context, connectionID string) (CalendarWatch, error) {
	return scanCalendarWatch(s.pool.QueryRow(ctx, calendarWatchSelect+` WHERE gw.connection_id = $1`, connectionID))
}

// WatchByChannel is the watch whose push channel is channelID; pgx.ErrNoRows
// for a channel this API did not open, or has since replaced.
func (s *GoogleCalendarSyncStore) WatchByChannel(ctx context.Context, channelID string) (CalendarWatch, error) {
	return scanCalendarWatch(s.pool.QueryRow(ctx, calendarWatchSelect+` WHERE gw.channel_id = $1`, channelID))
}

// SaveSyncToken records the sync token for connectionID's calendar; nil
// starts the next read from the beginning. A watch of another calendar is
// replaced, channel and all.
func (s *GoogleCalendarSyncStore) SaveSyncToken(ctx context.Context, connectionID, calendarID string, token *string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO google_calendar_watches (connection_id, calendar_id, sync_token) VALUES ($1, $2, $3)
		 ON CONFLICT (connection_id) DO UPDATE SET
		     sync_token = EXCLUDED.sync_token, updated_at = now(),
		     channel_id = CASE WHEN google_calendar_watches.calendar_id = EXCLUDED.calendar_id THEN google_calendar_watches.channel_id END,
		     channel_token_hash = CASE WHEN google_calendar_watches.calendar_id = EXCLUDED.calendar_id THEN google_calendar_watches.channel_token_hash END,
		     channel_resource_id = CASE WHEN google_calendar_watches.calendar_id = EXCLUDED.calendar_id THEN google_calendar_watches.channel_resource_id END,
		     channel_expires_at = CASE WHEN google_calendar_watches.calendar_id = EXCLUDED.calendar_id THEN google_calendar_watches.channel_expires_at END,
		     calendar_id = EXCLUDED.calendar_id`,
		connectionID, calendarID, token)
	return err
}

// SaveChannel records the push channel open on connectionID's calendar.
func (s *GoogleCalendarSyncStore) SaveChannel(ctx context.Context, connectionID, calendarID, channelID, tokenHash, resourceID string, expiresAt time.Time) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO google_calendar_watches (connection_id, calendar_id, channel_id, channel_token_hash, channel_resource_id, channel_expires_at)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (connection_id) DO UPDATE SET
		     calendar_id = EXCLUDED.calendar_id, channel_id = EXCLUDED.channel_id,
		     channel_token_hash = EXCLUDED.channel_token_hash, channel_resource_id = EXCLUDED.channel_resource_id,
		     channel_expires_at = EXCLUDED.channel_expires_at, updated_at = now()`,
		connectionID, calendarID, channelID, tokenHash, resourceID, expiresAt)
	return err
}

// MarkChanged records that something changed on either side of
// connectionID's calendar at.
func (s *GoogleCalendarSyncStore) MarkChanged(ctx context.Context, connectionID, calendarID string, at time.Time) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO google_calendar_watches (connection_id, calendar_id, last_change_at) VALUES ($1, $2, $3)
		 ON CONFLICT (connection_id) DO UPDATE SET last_change_at = EXCLUDED.last_change_at, updated_at = now()`,
		connectionID, calendarID, at)
	return err
}

// WorkoutDetails reads the workouts in ids that userID may see, keyed by id;
// a deleted or hidden workout is missing.
func (s *WorkoutStore) WorkoutDetails(ctx context.Context, ids []string, userID string) (map[string]WorkoutDetail, error) {
	return s.workoutDetails(ctx, ids, userID)
}
