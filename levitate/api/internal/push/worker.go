// Package push drains the notification outbox to APNs.
package push

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/apns"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

const (
	batchSize = 50
	// lease holds a claimed row from other claims while it is being sent.
	lease = 2 * time.Minute
	// maxAttempts and maxAge bound retries: a push that has failed this often,
	// or is this late, is dropped.
	maxAttempts = 5
	maxAge      = 24 * time.Hour
)

// Store is the outbox and device-token side of db.NotificationStore.
type Store interface {
	ClaimNotifications(ctx context.Context, limit int, lease time.Duration) ([]db.PendingNotification, error)
	CompleteNotification(ctx context.Context, id string) error
	RetryNotification(ctx context.Context, id string, delay time.Duration, reason string) error
	PruneNotifications(ctx context.Context, maxAge time.Duration) (int64, error)
	Devices(ctx context.Context, userID string) ([]db.DeviceToken, error)
	DeleteDevice(ctx context.Context, token string) error
}

type Worker struct {
	store    Store
	sender   apns.Sender
	interval time.Duration
}

func NewWorker(store Store, sender apns.Sender, interval time.Duration) *Worker {
	return &Worker{store: store, sender: sender, interval: interval}
}

// Run drains the outbox every interval until ctx is done.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		if _, err := w.Drain(ctx); err != nil {
			log.Printf("push worker: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Drain prunes stale rows, then sends every notification due now, a batch
// at a time, and returns how many it delivered to at least one device.
func (w *Worker) Drain(ctx context.Context) (int, error) {
	if _, err := w.store.PruneNotifications(ctx, maxAge); err != nil {
		return 0, fmt.Errorf("prune: %w", err)
	}
	delivered := 0
	for {
		batch, err := w.store.ClaimNotifications(ctx, batchSize, lease)
		if err != nil {
			return delivered, fmt.Errorf("claim: %w", err)
		}
		for _, n := range batch {
			ok, err := w.deliver(ctx, n)
			if err != nil {
				return delivered, err
			}
			if ok {
				delivered++
			}
		}
		if len(batch) < batchSize {
			return delivered, nil
		}
	}
}

// deliver sends n to each of its recipient's devices. The row is deleted
// once every device has it or has been forgotten; a retryable failure on any
// device reschedules it with backoff until maxAttempts. A retry re-sends to
// every device, so a device that already succeeded may see it twice.
func (w *Worker) deliver(ctx context.Context, n db.PendingNotification) (bool, error) {
	payload, err := Payload(n)
	if err != nil {
		log.Printf("push worker: render %s %s: %v", n.Kind, n.ID, err)
		return false, w.store.CompleteNotification(ctx, n.ID)
	}
	devices, err := w.store.Devices(ctx, n.UserID)
	if err != nil {
		return false, fmt.Errorf("devices: %w", err)
	}
	sent := false
	var retryErr error
	for _, d := range devices {
		var bundleID string
		if d.BundleID != nil {
			bundleID = *d.BundleID
		}
		err := w.sender.Send(ctx, apns.Notification{
			Token:    d.Token,
			Sandbox:  d.Environment == db.DeviceEnvironmentSandbox,
			BundleID: bundleID,
			Payload:  payload,
		})
		switch {
		case err == nil:
			sent = true
		case apns.IsUnregistered(err):
			if err := w.store.DeleteDevice(ctx, d.Token); err != nil {
				return sent, fmt.Errorf("delete device: %w", err)
			}
		case apns.IsPermanent(err):
			log.Printf("push worker: %s %s refused: %v", n.Kind, n.ID, err)
		default:
			retryErr = err
		}
	}
	if retryErr != nil && n.Attempts < maxAttempts {
		delay := time.Duration(1<<n.Attempts) * 30 * time.Second
		return sent, w.store.RetryNotification(ctx, n.ID, delay, retryErr.Error())
	}
	if retryErr != nil {
		log.Printf("push worker: giving up on %s %s after %d attempts: %v", n.Kind, n.ID, n.Attempts, retryErr)
	}
	return sent, w.store.CompleteNotification(ctx, n.ID)
}

// Payload renders n as an APNs payload: an alert, and the kind, the actor
// and its ids at the top level for the app to route a tap.
func Payload(n db.PendingNotification) ([]byte, error) {
	body, err := alertBody(n)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{
		"aps": map[string]any{
			"alert":     map[string]string{"body": body},
			"sound":     "default",
			"thread-id": n.Kind,
		},
		"kind":     n.Kind,
		"actor_id": n.ActorID,
	}
	for k, v := range n.Data {
		payload[k] = v
	}
	return json.Marshal(payload)
}

func alertBody(n db.PendingNotification) (string, error) {
	who := actorName(n)
	switch n.Kind {
	case db.NotificationUserReport:
		what, ok := reportTypeNames[n.Data["report_type"]]
		if !ok {
			what = reportTypeNames["account"]
		}
		return "New report about " + what + " — open User Reports to review it", nil
	case db.NotificationUserBlocked:
		return "An account has been blocked by " + n.Data["block_count"] + " people — open User Reports to review it", nil
	case db.NotificationFollowRequest:
		return who + " wants to follow you", nil
	case db.NotificationNewFollower:
		return who + " started following you", nil
	case db.NotificationFollowAccepted:
		return who + " accepted your follow request", nil
	case db.NotificationFistBump:
		return who + " fist-bumped your workout", nil
	case db.NotificationComment:
		return who + " commented on your workout", nil
	case db.NotificationWorkoutShare:
		return who + " sent you a workout", nil
	case db.NotificationTogetherInvite:
		return who + " invited you to work out together", nil
	case db.NotificationCoachMessage:
		if who == "Someone" {
			return "You have a new message", nil
		}
		return "New message from " + who, nil
	}
	return "", fmt.Errorf("unknown kind %q", n.Kind)
}

// reportTypeNames names a report's content type in an admin push; anything
// else is a report about the account itself.
var reportTypeNames = map[string]string{
	"account":           "an account",
	"profile":           "a profile",
	"photo":             "a profile photo",
	"coaching":          "a coaching relationship",
	"post":              "a post",
	"comment":           "a comment",
	"workout":           "a workout",
	"progression":       "a progression",
	"scheduled_workout": "a scheduled workout",
	"workout_log":       "a workout log",
}

// actorName is how the recipient knows the actor: their display name or
// handle. Only a coach message falls back to the account name, which coach
// and client already see; social pushes never show it.
func actorName(n db.PendingNotification) string {
	if n.ActorDisplayName != nil && *n.ActorDisplayName != "" {
		return *n.ActorDisplayName
	}
	if n.ActorHandle != nil && *n.ActorHandle != "" {
		return "@" + *n.ActorHandle
	}
	if n.Kind == db.NotificationCoachMessage && n.ActorName != nil && *n.ActorName != "" {
		return *n.ActorName
	}
	return "Someone"
}
