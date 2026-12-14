package db_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func coachNoteUser(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, userID) })
	return userID
}

// seedCoachNotes inserts n notes of one kind directly, the i-th created i
// minutes after the first.
func seedCoachNotes(t *testing.T, pool *pgxpool.Pool, userID, kind string, n int) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO coach_notes (user_id, kind, body, created_at, updated_at)
		 SELECT $1::uuid, $2::text, 'seeded ' || g, now() - interval '1 day' + g * interval '1 minute',
		        now() - interval '1 day' + g * interval '1 minute'
		 FROM generate_series(1, $3::int) g`,
		userID, kind, n); err != nil {
		t.Fatalf("seed %d %s notes: %v", n, kind, err)
	}
}

func TestCoachNoteStore_Create_Defaults(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := coachNoteUser(t, pool)

	n, err := db.NewCoachNoteStore(pool).Create(ctx, userID, "memory", "  Prefers barbell bench to dumbbells.  ", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if n.ID == "" || n.UserID != userID || n.Kind != "memory" {
		t.Errorf("Create: got %+v", n)
	}
	if n.Body != "Prefers barbell bench to dumbbells." {
		t.Errorf("Body = %q, want trimmed", n.Body)
	}
	if n.Status != "open" || n.Source != "mcp" || n.Outcome != nil || n.ResolvedAt != nil {
		t.Errorf("defaults: status=%q source=%q outcome=%v resolved_at=%v", n.Status, n.Source, n.Outcome, n.ResolvedAt)
	}

	app, err := db.NewCoachNoteStore(pool).Create(ctx, userID, "summary", "Reviewed the week.", "app")
	if err != nil || app.Source != "app" {
		t.Errorf("Create source app: got %+v, %v", app, err)
	}
}

func TestCoachNoteStore_Create_Invalid(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := coachNoteUser(t, pool)
	store := db.NewCoachNoteStore(pool)

	if _, err := store.Create(ctx, userID, "todo", "x", ""); !errors.Is(err, db.ErrCoachNoteKind) {
		t.Errorf("bad kind: got %v", err)
	}
	if _, err := store.Create(ctx, userID, "memory", "x", "web"); !errors.Is(err, db.ErrCoachNoteSource) {
		t.Errorf("bad source: got %v", err)
	}
	if _, err := store.Create(ctx, userID, "memory", "   ", ""); !errors.Is(err, db.ErrCoachNoteBody) {
		t.Errorf("blank body: got %v", err)
	}
	if _, err := store.Create(ctx, userID, "memory", strings.Repeat("é", 2001), ""); !errors.Is(err, db.ErrCoachNoteBody) {
		t.Errorf("2001-character body: got %v", err)
	}
	if n, err := store.Create(ctx, userID, "memory", strings.Repeat("é", 2000), ""); err != nil || len([]rune(n.Body)) != 2000 {
		t.Errorf("2000-character body: got %d characters, %v", len([]rune(n.Body)), err)
	}
}

func TestCoachNoteStore_List_FiltersAndScope(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := coachNoteUser(t, pool)
	otherID := coachNoteUser(t, pool)
	store := db.NewCoachNoteStore(pool)

	memory, _ := store.Create(ctx, userID, "memory", "m", "")
	thread, _ := store.Create(ctx, userID, "thread", "t1", "")
	resolved, _ := store.Create(ctx, userID, "thread", "t2", "")
	summary, _ := store.Create(ctx, userID, "summary", "s", "")
	if _, err := store.Update(ctx, resolved.ID, userID, db.CoachNoteUpdate{Status: ptr("resolved")}); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if _, err := store.Create(ctx, otherID, "memory", "not yours", ""); err != nil {
		t.Fatal(err)
	}

	ids := func(f db.CoachNoteFilter) []string {
		t.Helper()
		notes, err := store.List(ctx, userID, f)
		if err != nil {
			t.Fatalf("List %+v: %v", f, err)
		}
		out := []string{}
		for _, n := range notes {
			out = append(out, n.ID)
		}
		return out
	}
	check := func(name string, got []string, want ...string) {
		t.Helper()
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}

	// resolved was updated last, so it is newest.
	check("all", ids(db.CoachNoteFilter{}), resolved.ID, summary.ID, thread.ID, memory.ID)
	check("kind=thread", ids(db.CoachNoteFilter{Kind: "thread"}), resolved.ID, thread.ID)
	check("status=open", ids(db.CoachNoteFilter{Status: "open"}), summary.ID, thread.ID, memory.ID)
	check("thread open", ids(db.CoachNoteFilter{Kind: "thread", Status: "open"}), thread.ID)
	check("status=resolved", ids(db.CoachNoteFilter{Status: "resolved"}), resolved.ID)
	check("limit=2", ids(db.CoachNoteFilter{Limit: 2}), resolved.ID, summary.ID)

	if _, err := store.List(ctx, userID, db.CoachNoteFilter{Kind: "todo"}); !errors.Is(err, db.ErrCoachNoteKind) {
		t.Errorf("bad kind filter: got %v", err)
	}
	if _, err := store.List(ctx, userID, db.CoachNoteFilter{Status: "closed"}); !errors.Is(err, db.ErrCoachNoteStatus) {
		t.Errorf("bad status filter: got %v", err)
	}
}

func TestCoachNoteStore_List_LimitDefaultAndMax(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := coachNoteUser(t, pool)
	seedCoachNotes(t, pool, userID, "memory", 200)
	seedCoachNotes(t, pool, userID, "summary", 10)
	store := db.NewCoachNoteStore(pool)

	if notes, err := store.List(ctx, userID, db.CoachNoteFilter{}); err != nil || len(notes) != db.CoachNoteListDefault {
		t.Errorf("default limit: got %d, %v; want %d", len(notes), err, db.CoachNoteListDefault)
	}
	if notes, err := store.List(ctx, userID, db.CoachNoteFilter{Limit: 1000}); err != nil || len(notes) != db.CoachNoteListMax {
		t.Errorf("limit 1000: got %d, %v; want %d", len(notes), err, db.CoachNoteListMax)
	}
}

func TestCoachNoteStore_Update(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := coachNoteUser(t, pool)
	store := db.NewCoachNoteStore(pool)
	n, _ := store.Create(ctx, userID, "summary", "Reviewed the plan.", "")

	got, err := store.Update(ctx, n.ID, userID, db.CoachNoteUpdate{Body: ptr("Reviewed the plan and moved the deadlift.")})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got.Body != "Reviewed the plan and moved the deadlift." || got.Kind != "summary" || !got.UpdatedAt.After(n.UpdatedAt) {
		t.Errorf("Update: got %+v", got)
	}
	if _, err := store.Update(ctx, n.ID, userID, db.CoachNoteUpdate{Body: ptr(strings.Repeat("a", 2001))}); !errors.Is(err, db.ErrCoachNoteBody) {
		t.Errorf("long body: got %v", err)
	}
	if _, err := store.Update(ctx, n.ID, userID, db.CoachNoteUpdate{Status: ptr("closed")}); !errors.Is(err, db.ErrCoachNoteStatus) {
		t.Errorf("bad status: got %v", err)
	}
	if _, err := store.Update(ctx, n.ID, userID, db.CoachNoteUpdate{Status: ptr("resolved")}); !errors.Is(err, db.ErrCoachNoteNotThread) {
		t.Errorf("resolve a summary: got %v", err)
	}
	if _, err := store.Update(ctx, n.ID, userID, db.CoachNoteUpdate{Outcome: ptr("done")}); !errors.Is(err, db.ErrCoachNoteNotThread) {
		t.Errorf("outcome on a summary: got %v", err)
	}
}

func TestCoachNoteStore_ResolveAndReopenThread(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := coachNoteUser(t, pool)
	store := db.NewCoachNoteStore(pool)
	n, _ := store.Create(ctx, userID, "thread", "Which bar does the bench use?", "")

	if _, err := store.Update(ctx, n.ID, userID, db.CoachNoteUpdate{Status: ptr("resolved"), Outcome: ptr(strings.Repeat("a", 501))}); !errors.Is(err, db.ErrCoachNoteOutcome) {
		t.Errorf("501-character outcome: got %v", err)
	}
	got, err := store.Update(ctx, n.ID, userID, db.CoachNoteUpdate{Status: ptr("resolved"), Outcome: ptr("A 20 kg Olympic bar.")})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if got.Status != "resolved" || got.ResolvedAt == nil || got.Outcome == nil || *got.Outcome != "A 20 kg Olympic bar." {
		t.Errorf("resolve: got %+v", got)
	}

	got, err = store.Update(ctx, n.ID, userID, db.CoachNoteUpdate{Status: ptr("open")})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if got.Status != "open" || got.ResolvedAt != nil {
		t.Errorf("reopen: got %+v", got)
	}
}

func TestCoachNoteStore_MemoryCap(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := coachNoteUser(t, pool)
	seedCoachNotes(t, pool, userID, "memory", db.CoachMemoryCap)
	store := db.NewCoachNoteStore(pool)

	if _, err := store.Create(ctx, userID, "memory", "one too many", ""); !errors.Is(err, db.ErrCoachMemoryCap) {
		t.Errorf("memory past cap: got %v, want ErrCoachMemoryCap", err)
	}
	// The cap is per kind and per user.
	if _, err := store.Create(ctx, userID, "thread", "still fine", ""); err != nil {
		t.Errorf("thread beside full memory: %v", err)
	}
	if _, err := store.Create(ctx, coachNoteUser(t, pool), "memory", "another user", ""); err != nil {
		t.Errorf("another user's memory: %v", err)
	}
}

func TestCoachNoteStore_OpenThreadCap(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := coachNoteUser(t, pool)
	store := db.NewCoachNoteStore(pool)
	resolved, _ := store.Create(ctx, userID, "thread", "resolved one", "")
	if _, err := store.Update(ctx, resolved.ID, userID, db.CoachNoteUpdate{Status: ptr("resolved")}); err != nil {
		t.Fatal(err)
	}
	seedCoachNotes(t, pool, userID, "thread", db.CoachOpenThreadCap)

	if _, err := store.Create(ctx, userID, "thread", "one too many", ""); !errors.Is(err, db.ErrCoachThreadCap) {
		t.Errorf("thread past cap: got %v, want ErrCoachThreadCap", err)
	}
	if _, err := store.Update(ctx, resolved.ID, userID, db.CoachNoteUpdate{Status: ptr("open")}); !errors.Is(err, db.ErrCoachThreadCap) {
		t.Errorf("reopen past cap: got %v, want ErrCoachThreadCap", err)
	}

	// Resolving one makes room.
	open, _ := store.List(ctx, userID, db.CoachNoteFilter{Kind: "thread", Status: "open", Limit: 1})
	if _, err := store.Update(ctx, open[0].ID, userID, db.CoachNoteUpdate{Status: ptr("resolved")}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, userID, "thread", "now there is room", ""); err != nil {
		t.Errorf("thread after resolving one: %v", err)
	}
}

func TestCoachNoteStore_SummaryCapDropsOldest(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := coachNoteUser(t, pool)
	seedCoachNotes(t, pool, userID, "summary", db.CoachSummaryCap)
	store := db.NewCoachNoteStore(pool)

	n, err := store.Create(ctx, userID, "summary", "newest", "")
	if err != nil {
		t.Fatalf("summary past cap: %v", err)
	}
	var count int
	var oldestGone bool
	if err := pool.QueryRow(ctx,
		`SELECT count(*), NOT bool_or(body = 'seeded 1') FROM coach_notes WHERE user_id=$1 AND kind='summary'`,
		userID).Scan(&count, &oldestGone); err != nil {
		t.Fatal(err)
	}
	if count != db.CoachSummaryCap || !oldestGone {
		t.Errorf("after insert past cap: count=%d oldest gone=%v", count, oldestGone)
	}
	notes, _ := store.List(ctx, userID, db.CoachNoteFilter{Kind: "summary", Limit: 1})
	if len(notes) != 1 || notes[0].ID != n.ID {
		t.Errorf("newest summary: got %v", notes)
	}
}

func TestCoachNoteStore_OtherUsersNoteIsNotFound(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := coachNoteUser(t, pool)
	otherID := coachNoteUser(t, pool)
	store := db.NewCoachNoteStore(pool)
	n, _ := store.Create(ctx, userID, "thread", "mine", "")

	if _, err := store.Update(ctx, n.ID, otherID, db.CoachNoteUpdate{Body: ptr("theirs")}); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Update as other user: got %v, want pgx.ErrNoRows", err)
	}
	if err := store.Delete(ctx, n.ID, otherID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Delete as other user: got %v, want pgx.ErrNoRows", err)
	}
	if notes, _ := store.List(ctx, otherID, db.CoachNoteFilter{}); len(notes) != 0 {
		t.Errorf("List as other user: got %v", notes)
	}
	if err := store.Delete(ctx, n.ID, userID); err != nil {
		t.Errorf("Delete as owner: %v", err)
	}
	if err := store.Delete(ctx, n.ID, userID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Delete twice: got %v, want pgx.ErrNoRows", err)
	}
}

func TestCoachNoteStore_DeletedWithUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	if _, err := db.NewCoachNoteStore(pool).Create(ctx, userID, "memory", "m", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM coach_notes WHERE user_id=$1`, userID).Scan(&count); err != nil || count != 0 {
		t.Errorf("notes after account deletion: %d, %v", count, err)
	}
}
