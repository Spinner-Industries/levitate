package seed_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/seed"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

const freePersonaID = "00000000-0000-0000-0000-000000000001"

func cleanupScreenshotFixture(t *testing.T, pool testutil.DBTX) {
	t.Helper()
	ctx := context.Background()
	_, _ = pool.Exec(ctx, `DELETE FROM workouts WHERE id::text LIKE '12080000-0000-0000-0001-%'`)
	_, _ = pool.Exec(ctx, `DELETE FROM machine_types WHERE id = '12080000-0000-0000-0000-000000000002'`)
	_, _ = pool.Exec(ctx, `DELETE FROM band_types WHERE id = '12080000-0000-0000-0000-000000000001'`)
	_, _ = pool.Exec(ctx, `DELETE FROM gyms WHERE id = '12080000-0000-0000-0000-000000000003'`)
	// The social fixture's rows, the session copy a join makes, and the two
	// personas it renames; RunStagingPersonas makes them again.
	_, _ = pool.Exec(ctx, `DELETE FROM together_sessions WHERE id::text LIKE '12090000-0000-0000-%'`)
	_, _ = pool.Exec(ctx, `DELETE FROM workout_logs WHERE id::text LIKE '12090000-0000-0000-%'`)
	_, _ = pool.Exec(ctx, `DELETE FROM workouts WHERE id::text LIKE '12090000-0000-0000-%' OR (created_by = $1 AND origin = 'together')`, freePersonaID)
	_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1::uuid[])`, []string{freePersonaID, personaBasic, personaCoach})
}

func runScreenshotFixture(t *testing.T, pool *pgxpool.Pool, anchor time.Time, zone string) error {
	t.Helper()
	t.Setenv("APP_ENV", "staging")
	return seed.RunStagingScreenshotFixture(context.Background(), pool, anchor, zone)
}

func TestRunStagingScreenshotFixture_PopulatesFreePersona(t *testing.T) {
	pool := testutil.Connect(t)
	cleanupScreenshotFixture(t, pool)
	t.Cleanup(func() { cleanupScreenshotFixture(t, pool) })
	if err := seed.RunStagingPersonas(context.Background(), pool); err != nil {
		t.Fatalf("RunStagingPersonas: %v", err)
	}
	// Make sure at least one slot finds its catalog family, so the family
	// branch of the slot insert runs even on a catalog without "Goblet Squat".
	const familyID = "aaaaaaaa-0000-0000-0000-000000000003"
	if _, err := pool.Exec(context.Background(), `INSERT INTO exercise_families(id,name,is_custom)
		SELECT $1,'Goblet Squat',false
		WHERE NOT EXISTS (SELECT 1 FROM exercise_families WHERE name='Goblet Squat' AND NOT is_custom AND deleted_at IS NULL)`, familyID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM exercise_families WHERE id=$1`, familyID) })

	anchor := time.Date(2026, 9, 9, 23, 30, 0, 0, time.UTC)
	if err := runScreenshotFixture(t, pool, anchor, "America/Los_Angeles"); err != nil {
		t.Fatalf("RunStagingScreenshotFixture: %v", err)
	}

	// The fixture's 19 logs and 171 sets — six full weeks plus the capture
	// week's Monday, the one session before Wednesday — and the posted session
	// the persona seed gives Free (one log, two sets; ADR 064).
	for table, want := range map[string]int{
		"gyms": 1, "workouts": 3, "workout_exercises": 9,
		"workout_logs": 20, "set_logs": 173, "scheduled_workouts": 3,
	} {
		var got int
		query := `SELECT COUNT(*) FROM ` + table
		switch table {
		case "gyms":
			query = `SELECT COUNT(*) FROM user_gyms WHERE user_id = $1`
		case "scheduled_workouts":
			query += ` WHERE user_id = $1`
		case "workouts", "workout_logs":
			query += ` WHERE created_by = $1`
		case "workout_exercises":
			query += ` WHERE workout_id IN (SELECT id FROM workouts WHERE created_by = $1)`
		case "set_logs":
			query += ` WHERE workout_log_id IN (SELECT id FROM workout_logs WHERE created_by = $1)`
		}
		if err := pool.QueryRow(context.Background(), query, freePersonaID).Scan(&got); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if got != want {
			t.Errorf("%s count: got %d, want %d", table, got, want)
		}
	}

	ctx := context.Background()

	// 23:30 UTC is still September 9 in Los Angeles: today, then two and four
	// days later, never a day already past.
	rows, err := pool.Query(ctx, `SELECT date::text FROM scheduled_workouts WHERE user_id=$1 ORDER BY date`, freePersonaID)
	if err != nil {
		t.Fatal(err)
	}
	var dates []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			t.Fatal(err)
		}
		dates = append(dates, d)
	}
	rows.Close()
	if want := []string{"2026-09-09", "2026-09-11", "2026-09-13"}; strings.Join(dates, ",") != strings.Join(want, ",") {
		t.Errorf("schedule dates: got %v, want %v", dates, want)
	}

	// Nothing logged on or after the capture day.
	var future int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM workout_logs
		WHERE id::text LIKE '12080000-0000-0000-0003-%' AND (date AT TIME ZONE 'America/Los_Angeles')::date >= '2026-09-09'`).Scan(&future); err != nil {
		t.Fatal(err)
	}
	if future != 0 {
		t.Errorf("fixture logs on or after the capture day: got %d, want 0", future)
	}

	var name string
	if err := pool.QueryRow(ctx, `SELECT name FROM user_profiles WHERE id=$1`, freePersonaID).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Alex Rivera" {
		t.Errorf("persona name: got %q, want %q", name, "Alex Rivera")
	}

	// A slot is a family slot exactly when it found its family.
	var mismatched, families int
	if err := pool.QueryRow(ctx, `SELECT
		COUNT(*) FILTER (WHERE slot_kind IS DISTINCT FROM CASE WHEN family_id IS NULL THEN 'exercise' ELSE 'family' END),
		COUNT(*) FILTER (WHERE slot_kind='family')
		FROM workout_exercises WHERE id::text LIKE '12080000-0000-0000-0002-%'`).Scan(&mismatched, &families); err != nil {
		t.Fatal(err)
	}
	if mismatched != 0 {
		t.Errorf("slots whose kind disagrees with family_id: %d", mismatched)
	}
	if families == 0 {
		t.Error("no fixture slot linked to its catalog family")
	}
}

func TestRunStagingScreenshotFixture_IdempotentAndPreservesActivity(t *testing.T) {
	pool := testutil.Connect(t)
	cleanupScreenshotFixture(t, pool)
	t.Cleanup(func() { cleanupScreenshotFixture(t, pool) })
	if err := seed.RunStagingPersonas(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	const personalGymID = "aaaaaaaa-0000-0000-0000-000000000001"
	if _, err := pool.Exec(context.Background(), `INSERT INTO gyms(id,name,created_by) VALUES ($1,'Keep Me',$2)`, personalGymID, freePersonaID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `INSERT INTO user_gyms(user_id,gym_id) VALUES($2,$1)`, personalGymID, freePersonaID); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2; i++ {
		if err := runScreenshotFixture(t, pool, time.Date(2026, 9, 9, 12, 0, 0, 0, time.UTC), "UTC"); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	var gyms, logs int
	_ = pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM user_gyms WHERE user_id=$1`, freePersonaID).Scan(&gyms)
	_ = pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM workout_logs WHERE created_by=$1`, freePersonaID).Scan(&logs)
	// 19 fixture logs and the persona seed's posted session.
	if gyms != 2 || logs != 20 {
		t.Errorf("after rerun: gyms=%d logs=%d, want 2 and 20", gyms, logs)
	}
	// One weigh-in per week, not one per run.
	var weighIns int
	_ = pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM bodyweight_entries WHERE user_id=$1`, freePersonaID).Scan(&weighIns)
	if weighIns != 7 {
		t.Errorf("after rerun: bodyweight entries=%d, want 7", weighIns)
	}
}

func TestRunStagingScreenshotFixture_RejectsProductionAndWrongOwner(t *testing.T) {
	pool := testutil.Connect(t)
	cleanupScreenshotFixture(t, pool)
	t.Cleanup(func() { cleanupScreenshotFixture(t, pool) })
	if err := seed.RunStagingPersonas(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_ENV", "production")
	if err := seed.RunStagingScreenshotFixture(context.Background(), pool, time.Now(), "UTC"); err == nil {
		t.Fatal("production invocation succeeded")
	}

	const otherID = "aaaaaaaa-0000-0000-0000-000000000002"
	if _, err := pool.Exec(context.Background(), `INSERT INTO users(id,email) VALUES($1,'fixture-owner@test.invalid')`, otherID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, otherID) })
	if _, err := pool.Exec(context.Background(), `INSERT INTO gyms(id,name,created_by) VALUES('12080000-0000-0000-0000-000000000003','Occupied',$1)`, otherID); err != nil {
		t.Fatal(err)
	}
	if err := runScreenshotFixture(t, pool, time.Now(), "UTC"); err == nil {
		t.Fatal("fixture modified an ID owned by another user")
	}
}

func TestRunStagingScreenshotFixture_SocialScreens(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	cleanupScreenshotFixture(t, pool)
	t.Cleanup(func() { cleanupScreenshotFixture(t, pool) })
	if err := seed.RunStagingPersonas(ctx, pool); err != nil {
		t.Fatal(err)
	}
	// Twice: a rerun replaces the social rows rather than adding to them.
	for i := 0; i < 2; i++ {
		if err := runScreenshotFixture(t, pool, time.Now(), "UTC"); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}

	// Feed: the newest post is Maya's record, captioned, with two comments
	// and two fist bumps, one of them the persona's own.
	posts := db.NewActivityPostStore(pool)
	page, err := posts.Feed(ctx, freePersonaID, "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Posts) == 0 {
		t.Fatal("empty feed")
	}
	top := page.Posts[0]
	if top.ID != seed.ScreenshotPostWithComments {
		t.Fatalf("newest post: got %s, want %s", top.ID, seed.ScreenshotPostWithComments)
	}
	if top.Author.DisplayName == nil || *top.Author.DisplayName != "Maya Chen" {
		t.Errorf("newest post author: got %v, want Maya Chen", top.Author.DisplayName)
	}
	if top.Caption == nil || *top.Caption == "" {
		t.Error("newest post has no caption")
	}
	if top.CommentCount != 2 || top.ReactionCount != 2 || top.ViewerReaction == nil {
		t.Errorf("newest post: comments=%d reactions=%d viewer=%v, want 2, 2 and a reaction",
			top.CommentCount, top.ReactionCount, top.ViewerReaction)
	}
	if len(top.Summary.Records) == 0 {
		t.Error("newest post carries no record")
	}
	if top.Summary.WorkoutName != "Upper Strength" {
		t.Errorf("newest post workout: got %q", top.Summary.WorkoutName)
	}
	var fixturePosts int
	for _, p := range page.Posts {
		if strings.HasPrefix(p.ID, "12090000-") {
			fixturePosts++
		}
		if name := p.Author.DisplayName; name != nil && strings.Contains(*name, "Basic") {
			t.Errorf("feed still shows a QA name: %q", *name)
		}
	}
	if fixturePosts != 3 {
		t.Errorf("fixture posts in the feed: got %d, want 3", fixturePosts)
	}
	comments, err := posts.Comments(ctx, freePersonaID, seed.ScreenshotPostWithComments)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 2 {
		t.Errorf("comments: got %d, want 2", len(comments))
	}

	// Board: the persona and both friends, under their store names.
	board, err := db.NewBoardStore(pool).Weekly(ctx, freePersonaID, "UTC")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, e := range board.Entries {
		if e.DisplayName != nil {
			names[*e.DisplayName] = true
		}
	}
	for _, want := range []string{"Alex Rivera", "Maya Chen", "Jordan Brooks"} {
		if !names[want] {
			t.Errorf("board is missing %s: %v", want, names)
		}
	}

	// No QA-named share waits on Train.
	var pending int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM workout_shares WHERE to_user_id = $1 AND status = 'pending'`, freePersonaID).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 0 {
		t.Errorf("pending shares to the persona: got %d, want 0", pending)
	}

	// The lobby invite shows on Home, and joining it puts three in the lobby.
	together := db.NewTogetherStore(pool)
	invites, err := together.Invites(ctx, freePersonaID)
	if err != nil {
		t.Fatal(err)
	}
	if len(invites) != 1 || invites[0].SessionID != seed.ScreenshotTogetherSessionID || invites[0].ParticipantCount != 2 {
		t.Fatalf("invites: got %+v, want the fixture lobby with two in it", invites)
	}
	session, _, err := together.Join(ctx, freePersonaID, seed.ScreenshotTogetherSessionID)
	if err != nil {
		t.Fatalf("join: %v", err)
	}
	if session.Status != "lobby" || session.Code != seed.ScreenshotTogetherCode || len(session.Participants) != 3 {
		t.Errorf("joined session: status=%s code=%s participants=%d, want lobby, %s, 3",
			session.Status, session.Code, len(session.Participants), seed.ScreenshotTogetherCode)
	}
}
