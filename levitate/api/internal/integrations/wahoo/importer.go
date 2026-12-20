package wahoo

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/jackc/pgx/v5"
)

// BackfillDays is how far back connecting imports.
const BackfillDays = 90

// BackfillFailedMessage is the connection's last_error when the import on
// connect stopped before it finished.
const BackfillFailedMessage = "The import of your last 90 days from Wahoo stopped before it finished. Disconnect and connect again to try again."

// maxEvents is how many webhook events are worked on at once. Past it the
// webhook refuses the event and Wahoo sends it again.
const maxEvents = 16

// eventTimeout bounds one event's work.
const eventTimeout = time.Minute

// backfillTimeout bounds the import on connect. It is long because the
// import pauses rather than fails at a rate limit: a sandbox application's
// 250 requests a day make a busy 90 days take more than one.
const backfillTimeout = 72 * time.Hour

// Event is what Wahoo posts to the webhook. WebhookToken is the shared
// secret that says it is Wahoo's; the summary it carries is imported as is.
type Event struct {
	EventType    string `json:"event_type"`
	WebhookToken string `json:"webhook_token"`
	User         struct {
		ID int64 `json:"id"`
	} `json:"user"`
	WorkoutSummary *Summary `json:"workout_summary"`
}

// Importer brings Wahoo workouts into Levitate: each one a webhook summary
// carries, and the last BackfillDays when a user connects. Its background
// work runs on contexts of its own, not a request's.
type Importer struct {
	client      *Client
	connections *db.IntegrationConnectionStore
	activities  *db.ActivityStore
	// PerPage is the backfill's page size.
	PerPage int

	slots chan struct{}
	wg    sync.WaitGroup
}

func NewImporter(client *Client, connections *db.IntegrationConnectionStore, activities *db.ActivityStore) *Importer {
	return &Importer{client: client, connections: connections, activities: activities, PerPage: 30,
		slots: make(chan struct{}, maxEvents)}
}

// Enqueue works on ev in the background and returns at once; false when too
// many events are already being worked on.
func (im *Importer) Enqueue(ev Event) bool {
	select {
	case im.slots <- struct{}{}:
	default:
		return false
	}
	im.wg.Add(1)
	go func() {
		defer im.wg.Done()
		defer func() { <-im.slots }()
		ctx, cancel := context.WithTimeout(context.Background(), eventTimeout)
		defer cancel()
		if err := im.HandleEvent(ctx, ev); err != nil {
			telemetry.Logf(ctx, "wahoo: event %s user=%d: %v", ev.EventType, ev.User.ID, err)
		}
	}()
	return true
}

// StartBackfill runs Backfill for userID in the background.
func (im *Importer) StartBackfill(userID string) {
	im.wg.Add(1)
	go func() {
		defer im.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), backfillTimeout)
		defer cancel()
		err := im.Backfill(ctx, userID)
		if err == nil || errors.Is(err, ErrNeedsReconnect) || errors.Is(err, pgx.ErrNoRows) {
			// Done; or the connection already says why, or is gone.
			return
		}
		telemetry.Logf(ctx, "wahoo: backfill userID=%s: %v", userID, err)
		if err := im.connections.RecordSyncError(ctx, userID, Provider, BackfillFailedMessage); err != nil {
			telemetry.Logf(ctx, "wahoo: record backfill failure userID=%s: %v", userID, err)
		}
	}()
}

// Wait returns when the background work started so far is done.
func (im *Importer) Wait() { im.wg.Wait() }

// HandleEvent imports the workout summary ev carries for each user connected
// as its Wahoo user. Any other event, and a Wahoo user no one is connected
// as, is ignored.
func (im *Importer) HandleEvent(ctx context.Context, ev Event) error {
	if ev.EventType != "workout_summary" || ev.WorkoutSummary == nil {
		return nil
	}
	in, ok := ev.WorkoutSummary.Imported(nil)
	if !ok {
		return nil
	}
	users, err := im.connections.UsersByExternalAccount(ctx, Provider, strconv.FormatInt(ev.User.ID, 10))
	if err != nil {
		return err
	}
	var errs []error
	for _, userID := range users {
		if err := im.upsert(ctx, userID, in); err != nil {
			errs = append(errs, err)
			continue
		}
		errs = append(errs, im.connections.RecordSync(ctx, userID, Provider, time.Now()))
	}
	return errors.Join(errs...)
}

// Backfill imports userID's workouts from the last BackfillDays, newest
// first, fetching each one's summary, and waits at Wahoo's rate limits
// rather than stopping. A workout with no summary yet is skipped; the
// webhook brings it when it has one.
func (im *Importer) Backfill(ctx context.Context, userID string) error {
	cutoff := im.client.Now().AddDate(0, 0, -BackfillDays)
	for page := 1; ; page++ {
		// Read the token before each request: a backfill paused at a rate
		// limit outlives one.
		token, err := im.client.AccessToken(ctx, im.connections, userID)
		if err != nil {
			return err
		}
		workouts, err := im.client.ListWorkouts(ctx, token, page, im.PerPage)
		if err != nil {
			return err
		}
		for _, w := range workouts {
			if w.Starts.Before(cutoff) {
				return im.connections.RecordSync(ctx, userID, Provider, time.Now())
			}
			if err := im.backfillWorkout(ctx, userID, w); err != nil {
				return err
			}
		}
		if len(workouts) < im.PerPage {
			return im.connections.RecordSync(ctx, userID, Provider, time.Now())
		}
	}
}

func (im *Importer) backfillWorkout(ctx context.Context, userID string, w Workout) error {
	summary := w.Summary
	if summary == nil {
		token, err := im.client.AccessToken(ctx, im.connections, userID)
		if err != nil {
			return err
		}
		s, err := im.client.WorkoutSummary(ctx, token, w.ID)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		summary = &s
	}
	in, ok := summary.Imported(&w)
	if !ok {
		return nil
	}
	return im.upsert(ctx, userID, in)
}

// upsert stores in for userID; one the user deleted here stays deleted.
func (im *Importer) upsert(ctx context.Context, userID string, in db.ImportedActivityInput) error {
	_, err := im.activities.UpsertImported(ctx, userID, in)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}
