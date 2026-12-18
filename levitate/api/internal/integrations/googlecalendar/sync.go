package googlecalendar

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	// Event times are in the calendar's time zone, whatever the host has.
	_ "time/tzdata"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/estimate"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/jackc/pgx/v5"
)

// The window of scheduled workouts on the calendar, in days from today in
// the calendar's time zone, both ends included.
const (
	WindowPast   = 7
	WindowFuture = 60
)

// SyncErrorMessage is the connection's last_error while writes are failing
// and being retried.
const SyncErrorMessage = "Levitate could not update your Google Calendar. It will try again."

// DoneMark starts the title of a scheduled workout that was logged.
const DoneMark = "✓ "

// Syncer keeps each queued user's Levitate calendar and scheduled workouts
// in step. It first reads back what changed on the calendar (a moved,
// retimed or deleted event moves, retimes or unschedules its workout), then
// writes the workouts: one event per scheduled workout in the window,
// created, updated or deleted to match. A user's own requests only queue
// them (triggers do), so a failure here never fails one.
type Syncer struct {
	service   *Service
	queue     *db.GoogleCalendarSyncStore
	workouts  *db.WorkoutStore
	scheduled *db.ScheduledWorkoutStore
	// siteURL is the web app (PUBLIC_SITE_URL) an event links to; empty
	// leaves the link out.
	siteURL string
	// NotificationURL is where Google sends a calendar's change
	// notifications (GOOGLE_CALENDAR_NOTIFICATION_URL, the public
	// /integrations/google-calendar/notifications); empty opens no channel,
	// and the periodic sync alone reads changes back.
	NotificationURL string
	// ChannelTTL is how long a channel is asked to live; one within a day
	// of expiring is replaced.
	ChannelTTL time.Duration
	// Now is the clock; tests move it.
	Now func() time.Time
}

func NewSyncer(service *Service, queue *db.GoogleCalendarSyncStore, workouts *db.WorkoutStore, scheduled *db.ScheduledWorkoutStore, siteURL string) *Syncer {
	return &Syncer{
		service: service, queue: queue, workouts: workouts, scheduled: scheduled,
		siteURL: strings.TrimRight(siteURL, "/"), ChannelTTL: 7 * 24 * time.Hour, Now: time.Now,
	}
}

// The periodic sync, which covers a missed notification and moves the
// window with the days: a connection with a change in the last day every
// BusyEvery, any other every IdleEvery.
const (
	BusyEvery = 15 * time.Minute
	IdleEvery = time.Hour
)

// channelRenewal is how long before it expires a channel is replaced.
const channelRenewal = 24 * time.Hour

// Run syncs queued users every interval until ctx ends, and every minute
// queues the connections due a periodic sync. A channel close to expiring
// is replaced by the sync that finds it so.
func (s *Syncer) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var swept time.Time
	for {
		if time.Since(swept) >= time.Minute {
			if err := s.queue.EnqueuePeriodic(ctx, BusyEvery, IdleEvery); err != nil {
				telemetry.Logf(ctx, "google calendar sync: queue periodic syncs: %v", err)
			}
			swept = time.Now()
		}
		if err := s.RunOnce(ctx); err != nil {
			telemetry.Logf(ctx, "google calendar sync: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// RunOnce syncs the users due now. A user whose sync fails is retried with
// backoff, and their connection's last_error says so.
func (s *Syncer) RunOnce(ctx context.Context) error {
	claims, err := s.queue.Claim(ctx, 20, 5*time.Minute)
	if err != nil {
		return err
	}
	for _, c := range claims {
		err := s.Sync(ctx, c.UserID)
		if err == nil || errors.Is(err, ErrNeedsReconnect) || errors.Is(err, pgx.ErrNoRows) {
			if err := s.queue.Done(ctx, c); err != nil {
				return err
			}
			continue
		}
		telemetry.Logf(ctx, "google calendar sync failed userID=%s attempt=%d: %v", c.UserID, c.Attempts+1, err)
		if err := s.service.store.RecordSyncError(ctx, c.UserID, Provider, SyncErrorMessage); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := s.queue.Retry(ctx, c, Backoff(c.Attempts)); err != nil {
			return err
		}
	}
	return nil
}

// Backoff is the wait before retry number attempts+1: a minute, doubling,
// at most six hours.
func Backoff(attempts int) time.Duration {
	wait := time.Minute
	for i := 0; i < attempts && wait < 6*time.Hour; i++ {
		wait *= 2
	}
	return min(wait, 6*time.Hour)
}

// Sync reads back the changes made on userID's Levitate calendar, then makes
// it match their scheduled workouts in the window. Each event written is
// recorded as it is, so a sync that fails part way resumes where it
// stopped, and an event whose content has not changed is not written again.
// ErrNeedsReconnect when the connection cannot be used; pgx.ErrNoRows when
// there is none.
func (s *Syncer) Sync(ctx context.Context, userID string) error {
	target, err := s.service.Calendar(ctx, userID)
	if err != nil {
		return err
	}
	loc, err := time.LoadLocation(target.TimeZone)
	if err != nil || target.TimeZone == "" {
		loc, target.TimeZone = time.UTC, "UTC"
	}
	now := s.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	from := today.AddDate(0, 0, -WindowPast).Format(time.DateOnly)
	to := today.AddDate(0, 0, WindowFuture).Format(time.DateOnly)

	watch, err := s.queue.Watch(ctx, target.Connection.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	s.renewChannel(ctx, target, watch)
	changed, err := s.readBack(ctx, userID, target, loc, watch)
	if err != nil {
		return err
	}

	scheduled, err := s.queue.CalendarWorkouts(ctx, userID, from, to)
	if err != nil {
		return err
	}
	var ids []string
	for _, sw := range scheduled {
		if sw.WorkoutID != nil && !slices.Contains(ids, *sw.WorkoutID) {
			ids = append(ids, *sw.WorkoutID)
		}
	}
	details, err := s.workouts.WorkoutDetails(ctx, ids, userID)
	if err != nil {
		return err
	}
	written, err := s.queue.Events(ctx, target.Connection.ID)
	if err != nil {
		return err
	}
	byScheduled := map[string]db.CalendarEvent{}
	for _, e := range written {
		byScheduled[e.ScheduledWorkoutID] = e
	}

	wanted := map[string]bool{}
	for _, sw := range scheduled {
		if sw.WorkoutID == nil {
			continue
		}
		detail, ok := details[*sw.WorkoutID]
		if !ok {
			continue
		}
		wanted[sw.ScheduledWorkoutID] = true
		event := s.event(sw, detail, target.TimeZone, loc)
		hash := contentHash(event)
		prior, known := byScheduled[sw.ScheduledWorkoutID]
		if known && prior.CalendarID == target.CalendarID && prior.ContentHash == hash {
			continue
		}
		saved, err := s.write(ctx, target, event, prior, known && prior.CalendarID == target.CalendarID)
		if err != nil {
			return err
		}
		etag := saved.ETag
		if err := s.queue.SaveEvent(ctx, target.Connection.ID, db.CalendarEvent{
			ScheduledWorkoutID: sw.ScheduledWorkoutID, CalendarID: target.CalendarID, EventID: event.ID,
			ETag: &etag, ContentHash: hash, EventDate: sw.Date,
		}); err != nil {
			return err
		}
		changed = true
	}

	var ahead []string
	for _, e := range written {
		if !wanted[e.ScheduledWorkoutID] && e.EventDate > to {
			ahead = append(ahead, e.ScheduledWorkoutID)
		}
	}
	stillScheduled, err := s.queue.ScheduledStates(ctx, userID, ahead)
	if err != nil {
		return err
	}
	for _, e := range written {
		if wanted[e.ScheduledWorkoutID] {
			continue
		}
		// An event moved past the window on the calendar stays while its
		// workout is scheduled there.
		if _, ok := stillScheduled[e.ScheduledWorkoutID]; ok && e.CalendarID == target.CalendarID {
			continue
		}
		// An event on a calendar since replaced went with it; one whose date
		// has left the window is kept as history.
		if e.CalendarID == target.CalendarID && e.EventDate >= from {
			err := s.service.client.DeleteEvent(ctx, target.AccessToken, target.CalendarID, e.EventID)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
			changed = true
		}
		if err := s.queue.ForgetEvent(ctx, target.Connection.ID, e.ScheduledWorkoutID); err != nil {
			return err
		}
	}
	if changed {
		if err := s.queue.MarkChanged(ctx, target.Connection.ID, target.CalendarID, time.Now()); err != nil {
			return err
		}
	}
	return s.service.store.RecordSync(ctx, userID, Provider, s.Now())
}

// readBack applies the changes made on the calendar since the last read
// (all of it after a 410), and reports whether it changed anything:
//
//   - only events this API wrote, still recorded, are read, matched by
//     event id; one the user made has no record and is left alone;
//   - an event whose etag is the one recorded is this API's own write, or
//     unchanged, and is skipped, so a write never comes back as a change;
//   - a moved or retimed event moves or retimes its workout, through the
//     same store the app's own moves go through; deleted, it unschedules it;
//   - when the workout also changed since the event was last written, the
//     newer change wins: an older calendar change is overwritten on the
//     next write.
//
// Each change read is recorded with the event's etag and a hash of what it
// now shows, so the write that follows rewrites only what Levitate owns and
// the calendar no longer matches (a title, description or length).
func (s *Syncer) readBack(ctx context.Context, userID string, target Target, loc *time.Location, watch db.CalendarWatch) (bool, error) {
	client := s.service.client
	token := ""
	if watch.CalendarID == target.CalendarID && watch.SyncToken != nil {
		token = *watch.SyncToken
	}
	events, next, err := client.ListEvents(ctx, target.AccessToken, target.CalendarID, token)
	if errors.Is(err, ErrGone) && token != "" {
		events, next, err = client.ListEvents(ctx, target.AccessToken, target.CalendarID, "")
	}
	if err != nil {
		return false, err
	}

	records, err := s.queue.Events(ctx, target.Connection.ID)
	if err != nil {
		return false, err
	}
	byEvent := map[string]db.CalendarEvent{}
	var ids []string
	for _, r := range records {
		if r.CalendarID == target.CalendarID {
			byEvent[r.EventID] = r
			ids = append(ids, r.ScheduledWorkoutID)
		}
	}
	states, err := s.queue.ScheduledStates(ctx, userID, ids)
	if err != nil {
		return false, err
	}

	changed := false
	for _, e := range events {
		// Matched by id alone: a deleted event comes back as only its id,
		// etag and status, with no extended properties, and the id, made
		// from the scheduled workout's, is recorded for this connection and
		// calendar. An event the user made has no record.
		record, ok := byEvent[e.ID]
		if !ok {
			continue
		}
		if record.ETag != nil && *record.ETag == e.ETag {
			continue
		}
		state, scheduled := states[record.ScheduledWorkoutID]
		if !scheduled {
			// Unscheduled in the app since; the write deletes the event.
			continue
		}
		etag := e.ETag
		record.ETag = &etag
		// A deleted event may carry no updated time: its zero time loses to
		// any change the app made since the last write, so that change is
		// written back and the event restored.
		changedAt, _ := time.Parse(time.RFC3339Nano, e.Updated)
		if state.UpdatedAt.After(record.WrittenAt) && !changedAt.After(state.UpdatedAt) {
			// Both changed, and the app last: write it back over the event.
			record.ContentHash = ""
			if err := s.queue.SaveEvent(ctx, target.Connection.ID, record); err != nil {
				return false, err
			}
			continue
		}
		if e.Status == "cancelled" {
			if err := s.scheduled.Delete(ctx, record.ScheduledWorkoutID, userID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return false, err
			}
			if err := s.queue.ForgetEvent(ctx, target.Connection.ID, record.ScheduledWorkoutID); err != nil {
				return false, err
			}
			changed = true
			continue
		}
		date, startTime, ok := eventSchedule(e, loc)
		if !ok {
			continue
		}
		if date != state.Date || derefString(startTime) != derefString(state.StartTime) {
			// The scheduled_workouts trigger queues the user again, so one
			// more sync follows this one. It writes nothing: the event's etag
			// is recorded below, and its content hash matches.
			_, err := s.scheduled.Update(ctx, record.ScheduledWorkoutID, userID, date,
				db.StartTimeChange{Set: true, Value: startTime}, state.Notes, nil, nil)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return false, err
			}
			changed = true
		}
		record.ContentHash = contentHash(normalize(e, target.TimeZone, loc))
		record.EventDate = date
		if err := s.queue.SaveEvent(ctx, target.Connection.ID, record); err != nil {
			return false, err
		}
	}
	if next != "" {
		if err := s.queue.SaveSyncToken(ctx, target.Connection.ID, target.CalendarID, &next); err != nil {
			return false, err
		}
	}
	return changed, nil
}

const localDateTime = "2006-01-02T15:04:05"

// eventTime reads an event's start or end in loc: a date-time with an
// offset, or a local one in its own time zone (loc's when it has none).
func eventTime(t EventTime, loc *time.Location) (time.Time, bool) {
	if at, err := time.Parse(time.RFC3339, t.DateTime); err == nil {
		return at.In(loc), true
	}
	zone := loc
	if t.TimeZone != "" {
		if z, err := time.LoadLocation(t.TimeZone); err == nil {
			zone = z
		}
	}
	at, err := time.ParseInLocation(localDateTime, t.DateTime, zone)
	return at.In(loc), err == nil
}

// eventSchedule is the date and start time ("HH:MM") an event says, in loc;
// an all-day event has no start time.
func eventSchedule(e Event, loc *time.Location) (string, *string, bool) {
	if e.Start.Date != "" {
		_, err := time.Parse(time.DateOnly, e.Start.Date)
		return e.Start.Date, nil, err == nil
	}
	start, ok := eventTime(e.Start, loc)
	if !ok {
		return "", nil, false
	}
	clock := start.Format("15:04")
	return start.Format(time.DateOnly), &clock, true
}

// normalize is e as this API would have written it, so its hash matches the
// hash of a write that would change nothing.
func normalize(e Event, timeZone string, loc *time.Location) Event {
	out := Event{
		ID: e.ID, Status: e.Status, Summary: e.Summary, Description: e.Description,
		ExtendedProperties: ExtendedProperties{Private: e.ExtendedProperties.Private},
	}
	for _, pair := range []struct{ in, out *EventTime }{{&e.Start, &out.Start}, {&e.End, &out.End}} {
		if pair.in.Date != "" {
			*pair.out = EventTime{Date: pair.in.Date}
		} else if at, ok := eventTime(*pair.in, loc); ok {
			*pair.out = EventTime{DateTime: at.Format(localDateTime), TimeZone: timeZone}
		}
	}
	return out
}

// renewChannel opens a push channel on the calendar when there is none, or
// the one open expires within channelRenewal, and stops the one it
// replaces. A failure is logged: the periodic sync still reads changes.
func (s *Syncer) renewChannel(ctx context.Context, target Target, watch db.CalendarWatch) {
	if s.NotificationURL == "" {
		return
	}
	current := watch.CalendarID == target.CalendarID && watch.ChannelID != nil && watch.ChannelExpiresAt != nil
	if current && time.Until(*watch.ChannelExpiresAt) > channelRenewal {
		return
	}
	client := s.service.client
	id, token := randomToken(16), randomToken(32)
	channel, err := client.Watch(ctx, target.AccessToken, target.CalendarID, "lev-"+id, s.NotificationURL, token, s.ChannelTTL)
	if err != nil {
		telemetry.Logf(ctx, "google calendar: open channel failed connection=%s: %v", target.Connection.ID, err)
		return
	}
	if err := s.queue.SaveChannel(ctx, target.Connection.ID, target.CalendarID, channel.ID, tokenHash(token), channel.ResourceID, channel.Expires); err != nil {
		telemetry.Logf(ctx, "google calendar: save channel failed connection=%s: %v", target.Connection.ID, err)
		return
	}
	if watch.ChannelID != nil && watch.ChannelResourceID != nil {
		if err := client.StopChannel(ctx, target.AccessToken, *watch.ChannelID, *watch.ChannelResourceID); err != nil && !errors.Is(err, ErrNotFound) {
			telemetry.Logf(ctx, "google calendar: stop channel failed connection=%s: %v", target.Connection.ID, err)
		}
	}
}

func randomToken(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// write puts event on the calendar: an update of the event already written,
// or a create. Event ids come from the scheduled workout's, so a create that
// reached Google but whose answer was lost is a conflict the next time,
// and becomes an update rather than a second event.
func (s *Syncer) write(ctx context.Context, target Target, event Event, prior db.CalendarEvent, known bool) (Event, error) {
	client := s.service.client
	if known {
		saved, err := client.UpdateEvent(ctx, target.AccessToken, target.CalendarID, prior.EventID, event)
		if !errors.Is(err, ErrNotFound) {
			return saved, err
		}
	}
	saved, err := client.InsertEvent(ctx, target.AccessToken, target.CalendarID, event)
	if errors.Is(err, ErrConflict) {
		return client.UpdateEvent(ctx, target.AccessToken, target.CalendarID, event.ID, event)
	}
	return saved, err
}

// EventID is the event id for a scheduled workout: Google's alphabet is
// base32hex (0-9, a-v), which a UUID's hex digits fit.
func EventID(scheduledWorkoutID string) string {
	return "lev" + strings.ReplaceAll(strings.ToLower(scheduledWorkoutID), "-", "")
}

// Duration is how long a timed event lasts for a workout estimated at
// requiredSec: rounded up to 5 minutes, at least 15.
func Duration(requiredSec int) time.Duration {
	minutes := (requiredSec + 299) / 300 * 5
	return time.Duration(max(minutes, 15)) * time.Minute
}

func (s *Syncer) event(sw db.CalendarWorkout, d db.WorkoutDetail, timeZone string, loc *time.Location) Event {
	event := Event{
		ID:          EventID(sw.ScheduledWorkoutID),
		Status:      "confirmed",
		Summary:     d.Name,
		Description: s.description(sw, d),
		ExtendedProperties: ExtendedProperties{Private: map[string]string{
			"levitate_scheduled_workout_id": sw.ScheduledWorkoutID,
			"levitate_workout_id":           d.ID,
		}},
	}
	if sw.Completed {
		event.Summary = DoneMark + d.Name
	}
	day, _ := time.ParseInLocation(time.DateOnly, sw.Date, loc)
	clock, err := time.Parse("15:04", derefString(sw.StartTime))
	if sw.StartTime == nil || err != nil {
		event.Start = EventTime{Date: day.Format(time.DateOnly)}
		event.End = EventTime{Date: day.AddDate(0, 0, 1).Format(time.DateOnly)}
		return event
	}
	start := time.Date(day.Year(), day.Month(), day.Day(), clock.Hour(), clock.Minute(), 0, 0, loc)
	end := start.Add(Duration(estimate.Workout(d).RequiredSec))
	event.Start = EventTime{DateTime: start.Format(localDateTime), TimeZone: timeZone}
	event.End = EventTime{DateTime: end.Format(localDateTime), TimeZone: timeZone}
	return event
}

// description is the workout's sections and exercises as plain text, and a
// link to the week it is in on the web app.
func (s *Syncer) description(sw db.CalendarWorkout, d db.WorkoutDetail) string {
	var b strings.Builder
	sections := slices.Clone(d.Sections)
	slices.SortStableFunc(sections, func(a, b db.WorkoutSection) int { return a.SortOrder - b.SortOrder })
	listed := map[string]bool{}
	for _, section := range sections {
		var lines []string
		for _, e := range d.Exercises {
			if e.SectionID != nil && *e.SectionID == section.ID {
				lines = append(lines, exerciseLine(e))
				listed[e.ID] = true
			}
		}
		if len(lines) == 0 {
			continue
		}
		fmt.Fprintf(&b, "%s\n%s\n\n", section.Name, strings.Join(lines, "\n"))
	}
	var rest []string
	for _, e := range d.Exercises {
		if !listed[e.ID] {
			rest = append(rest, exerciseLine(e))
		}
	}
	if len(rest) > 0 {
		fmt.Fprintf(&b, "%s\n\n", strings.Join(rest, "\n"))
	}
	if s.siteURL != "" {
		day, _ := time.Parse(time.DateOnly, sw.Date)
		monday := day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
		fmt.Fprintf(&b, "Open in Levitate: %s/plan/week?week=%s", s.siteURL, monday.Format(time.DateOnly))
	}
	return strings.TrimSpace(b.String())
}

func exerciseLine(e db.WorkoutExercise) string {
	name := e.ExerciseName
	if name == "" {
		name = e.MovementName
	}
	switch {
	case e.SuggestedSets != nil && e.SuggestedReps != nil:
		return fmt.Sprintf("- %s: %d × %d", name, *e.SuggestedSets, *e.SuggestedReps)
	case e.SuggestedSets != nil && e.SuggestedDuration != nil:
		return fmt.Sprintf("- %s: %d × %d s", name, *e.SuggestedSets, *e.SuggestedDuration)
	case e.SuggestedSets != nil:
		return fmt.Sprintf("- %s: %d sets", name, *e.SuggestedSets)
	case e.SuggestedDuration != nil:
		return fmt.Sprintf("- %s: %d s", name, *e.SuggestedDuration)
	}
	return "- " + name
}

func contentHash(e Event) string {
	raw, _ := json.Marshal(e)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
