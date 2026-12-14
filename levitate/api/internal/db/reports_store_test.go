package db_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// ADR 047: per-bucket history reports.

type reportFixture struct {
	t      *testing.T
	ctx    context.Context
	pool   *pgxpool.Pool
	store  *db.ReportStore
	userID string
}

func newReportFixture(t *testing.T) *reportFixture {
	t.Helper()
	pool := testutil.Connect(t)
	f := &reportFixture{t: t, ctx: context.Background(), pool: pool, store: db.NewReportStore(pool), userID: testutil.User(t, pool)}
	f.cleanup(`DELETE FROM users WHERE id = $1`, f.userID)
	f.cleanup(`DELETE FROM workout_logs WHERE created_by = $1`, f.userID)
	return f
}

// cleanup registers a statement to run after the test; later ones run first.
func (f *reportFixture) cleanup(sql string, args ...any) {
	f.t.Cleanup(func() { f.pool.Exec(context.Background(), sql, args...) })
}

func (f *reportFixture) id(sql string, args ...any) string {
	f.t.Helper()
	var id string
	if err := f.pool.QueryRow(f.ctx, sql, args...).Scan(&id); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
	return id
}

func (f *reportFixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.pool.Exec(f.ctx, sql, args...); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
}

type reportLog struct {
	at                      time.Time
	userID                  string
	duration                int
	workoutID, gymID        *string
	scheduledID             *string
	rpe                     *int
	sleep, soreness, energy *int
}

func (f *reportFixture) log(l reportLog) string {
	f.t.Helper()
	if l.userID == "" {
		l.userID = f.userID
	}
	return f.id(`INSERT INTO workout_logs (created_by, date, duration_seconds, workout_id, gym_id, scheduled_workout_id,
	                                       session_rpe, readiness_sleep, readiness_soreness, readiness_energy)
	             VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		l.userID, l.at, l.duration, l.workoutID, l.gymID, l.scheduledID, l.rpe, l.sleep, l.soreness, l.energy)
}

type reportSet struct {
	name             string
	exerciseID       *string
	chosenExerciseID *string
	weight           *float64
	unit             *string
	reps, repsRight  *int
	weightRight      *float64
	band             bool
	duration         *int
	distance         *float64
	distanceUnit     *string
}

func (f *reportFixture) sets(logID string, sets ...reportSet) {
	f.t.Helper()
	for i, s := range sets {
		var band *string
		if s.band {
			band = strPtr("red")
		}
		unit := s.unit
		if unit == nil {
			unit = strPtr("lb")
		}
		f.exec(`INSERT INTO set_logs (workout_log_id, movement_name, set_number, exercise_id, chosen_exercise_id,
		                              weight, weight_unit, reps, reps_right, weight_right, band_color,
		                              duration_seconds, distance, distance_unit)
		        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
			logID, s.name, i+1, s.exerciseID, s.chosenExerciseID,
			s.weight, unit, s.reps, s.repsRight, s.weightRight, band,
			s.duration, s.distance, s.distanceUnit)
	}
}

func (f *reportFixture) movement(name string) string {
	f.t.Helper()
	id := f.id(`INSERT INTO movements (name) VALUES ($1) RETURNING id`, name+" "+uuid.NewString()[:8])
	f.cleanup(`DELETE FROM movements WHERE id = $1`, id)
	return id
}

// muscle adds a primary muscle in group to movement.
func (f *reportFixture) muscle(movementID, group string) {
	f.t.Helper()
	id := f.id(`INSERT INTO muscles (name, muscle_group, body_region) VALUES ($1, $2, 'chest') RETURNING id`,
		"Report muscle "+uuid.NewString()[:8], group)
	f.cleanup(`DELETE FROM muscles WHERE id = $1`, id)
	f.exec(`INSERT INTO movement_muscles (movement_id, muscle_id, is_primary) VALUES ($1, $2, true)`, movementID, id)
}

func (f *reportFixture) history(p db.ReportParams) *db.HistoryReport {
	f.t.Helper()
	r, err := f.store.History(f.ctx, f.userID, p)
	if err != nil {
		f.t.Fatalf("History(%+v): %v", p, err)
	}
	return r
}

func day(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func seriesByKey(r *db.HistoryReport) map[string]db.ReportSeries {
	out := map[string]db.ReportSeries{}
	for _, s := range r.Series {
		out[s.Key] = s
	}
	return out
}

func bucketStarts(r *db.HistoryReport) []string {
	var out []string
	for _, b := range r.Buckets {
		out = append(out, b.Start)
	}
	return out
}

func valueAt(t *testing.T, s db.ReportSeries, bucket string) db.ReportMetrics {
	t.Helper()
	for _, v := range s.Values {
		if v.Bucket == bucket {
			return v.ReportMetrics
		}
	}
	t.Fatalf("series %s has no bucket %s: %+v", s.Key, bucket, s.Values)
	return db.ReportMetrics{}
}

func TestReportStore_History_DefaultsToSessionsPerWeekOverLastFourWeeksAndCurrent(t *testing.T) {
	f := newReportFixture(t)
	logID := f.log(reportLog{at: time.Now(), duration: 1800})
	f.sets(logID, reportSet{name: "Squat", weight: f64(100), reps: intPtr(5)}, reportSet{name: "Squat", weight: f64(100), reps: intPtr(5)})

	r := f.history(db.ReportParams{})
	if r.Bucket != "week" || r.Dimension != "session" || r.TZ != "UTC" || r.WeekStart != "monday" || r.Unit != "lb" {
		t.Errorf("defaults = %s %s %s %s %s", r.Bucket, r.Dimension, r.TZ, r.WeekStart, r.Unit)
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	if r.To != today.Format(time.DateOnly) {
		t.Errorf("to = %s, want today %s", r.To, today.Format(time.DateOnly))
	}
	from := day(r.From)
	if from.Weekday() != time.Monday || today.Sub(from) < 28*24*time.Hour || today.Sub(from) >= 35*24*time.Hour {
		t.Errorf("from = %s, want the Monday four full weeks before this week", r.From)
	}
	if len(r.Buckets) != 5 || len(r.Totals) != 5 {
		t.Fatalf("buckets = %v, totals = %d; want 5 of each", bucketStarts(r), len(r.Totals))
	}
	if len(r.Series) != 1 || r.Series[0].Key != "all" || r.Series[0].Name != "Sessions" || len(r.Series[0].Values) != 5 {
		t.Fatalf("series = %+v, want one all/Sessions series over 5 buckets", r.Series)
	}
	last := r.Series[0].Values[4]
	if last.Sessions != 1 || last.Sets != 2 || last.Reps != 10 || last.Volume != 1000 || last.DurationSeconds != 1800 {
		t.Errorf("current week = %+v, want 1 session, 2 sets, 10 reps, 1000 volume, 1800 s", last)
	}
	if first := r.Series[0].Values[0]; first.Sessions != 0 || first.Sets != 0 {
		t.Errorf("empty first week = %+v, want zeros", first)
	}
	if r.Summary.Sessions != 1 || r.Summary.Sets != 2 || r.Summary.TrainingDays != 1 || r.Summary.LongestStreakBuckets != 1 {
		t.Errorf("summary = %+v", r.Summary)
	}
}

func TestReportStore_History_EmptyRangeHasEveryBucket(t *testing.T) {
	f := newReportFixture(t)
	r := f.history(db.ReportParams{From: day("2026-01-05"), To: day("2026-01-25"), Dimension: "movement"})
	if got := bucketStarts(r); fmt.Sprint(got) != "[2026-01-05 2026-01-12 2026-01-19]" {
		t.Errorf("buckets = %v", got)
	}
	if r.Series == nil || len(r.Series) != 0 || len(r.Totals) != 3 {
		t.Errorf("series = %v, totals = %v; want [] and three zero totals", r.Series, r.Totals)
	}
	if r.Summary.Sessions != 0 || r.Summary.AvgSessionRPE != nil || r.Summary.AvgReadiness.Sleep != nil {
		t.Errorf("summary = %+v, want zeros and null averages", r.Summary)
	}
}

// DST ends in Los Angeles on 2026-11-01. Each log lands in a different bucket
// in local time than it would in UTC.
func TestReportStore_History_WeekAndMonthBucketsInLocalTimeAcrossDST(t *testing.T) {
	f := newReportFixture(t)
	f.log(reportLog{at: at("2026-10-01T05:00:00Z")}) // Wed Sep 30, 22:00 PDT
	f.log(reportLog{at: at("2026-11-02T06:30:00Z")}) // Sun Nov 1, 22:30 PST
	f.log(reportLog{at: at("2026-11-08T07:30:00Z")}) // Sat Nov 7, 23:30 PST
	tz := "America/Los_Angeles"

	week := f.history(db.ReportParams{From: day("2026-09-28"), To: day("2026-11-08"), Bucket: "week", TZ: tz})
	if got := bucketStarts(week); fmt.Sprint(got) != "[2026-09-28 2026-10-05 2026-10-12 2026-10-19 2026-10-26 2026-11-02]" {
		t.Fatalf("week buckets = %v", got)
	}
	if b := week.Buckets[5]; b.End != "2026-11-08" {
		t.Errorf("last week = %+v, want it to end 2026-11-08", b)
	}
	sessions := func(r *db.HistoryReport) []int {
		var out []int
		for _, t := range r.Totals {
			out = append(out, t.Sessions)
		}
		return out
	}
	if got := sessions(week); fmt.Sprint(got) != "[1 0 0 0 1 1]" {
		t.Errorf("week sessions = %v, want [1 0 0 0 1 1]", got)
	}
	if week.Summary.LongestStreakBuckets != 2 || week.Summary.TrainingDays != 3 {
		t.Errorf("summary = %+v, want streak 2 and 3 training days", week.Summary)
	}

	month := f.history(db.ReportParams{From: day("2026-09-28"), To: day("2026-11-08"), Bucket: "month", TZ: tz})
	want := []db.ReportBucket{{Start: "2026-09-28", End: "2026-09-30"}, {Start: "2026-10-01", End: "2026-10-31"}, {Start: "2026-11-01", End: "2026-11-08"}}
	if fmt.Sprint(month.Buckets) != fmt.Sprint(want) {
		t.Fatalf("month buckets = %v, want %v", month.Buckets, want)
	}
	if got := sessions(month); fmt.Sprint(got) != "[1 0 2]" {
		t.Errorf("month sessions = %v, want [1 0 2]", got)
	}

	utc := f.history(db.ReportParams{From: day("2026-09-28"), To: day("2026-11-08"), Bucket: "month"})
	if got := sessions(utc); fmt.Sprint(got) != "[0 1 2]" {
		t.Errorf("UTC month sessions = %v, want [0 1 2]", got)
	}
}

func TestReportStore_History_WeekStartSunday(t *testing.T) {
	f := newReportFixture(t)
	f.log(reportLog{at: at("2026-10-10T12:00:00Z")}) // Saturday
	f.log(reportLog{at: at("2026-10-11T12:00:00Z")}) // Sunday

	sunday := f.history(db.ReportParams{From: day("2026-10-04"), To: day("2026-10-17"), WeekStart: "sunday"})
	want := []db.ReportBucket{{Start: "2026-10-04", End: "2026-10-10"}, {Start: "2026-10-11", End: "2026-10-17"}}
	if fmt.Sprint(sunday.Buckets) != fmt.Sprint(want) {
		t.Fatalf("buckets = %v, want %v", sunday.Buckets, want)
	}
	if sunday.Totals[0].Sessions != 1 || sunday.Totals[1].Sessions != 1 {
		t.Errorf("totals = %+v, want one session in each week", sunday.Totals)
	}

	monday := f.history(db.ReportParams{From: day("2026-10-04"), To: day("2026-10-17")})
	if got := bucketStarts(monday); fmt.Sprint(got) != "[2026-10-04 2026-10-05 2026-10-12]" {
		t.Fatalf("monday buckets = %v", got)
	}
	if monday.Totals[1].Sessions != 2 {
		t.Errorf("monday totals = %+v, want both sessions in the week of Oct 5", monday.Totals)
	}
}

func TestReportStore_History_ConvertsMixedUnitVolume(t *testing.T) {
	f := newReportFixture(t)
	logID := f.log(reportLog{at: at("2026-10-07T12:00:00Z")})
	f.sets(logID,
		reportSet{name: "Bench", weight: f64(100), unit: strPtr("lb"), reps: intPtr(10)},
		reportSet{name: "Bench", weight: f64(50), unit: strPtr("kg"), reps: intPtr(10)},
		reportSet{name: "Lunge", weight: f64(20), unit: strPtr("kg"), reps: intPtr(5), weightRight: f64(20), repsRight: intPtr(5)},
		reportSet{name: "Band Pull", weight: f64(30), reps: intPtr(15), band: true},
		reportSet{name: "Push-up", reps: intPtr(20)},
	)
	f.exec(`UPDATE set_logs SET weight_unit = NULL WHERE workout_log_id = $1 AND movement_name = 'Bench' AND weight = 100`, logID)

	params := db.ReportParams{From: day("2026-10-05"), To: day("2026-10-11"), Dimension: "exercise"}
	lb := f.history(params)
	// 100 lb × 10 (NULL unit reads as lb) + 50 kg × 10 + 20 kg × 5 per side.
	if got := lb.Summary.Volume; got != 2102.3+440.9 {
		t.Errorf("lb volume = %v, want %v", got, 2102.3+440.9)
	}
	series := seriesByKey(lb)
	if v := valueAt(t, series["name:bench"], "2026-10-05"); v.Volume != 2102.3 || v.Sets != 2 || v.Reps != 20 {
		t.Errorf("bench = %+v, want 2102.3 lb over 2 sets, 20 reps", v)
	}
	if v := valueAt(t, series["name:lunge"], "2026-10-05"); v.Reps != 10 || v.Volume != 440.9 {
		t.Errorf("lunge = %+v, want both sides' reps and volume", v)
	}
	for _, key := range []string{"name:band pull", "name:push-up"} {
		if v := valueAt(t, series[key], "2026-10-05"); v.Volume != 0 || v.Sets != 1 {
			t.Errorf("%s = %+v, want a set with no volume", key, v)
		}
	}

	params.Unit = "kg"
	kg := f.history(params)
	if got := kg.Summary.Volume; got != 953.6+200 {
		t.Errorf("kg volume = %v, want %v", got, 953.6+200)
	}
	if kg.Unit != "kg" {
		t.Errorf("unit = %s", kg.Unit)
	}
}

func TestReportStore_History_ExerciseDimensionUsesHistoryKey(t *testing.T) {
	f := newReportFixture(t)
	first := f.log(reportLog{at: at("2026-10-06T12:00:00Z")})
	f.sets(first, reportSet{name: "squat"}, reportSet{name: "Deadlift"})
	second := f.log(reportLog{at: at("2026-10-13T12:00:00Z")})
	f.sets(second, reportSet{name: " Squat "}, reportSet{name: "Squat"})

	r := f.history(db.ReportParams{From: day("2026-10-05"), To: day("2026-10-18"), Dimension: "exercise"})
	if len(r.Series) != 2 || r.Series[0].Key != "name:squat" || r.Series[1].Key != "name:deadlift" {
		t.Fatalf("series = %+v, want squat (3 sets) before deadlift (1)", r.Series)
	}
	squat := r.Series[0]
	if squat.Name != "Squat" {
		t.Errorf("name = %q, want the latest resolved name", squat.Name)
	}
	if v := valueAt(t, squat, "2026-10-12"); v.Sessions != 1 || v.Sets != 2 {
		t.Errorf("second week = %+v", v)
	}
	if r.Totals[0].Distinct != 2 || r.Totals[1].Distinct != 1 {
		t.Errorf("distinct = %d, %d; want 2, 1", r.Totals[0].Distinct, r.Totals[1].Distinct)
	}
}

func TestReportStore_History_MovementDimension(t *testing.T) {
	f := newReportFixture(t)
	hinge := f.movement("Hinge")
	squat := f.movement("Squat")
	rdl := f.id(`INSERT INTO exercises (name, movement_id) VALUES ('Report RDL', $1) RETURNING id`, hinge)
	f.cleanup(`DELETE FROM exercises WHERE id = $1`, rdl)
	workoutID := f.id(`INSERT INTO workouts (name, created_by) VALUES ('Legs', $1) RETURNING id`, f.userID)
	f.cleanup(`DELETE FROM workouts WHERE id = $1`, workoutID)
	section := f.id(`INSERT INTO workout_sections (workout_id, name, sort_order) VALUES ($1, 'Main', 0) RETURNING id`, workoutID)
	slot := f.id(`INSERT INTO workout_exercises (workout_id, section_id, movement_id, movement_name) VALUES ($1, $2, $3, 'Squat slot') RETURNING id`,
		workoutID, section, squat)

	logID := f.log(reportLog{at: at("2026-10-07T12:00:00Z"), workoutID: &workoutID})
	f.sets(logID,
		reportSet{exerciseID: &slot},                         // the slot's movement
		reportSet{exerciseID: &slot, chosenExerciseID: &rdl}, // the chosen exercise wins
		reportSet{exerciseID: &slot, chosenExerciseID: &rdl},
		reportSet{name: "Free curl"}, // no movement
	)

	r := f.history(db.ReportParams{From: day("2026-10-05"), To: day("2026-10-11"), Dimension: "movement"})
	series := seriesByKey(r)
	if s := series["movement:"+hinge]; len(s.Values) != 1 || s.Values[0].Sets != 2 || s.Values[0].Sessions != 1 {
		t.Errorf("hinge = %+v, want 2 sets", s)
	}
	if s := series["movement:"+squat]; len(s.Values) != 1 || s.Values[0].Sets != 1 {
		t.Errorf("squat = %+v, want 1 set", s)
	}
	if s := series["movement:none"]; s.Name != "Unlinked" || s.Values[0].Sets != 1 {
		t.Errorf("unlinked = %+v", s)
	}
	if len(r.Series) != 3 || r.Totals[0].Distinct != 3 || r.Totals[0].Sets != 4 {
		t.Errorf("series = %d, totals = %+v", len(r.Series), r.Totals)
	}
}

func TestReportStore_History_BodyAreaCountsATwoGroupMovementInBoth(t *testing.T) {
	f := newReportFixture(t)
	chest, arms := "Chest "+uuid.NewString()[:8], "Arms "+uuid.NewString()[:8]
	dip := f.movement("Dip")
	f.muscle(dip, chest)
	f.muscle(dip, arms)
	f.muscle(dip, arms) // two primary muscles in one group still count once
	dipEx := f.id(`INSERT INTO exercises (name, movement_id) VALUES ('Report Dip', $1) RETURNING id`, dip)
	f.cleanup(`DELETE FROM exercises WHERE id = $1`, dipEx)

	logID := f.log(reportLog{at: at("2026-10-07T12:00:00Z")})
	f.sets(logID,
		reportSet{chosenExerciseID: &dipEx, reps: intPtr(10)},
		reportSet{chosenExerciseID: &dipEx, reps: intPtr(8)},
		reportSet{name: "Mystery", reps: intPtr(5)},
	)

	r := f.history(db.ReportParams{From: day("2026-10-05"), To: day("2026-10-11"), Dimension: "body_area"})
	series := seriesByKey(r)
	for _, group := range []string{chest, arms} {
		s := series["area:"+group]
		if s.Name != group || s.Values[0].Sets != 2 || s.Values[0].Reps != 18 || s.Values[0].Sessions != 1 {
			t.Errorf("%s = %+v, want both dip sets", group, s)
		}
	}
	if s := series["area:none"]; s.Name != "Unlinked" || s.Values[0].Sets != 1 {
		t.Errorf("unlinked = %+v", s)
	}
	if r.Totals[0].Sets != 3 || r.Totals[0].Distinct != 3 {
		t.Errorf("totals = %+v, want each set once and 3 areas", r.Totals[0])
	}
	if r.Notes != db.ReportBodyAreaNote {
		t.Errorf("notes = %q", r.Notes)
	}
}

func TestReportStore_History_WorkoutDimensionCollapsesVersions(t *testing.T) {
	f := newReportFixture(t)
	v1 := f.id(`INSERT INTO workouts (name, created_by) VALUES ('Push', $1) RETURNING id`, f.userID)
	root := f.id(`SELECT root_id FROM workouts WHERE id = $1`, v1)
	v2 := f.id(`INSERT INTO workouts (name, created_by, root_id, version) VALUES ('Push Day', $1, $2, 2) RETURNING id`, f.userID, root)
	f.cleanup(`DELETE FROM workouts WHERE id = ANY($1)`, []string{v1, v2})

	f.sets(f.log(reportLog{at: at("2026-10-06T12:00:00Z"), workoutID: &v1, duration: 600}), reportSet{name: "Bench"})
	f.sets(f.log(reportLog{at: at("2026-10-08T12:00:00Z"), workoutID: &v2, duration: 900}), reportSet{name: "Bench"}, reportSet{name: "Bench"})
	f.log(reportLog{at: at("2026-10-09T12:00:00Z"), duration: 300})

	r := f.history(db.ReportParams{From: day("2026-10-05"), To: day("2026-10-11"), Dimension: "workout"})
	series := seriesByKey(r)
	push := series["workout:"+root]
	if push.Name != "Push Day" {
		t.Errorf("name = %q, want the latest version's", push.Name)
	}
	if v := push.Values[0]; v.Sessions != 2 || v.Sets != 3 || v.DurationSeconds != 1500 {
		t.Errorf("push = %+v, want both versions' sessions, sets and time", v)
	}
	if free := series["workout:free"]; free.Name != "Free-form" || free.Values[0].Sessions != 1 || free.Values[0].Sets != 0 {
		t.Errorf("free = %+v, want the set-less free-form session", free)
	}
	if r.Totals[0].Sessions != 3 || r.Totals[0].DurationSeconds != 1800 {
		t.Errorf("totals = %+v", r.Totals[0])
	}
}

func TestReportStore_History_GymDimension(t *testing.T) {
	f := newReportFixture(t)
	gym := f.id(`INSERT INTO gyms (name, catalog_status) VALUES ('Report Gym', 'approved') RETURNING id`)
	f.cleanup(`DELETE FROM gyms WHERE id = $1`, gym)
	f.log(reportLog{at: at("2026-10-06T12:00:00Z"), gymID: &gym})
	f.log(reportLog{at: at("2026-10-07T12:00:00Z"), gymID: &gym})
	f.log(reportLog{at: at("2026-10-08T12:00:00Z")})

	r := f.history(db.ReportParams{From: day("2026-10-05"), To: day("2026-10-11"), Dimension: "gym"})
	series := seriesByKey(r)
	if s := series["gym:"+gym]; s.Name != "Report Gym" || s.Values[0].Sessions != 2 {
		t.Errorf("gym = %+v", s)
	}
	if s := series["gym:none"]; s.Name != "No gym" || s.Values[0].Sessions != 1 {
		t.Errorf("none = %+v", s)
	}
}

func TestReportStore_History_CapsSeriesAt25BySets(t *testing.T) {
	f := newReportFixture(t)
	logID := f.log(reportLog{at: at("2026-10-07T12:00:00Z")})
	var sets []reportSet
	for i := range 30 {
		for range i/10 + 1 { // exercises 20–29 have 3 sets, 10–19 two, 0–9 one
			sets = append(sets, reportSet{name: fmt.Sprintf("Exercise %02d", i)})
		}
	}
	f.sets(logID, sets...)

	r := f.history(db.ReportParams{From: day("2026-10-05"), To: day("2026-10-11"), Dimension: "exercise"})
	if len(r.Series) != db.ReportMaxSeries {
		t.Fatalf("series = %d, want %d", len(r.Series), db.ReportMaxSeries)
	}
	if r.Series[0].Key != "name:exercise 20" || r.Series[24].Key != "name:exercise 04" {
		t.Errorf("series run %s … %s, want most sets first, ties by key", r.Series[0].Key, r.Series[24].Key)
	}
	if r.Totals[0].Distinct != 30 || r.Totals[0].Sets != 60 {
		t.Errorf("totals = %+v, want every series counted", r.Totals[0])
	}
}

func TestReportStore_History_Previous(t *testing.T) {
	f := newReportFixture(t)
	f.sets(f.log(reportLog{at: at("2026-10-14T12:00:00Z"), duration: 600}), reportSet{name: "Row", reps: intPtr(10)})

	start := f.history(db.ReportParams{From: day("2026-10-12"), To: day("2026-10-18")})
	if start.Summary.Previous != (db.ReportMetrics{}) {
		t.Errorf("previous at the start of history = %+v, want zeros", start.Summary.Previous)
	}

	f.sets(f.log(reportLog{at: at("2026-10-05T12:00:00Z"), duration: 900}), reportSet{name: "Row", reps: intPtr(8)})
	f.log(reportLog{at: at("2026-10-04T12:00:00Z")}) // before the previous period

	r := f.history(db.ReportParams{From: day("2026-10-12"), To: day("2026-10-18")})
	want := db.ReportMetrics{Sessions: 1, Sets: 1, Reps: 8, DurationSeconds: 900}
	if r.Summary.Previous != want {
		t.Errorf("previous = %+v, want %+v", r.Summary.Previous, want)
	}
	if r.Summary.Sessions != 1 || r.Summary.Reps != 10 {
		t.Errorf("summary = %+v", r.Summary)
	}
}

func TestReportStore_History_SummaryAveragesAndAdherence(t *testing.T) {
	f := newReportFixture(t)
	scheduled := func(date string) string {
		return f.id(`INSERT INTO scheduled_workouts (user_id, date) VALUES ($1, $2) RETURNING id`, f.userID, date)
	}
	done := scheduled("2026-10-06")
	scheduled("2026-10-08")
	scheduled("2026-10-20") // outside the range

	f.log(reportLog{at: at("2026-10-06T08:00:00Z"), scheduledID: &done, rpe: intPtr(8), sleep: intPtr(4), soreness: intPtr(2), energy: intPtr(5)})
	f.log(reportLog{at: at("2026-10-06T18:00:00Z"), rpe: intPtr(7), sleep: intPtr(3)})
	f.log(reportLog{at: at("2026-10-09T12:00:00Z")})

	s := f.history(db.ReportParams{From: day("2026-10-05"), To: day("2026-10-11"), Bucket: "day"}).Summary
	if s.Sessions != 3 || s.TrainingDays != 2 || s.LongestStreakBuckets != 1 {
		t.Errorf("sessions %d, training days %d, streak %d; want 3, 2, 1", s.Sessions, s.TrainingDays, s.LongestStreakBuckets)
	}
	if s.AvgSessionRPE == nil || *s.AvgSessionRPE != 7.5 || s.SessionRPECount != 2 {
		t.Errorf("rpe = %v over %d, want 7.5 over 2", s.AvgSessionRPE, s.SessionRPECount)
	}
	if s.AvgReadiness.Sleep == nil || *s.AvgReadiness.Sleep != 3.5 || s.ReadinessCounts.Sleep != 2 ||
		s.AvgReadiness.Soreness == nil || *s.AvgReadiness.Soreness != 2 || s.ReadinessCounts.Soreness != 1 ||
		s.AvgReadiness.Energy == nil || *s.AvgReadiness.Energy != 5 || s.ReadinessCounts.Energy != 1 {
		t.Errorf("readiness = %+v / %+v", s.AvgReadiness, s.ReadinessCounts)
	}
	if s.Scheduled != 2 || s.CompletedScheduled != 1 {
		t.Errorf("scheduled %d, completed %d; want 2, 1", s.Scheduled, s.CompletedScheduled)
	}
}

func TestReportStore_History_IgnoresOtherUsers(t *testing.T) {
	f := newReportFixture(t)
	other := testutil.User(t, f.pool)
	f.cleanup(`DELETE FROM users WHERE id = $1`, other)
	f.cleanup(`DELETE FROM workout_logs WHERE created_by = $1`, other)
	f.sets(f.log(reportLog{at: at("2026-10-07T12:00:00Z"), userID: other}), reportSet{name: "Bench"})
	f.exec(`INSERT INTO scheduled_workouts (user_id, date) VALUES ($1, '2026-10-07')`, other)

	r := f.history(db.ReportParams{From: day("2026-10-05"), To: day("2026-10-11")})
	if r.Summary.Sessions != 0 || r.Summary.Sets != 0 || r.Summary.Scheduled != 0 {
		t.Errorf("summary = %+v, want nothing from another user", r.Summary)
	}
}

func TestReportStore_History_RejectsInvalidParams(t *testing.T) {
	f := newReportFixture(t)
	cases := map[string]db.ReportParams{
		"unknown tz":        {TZ: "Mars/Olympus_Mons"},
		"tz abbreviation":   {TZ: "PST"},
		"bad bucket":        {Bucket: "year"},
		"bad dimension":     {Dimension: "muscle"},
		"bad week_start":    {WeekStart: "friday"},
		"bad unit":          {Unit: "stone"},
		"from after to":     {From: day("2026-10-12"), To: day("2026-10-11")},
		"over two years":    {From: day("2024-10-11"), To: day("2026-10-12")},
		"day over 400 days": {From: day("2025-08-31"), To: day("2026-10-05"), Bucket: "day"},
	}
	for name, p := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := f.store.History(f.ctx, f.userID, p); !errors.Is(err, db.ErrInvalidReportParams) {
				t.Errorf("History(%+v) = %v, want ErrInvalidReportParams", p, err)
			}
		})
	}

	for name, p := range map[string]db.ReportParams{
		"exactly two years": {From: day("2024-10-12"), To: day("2026-10-12"), Bucket: "month"},
		"400 days by day":   {From: day("2025-09-01"), To: day("2026-10-05"), Bucket: "day"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := f.store.History(f.ctx, f.userID, p); err != nil {
				t.Errorf("History(%+v) = %v, want it accepted", p, err)
			}
		})
	}
}

func TestReportStore_Sets(t *testing.T) {
	f := newReportFixture(t)
	f.sets(f.log(reportLog{at: at("2026-10-07T12:00:00Z")}), reportSet{name: "Bench", weight: f64(50), unit: strPtr("kg"), reps: intPtr(5)})
	f.sets(f.log(reportLog{at: at("2026-10-12T12:00:00Z")}), reportSet{name: "Outside the range"})

	// The report-only parameters don't apply to the export.
	export, err := f.store.Sets(f.ctx, f.userID, db.ReportParams{From: day("2026-10-05"), To: day("2026-10-11"), Bucket: "year", Unit: "lb"})
	if err != nil {
		t.Fatalf("Sets: %v", err)
	}
	var got []db.ReportSet
	if err := export.Each(func(s db.ReportSet) error { got = append(got, s); return nil }); err != nil {
		t.Fatalf("Each: %v", err)
	}
	if export.From != "2026-10-05" || export.To != "2026-10-11" || export.Unit != "lb" {
		t.Errorf("export = %+v", export)
	}
	if len(got) != 1 || got[0].Exercise != "Bench" || got[0].LocalDate != "2026-10-07" || got[0].Weight == nil || *got[0].Weight != 110.23 {
		t.Errorf("sets = %+v, want the one bench set at 110.23 lb", got)
	}

	for _, p := range []db.ReportParams{{TZ: "Nowhere/Land"}, {Unit: "stone"}, {From: day("2024-01-01"), To: day("2026-10-01")}} {
		if _, err := f.store.Sets(f.ctx, f.userID, p); !errors.Is(err, db.ErrInvalidReportParams) {
			t.Errorf("Sets(%+v) = %v, want ErrInvalidReportParams", p, err)
		}
	}
}
