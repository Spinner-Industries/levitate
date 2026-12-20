package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func activityInput(sport, name string, startedAt time.Time) db.ActivityInput {
	return db.ActivityInput{Sport: sport, Name: name, StartedAt: startedAt}
}

func TestActivityStore_Create_ManualAndDerivesLocalDate(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	// 23:30 on Oct 4 in UTC-7 is already Oct 5 in UTC; the local day is the 4th.
	started := time.Date(2026, 10, 4, 23, 30, 0, 0, time.FixedZone("PDT", -7*3600))
	duration, distance := 5400, 42195.5
	in := activityInput("cycling", "Evening ride", started)
	in.DurationSeconds = &duration
	in.DistanceMeters = &distance
	a, err := db.NewActivityStore(pool).Create(ctx, userID, in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if a.ID == "" || a.UserID != userID || a.Sport != "cycling" || a.Name != "Evening ride" {
		t.Errorf("Create: got %+v", a)
	}
	if a.Source != "manual" || a.ExternalID != nil || a.ExternalURL != nil {
		t.Errorf("Create: source=%q external_id=%v external_url=%v, want manual with no external fields", a.Source, a.ExternalID, a.ExternalURL)
	}
	if a.LocalDate != "2026-10-04" {
		t.Errorf("Create: local_date %q, want 2026-10-04", a.LocalDate)
	}
	if !a.StartedAt.Equal(started) {
		t.Errorf("Create: started_at %v, want %v", a.StartedAt, started)
	}
	if a.DurationSeconds == nil || *a.DurationSeconds != duration || a.DistanceMeters == nil || *a.DistanceMeters != distance {
		t.Errorf("Create: duration=%v distance=%v", a.DurationSeconds, a.DistanceMeters)
	}
	if a.MovingSeconds != nil || a.ElevationGainMeters != nil || a.Notes != nil {
		t.Errorf("Create: unset fields came back set: %+v", a)
	}

	in.LocalDate = "2026-10-05"
	a, err = db.NewActivityStore(pool).Create(ctx, userID, in)
	if err != nil || a.LocalDate != "2026-10-05" {
		t.Errorf("Create with local_date: got %q err=%v", a.LocalDate, err)
	}
}

func TestActivityStore_Create_Invalid(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewActivityStore(pool)
	started := time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC)
	negative := -1
	badDate := activityInput("cycling", "Ride", started)
	badDate.LocalDate = "04/10/2026"
	badDuration := activityInput("cycling", "Ride", started)
	badDuration.DurationSeconds = &negative
	for _, tc := range []struct {
		name string
		in   db.ActivityInput
		want error
	}{
		{"blank name", activityInput("cycling", "  ", started), db.ErrActivityNameRequired},
		{"no start", activityInput("cycling", "Ride", time.Time{}), db.ErrActivityStartRequired},
		{"unknown sport", activityInput("hovercraft", "Ride", started), db.ErrInvalidActivitySport},
		{"bad local date", badDate, db.ErrInvalidActivityDate},
		{"negative duration", badDuration, db.ErrInvalidActivityMetric},
	} {
		if _, err := store.Create(ctx, userID, tc.in); !errors.Is(err, tc.want) {
			t.Errorf("Create %s: got %v, want %v", tc.name, err, tc.want)
		}
	}
}

func TestActivityStore_List_RangeSportPagingAndOwner(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userID, otherID}) })

	store := db.NewActivityStore(pool)
	create := func(owner, sport, name string, day int) db.Activity {
		t.Helper()
		a, err := store.Create(ctx, owner, activityInput(sport, name, time.Date(2026, 10, day, 9, 0, 0, 0, time.UTC)))
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	create(userID, "cycling", "Oct 1 ride", 1)
	create(userID, "climbing", "Oct 3 crag", 3)
	create(userID, "cycling", "Oct 5 ride", 5)
	create(userID, "cycling", "Oct 9 ride", 9)
	create(otherID, "cycling", "Someone else's ride", 4)

	names := func(f db.ActivityFilter) []string {
		t.Helper()
		got, err := store.List(ctx, userID, f)
		if err != nil {
			t.Fatalf("List %+v: %v", f, err)
		}
		out := []string{}
		for _, a := range got {
			out = append(out, a.Name)
		}
		return out
	}
	day := func(d int) *time.Time { v := time.Date(2026, 10, d, 0, 0, 0, 0, time.UTC); return &v }
	equal := func(got, want []string) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}

	if got, want := names(db.ActivityFilter{Limit: 50}), []string{"Oct 9 ride", "Oct 5 ride", "Oct 3 crag", "Oct 1 ride"}; !equal(got, want) {
		t.Errorf("List all: got %v, want %v", got, want)
	}
	if got, want := names(db.ActivityFilter{From: day(3), To: day(5), Limit: 50}), []string{"Oct 5 ride", "Oct 3 crag"}; !equal(got, want) {
		t.Errorf("List Oct 3–5: got %v, want %v", got, want)
	}
	if got, want := names(db.ActivityFilter{Sport: "cycling", From: day(2), Limit: 50}), []string{"Oct 9 ride", "Oct 5 ride"}; !equal(got, want) {
		t.Errorf("List cycling from Oct 2: got %v, want %v", got, want)
	}
	if got, want := names(db.ActivityFilter{Limit: 2, Offset: 1}), []string{"Oct 5 ride", "Oct 3 crag"}; !equal(got, want) {
		t.Errorf("List page 2: got %v, want %v", got, want)
	}
	empty, err := store.List(ctx, otherID, db.ActivityFilter{Sport: "climbing", Limit: 50})
	if err != nil || empty == nil || len(empty) != 0 {
		t.Errorf("List none: got %v err=%v, want empty non-nil slice", empty, err)
	}
}

func TestActivityStore_Get_OwnerOnly(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userID, otherID}) })

	store := db.NewActivityStore(pool)
	a, err := store.Create(ctx, userID, activityInput("climbing", "Crag day", time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	got, err := store.Get(ctx, a.ID, userID)
	if err != nil || got.ID != a.ID || got.Name != "Crag day" {
		t.Errorf("Get: got %+v err=%v", got, err)
	}
	if _, err := store.Get(ctx, a.ID, otherID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Get by other user: got %v, want ErrNoRows", err)
	}
}

func TestActivityStore_Update(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userID, otherID}) })

	store := db.NewActivityStore(pool)
	distance := 30000.0
	in := activityInput("cycling", "Ride", time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC))
	in.DistanceMeters = &distance
	a, err := store.Create(ctx, userID, in)
	if err != nil {
		t.Fatal(err)
	}

	name, notes, sport, duration := "Gravel ride", "Muddy", "running", 3600
	updated, err := store.Update(ctx, a.ID, userID, db.ActivityPatch{Name: &name, Notes: &notes, Sport: &sport, DurationSeconds: &duration})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Name != name || updated.Notes == nil || *updated.Notes != notes || updated.Sport != sport ||
		updated.DurationSeconds == nil || *updated.DurationSeconds != duration {
		t.Errorf("Update: got %+v", updated)
	}
	if updated.DistanceMeters == nil || *updated.DistanceMeters != distance || updated.LocalDate != a.LocalDate {
		t.Errorf("Update changed fields it was not given: %+v", updated)
	}
	if !updated.UpdatedAt.After(a.UpdatedAt) && !updated.UpdatedAt.Equal(a.UpdatedAt) {
		t.Errorf("Update: updated_at went backwards")
	}

	// An omitted field keeps its value; an empty patch is a no-op read.
	same, err := store.Update(ctx, a.ID, userID, db.ActivityPatch{})
	if err != nil || same.Name != name || same.Sport != sport {
		t.Errorf("empty Update: got %+v err=%v", same, err)
	}

	blank, bad, negative := " ", "hovercraft", -5
	for _, tc := range []struct {
		name  string
		patch db.ActivityPatch
		want  error
	}{
		{"blank name", db.ActivityPatch{Name: &blank}, db.ErrActivityNameRequired},
		{"unknown sport", db.ActivityPatch{Sport: &bad}, db.ErrInvalidActivitySport},
		{"negative duration", db.ActivityPatch{DurationSeconds: &negative}, db.ErrInvalidActivityMetric},
	} {
		if _, err := store.Update(ctx, a.ID, userID, tc.patch); !errors.Is(err, tc.want) {
			t.Errorf("Update %s: got %v, want %v", tc.name, err, tc.want)
		}
	}
	if _, err := store.Update(ctx, a.ID, otherID, db.ActivityPatch{Name: &name}); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Update by other user: got %v, want ErrNoRows", err)
	}
}

func insertImportedActivity(t *testing.T, ctx context.Context, userID, externalID string) string {
	t.Helper()
	pool := testutil.Connect(t)
	var id string
	err := pool.QueryRow(ctx,
		`INSERT INTO activities (user_id, sport, name, started_at, local_date, source, external_id, external_url)
		 VALUES ($1, 'cycling', 'Imported ride', now(), CURRENT_DATE, 'strava', $2, 'https://www.strava.com/activities/' || $2)
		 RETURNING id`, userID, externalID).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestActivityStore_Update_ImportedKeepsSource(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewActivityStore(pool)
	id := insertImportedActivity(t, ctx, userID, "12345")
	name := "Renamed"
	a, err := store.Update(ctx, id, userID, db.ActivityPatch{Name: &name})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if a.Name != name || a.Source != "strava" || a.ExternalID == nil || *a.ExternalID != "12345" ||
		a.ExternalURL == nil || *a.ExternalURL != "https://www.strava.com/activities/12345" {
		t.Errorf("Update imported: got %+v", a)
	}
}

func TestActivityStore_Delete(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userID, otherID}) })

	store := db.NewActivityStore(pool)
	tombstones := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM activity_tombstones WHERE user_id=$1`, userID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	manual, err := store.Create(ctx, userID, activityInput("climbing", "Gym session", time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, manual.ID, otherID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Delete by other user: got %v, want ErrNoRows", err)
	}
	if err := store.Delete(ctx, manual.ID, userID); err != nil {
		t.Fatalf("Delete manual: %v", err)
	}
	if n := tombstones(); n != 0 {
		t.Errorf("Delete manual: %d tombstones, want 0", n)
	}
	if err := store.Delete(ctx, manual.ID, userID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Delete twice: got %v, want ErrNoRows", err)
	}

	imported := insertImportedActivity(t, ctx, userID, "777")
	if err := store.Delete(ctx, imported, userID); err != nil {
		t.Fatalf("Delete imported: %v", err)
	}
	var source, externalID string
	if err := pool.QueryRow(ctx, `SELECT source, external_id FROM activity_tombstones WHERE user_id=$1`, userID).Scan(&source, &externalID); err != nil {
		t.Fatalf("tombstone: %v", err)
	}
	if source != "strava" || externalID != "777" {
		t.Errorf("tombstone: got %s/%s, want strava/777", source, externalID)
	}

	// The same import deleted again (re-imported by hand, say) keeps one tombstone.
	again := insertImportedActivity(t, ctx, userID, "777")
	if err := store.Delete(ctx, again, userID); err != nil {
		t.Fatalf("Delete re-imported: %v", err)
	}
	if n := tombstones(); n != 1 {
		t.Errorf("tombstones after second delete: %d, want 1", n)
	}
}

func TestActivityStore_Create_SameClientIDIsOneRow(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userID, otherID}) })

	store := db.NewActivityStore(pool)
	clientID := "6f1c1a52-3d0e-4c4b-9a52-6b0c1d2e3f40"
	in := activityInput("cycling", "Offline ride", time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC))
	in.ClientID = &clientID
	first, err := store.Create(ctx, userID, in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if first.ClientID == nil || *first.ClientID != clientID {
		t.Errorf("Create: client_id = %v, want %s", first.ClientID, clientID)
	}

	// A retry after a lost reply, even with a changed body, returns the first row.
	in.Name = "Offline ride (retry)"
	again, err := store.Create(ctx, userID, in)
	if err != nil {
		t.Fatalf("Create retry: %v", err)
	}
	if again.ID != first.ID || again.Name != "Offline ride" {
		t.Errorf("Create retry: got %s %q, want the first row %s", again.ID, again.Name, first.ID)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM activities WHERE user_id=$1`, userID).Scan(&n); err != nil || n != 1 {
		t.Errorf("rows = %d (err %v), want 1", n, err)
	}

	// The key is the user's own: another user may use the same one.
	if other, err := store.Create(ctx, otherID, in); err != nil || other.ID == first.ID {
		t.Errorf("another user's Create with the same client_id: got %s err=%v, want a row of their own", other.ID, err)
	}
	// Without a client_id, two creates are two activities.
	in.ClientID = nil
	a, _ := store.Create(ctx, userID, in)
	b, _ := store.Create(ctx, userID, in)
	if a.ID == "" || a.ID == b.ID || a.ClientID != nil {
		t.Errorf("creates without client_id: %s and %s, want two rows", a.ID, b.ID)
	}
}

func TestActivityStore_Create_RefusesADeactivatedSport(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	if _, err := pool.Exec(ctx, `INSERT INTO sports (name, label, is_active) VALUES ('retired_sport', 'Retired sport', false)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM sports WHERE name='retired_sport'`)
	})

	_, err := db.NewActivityStore(pool).Create(ctx, userID, activityInput("retired_sport", "Ride", time.Now()))
	if !errors.Is(err, db.ErrInvalidActivitySport) {
		t.Errorf("Create with a deactivated sport: got %v, want ErrInvalidActivitySport", err)
	}
}

func importedInput(externalID, name string) db.ImportedActivityInput {
	duration, moving, distance := 3600, 3300, 30000.0
	url := "https://www.strava.com/activities/" + externalID
	return db.ImportedActivityInput{
		Source: "strava", ExternalID: externalID, ExternalURL: &url, Sport: "cycling", Name: name,
		StartedAt: time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC), LocalDate: "2026-11-30",
		DurationSeconds: &duration, MovingSeconds: &moving, DistanceMeters: &distance,
	}
}

func TestActivityStore_UpsertImported(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userID, otherID}) })
	store := db.NewActivityStore(pool)

	first, err := store.UpsertImported(ctx, userID, importedInput("901", "Morning ride"))
	if err != nil {
		t.Fatalf("UpsertImported: %v", err)
	}
	if first.Source != "strava" || first.ExternalID == nil || *first.ExternalID != "901" || first.LocalDate != "2026-11-30" ||
		first.ExternalURL == nil || first.Sport != "cycling" || first.MovingSeconds == nil || *first.MovingSeconds != 3300 {
		t.Errorf("UpsertImported: got %+v", first)
	}

	// The user's notes survive a second import; the fields Strava owns follow it.
	notes := "felt strong"
	if _, err := store.Update(ctx, first.ID, userID, db.ActivityPatch{Notes: &notes}); err != nil {
		t.Fatal(err)
	}
	again := importedInput("901", "Renamed on Strava")
	again.Sport = "running"
	second, err := store.UpsertImported(ctx, userID, again)
	if err != nil {
		t.Fatalf("UpsertImported again: %v", err)
	}
	if second.ID != first.ID || second.Name != "Renamed on Strava" || second.Sport != "running" || second.Notes == nil || *second.Notes != notes {
		t.Errorf("second UpsertImported: got %+v, want the same row renamed with its notes kept", second)
	}

	// Another user importing the same Strava id gets a row of their own.
	if other, err := store.UpsertImported(ctx, otherID, importedInput("901", "Theirs")); err != nil || other.ID == first.ID {
		t.Errorf("another user's import: %+v err=%v", other, err)
	}

	// Deleted here, it stays deleted.
	if err := store.Delete(ctx, first.ID, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertImported(ctx, userID, importedInput("901", "Back again")); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("UpsertImported of a deleted activity: got %v, want ErrNoRows", err)
	}
	if list, _ := store.List(ctx, userID, db.ActivityFilter{Limit: 10}); len(list) != 0 {
		t.Errorf("deleted activity came back: %+v", list)
	}
}

func TestActivityStore_DeleteImported(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })
	store := db.NewActivityStore(pool)

	if _, err := store.UpsertImported(ctx, userID, importedInput("902", "Ride")); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteImported(ctx, userID, "strava", "902"); err != nil {
		t.Fatalf("DeleteImported: %v", err)
	}
	if err := store.DeleteImported(ctx, userID, "strava", "902"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("DeleteImported twice: got %v, want ErrNoRows", err)
	}
	// Deleted at the source, not by the user: no tombstone, so a later
	// import (Strava restoring it) brings it back.
	if _, err := store.UpsertImported(ctx, userID, importedInput("902", "Ride")); err != nil {
		t.Errorf("UpsertImported after DeleteImported: %v", err)
	}
}

func TestActivityStore_DeleteFromSource(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userID, otherID}) })
	store := db.NewActivityStore(pool)

	for _, id := range []string{"903", "904"} {
		if _, err := store.UpsertImported(ctx, userID, importedInput(id, "Ride")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.UpsertImported(ctx, otherID, importedInput("903", "Theirs")); err != nil {
		t.Fatal(err)
	}
	manual, err := store.Create(ctx, userID, activityInput("cycling", "By hand", time.Now()))
	if err != nil {
		t.Fatal(err)
	}

	n, err := store.DeleteFromSource(ctx, userID, "strava")
	if err != nil || n != 2 {
		t.Fatalf("DeleteFromSource = %d, %v; want 2", n, err)
	}
	list, _ := store.List(ctx, userID, db.ActivityFilter{Limit: 10})
	if len(list) != 1 || list[0].ID != manual.ID {
		t.Errorf("left = %+v, want only the manual activity", list)
	}
	if theirs, _ := store.List(ctx, otherID, db.ActivityFilter{Limit: 10}); len(theirs) != 1 {
		t.Errorf("another user's import was deleted")
	}
	// No tombstones: connecting again imports them again.
	if _, err := store.UpsertImported(ctx, userID, importedInput("903", "Ride")); err != nil {
		t.Errorf("UpsertImported after DeleteFromSource: %v", err)
	}
	if n, err := store.DeleteFromSource(ctx, userID, "wahoo"); err != nil || n != 0 {
		t.Errorf("DeleteFromSource with none = %d, %v; want 0", n, err)
	}
}
