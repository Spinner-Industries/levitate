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

// backfillTimeout bounds the import on connect. It is long because the
// import pauses rather than fails at a rate limit, and a daily limit's pause
// lasts until midnight UTC; 90 days is a few pages, so two days is room for
// that and no more than a stuck call needs to give up.
const backfillTimeout = 48 * time.Hour

// Event is a webhook event. The webhook is public, so nothing in it is
// trusted beyond the athlete and object it names, and nothing is changed on
// its word alone: what it reports is checked with Strava, using the stored
// token of that athlete's connection, before the import follows it.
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
		ctx, cancel := context.WithTimeout(context.Background(), backfillTimeout)
		defer cancel()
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

// HandleEvent does what ev reports, once Strava confirms it, for each user
// connected as its athlete: imports or updates the activity it names, removes
// it when Strava no longer has it, or drops the connection of an athlete
// whose token Strava now refuses. An athlete no one is connected as is
// ignored.
func (im *Importer) HandleEvent(ctx context.Context, ev Event) error {
	if !ev.deauthorized() && ev.ObjectType != "activity" {
		return nil
	}
	users, err := im.connections.UsersByExternalAccount(ctx, Provider, strconv.FormatInt(ev.OwnerID, 10))
	if err != nil {
		return err
	}
	var errs []error
	for _, userID := range users {
		if ev.deauthorized() {
			errs = append(errs, im.deauthorization(ctx, userID))
		} else {
			errs = append(errs, im.activityEvent(ctx, userID, ev))
		}
	}
	return errors.Join(errs...)
}

// deauthorization drops userID's connection, tokens and all, if Strava
// refuses its token: a refresh it rejects, or a 401 on a read. A token Strava
// still accepts means the event was not Strava's, and nothing changes.
func (im *Importer) deauthorization(ctx context.Context, userID string) error {
	token, err := im.client.AccessToken(ctx, im.connections, userID)
	if err == nil {
		err = im.client.CheckToken(ctx, token)
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNeedsReconnect), errors.Is(err, ErrUnauthorized):
		return ignoreNoRows(im.connections.Delete(ctx, userID, Provider))
	default:
		return err
	}
}

// activityEvent reads the activity ev names from Strava and follows what
// Strava says, whatever ev's aspect: an activity Strava has is upserted, one
// it no longer shows is removed. A delete event for an activity Strava still
// has changes nothing.
func (im *Importer) activityEvent(ctx context.Context, userID string, ev Event) error {
	switch ev.AspectType {
	case "create", "update", "delete":
	default:
		return nil
	}
	token, err := im.client.AccessToken(ctx, im.connections, userID)
	if err != nil {
		return err
	}
	a, err := im.client.GetActivity(ctx, token, ev.ObjectID)
	if errors.Is(err, ErrNotFound) {
		// Deleted, or made private beyond the granted scope.
		return ignoreNoRows(im.activities.DeleteImported(ctx, userID, Provider, strconv.FormatInt(ev.ObjectID, 10)))
	}
	if err != nil {
		return err
	}
	if ev.AspectType == "delete" || a.Athlete.ID != ev.OwnerID {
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
