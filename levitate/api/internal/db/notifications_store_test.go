package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	testDeviceA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	testDeviceB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func notificationUser(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	id := testutil.UserWithProfile(t, pool, "user")
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, id) })
	return id
}

func outboxKinds(t *testing.T, pool *pgxpool.Pool, userID string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT kind FROM notification_outbox WHERE user_id = $1 ORDER BY created_at, kind`, userID)
	if err != nil {
		t.Fatal(err)
	}
	kinds, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return kinds
}

func TestNotificationStore_Devices(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Connect(t)
	store := db.NewNotificationStore(pool)
	aliceID := notificationUser(t, pool)
	bobID := notificationUser(t, pool)

	d, err := store.RegisterDevice(ctx, aliceID, testDeviceA, db.DeviceEnvironmentSandbox, nil)
	if err != nil || d.Token != testDeviceA || d.Environment != db.DeviceEnvironmentSandbox {
		t.Fatalf("RegisterDevice: %+v, %v", d, err)
	}
	// Signing in as Bob on the same phone moves the token to him.
	if _, err := store.RegisterDevice(ctx, bobID, testDeviceA, db.DeviceEnvironmentProduction, nil); err != nil {
		t.Fatal(err)
	}
	if devices, _ := store.Devices(ctx, aliceID); len(devices) != 0 {
		t.Errorf("Alice's devices after Bob took the token: %+v", devices)
	}
	if devices, _ := store.Devices(ctx, bobID); len(devices) != 1 || devices[0].Environment != db.DeviceEnvironmentProduction {
		t.Errorf("Bob's devices: %+v", devices)
	}

	// Alice cannot unregister Bob's token; Bob can.
	if err := store.UnregisterDevice(ctx, aliceID, testDeviceA); err != nil {
		t.Fatal(err)
	}
	if devices, _ := store.Devices(ctx, bobID); len(devices) != 1 {
		t.Errorf("Alice unregistered Bob's token")
	}
	if err := store.UnregisterDevice(ctx, bobID, testDeviceA); err != nil {
		t.Fatal(err)
	}
	if devices, _ := store.Devices(ctx, bobID); len(devices) != 0 {
		t.Errorf("Bob's devices after unregister: %+v", devices)
	}

	if _, err := store.RegisterDevice(ctx, bobID, testDeviceB, db.DeviceEnvironmentProduction, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteDevice(ctx, testDeviceB); err != nil {
		t.Fatal(err)
	}
	if devices, _ := store.Devices(ctx, bobID); len(devices) != 0 {
		t.Errorf("devices after DeleteDevice: %+v", devices)
	}

	noProfile := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, noProfile) })
	if _, err := store.RegisterDevice(ctx, noProfile, testDeviceB, db.DeviceEnvironmentProduction, nil); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("RegisterDevice without a profile: got %v, want pgx.ErrNoRows", err)
	}
}

func TestNotificationStore_DeviceBundleID(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Connect(t)
	store := db.NewNotificationStore(pool)
	userID := notificationUser(t, pool)

	// Each registration of the same token replaces the bundle ID, none
	// included.
	first, second := "ScotSpinner.Levitate", "com.example.fork"
	for _, want := range []*string{nil, &first, &second, nil} {
		d, err := store.RegisterDevice(ctx, userID, testDeviceA, db.DeviceEnvironmentProduction, want)
		if err != nil {
			t.Fatal(err)
		}
		devices, err := store.Devices(ctx, userID)
		if err != nil || len(devices) != 1 {
			t.Fatalf("Devices: %+v, %v; want one", devices, err)
		}
		for name, got := range map[string]*string{"RegisterDevice": d.BundleID, "Devices": devices[0].BundleID} {
			if (got == nil) != (want == nil) || (got != nil && *got != *want) {
				t.Errorf("%s bundle ID: got %v, want %v", name, got, want)
			}
		}
	}
}

func TestNotificationStore_Prefs(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Connect(t)
	store := db.NewNotificationStore(pool)
	userID := notificationUser(t, pool)

	prefs, err := store.Prefs(ctx, userID)
	if err != nil || len(prefs) != len(db.NotificationPrefGroups) {
		t.Fatalf("Prefs: %v, %v", prefs, err)
	}
	for group, on := range prefs {
		if !on {
			t.Errorf("default %s: off, want on", group)
		}
	}

	prefs, err = store.UpdatePrefs(ctx, userID, map[string]bool{"comments": false})
	if err != nil || prefs["comments"] || !prefs["fist_bumps"] {
		t.Fatalf("UpdatePrefs comments off: %v, %v", prefs, err)
	}
	prefs, err = store.UpdatePrefs(ctx, userID, map[string]bool{"fist_bumps": false})
	if err != nil || prefs["comments"] || prefs["fist_bumps"] {
		t.Fatalf("UpdatePrefs keeps earlier changes: %v, %v", prefs, err)
	}
	if prefs, err = store.UpdatePrefs(ctx, userID, nil); err != nil || prefs["comments"] {
		t.Fatalf("UpdatePrefs with nothing: %v, %v", prefs, err)
	}
	if _, err := store.UpdatePrefs(ctx, userID, map[string]bool{"marketing": true}); !errors.Is(err, db.ErrUnknownNotificationPref) {
		t.Errorf("UpdatePrefs unknown group: got %v, want ErrUnknownNotificationPref", err)
	}
	if _, err := store.Prefs(ctx, "00000000-0000-0000-0000-000000000000"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Prefs of no one: got %v, want pgx.ErrNoRows", err)
	}
}

func TestEnqueueNotification_RespectsPrefsSelfAndDevices(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Connect(t)
	store := db.NewNotificationStore(pool)
	actorID := notificationUser(t, pool)
	recipientID := notificationUser(t, pool)

	// No device yet: nothing to send to.
	if err := db.EnqueueNotification(ctx, pool, recipientID, actorID, db.NotificationFistBump, nil); err != nil {
		t.Fatal(err)
	}
	if kinds := outboxKinds(t, pool, recipientID); len(kinds) != 0 {
		t.Fatalf("enqueued without a device: %v", kinds)
	}

	if _, err := store.RegisterDevice(ctx, recipientID, testDeviceA, db.DeviceEnvironmentProduction, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpdatePrefs(ctx, recipientID, map[string]bool{"comments": false}); err != nil {
		t.Fatal(err)
	}
	if err := db.EnqueueNotification(ctx, pool, recipientID, actorID, db.NotificationFistBump, map[string]string{"post_id": "p"}); err != nil {
		t.Fatal(err)
	}
	if err := db.EnqueueNotification(ctx, pool, recipientID, actorID, db.NotificationComment, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.EnqueueNotification(ctx, pool, recipientID, recipientID, db.NotificationFistBump, nil); err != nil {
		t.Fatal(err)
	}
	if kinds := outboxKinds(t, pool, recipientID); len(kinds) != 1 || kinds[0] != db.NotificationFistBump {
		t.Errorf("outbox: %v, want only the fist bump (comments off, no self-notification)", kinds)
	}
	if err := db.EnqueueNotification(ctx, pool, recipientID, actorID, "nope", nil); err == nil {
		t.Error("EnqueueNotification unknown kind: got nil error")
	}
}

func TestNotificationStore_ClaimRetryCompletePrune(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Connect(t)
	store := db.NewNotificationStore(pool)
	actorID := notificationUser(t, pool)
	recipientID := notificationUser(t, pool)
	handle := "claim_actor"
	if _, err := pool.Exec(ctx, `UPDATE user_profiles SET handle = $2 WHERE id = $1`, actorID, handle); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RegisterDevice(ctx, recipientID, testDeviceB, db.DeviceEnvironmentProduction, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.EnqueueNotification(ctx, pool, recipientID, actorID, db.NotificationWorkoutShare, map[string]string{"share_id": "s1"}); err != nil {
		t.Fatal(err)
	}

	mine := func(claimed []db.PendingNotification) []db.PendingNotification {
		var out []db.PendingNotification
		for _, n := range claimed {
			if n.UserID == recipientID {
				out = append(out, n)
			}
		}
		return out
	}
	claimed, err := store.ClaimNotifications(ctx, 1000, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	got := mine(claimed)
	if len(got) != 1 || got[0].Kind != db.NotificationWorkoutShare || got[0].Attempts != 1 || got[0].ActorID != actorID ||
		got[0].Data["share_id"] != "s1" || got[0].ActorHandle == nil || *got[0].ActorHandle != handle {
		t.Fatalf("ClaimNotifications: %+v", got)
	}
	// Leased: not claimable again until the lease runs out.
	if again, _ := store.ClaimNotifications(ctx, 1000, time.Minute); len(mine(again)) != 0 {
		t.Fatalf("claimed a leased row again: %+v", mine(again))
	}

	if err := store.RetryNotification(ctx, got[0].ID, 0, "connection reset"); err != nil {
		t.Fatal(err)
	}
	retried, _ := store.ClaimNotifications(ctx, 1000, time.Minute)
	if r := mine(retried); len(r) != 1 || r[0].Attempts != 2 {
		t.Fatalf("claim after retry: %+v", r)
	}

	if err := store.CompleteNotification(ctx, got[0].ID); err != nil {
		t.Fatal(err)
	}
	if kinds := outboxKinds(t, pool, recipientID); len(kinds) != 0 {
		t.Fatalf("outbox after complete: %v", kinds)
	}

	if err := db.EnqueueNotification(ctx, pool, recipientID, actorID, db.NotificationFistBump, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE notification_outbox SET created_at = now() - interval '2 days' WHERE user_id = $1`, recipientID); err != nil {
		t.Fatal(err)
	}
	if n, err := store.PruneNotifications(ctx, 24*time.Hour); err != nil || n < 1 {
		t.Fatalf("PruneNotifications: %d, %v", n, err)
	}
	if kinds := outboxKinds(t, pool, recipientID); len(kinds) != 0 {
		t.Errorf("outbox after prune: %v", kinds)
	}
}

func TestEnqueueAdminNotification_ReachesAdminsWithDevices(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Connect(t)
	store := db.NewNotificationStore(pool)
	actorID := notificationUser(t, pool)
	userID := notificationUser(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, adminID) })
	quietAdminID := testutil.UserWithProfile(t, pool, "admin")
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, quietAdminID) })
	if _, err := store.RegisterDevice(ctx, adminID, testDeviceA, db.DeviceEnvironmentProduction, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RegisterDevice(ctx, userID, testDeviceB, db.DeviceEnvironmentProduction, nil); err != nil {
		t.Fatal(err)
	}
	// Social preferences do not silence an admin notification.
	if _, err := store.UpdatePrefs(ctx, adminID, map[string]bool{"follows": false, "comments": false}); err != nil {
		t.Fatal(err)
	}

	if err := db.EnqueueAdminNotification(ctx, pool, actorID, db.NotificationUserReport, map[string]string{"report_id": "r"}); err != nil {
		t.Fatal(err)
	}
	if kinds := outboxKinds(t, pool, adminID); len(kinds) != 1 || kinds[0] != db.NotificationUserReport {
		t.Errorf("admin's outbox: %v, want [user_report]", kinds)
	}
	if kinds := outboxKinds(t, pool, userID); len(kinds) != 0 {
		t.Errorf("non-admin's outbox: %v, want none", kinds)
	}
	if kinds := outboxKinds(t, pool, quietAdminID); len(kinds) != 0 {
		t.Errorf("admin without a device: %v, want none", kinds)
	}

	// An admin who is the actor is not told about their own action.
	if err := db.EnqueueAdminNotification(ctx, pool, adminID, db.NotificationUserBlocked, nil); err != nil {
		t.Fatal(err)
	}
	if kinds := outboxKinds(t, pool, adminID); len(kinds) != 1 {
		t.Errorf("admin's outbox after their own action: %v, want only the report", kinds)
	}
	if err := db.EnqueueAdminNotification(ctx, pool, actorID, db.NotificationFistBump, nil); err == nil {
		t.Error("EnqueueAdminNotification of a social kind: got nil error")
	}
}
