package googlecalendar

import (
	"context"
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

// Syncer writes each queued user's scheduled workouts to their Levitate
// calendar: one event per scheduled workout in the window, created, updated
// or deleted to match. A user's own requests only queue them (triggers do),
// so a failure here never fails one.
type Syncer struct {
	service  *Service
	queue    *db.GoogleCalendarSyncStore
	workouts *db.WorkoutStore
	// siteURL is the web app (PUBLIC_SITE_URL) an event links to; empty
	// leaves the link out.
	siteURL string
	// Now is the clock; tests move it.
	Now func() time.Time
}

func NewSyncer(service *Service, queue *db.GoogleCalendarSyncStore, workouts *db.WorkoutStore, siteURL string) *Syncer {
	return &Syncer{service: service, queue: queue, workouts: workouts, siteURL: strings.TrimRight(siteURL, "/"), Now: time.Now}
}

// Run syncs queued users every interval until ctx ends, and every hour queues
// the connections not synced for six hours, so the window moves with the
// days.
func (s *Syncer) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var swept time.Time
	for {
		if time.Since(swept) >= time.Hour {
			if err := s.queue.EnqueueStale(ctx, 6*time.Hour); err != nil {
				telemetry.Logf(ctx, "google calendar sync: queue stale connections: %v", err)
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

// Sync makes userID's Levitate calendar match their scheduled workouts in
// the window. Each event written is recorded as it is, so a sync that fails
// part way resumes where it stopped, and an event whose content has not
// changed is not written again. ErrNeedsReconnect when the connection cannot
// be used; pgx.ErrNoRows when there is none.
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
	}

	for _, e := range written {
		if wanted[e.ScheduledWorkoutID] {
			continue
		}
		// An event on a calendar since replaced went with it; one whose date
		// has left the window is kept as history.
		if e.CalendarID == target.CalendarID && e.EventDate >= from {
			err := s.service.client.DeleteEvent(ctx, target.AccessToken, target.CalendarID, e.EventID)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
		}
		if err := s.queue.ForgetEvent(ctx, target.Connection.ID, e.ScheduledWorkoutID); err != nil {
			return err
		}
	}
	return s.service.store.RecordSync(ctx, userID, Provider, s.Now())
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
	const local = "2006-01-02T15:04:05"
	event.Start = EventTime{DateTime: start.Format(local), TimeZone: timeZone}
	event.End = EventTime{DateTime: end.Format(local), TimeZone: timeZone}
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
