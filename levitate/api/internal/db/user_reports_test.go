package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestUserReportStore_RejectsSelfReportConstraint(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_reports", "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")

	_, err := db.NewUserReportStore(pool).Create(context.Background(), userID, userID, nil, "profile", "self report")
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatalf("self report: got %v, want check violation", err)
	}
}

func TestUserReportStore_CreateListResolveAndReportAgain(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_reports", "user_blocks", "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()
	reporterID := testutil.UserWithProfile(t, pool, "user")
	reportedID := testutil.UserWithProfile(t, pool, "user")
	store := db.NewUserReportStore(pool)

	first, err := store.Create(ctx, reporterID, reportedID, nil, "profile", "abuse")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if first.Status != "open" {
		t.Errorf("status: got %q, want open", first.Status)
	}
	if _, err := store.Create(ctx, reporterID, reportedID, nil, "profile", "duplicate"); err == nil {
		t.Fatal("duplicate open report: expected unique violation")
	} else {
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
			t.Fatalf("duplicate open report: got %v, want 23505", err)
		}
	}

	open, err := store.ListOpen(ctx)
	if err != nil {
		t.Fatalf("ListOpen: %v", err)
	}
	if len(open) != 1 || open[0].ID != first.ID {
		t.Fatalf("ListOpen: got %+v, want first report", open)
	}

	resolved, err := store.Resolve(ctx, first.ID, "none")
	if err != nil {
		t.Fatalf("Resolve none: %v", err)
	}
	if resolved.Status != "resolved" || resolved.ResolutionAction == nil || *resolved.ResolutionAction != "none" || resolved.ResolvedAt == nil {
		t.Errorf("resolved report: got %+v", resolved)
	}
	if _, err := store.Create(ctx, reporterID, reportedID, nil, "profile", "new incident"); err != nil {
		t.Fatalf("Create after resolution: %v", err)
	}
}

func TestUserReportStore_ResolveBlockIsAtomicAndPreventsBothInviteDirections(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_reports", "user_blocks", "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()
	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	var relationshipID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
		 VALUES ($1, $2, 'active', now()) RETURNING id`, coachID, clientID,
	).Scan(&relationshipID); err != nil {
		t.Fatalf("seed relationship: %v", err)
	}

	store := db.NewUserReportStore(pool)
	report, err := store.Create(ctx, clientID, coachID, &relationshipID, "coaching", "abuse")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	resolved, err := store.Resolve(ctx, report.ID, "block")
	if err != nil {
		t.Fatalf("Resolve block: %v", err)
	}
	if resolved.ResolutionAction == nil || *resolved.ResolutionAction != "block" {
		t.Fatalf("resolution_action: got %v, want block", resolved.ResolutionAction)
	}

	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM coach_client_relationships WHERE id = $1`, relationshipID).Scan(&status); err != nil {
		t.Fatalf("relationship status: %v", err)
	}
	if status != "removed" {
		t.Errorf("relationship status: got %q, want removed", status)
	}
	var blockCount int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM user_blocks WHERE blocker_user_id = $1 AND blocked_user_id = $2`, clientID, coachID,
	).Scan(&blockCount); err != nil {
		t.Fatalf("count block: %v", err)
	}
	if blockCount != 1 {
		t.Fatalf("block count: got %d, want 1", blockCount)
	}

	relStore := db.NewCoachClientRelationshipStore(pool)
	if _, err := relStore.CreateClientRequestWithCapacityCheck(ctx, coachID, clientID, 1); !errors.Is(err, db.ErrUserBlocked) {
		t.Fatalf("forward invite: got %v, want ErrUserBlocked", err)
	}
	if _, err := relStore.CreateClientRequestWithCapacityCheck(ctx, clientID, coachID, 1); !errors.Is(err, db.ErrUserBlocked) {
		t.Fatalf("reverse invite: got %v, want ErrUserBlocked", err)
	}
}

func TestUserReportStore_ResolveSuspendUserRemovesAllActiveRelationships(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_reports", "user_blocks", "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()
	offenderID := testutil.UserWithProfile(t, pool, "user")
	reporterID := testutil.UserWithProfile(t, pool, "user")
	thirdID := testutil.UserWithProfile(t, pool, "user")
	for _, pair := range [][2]string{{reporterID, offenderID}, {offenderID, thirdID}} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
			 VALUES ($1, $2, 'active', now())`, pair[0], pair[1],
		); err != nil {
			t.Fatalf("seed active relationship: %v", err)
		}
	}

	store := db.NewUserReportStore(pool)
	report, err := store.Create(ctx, reporterID, offenderID, nil, "profile", "repeated harassment")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	resolved, err := store.Resolve(ctx, report.ID, "suspend_user")
	if err != nil {
		t.Fatalf("Resolve suspend_user: %v", err)
	}
	if resolved.ResolutionAction == nil || *resolved.ResolutionAction != "suspend_user" {
		t.Fatalf("resolution action: %v", resolved.ResolutionAction)
	}

	var suspended bool
	var reason string
	if err := pool.QueryRow(ctx,
		`SELECT suspended_at IS NOT NULL, suspension_reason FROM user_profiles WHERE id=$1`, offenderID,
	).Scan(&suspended, &reason); err != nil {
		t.Fatalf("load suspension: %v", err)
	}
	if !suspended || reason != "repeated harassment" {
		t.Fatalf("suspension: suspended=%v reason=%q", suspended, reason)
	}
	// The suspension revokes the offender's sessions (#3389).
	var generation int64
	if err := pool.QueryRow(ctx, `SELECT token_generation FROM users WHERE id=$1`, offenderID).Scan(&generation); err != nil || generation != 1 {
		t.Fatalf("token_generation = %d, %v; want 1", generation, err)
	}
	var activeCount int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM coach_client_relationships
		 WHERE status='active' AND (coach_user_id=$1 OR client_user_id=$1)`, offenderID,
	).Scan(&activeCount); err != nil {
		t.Fatalf("count active relationships: %v", err)
	}
	if activeCount != 0 {
		t.Fatalf("active relationships: got %d, want 0", activeCount)
	}

	relStore := db.NewCoachClientRelationshipStore(pool)
	for _, pair := range [][2]string{{reporterID, offenderID}, {offenderID, reporterID}} {
		if _, err := relStore.CreateClientRequestWithCapacityCheck(ctx, pair[0], pair[1], 10); !errors.Is(err, db.ErrUserSuspended) {
			t.Fatalf("invite %s -> %s: got %v, want ErrUserSuspended", pair[0], pair[1], err)
		}
	}
	var pendingCount int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM coach_client_relationships
		 WHERE status='pending' AND (coach_user_id=$1 OR client_user_id=$1)`, offenderID,
	).Scan(&pendingCount); err != nil {
		t.Fatalf("count pending relationships: %v", err)
	}
	if pendingCount != 0 {
		t.Fatalf("pending relationships after rejected invitations: got %d, want 0", pendingCount)
	}
}

func TestUserReportStore_ResolveSuspendUserRollsBackAtomically(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_reports", "user_blocks", "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()
	reporterID := testutil.UserWithProfile(t, pool, "user")
	offenderID := testutil.UserWithProfile(t, pool, "user")
	if _, err := pool.Exec(ctx,
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
		 VALUES ($1, $2, 'active', now())`, reporterID, offenderID,
	); err != nil {
		t.Fatalf("seed relationship: %v", err)
	}
	store := db.NewUserReportStore(pool)
	report, err := store.Create(ctx, reporterID, offenderID, nil, "profile", "abuse")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := pool.Exec(ctx, `CREATE OR REPLACE FUNCTION reject_test_suspension_removal() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'reject'; END $$`); err != nil {
		t.Fatalf("create trigger function: %v", err)
	}
	if _, err := pool.Exec(ctx, `CREATE TRIGGER reject_test_suspension_removal BEFORE UPDATE ON coach_client_relationships FOR EACH ROW WHEN (OLD.status = 'active' AND NEW.status = 'removed') EXECUTE FUNCTION reject_test_suspension_removal()`); err != nil {
		t.Fatalf("create trigger: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DROP TRIGGER IF EXISTS reject_test_suspension_removal ON coach_client_relationships`)
		pool.Exec(context.Background(), `DROP FUNCTION IF EXISTS reject_test_suspension_removal()`)
	})

	if _, err := store.Resolve(ctx, report.ID, "suspend_user"); err == nil {
		t.Fatal("Resolve suspend_user: expected error")
	}
	var status string
	var action *string
	if err := pool.QueryRow(ctx, `SELECT status, resolution_action FROM user_reports WHERE id=$1`, report.ID).Scan(&status, &action); err != nil {
		t.Fatalf("load report: %v", err)
	}
	if status != "open" || action != nil {
		t.Fatalf("report changed after rollback: status=%q action=%v", status, action)
	}
	var suspendedAt *string
	if err := pool.QueryRow(ctx, `SELECT suspended_at::text FROM user_profiles WHERE id=$1`, offenderID).Scan(&suspendedAt); err != nil {
		t.Fatalf("load profile: %v", err)
	}
	if suspendedAt != nil {
		t.Fatalf("suspended_at persisted after rollback: %v", suspendedAt)
	}
}

func TestUserReports_RelationshipDeletionNullsMultipleHistoricalReferences(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_reports", "user_blocks", "coach_client_relationships", "user_profiles", "users")
	ctx := context.Background()
	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	var relationshipID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status)
		 VALUES ($1, $2, 'pending') RETURNING id`, coachID, clientID,
	).Scan(&relationshipID); err != nil {
		t.Fatalf("seed relationship: %v", err)
	}
	store := db.NewUserReportStore(pool)
	first, err := store.Create(ctx, coachID, clientID, &relationshipID, "coaching", "first")
	if err != nil {
		t.Fatalf("Create first: %v", err)
	}
	if _, err := store.Resolve(ctx, first.ID, "none"); err != nil {
		t.Fatalf("Resolve first: %v", err)
	}
	if _, err := store.Create(ctx, coachID, clientID, &relationshipID, "coaching", "second"); err != nil {
		t.Fatalf("Create second: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE coach_client_relationships
		 SET status = 'removed', updated_at = now() - INTERVAL '91 days' WHERE id = $1`, relationshipID,
	); err != nil {
		t.Fatalf("age relationship: %v", err)
	}
	if _, err := db.NewCoachClientRelationshipStore(pool).ArchiveTerminalRelationships(ctx); err != nil {
		t.Fatalf("archive relationship: %v", err)
	}
	var nullCount int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM user_reports
		 WHERE reporter_user_id = $1 AND reported_user_id = $2 AND coach_client_relationship_id IS NULL`,
		coachID, clientID,
	).Scan(&nullCount); err != nil {
		t.Fatalf("count null references: %v", err)
	}
	if nullCount != 2 {
		t.Fatalf("null relationship references: got %d, want 2", nullCount)
	}
}

func TestUserReportStore_CreateNotifiesAdminsAndCountsBlocks(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "notification_outbox", "device_tokens", "user_reports", "user_blocks", "user_profiles", "users")
	ctx := context.Background()
	reporterID := testutil.UserWithProfile(t, pool, "user")
	reportedID := testutil.UserWithProfile(t, pool, "user")
	otherID := testutil.UserWithProfile(t, pool, "user")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	if _, err := db.NewNotificationStore(pool).RegisterDevice(ctx, adminID,
		"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc", db.DeviceEnvironmentProduction); err != nil {
		t.Fatal(err)
	}
	blocks := db.NewUserBlockStore(pool)
	for _, blockerID := range []string{reporterID, otherID} {
		if err := blocks.Block(ctx, blockerID, reportedID); err != nil {
			t.Fatalf("Block: %v", err)
		}
	}
	if _, err := pool.Exec(ctx, `DELETE FROM notification_outbox`); err != nil {
		t.Fatal(err)
	}

	report, err := db.NewUserReportStore(pool).Create(ctx, reporterID, reportedID, nil, "profile", "abuse")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if report.ReportedUserBlockCount != 2 {
		t.Errorf("ReportedUserBlockCount: got %d, want 2", report.ReportedUserBlockCount)
	}
	var kind, actorID string
	var data map[string]string
	if err := pool.QueryRow(ctx,
		`SELECT kind, actor_id::text, data FROM notification_outbox WHERE user_id = $1`, adminID,
	).Scan(&kind, &actorID, &data); err != nil {
		t.Fatalf("admin's outbox: %v", err)
	}
	if kind != db.NotificationUserReport || actorID != reporterID ||
		data["report_id"] != report.ID || data["report_type"] != "profile" {
		t.Errorf("admin notification: kind %q actor %q data %v", kind, actorID, data)
	}
	if _, ok := data["reason"]; ok {
		t.Error("admin notification carries the report's reason")
	}
}

func TestUserReportStore_OldestOpenAge(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_reports", "user_blocks", "user_profiles", "users")
	ctx := context.Background()
	store := db.NewUserReportStore(pool)
	reporterID := testutil.UserWithProfile(t, pool, "user")
	reportedID := testutil.UserWithProfile(t, pool, "user")
	otherID := testutil.UserWithProfile(t, pool, "user")

	if age, err := store.OldestOpenAge(ctx); err != nil || age != 0 {
		t.Fatalf("OldestOpenAge with none open: %v, %v; want 0", age, err)
	}
	old, err := store.Create(ctx, reporterID, reportedID, nil, "profile", "abuse")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, reporterID, otherID, nil, "profile", "abuse"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE user_reports SET created_at = now() - interval '25 hours' WHERE id = $1`, old.ID); err != nil {
		t.Fatal(err)
	}
	age, err := store.OldestOpenAge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if age < 25*time.Hour || age > 25*time.Hour+time.Minute {
		t.Errorf("OldestOpenAge: got %v, want about 25h", age)
	}

	// A resolved report no longer waits.
	if _, err := store.Resolve(ctx, old.ID, "none"); err != nil {
		t.Fatal(err)
	}
	if age, err := store.OldestOpenAge(ctx); err != nil || age > time.Minute {
		t.Errorf("OldestOpenAge after resolving the old report: %v, %v; want under a minute", age, err)
	}
}
