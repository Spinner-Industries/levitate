package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ADR 031 Task 17: deloads offered after POST /workout-logs, and
// GET /deloads, POST /deloads/{id}/accept and /dismiss.

type deloadFixture struct {
	t      *testing.T
	ctx    context.Context
	pool   *pgxpool.Pool
	url    string
	userID string
	token  string
	// workoutID, when set, is the workout past and logNow log against; a
	// free-form session keeps no prescribed targets.
	workoutID *string
}

func newDeloadFixture(t *testing.T) *deloadFixture {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "deload_workouts", "deloads", "set_logs", "workout_logs", "workout_exercise_sets",
		"workout_exercises", "workout_sections", "workouts", "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	return &deloadFixture{t: t, ctx: context.Background(), pool: pool, url: srv.URL + "/levitate/v1",
		userID: userID, token: testutil.SignedToken(t, userID, testSecret)}
}

// past logs a free-form session directly and dates it daysAgo days back.
func (f *deloadFixture) past(daysAgo int, rpe *int, durationSec int, sets ...db.SetLogInput) {
	f.t.Helper()
	log, err := db.NewWorkoutLogStore(f.pool).Create(f.ctx, f.workoutID, f.userID, "youLead", durationSec, nil, rpe, db.Readiness{}, nil, nil, sets, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE workout_logs SET date = now() - make_interval(days => $1) WHERE id = $2`, daysAgo, log.ID); err != nil {
		f.t.Fatal(err)
	}
}

// logNow posts a session through the API, which runs the deload check.
func (f *deloadFixture) logNow(sets string) {
	f.t.Helper()
	workout := ""
	if f.workoutID != nil {
		workout = fmt.Sprintf(`"workout_id":%q,`, *f.workoutID)
	}
	resp := doRequest(f.t, "POST", f.url+"/workout-logs", f.token,
		fmt.Sprintf(`{%s"duration_seconds":600,"session_mode":"youLead","sets":[%s]}`, workout, sets))
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		f.t.Fatalf("POST /workout-logs: got %d, want 201", resp.StatusCode)
	}
}

func (f *deloadFixture) deloads() []db.Deload {
	f.t.Helper()
	resp := doRequest(f.t, "GET", f.url+"/deloads", f.token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		f.t.Fatalf("GET /deloads: got %d, want 200", resp.StatusCode)
	}
	var out []db.Deload
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		f.t.Fatal(err)
	}
	return out
}

// weeks logs two effort sessions per week totalling each week's session load,
// oldest week first, ending with the latest seven complete days.
func (f *deloadFixture) weeks(totals ...int) {
	f.t.Helper()
	for i, total := range totals {
		weekEnd := 7*(len(totals)-i) - 6 // days ago of the week's last day
		rpe := 1
		f.past(weekEnd+5, &rpe, (total/2)*60)
		f.past(weekEnd+1, &rpe, (total-total/2)*60)
	}
}

func TestDeloads_LoadSpikeThreshold(t *testing.T) {
	for _, tc := range []struct {
		latest int
		want   bool
	}{{300, true}, {299, false}} {
		f := newDeloadFixture(t)
		f.weeks(200, 200, 200, 200, tc.latest)
		f.logNow("")
		got := f.deloads()
		if fired := len(got) == 1; fired != tc.want {
			t.Fatalf("latest week %d after [200 200 200 200]: deloads = %+v, want fired=%v", tc.latest, got, tc.want)
		}
		if tc.want {
			d := got[0]
			if d.Signal != "load_spike" || d.Status != "offered" || !strings.Contains(d.Reason, "training load") {
				t.Errorf("deload = %+v, want an offered load_spike telling the user why", d)
			}
			if d.EndsAt.Sub(d.StartsAt) != 7*24*time.Hour || d.ReductionPercent != 40 {
				t.Errorf("deload runs %v at %d%%, want seven days at 40%%", d.EndsAt.Sub(d.StartsAt), d.ReductionPercent)
			}
		}
	}
}

func TestDeloads_TooFewLoadObservations(t *testing.T) {
	f := newDeloadFixture(t)
	f.weeks(300)
	rpe := 1
	f.past(20, &rpe, 50*60) // one effort session in the preceding 28 days
	f.logNow("")
	if got := f.deloads(); len(got) != 0 {
		t.Errorf("deloads = %+v, want none with one session in the preceding 28 days", got)
	}
}

func squatSet(reps, rir int, reason string) db.SetLogInput {
	s := db.SetLogInput{MovementName: "Back Squat", SetNumber: 1, Weight: ptrTo(100.0), WeightUnit: "lb",
		Reps: ptrTo(reps), RIR: ptrTo(rir), TargetRepsLo: ptrTo(6), TargetRepsHi: ptrTo(8), TargetRirLo: ptrTo(1), TargetRirHi: ptrTo(2)}
	if reason != "" {
		s.TerminationReason = ptrTo(reason)
	}
	return s
}

func squatJSON(reps, rir int, reason string) string {
	r := "null"
	if reason != "" {
		r = fmt.Sprintf("%q", reason)
	}
	return fmt.Sprintf(`{"movement_name":"Back Squat","set_number":1,"weight":100,"weight_unit":"lb","reps":%d,"rir":%d,
		"target_reps_lo":6,"target_reps_hi":8,"target_rir_lo":1,"target_rir_hi":2,"termination_reason":%s}`, reps, rir, r)
}

func TestDeloads_TargetMisses(t *testing.T) {
	f := newDeloadFixture(t)
	f.loggedAgainstWorkout()
	f.past(6, nil, 600, squatSet(5, 0, ""))
	f.past(3, nil, 600, squatSet(7, 1, ""))
	f.logNow(squatJSON(5, 0, ""))
	got := f.deloads()
	if len(got) != 1 || got[0].Signal != "target_misses" || !strings.Contains(got[0].Reason, "Back Squat") {
		t.Fatalf("two misses in the last three: deloads = %+v, want a target_misses offer naming Back Squat", got)
	}

	g := newDeloadFixture(t)
	g.loggedAgainstWorkout()
	g.past(6, nil, 600, squatSet(7, 1, ""))
	g.past(3, nil, 600, squatSet(7, 1, ""))
	g.logNow(squatJSON(5, 0, ""))
	if got := g.deloads(); len(got) != 0 {
		t.Errorf("one miss in the last three: deloads = %+v, want none", got)
	}
}

func TestDeloads_FormBreakdownWindow(t *testing.T) {
	for _, tc := range []struct {
		daysApart int
		want      bool
	}{{14, true}, {15, false}} {
		f := newDeloadFixture(t)
		f.past(tc.daysApart, nil, 600, squatSet(7, 1, "form_breakdown"))
		f.logNow(squatJSON(7, 1, "form_breakdown"))
		got := f.deloads()
		if fired := len(got) == 1; fired != tc.want {
			t.Fatalf("form breakdowns %d days apart: deloads = %+v, want fired=%v", tc.daysApart, got, tc.want)
		}
		if tc.want && (got[0].Signal != "form_breakdown" || !strings.Contains(got[0].Reason, "form breakdown on Back Squat")) {
			t.Errorf("deload = %+v, want a form_breakdown offer naming Back Squat", got[0])
		}
	}
}

func TestDeloads_NoOfferInsideTheInterval(t *testing.T) {
	f := newDeloadFixture(t)
	if _, err := f.pool.Exec(f.ctx,
		`INSERT INTO deloads (user_id, signal, reason, reduction_percent, starts_at, ends_at, disposition, decided_at)
		 VALUES ($1, 'load_spike', 'r', 40, now() - interval '41 days', now() - interval '34 days', 'dismissed', now() - interval '41 days')`,
		f.userID); err != nil {
		t.Fatal(err)
	}
	f.weeks(200, 200, 200, 200, 400)
	f.logNow("")
	if got := f.deloads(); len(got) != 1 {
		t.Errorf("deloads = %+v, want no new offer 41 days after a dismissed one", got)
	}
}

func TestDeloads_DismissRecordsDisposition(t *testing.T) {
	f := newDeloadFixture(t)
	f.weeks(200, 200, 200, 200, 300)
	f.logNow("")
	offer := f.deloads()[0]

	resp := doRequest(t, "POST", f.url+"/deloads/"+offer.ID+"/dismiss", f.token, "")
	var d db.Deload
	json.NewDecoder(resp.Body).Decode(&d)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || d.Disposition == nil || *d.Disposition != "dismissed" || d.Status != "dismissed" ||
		d.DecidedAt == nil || !d.StartsAt.Equal(offer.StartsAt) || !d.EndsAt.Equal(offer.EndsAt) {
		t.Fatalf("dismiss: got %d %+v, want 200 with start, end and the dismissal", resp.StatusCode, d)
	}

	resp = doRequest(t, "POST", f.url+"/deloads/"+offer.ID+"/accept", f.token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("accepting a dismissed deload: got %d, want 409", resp.StatusCode)
	}
}

func TestDeloads_DecideErrors(t *testing.T) {
	f := newDeloadFixture(t)
	for _, id := range []string{"not-a-uuid", "00000000-0000-0000-0000-000000000000"} {
		resp := doRequest(t, "POST", f.url+"/deloads/"+id+"/accept", f.token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("accept %s: got %d, want 404", id, resp.StatusCode)
		}
	}
	for _, req := range [][2]string{{"GET", "/deloads"}, {"POST", "/deloads/00000000-0000-0000-0000-000000000000/dismiss"}} {
		resp := doRequest(t, req[0], f.url+req[1], "", "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: got %d, want 401", req[0], req[1], resp.StatusCode)
		}
	}
}

// adaptiveWorkout creates an opted-in AI workout with one exercise of the
// given number of working sets.
// loggedAgainstWorkout makes later sessions log against a workout, so their
// sets keep the targets the miss signal compares against.
func (f *deloadFixture) loggedAgainstWorkout() {
	f.t.Helper()
	w := f.adaptiveWorkout(1)
	f.workoutID = &w
}

func (f *deloadFixture) adaptiveWorkout(working int) string {
	f.t.Helper()
	store := db.NewWorkoutStore(f.pool)
	w, err := store.CreateWithOrigin(f.ctx, f.userID, "Legs", "personalized", "youLead", "full", "ai", 90, 0, nil, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	var exerciseID string
	if err := f.pool.QueryRow(f.ctx, `
		INSERT INTO workout_exercises (workout_id, movement_name, exercise_name, exercise_type, section, section_id, sort_order)
		SELECT $1, 'Squat', 'Back Squat', 'set', 'main', id, 0
		FROM workout_sections WHERE workout_id = $1 AND name = 'Main' RETURNING id`, w.ID).Scan(&exerciseID); err != nil {
		f.t.Fatal(err)
	}
	var sets []db.WorkoutExerciseSetInput
	for i := 0; i < working; i++ {
		sets = append(sets, db.WorkoutExerciseSetInput{SetIndex: i, SetType: "working", RepsLo: ptrTo(6), RepsHi: ptrTo(8)})
	}
	if _, err := store.SetExerciseSets(f.ctx, exerciseID, w.ID, f.userID, sets); err != nil {
		f.t.Fatal(err)
	}
	return w.ID
}

func (f *deloadFixture) latestWorkingSets(workoutID string) (int, string) {
	f.t.Helper()
	store := db.NewWorkoutStore(f.pool)
	latestID, err := store.LatestVersionID(f.ctx, workoutID, f.userID)
	if err != nil {
		f.t.Fatal(err)
	}
	d, err := store.GetWithExercises(f.ctx, latestID, f.userID)
	if err != nil {
		f.t.Fatal(err)
	}
	n := 0
	for _, s := range d.Exercises[0].Sets {
		if s.SetType == "working" {
			n++
		}
	}
	reason := ""
	if d.VersionReason != nil {
		reason = *d.VersionReason
	}
	return n, reason
}

func TestDeloads_AcceptCutsAndRestoresAdaptiveWorkouts(t *testing.T) {
	f := newDeloadFixture(t)
	workoutID := f.adaptiveWorkout(5)
	f.weeks(200, 200, 200, 200, 300)
	f.logNow("")
	offer := f.deloads()[0]

	resp := doRequest(t, "POST", f.url+"/deloads/"+offer.ID+"/accept", f.token, "")
	var d db.Deload
	json.NewDecoder(resp.Body).Decode(&d)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || d.Status != "active" || d.Disposition == nil || *d.Disposition != "accepted" {
		t.Fatalf("accept: got %d %+v, want 200 and an active accepted deload", resp.StatusCode, d)
	}
	if n, reason := f.latestWorkingSets(workoutID); n != 3 || !strings.Contains(reason, "40%") {
		t.Fatalf("during the deload: %d working sets (%q), want 5 cut by 40%% to 3 with the reason", n, reason)
	}

	if _, err := f.pool.Exec(f.ctx, `UPDATE deloads SET starts_at = starts_at - interval '8 days',
		ends_at = ends_at - interval '8 days', decided_at = decided_at - interval '8 days' WHERE id = $1`, d.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.deloads(); got[0].Status != "completed" {
		t.Errorf("after the end: status = %s, want completed", got[0].Status)
	}
	if n, reason := f.latestWorkingSets(workoutID); n != 5 || !strings.HasPrefix(reason, "Restored") {
		t.Errorf("after the deload: %d working sets (%q), want the 5 restored", n, reason)
	}
	// Restoring happens once.
	f.deloads()
	versions, err := db.NewWorkoutStore(f.pool).ListVersions(f.ctx, workoutID, f.userID)
	if err != nil || len(versions) != 3 {
		t.Errorf("versions = %d (%v), want original, cut and restore", len(versions), err)
	}
}

// A failed telemetry row must not stop the cuts: the decision is already
// recorded and cannot be retried, so every opted-in workout is still cut.
func TestDeloads_AcceptCutsEveryWorkoutEvenWhenTelemetryFails(t *testing.T) {
	f := newDeloadFixture(t)
	first := f.adaptiveWorkout(5)
	if _, err := f.pool.Exec(f.ctx, `UPDATE workouts SET name = 'Legs A' WHERE id = $1`, first); err != nil {
		t.Fatal(err)
	}
	second := f.adaptiveWorkout(5)
	f.weeks(200, 200, 200, 200, 300)
	f.logNow("")
	offer := f.deloads()[0]
	// RecordDecision rejects a reasonless row, so the telemetry write fails.
	if _, err := f.pool.Exec(f.ctx, `UPDATE deloads SET reason = '' WHERE id = $1`, offer.ID); err != nil {
		t.Fatal(err)
	}

	resp := doRequest(t, "POST", f.url+"/deloads/"+offer.ID+"/accept", f.token, "")
	var d db.Deload
	json.NewDecoder(resp.Body).Decode(&d)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || d.Disposition == nil || *d.Disposition != "accepted" {
		t.Fatalf("accept: got %d %+v, want 200 and the acceptance recorded", resp.StatusCode, d)
	}
	for _, id := range []string{first, second} {
		if n, _ := f.latestWorkingSets(id); n != 3 {
			t.Errorf("workout %s: %d working sets, want 5 cut to 3", id, n)
		}
	}
}

// adaptiveWorkoutOf creates an opted-in AI workout whose exercises, one per
// name, all share sort_order 0 and created_at, so GetWithExercises may list
// them in either order; each has the given number of working sets.
func (f *deloadFixture) adaptiveWorkoutOf(working int, names ...string) string {
	f.t.Helper()
	store := db.NewWorkoutStore(f.pool)
	w, err := store.CreateWithOrigin(f.ctx, f.userID, "Full Body", "personalized", "youLead", "full", "ai", 90, 0, nil, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	rows, err := f.pool.Query(f.ctx, `
		INSERT INTO workout_exercises (workout_id, movement_name, exercise_name, exercise_type, section, section_id, sort_order)
		SELECT $1, n, n, 'set', 'main', s.id, 0
		FROM workout_sections s, unnest($2::text[]) AS n
		WHERE s.workout_id = $1 AND s.name = 'Main' RETURNING id`, w.ID, names)
	if err != nil {
		f.t.Fatal(err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			f.t.Fatal(err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	var sets []db.WorkoutExerciseSetInput
	for i := 0; i < working; i++ {
		sets = append(sets, db.WorkoutExerciseSetInput{SetIndex: i, SetType: "working", RepsLo: ptrTo(6), RepsHi: ptrTo(8)})
	}
	for _, id := range ids {
		if _, err := store.SetExerciseSets(f.ctx, id, w.ID, f.userID, sets); err != nil {
			f.t.Fatal(err)
		}
	}
	return w.ID
}

// workingSetsByName counts the working sets of each exercise in the latest
// version of workoutID.
func (f *deloadFixture) workingSetsByName(workoutID string) map[string]int {
	f.t.Helper()
	store := db.NewWorkoutStore(f.pool)
	latestID, err := store.LatestVersionID(f.ctx, workoutID, f.userID)
	if err != nil {
		f.t.Fatal(err)
	}
	d, err := store.GetWithExercises(f.ctx, latestID, f.userID)
	if err != nil {
		f.t.Fatal(err)
	}
	out := map[string]int{}
	for _, ex := range d.Exercises {
		for _, s := range ex.Sets {
			if s.SetType == "working" {
				out[ex.ExerciseName]++
			}
		}
	}
	return out
}

// acceptDeload has the engine offer a deload and accepts it.
func (f *deloadFixture) acceptDeload() db.Deload {
	f.t.Helper()
	f.weeks(200, 200, 200, 200, 300)
	f.logNow("")
	offer := f.deloads()[0]
	resp := doRequest(f.t, "POST", f.url+"/deloads/"+offer.ID+"/accept", f.token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		f.t.Fatalf("accept: got %d, want 200", resp.StatusCode)
	}
	return offer
}

// endDeload moves a deload into the past so the next run restores it.
func (f *deloadFixture) endDeload(id string) {
	f.t.Helper()
	if _, err := f.pool.Exec(f.ctx, `UPDATE deloads SET starts_at = starts_at - interval '8 days',
		ends_at = ends_at - interval '8 days', decided_at = decided_at - interval '8 days' WHERE id = $1`, id); err != nil {
		f.t.Fatal(err)
	}
}

// Restoring matches each exercise to the version before the cut by identity,
// not position: exercises tied on sort_order may come back in another order,
// and one added during the deload shifts every position after it.
func TestDeloads_RestoreMatchesExercisesByIdentity(t *testing.T) {
	f := newDeloadFixture(t)
	workoutID := f.adaptiveWorkoutOf(5, "Back Squat", "Bench Press")
	d := f.acceptDeload()
	if got := f.workingSetsByName(workoutID); got["Back Squat"] != 3 || got["Bench Press"] != 3 {
		t.Fatalf("during the deload: %v, want both cut to 3", got)
	}

	// The user adds an exercise ahead of both during the deload.
	latestID, err := db.NewWorkoutStore(f.pool).LatestVersionID(f.ctx, workoutID, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, `
		INSERT INTO workout_exercises (workout_id, movement_name, exercise_name, exercise_type, section, section_id, sort_order)
		SELECT $1, 'Lunge', 'Lunge', 'set', 'main', id, -1
		FROM workout_sections WHERE workout_id = $1 AND name = 'Main'`, latestID); err != nil {
		t.Fatal(err)
	}

	f.endDeload(d.ID)
	f.deloads()
	if got := f.workingSetsByName(workoutID); got["Back Squat"] != 5 || got["Bench Press"] != 5 {
		t.Errorf("after the deload: %v, want Back Squat and Bench Press both restored to 5", got)
	}
}

// A workout the user turned adaptive off on during the deload is not written:
// its restore stays pending, and runs once the user opts back in.
func TestDeloads_RestoreWaitsForTheOptIn(t *testing.T) {
	f := newDeloadFixture(t)
	workoutID := f.adaptiveWorkout(5)
	d := f.acceptDeload()
	setAdaptive := func(on bool) {
		t.Helper()
		if _, err := f.pool.Exec(f.ctx, `UPDATE workouts SET adaptive_enabled = $2
			WHERE root_id = (SELECT root_id FROM workouts WHERE id = $1)`, workoutID, on); err != nil {
			t.Fatal(err)
		}
	}
	setAdaptive(false)

	f.endDeload(d.ID)
	f.deloads()
	if n, _ := f.latestWorkingSets(workoutID); n != 3 {
		t.Fatalf("opted out: %d working sets, want the cut 3 left alone", n)
	}
	var pending int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM deload_workouts WHERE deload_id = $1 AND restored_at IS NULL`, d.ID).Scan(&pending); err != nil || pending != 1 {
		t.Fatalf("pending restores = %d (%v), want 1", pending, err)
	}

	setAdaptive(true)
	f.deloads()
	if n, reason := f.latestWorkingSets(workoutID); n != 5 || !strings.HasPrefix(reason, "Restored") {
		t.Errorf("opted back in: %d working sets (%q), want the 5 restored", n, reason)
	}
}
