package strava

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
const BackfillFailedMessage = "The import of your last 90 days from Strava stopped before it finished. Disconnect and connect again to try again."

// maxEvents is how many webhook events are worked on at once. Past it the
// webhook refuses the event and Strava sends it again.
const maxEvents = 16

// eventTimeout bounds one event's work, rate-limit pauses included.
const eventTimeout = 20 * time.Minute

// Event is a webhook event. Nothing in it is trusted beyond the athlete and
// object it names: the activity is read from Strava with the stored token of
// that athlete's connection.
type Event struct {
	ObjectType string         `json:"object_type"`
	ObjectID   int64          `json:"object_id"`
	AspectType string         `json:"aspect_type"`
	OwnerID    int64          `json:"owner_id"`
	Updates    map[string]any `json:"updates"`
}

// deauthorized is an athlete revoking the application's access.
func (e Event) deauthorized() bool {
	v := e.Updates["authorized"]
	return e.ObjectType == "athlete" && e.AspectType == "update" && (v == "false" || v == false)
}

// Importer brings Strava activities into Levitate: each one a webhook event
// names, and the last BackfillDays when a user connects. Its background work
// runs on contexts of its own, not a request's.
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
	return &Importer{client: client, connections: connections, activities: activities, PerPage: 100,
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
			telemetry.Logf(ctx, "strava: event %s %s object=%d owner=%d: %v", ev.ObjectType, ev.AspectType, ev.ObjectID, ev.OwnerID, err)
		}
	}()
	return true
}

// StartBackfill runs Backfill for userID in the background.
func (im *Importer) StartBackfill(userID string) {
	im.wg.Add(1)
	go func() {
		defer im.wg.Done()
		ctx := context.Background()
		err := im.Backfill(ctx, userID)
		if err == nil || errors.Is(err, ErrNeedsReconnect) || errors.Is(err, pgx.ErrNoRows) {
			// Done; or the connection already says why, or is gone.
			return
		}
		telemetry.Logf(ctx, "strava: backfill userID=%s: %v", userID, err)
		if err := im.connections.RecordSyncError(ctx, userID, Provider, BackfillFailedMessage); err != nil {
			telemetry.Logf(ctx, "strava: record backfill failure userID=%s: %v", userID, err)
		}
	}()
}

// Wait returns when the background work started so far is done.
func (im *Importer) Wait() { im.wg.Wait() }

// HandleEvent does what ev asks: imports, updates or deletes the activity it
// names for each user connected as its athlete, or drops the connection of an
// athlete who revoked access. An athlete no one is connected as is ignored.
func (im *Importer) HandleEvent(ctx context.Context, ev Event) error {
	athlete := strconv.FormatInt(ev.OwnerID, 10)
	if ev.deauthorized() {
		_, err := im.connections.DeleteByExternalAccount(ctx, Provider, athlete)
		return err
	}
	if ev.ObjectType != "activity" {
		return nil
	}
	users, err := im.connections.UsersByExternalAccount(ctx, Provider, athlete)
	if err != nil {
		return err
	}
	var errs []error
	for _, userID := range users {
		errs = append(errs, im.activityEvent(ctx, userID, ev))
	}
	return errors.Join(errs...)
}

func (im *Importer) activityEvent(ctx context.Context, userID string, ev Event) error {
	id := strconv.FormatInt(ev.ObjectID, 10)
	switch ev.AspectType {
	case "delete":
		return ignoreNoRows(im.activities.DeleteImported(ctx, userID, Provider, id))
	case "create", "update":
	default:
		return nil
	}
	token, err := im.client.AccessToken(ctx, im.connections, userID)
	if err != nil {
		return err
	}
	a, err := im.client.GetActivity(ctx, token, ev.ObjectID)
	if errors.Is(err, ErrNotFound) {
		// Deleted since, or made private beyond the granted scope.
		return ignoreNoRows(im.activities.DeleteImported(ctx, userID, Provider, id))
	}
	if err != nil {
		return err
	}
	if a.Athlete.ID != ev.OwnerID {
		return nil
	}
	if err := im.upsert(ctx, userID, a); err != nil {
		return err
	}
	return im.connections.RecordSync(ctx, userID, Provider, time.Now())
}

// Backfill imports userID's activities from the last BackfillDays, newest
// first, pausing near Strava's rate limits.
func (im *Importer) Backfill(ctx context.Context, userID string) error {
	now := im.client.Now()
	cutoff := now.AddDate(0, 0, -BackfillDays)
	for page := 1; ; page++ {
		// Read the token for each page: a long backfill outlives one.
		token, err := im.client.AccessToken(ctx, im.connections, userID)
		if err != nil {
			return err
		}
		activities, err := im.client.ListActivities(ctx, token, now, page, im.PerPage)
		if err != nil {
			return err
		}
		for _, a := range activities {
			if a.StartDate.Before(cutoff) {
				return im.connections.RecordSync(ctx, userID, Provider, time.Now())
			}
			if err := im.upsert(ctx, userID, a); err != nil {
				return err
			}
		}
		if len(activities) < im.PerPage {
			return im.connections.RecordSync(ctx, userID, Provider, time.Now())
		}
	}
}

// upsert stores a for userID; one the user deleted here stays deleted.
func (im *Importer) upsert(ctx context.Context, userID string, a Activity) error {
	_, err := im.activities.UpsertImported(ctx, userID, a.Imported())
	return ignoreNoRows(err)
}

func ignoreNoRows(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}
