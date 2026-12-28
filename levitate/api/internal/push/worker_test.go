package push

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/apns"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// memStore is the outbox in memory: claim hands out every row not yet
// completed or rescheduled.
type memStore struct {
	pending   []db.PendingNotification
	devices   map[string][]db.DeviceToken
	completed []string
	retried   map[string]time.Duration
	deleted   []string
	pruned    int
}

func (s *memStore) ClaimNotifications(_ context.Context, limit int, _ time.Duration) ([]db.PendingNotification, error) {
	var out []db.PendingNotification
	for len(s.pending) > 0 && len(out) < limit {
		n := s.pending[0]
		s.pending = s.pending[1:]
		n.Attempts++
		out = append(out, n)
	}
	return out, nil
}

func (s *memStore) CompleteNotification(_ context.Context, id string) error {
	s.completed = append(s.completed, id)
	return nil
}

func (s *memStore) RetryNotification(_ context.Context, id string, delay time.Duration, _ string) error {
	if s.retried == nil {
		s.retried = map[string]time.Duration{}
	}
	s.retried[id] = delay
	return nil
}

func (s *memStore) PruneNotifications(context.Context, time.Duration) (int64, error) {
	s.pruned++
	return 0, nil
}

func (s *memStore) Devices(_ context.Context, userID string) ([]db.DeviceToken, error) {
	return s.devices[userID], nil
}

func (s *memStore) DeleteDevice(_ context.Context, token string) error {
	s.deleted = append(s.deleted, token)
	return nil
}

func strp(s string) *string { return &s }

func TestDrain_SendsToEveryDeviceAndCompletes(t *testing.T) {
	store := &memStore{
		pending: []db.PendingNotification{{ID: "n1", UserID: "u1", ActorID: "a1", Kind: db.NotificationFistBump,
			Data: map[string]string{"post_id": "p1"}, ActorDisplayName: strp("Sam")}},
		devices: map[string][]db.DeviceToken{"u1": {
			{Token: "phone", Environment: db.DeviceEnvironmentProduction},
			{Token: "devbuild", Environment: db.DeviceEnvironmentSandbox},
		}},
	}
	sender := &apns.Fake{}
	delivered, err := NewWorker(store, sender, time.Second).Drain(context.Background())
	if err != nil || delivered != 1 {
		t.Fatalf("Drain: %d, %v; want 1 delivered", delivered, err)
	}
	sent := sender.Sent()
	if len(sent) != 2 || sent[0].Sandbox || !sent[1].Sandbox {
		t.Fatalf("sent: %+v; want production then sandbox", sent)
	}
	var payload map[string]any
	if err := json.Unmarshal(sent[0].Payload, &payload); err != nil {
		t.Fatal(err)
	}
	alert := payload["aps"].(map[string]any)["alert"].(map[string]any)
	if alert["body"] != "Sam fist-bumped your workout" || payload["kind"] != "fist_bump" || payload["post_id"] != "p1" || payload["actor_id"] != "a1" {
		t.Errorf("payload: %v", payload)
	}
	if len(store.completed) != 1 || store.completed[0] != "n1" || store.pruned != 1 {
		t.Errorf("completed %v pruned %d; want n1 completed after one prune", store.completed, store.pruned)
	}
}

func TestDrain_SendsEachDevicesBundleID(t *testing.T) {
	store := &memStore{
		pending: []db.PendingNotification{{ID: "n1", UserID: "u1", Kind: db.NotificationFistBump}},
		devices: map[string][]db.DeviceToken{"u1": {
			{Token: "fork", BundleID: strp("com.example.fork")},
			{Token: "old"},
		}},
	}
	sender := &apns.Fake{}
	if _, err := NewWorker(store, sender, time.Second).Drain(context.Background()); err != nil {
		t.Fatal(err)
	}
	sent := sender.Sent()
	if len(sent) != 2 || sent[0].BundleID != "com.example.fork" || sent[1].BundleID != "" {
		t.Fatalf("sent: %+v; want the fork's bundle ID, then none", sent)
	}
}

func TestDrain_ForgetsUnregisteredTokens(t *testing.T) {
	store := &memStore{
		pending: []db.PendingNotification{{ID: "n1", UserID: "u1", Kind: db.NotificationComment}},
		devices: map[string][]db.DeviceToken{"u1": {{Token: "gone"}, {Token: "live"}}},
	}
	sender := &apns.Fake{Errs: map[string]error{"gone": &apns.Error{Status: 410, Reason: "Unregistered"}}}
	if _, err := NewWorker(store, sender, time.Second).Drain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(store.deleted) != 1 || store.deleted[0] != "gone" {
		t.Errorf("deleted: %v, want [gone]", store.deleted)
	}
	if len(store.completed) != 1 || len(sender.Sent()) != 1 {
		t.Errorf("completed %v sent %d; want completed after the live send", store.completed, len(sender.Sent()))
	}
}

func TestDrain_RetriesTransientFailuresThenGivesUp(t *testing.T) {
	store := &memStore{
		pending: []db.PendingNotification{{ID: "n1", UserID: "u1", Kind: db.NotificationWorkoutShare}},
		devices: map[string][]db.DeviceToken{"u1": {{Token: "phone"}}},
	}
	sender := &apns.Fake{Errs: map[string]error{"phone": errors.New("connection reset")}}
	w := NewWorker(store, sender, time.Second)
	if _, err := w.Drain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if delay, ok := store.retried["n1"]; !ok || delay != time.Minute || len(store.completed) != 0 {
		t.Fatalf("first failure: retried %v completed %v; want a retry in 1m", store.retried, store.completed)
	}

	store.pending = []db.PendingNotification{{ID: "n2", UserID: "u1", Kind: db.NotificationWorkoutShare, Attempts: maxAttempts - 1}}
	if _, err := w.Drain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.retried["n2"]; ok || len(store.completed) != 1 || store.completed[0] != "n2" {
		t.Errorf("last attempt: retried %v completed %v; want dropped", store.retried, store.completed)
	}
}

func TestDrain_PermanentRefusalIsNotRetried(t *testing.T) {
	store := &memStore{
		pending: []db.PendingNotification{{ID: "n1", UserID: "u1", Kind: db.NotificationNewFollower}},
		devices: map[string][]db.DeviceToken{"u1": {{Token: "phone"}}},
	}
	sender := &apns.Fake{Errs: map[string]error{"phone": &apns.Error{Status: 400, Reason: "PayloadTooLarge"}}}
	if _, err := NewWorker(store, sender, time.Second).Drain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(store.retried) != 0 || len(store.completed) != 1 || len(store.deleted) != 0 {
		t.Errorf("retried %v completed %v deleted %v; want completed, token kept", store.retried, store.completed, store.deleted)
	}
}

func TestDrain_DrainsMoreThanOneBatch(t *testing.T) {
	store := &memStore{devices: map[string][]db.DeviceToken{"u1": {{Token: "phone"}}}}
	for i := 0; i < batchSize+3; i++ {
		store.pending = append(store.pending, db.PendingNotification{ID: string(rune('a' + i%26)), UserID: "u1", Kind: db.NotificationFistBump})
	}
	delivered, err := NewWorker(store, &apns.Fake{}, time.Second).Drain(context.Background())
	if err != nil || delivered != batchSize+3 {
		t.Fatalf("Drain: %d, %v; want %d", delivered, err, batchSize+3)
	}
}

func TestPayload_AlertText(t *testing.T) {
	cases := []struct {
		n    db.PendingNotification
		want string
	}{
		{db.PendingNotification{Kind: db.NotificationFollowRequest, ActorHandle: strp("sam")}, "@sam wants to follow you"},
		{db.PendingNotification{Kind: db.NotificationNewFollower, ActorDisplayName: strp("Sam"), ActorHandle: strp("sam")}, "Sam started following you"},
		{db.PendingNotification{Kind: db.NotificationFollowAccepted, ActorName: strp("Samuel Real")}, "Someone accepted your follow request"},
		{db.PendingNotification{Kind: db.NotificationComment, ActorHandle: strp("sam")}, "@sam commented on your workout"},
		{db.PendingNotification{Kind: db.NotificationWorkoutShare, ActorHandle: strp("sam")}, "@sam sent you a workout"},
		{db.PendingNotification{Kind: db.NotificationTogetherInvite, ActorDisplayName: strp("Sam")}, "Sam invited you to work out together"},
		{db.PendingNotification{Kind: db.NotificationCoachMessage, ActorName: strp("Coach Pat")}, "New message from Coach Pat"},
		{db.PendingNotification{Kind: db.NotificationCoachMessage}, "You have a new message"},
		{db.PendingNotification{Kind: db.NotificationUserReport, ActorHandle: strp("sam"), Data: map[string]string{"report_type": "comment"}},
			"New report about a comment — open User Reports to review it"},
		{db.PendingNotification{Kind: db.NotificationUserReport, Data: map[string]string{"report_type": "photo"}},
			"New report about a profile photo — open User Reports to review it"},
		{db.PendingNotification{Kind: db.NotificationUserReport, Data: map[string]string{"report_type": "account"}},
			"New report about an account — open User Reports to review it"},
		{db.PendingNotification{Kind: db.NotificationUserBlocked, Data: map[string]string{"block_count": "3"}},
			"An account has been blocked by 3 people — open User Reports to review it"},
	}
	for _, c := range cases {
		raw, err := Payload(c.n)
		if err != nil {
			t.Fatalf("Payload(%s): %v", c.n.Kind, err)
		}
		var p struct {
			APS struct {
				Alert struct {
					Body string `json:"body"`
				} `json:"alert"`
			} `json:"aps"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatal(err)
		}
		if p.APS.Alert.Body != c.want {
			t.Errorf("%s: got %q, want %q", c.n.Kind, p.APS.Alert.Body, c.want)
		}
	}
	if _, err := Payload(db.PendingNotification{Kind: "nope"}); err == nil {
		t.Error("Payload of an unknown kind: got nil error")
	}
}
