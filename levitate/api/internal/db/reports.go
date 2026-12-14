package db

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// History report limits (ADR 047). Exceeding a range limit is a 400, never a
// silent clamp.
const (
	ReportMaxRangeYears = 2
	ReportMaxDayBuckets = 400
	ReportMaxSeries     = 25
)

// ReportBodyAreaNote is returned with every body_area report.
const ReportBodyAreaNote = "A set whose movement has primary muscles in more than one body area counts once in each, so the series can add up to more than the totals."

var ErrInvalidReportParams = errors.New("invalid report parameters")

// ReportParams selects a history report. Empty strings and zero dates take the
// ADR defaults; From and To are inclusive local dates in TZ.
type ReportParams struct {
	From      time.Time
	To        time.Time
	Bucket    string
	Dimension string
	TZ        string
	WeekStart string
	Unit      string
}

type ReportBucket struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// ReportMetrics are the counts every series value, total and summary carries.
// Volume is in the report's unit and DistanceM in metres.
type ReportMetrics struct {
	Sessions        int     `json:"sessions"`
	Sets            int     `json:"sets"`
	Reps            int     `json:"reps"`
	Volume          float64 `json:"volume"`
	DurationSeconds int     `json:"duration_seconds"`
	DistanceM       float64 `json:"distance_m"`
}

func (m *ReportMetrics) add(o ReportMetrics) {
	m.Sessions += o.Sessions
	m.Sets += o.Sets
	m.Reps += o.Reps
	m.Volume += o.Volume
	m.DurationSeconds += o.DurationSeconds
	m.DistanceM += o.DistanceM
}

func (m *ReportMetrics) round() {
	m.Volume = math.Round(m.Volume*10) / 10
	m.DistanceM = math.Round(m.DistanceM*10) / 10
}

type ReportValue struct {
	Bucket string `json:"bucket"`
	ReportMetrics
}

type ReportSeries struct {
	Key    string        `json:"key"`
	Name   string        `json:"name"`
	Values []ReportValue `json:"values"`
}

// ReportTotal is one bucket's totals; Distinct counts the series keys in it.
type ReportTotal struct {
	Bucket string `json:"bucket"`
	ReportMetrics
	Distinct int `json:"distinct"`
}

type ReportReadiness struct {
	Sleep    *float64 `json:"sleep"`
	Soreness *float64 `json:"soreness"`
	Energy   *float64 `json:"energy"`
}

type ReportReadinessCounts struct {
	Sleep    int `json:"sleep"`
	Soreness int `json:"soreness"`
	Energy   int `json:"energy"`
}

// ReportSummary covers the whole range. Averages are over the sessions that
// recorded the input, and are null when none did; the counts say how many.
type ReportSummary struct {
	ReportMetrics
	TrainingDays         int                   `json:"training_days"`
	LongestStreakBuckets int                   `json:"longest_streak_buckets"`
	AvgSessionRPE        *float64              `json:"avg_session_rpe"`
	SessionRPECount      int                   `json:"session_rpe_count"`
	AvgReadiness         ReportReadiness       `json:"avg_readiness"`
	ReadinessCounts      ReportReadinessCounts `json:"readiness_counts"`
	Scheduled            int                   `json:"scheduled"`
	CompletedScheduled   int                   `json:"completed_scheduled"`
	Previous             ReportMetrics         `json:"previous"`
}

type HistoryReport struct {
	From      string         `json:"from"`
	To        string         `json:"to"`
	Bucket    string         `json:"bucket"`
	Dimension string         `json:"dimension"`
	TZ        string         `json:"tz"`
	WeekStart string         `json:"week_start"`
	Unit      string         `json:"unit"`
	Notes     string         `json:"notes,omitempty"`
	Buckets   []ReportBucket `json:"buckets"`
	Series    []ReportSeries `json:"series"`
	Totals    []ReportTotal  `json:"totals"`
	Summary   ReportSummary  `json:"summary"`
}

type ReportStore struct {
	pool *pgxpool.Pool
}

func NewReportStore(pool *pgxpool.Pool) *ReportStore {
	return &ReportStore{pool: pool}
}

// reportBucketSQL truncates the date expression col to the start of its bucket.
// bucket is the placeholder for day|week|month and shift for the week-start
// offset: 0 for Monday (date_trunc's ISO week), 1 for Sunday.
func reportBucketSQL(col, bucket, shift string) string {
	return fmt.Sprintf(`CASE %[2]s::text
	    WHEN 'day' THEN %[1]s
	    WHEN 'week' THEN (date_trunc('week', (%[1]s + %[3]s::int)::timestamp) - make_interval(days => %[3]s::int))::date
	    ELSE date_trunc('month', (%[1]s)::timestamp)::date END`, col, bucket, shift)
}

// reportLogsCTE selects the user's logs in the range by local date, each with
// its local date and its bucket, clipped to the range start. Parameters: $1
// user, $2 tz, $3 from, $4 to, $5 bucket, $6 week-start shift.
var reportLogsCTE = `report_logs AS (
    SELECT wl.*, (wl.date AT TIME ZONE $2::text)::date AS local_date
    FROM workout_logs wl
    WHERE wl.created_by = $1
      AND wl.date >= $3::date::timestamp AT TIME ZONE $2::text
      AND wl.date < ($4::date + 1)::timestamp AT TIME ZONE $2::text
), bucketed_logs AS (
    SELECT rl.*, GREATEST($3::date, ` + reportBucketSQL("rl.local_date", "$5", "$6") + `) AS bucket
    FROM report_logs rl
)`

// Per-set metrics over set_logs sl; $7 is the volume unit. Both sides of a
// unilateral set count. Band sets and sets with no weight add no volume, and a
// NULL weight_unit is the column default, lb.
const (
	reportRepsSQL   = `COALESCE(sl.reps, 0) + COALESCE(sl.reps_right, 0)`
	reportVolumeSQL = `CASE WHEN sl.band_brand IS NOT NULL OR sl.band_color IS NOT NULL THEN 0
	    ELSE (COALESCE(sl.weight, 0) * COALESCE(sl.reps, 0) + COALESCE(sl.weight_right, sl.weight, 0) * COALESCE(sl.reps_right, 0))
	       * CASE WHEN COALESCE(sl.weight_unit, 'lb') = $7::text THEN 1
	              WHEN $7::text = 'kg' THEN 0.45359237
	              ELSE 1 / 0.45359237 END END`
	reportDurationSQL = `COALESCE(sl.duration_seconds, 0) + COALESCE(sl.duration_seconds_right, 0)`
	reportDistanceSQL = `(COALESCE(sl.distance, 0) + COALESCE(sl.distance_right, 0))
	    * CASE sl.distance_unit WHEN 'km' THEN 1000 WHEN 'miles' THEN 1609.344 WHEN 'mi' THEN 1609.344 ELSE 1 END`
)

// reportDimension says how a dimension keys and names its series. A log-level
// dimension keys whole sessions (bucketed_logs bl), so its duration is session
// time; a set-level one keys sets (set_logs sl, workout_exercises we), so its
// duration is time under the sets.
type reportDimension struct {
	logLevel bool
	joins    string
	key      string
	name     string
}

const reportMovementIDSQL = `COALESCE(ce.movement_id, we.movement_id)`

var reportDimensions = map[string]reportDimension{
	"session": {logLevel: true, key: `'all'`, name: `'Sessions'`},
	"workout": {
		logLevel: true,
		joins: `LEFT JOIN workouts w ON w.id = bl.workout_id
		LEFT JOIN LATERAL (
		    SELECT lw.name FROM workouts lw WHERE lw.root_id = w.root_id ORDER BY lw.version DESC LIMIT 1
		) latest ON true`,
		key:  `COALESCE('workout:' || w.root_id::text, 'workout:free')`,
		name: `COALESCE(latest.name, 'Free-form')`,
	},
	"gym": {
		logLevel: true,
		joins:    `LEFT JOIN gyms g ON g.id = bl.gym_id`,
		key:      `COALESCE('gym:' || g.id::text, 'gym:none')`,
		name:     `COALESCE(g.name, 'No gym')`,
	},
	"exercise": {key: historyKeySQL, name: movementNameSQL},
	"movement": {
		joins: `LEFT JOIN exercises ce ON ce.id = sl.chosen_exercise_id
		LEFT JOIN movements mv ON mv.id = ` + reportMovementIDSQL,
		key:  `COALESCE('movement:' || mv.id::text, 'movement:none')`,
		name: `COALESCE(mv.name, 'Unlinked')`,
	},
	"body_area": {
		joins: `LEFT JOIN exercises ce ON ce.id = sl.chosen_exercise_id
		LEFT JOIN LATERAL (
		    SELECT DISTINCT mu.muscle_group
		    FROM movement_muscles mm JOIN muscles mu ON mu.id = mm.muscle_id
		    WHERE mm.movement_id = ` + reportMovementIDSQL + ` AND mm.is_primary AND mu.muscle_group <> ''
		) area ON true`,
		key:  `COALESCE('area:' || area.muscle_group, 'area:none')`,
		name: `COALESCE(area.muscle_group, 'Unlinked')`,
	},
}

func (d reportDimension) query() string {
	if d.logLevel {
		return `WITH ` + reportLogsCTE + `
		SELECT bl.bucket::text, ` + d.key + `, ` + d.name + `,
		       COUNT(*), SUM(s.sets), SUM(s.reps), SUM(s.volume)::float8,
		       SUM(bl.duration_seconds), SUM(s.distance_m)::float8
		FROM bucketed_logs bl
		CROSS JOIN LATERAL (
		    SELECT COUNT(sl.id) AS sets,
		           COALESCE(SUM(` + reportRepsSQL + `), 0) AS reps,
		           COALESCE(SUM(` + reportVolumeSQL + `), 0) AS volume,
		           COALESCE(SUM(` + reportDistanceSQL + `), 0) AS distance_m
		    FROM set_logs sl WHERE sl.workout_log_id = bl.id
		) s
		` + d.joins + `
		GROUP BY 1, 2, 3`
	}
	return `WITH ` + reportLogsCTE + `
		SELECT bl.bucket::text, ` + d.key + ` AS series_key,
		       (array_agg(` + d.name + ` ORDER BY bl.date DESC))[1],
		       COUNT(DISTINCT bl.id), COUNT(*), SUM(` + reportRepsSQL + `),
		       SUM(` + reportVolumeSQL + `)::float8,
		       SUM(` + reportDurationSQL + `), SUM(` + reportDistanceSQL + `)::float8
		FROM bucketed_logs bl
		JOIN set_logs sl ON sl.workout_log_id = bl.id
		LEFT JOIN workout_exercises we ON we.id = sl.exercise_id
		` + d.joins + `
		GROUP BY 1, 2`
}

type reportRow struct {
	bucket string
	key    *string
	name   string
	ReportMetrics
}

// reportRange is a validated range and its bucketing.
type reportRange struct {
	userID, tz, from, to, bucket, unit string
	shift                              int
}

func (r reportRange) args() []any {
	return []any{r.userID, r.tz, r.from, r.to, r.bucket, r.shift, r.unit}
}

func (s *ReportStore) rows(ctx context.Context, r reportRange, dim reportDimension) ([]reportRow, error) {
	rows, err := s.pool.Query(ctx, dim.query(), r.args()...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (reportRow, error) {
		var rr reportRow
		err := row.Scan(&rr.bucket, &rr.key, &rr.name, &rr.Sessions, &rr.Sets, &rr.Reps, &rr.Volume,
			&rr.DurationSeconds, &rr.DistanceM)
		return rr, err
	})
}

// resolveReportParams applies the defaults and validates p, returning the
// week-start shift and the range length in days.
func (s *ReportStore) resolveReportParams(ctx context.Context, p ReportParams) (ReportParams, int, int, error) {
	p = withReportDefaults(p)
	if _, ok := reportDimensions[p.Dimension]; !ok {
		return p, 0, 0, fmt.Errorf("%w: dimension must be session, workout, exercise, movement, body_area or gym", ErrInvalidReportParams)
	}
	if p.Bucket != "day" && p.Bucket != "week" && p.Bucket != "month" {
		return p, 0, 0, fmt.Errorf("%w: bucket must be day, week or month", ErrInvalidReportParams)
	}
	if p.WeekStart != "monday" && p.WeekStart != "sunday" {
		return p, 0, 0, fmt.Errorf("%w: week_start must be monday or sunday", ErrInvalidReportParams)
	}
	if p.Unit != "lb" && p.Unit != "kg" {
		return p, 0, 0, fmt.Errorf("%w: unit must be lb or kg", ErrInvalidReportParams)
	}
	shift := 0
	if p.WeekStart == "sunday" {
		shift = 1
	}

	// Postgres does the zone arithmetic, so the zone must be one it names.
	var today, weekStart time.Time
	err := s.pool.QueryRow(ctx,
		`SELECT today, (date_trunc('week', (today + $2::int)::timestamp) - make_interval(days => $2::int))::date
		 FROM (SELECT (now() AT TIME ZONE name)::date AS today FROM pg_timezone_names WHERE name = $1) t`,
		p.TZ, shift,
	).Scan(&today, &weekStart)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, 0, 0, fmt.Errorf("%w: tz must be an IANA time zone name", ErrInvalidReportParams)
	}
	if err != nil {
		return p, 0, 0, err
	}
	if p.To.IsZero() {
		p.To = today
	}
	if p.From.IsZero() {
		p.From = weekStart.AddDate(0, 0, -28)
	}
	if p.From.After(p.To) {
		return p, 0, 0, fmt.Errorf("%w: from must not be after to", ErrInvalidReportParams)
	}
	if p.To.After(p.From.AddDate(ReportMaxRangeYears, 0, 0)) {
		return p, 0, 0, fmt.Errorf("%w: the range may span at most %d years", ErrInvalidReportParams, ReportMaxRangeYears)
	}
	days := int(p.To.Sub(p.From).Hours()/24) + 1
	if p.Bucket == "day" && days > ReportMaxDayBuckets {
		return p, 0, 0, fmt.Errorf("%w: a day bucket may span at most %d days", ErrInvalidReportParams, ReportMaxDayBuckets)
	}

	return p, shift, days, nil
}

// History returns the report ADR 047 describes for userID's logs. Invalid
// parameters wrap ErrInvalidReportParams.
func (s *ReportStore) History(ctx context.Context, userID string, p ReportParams) (*HistoryReport, error) {
	p, shift, days, err := s.resolveReportParams(ctx, p)
	if err != nil {
		return nil, err
	}
	dim := reportDimensions[p.Dimension]

	r := reportRange{userID: userID, tz: p.TZ, from: p.From.Format(time.DateOnly), to: p.To.Format(time.DateOnly),
		bucket: p.Bucket, unit: p.Unit, shift: shift}
	report := &HistoryReport{From: r.from, To: r.to, Bucket: p.Bucket, Dimension: p.Dimension, TZ: p.TZ,
		WeekStart: p.WeekStart, Unit: p.Unit}
	if p.Dimension == "body_area" {
		report.Notes = ReportBodyAreaNote
	}

	if report.Buckets, err = s.buckets(ctx, r); err != nil {
		return nil, err
	}
	totals, err := s.rows(ctx, r, reportDimensions["session"])
	if err != nil {
		return nil, err
	}
	series := totals
	if p.Dimension != "session" {
		if series, err = s.rows(ctx, r, dim); err != nil {
			return nil, err
		}
	}
	report.Series, report.Totals = assembleReport(report.Buckets, totals, series, p.Dimension == "session")

	streak := 0
	for _, t := range report.Totals {
		report.Summary.add(t.ReportMetrics)
		if t.Sessions == 0 {
			streak = 0
			continue
		}
		streak++
		report.Summary.LongestStreakBuckets = max(report.Summary.LongestStreakBuckets, streak)
	}
	report.Summary.round()

	if err := s.summarize(ctx, r, &report.Summary); err != nil {
		return nil, err
	}

	prev := r
	prev.to = p.From.AddDate(0, 0, -1).Format(time.DateOnly)
	prev.from = p.From.AddDate(0, 0, -days).Format(time.DateOnly)
	prevRows, err := s.rows(ctx, prev, reportDimensions["session"])
	if err != nil {
		return nil, err
	}
	for _, row := range prevRows {
		report.Summary.Previous.add(row.ReportMetrics)
	}
	report.Summary.Previous.round()
	return report, nil
}

func withReportDefaults(p ReportParams) ReportParams {
	if p.Bucket == "" {
		p.Bucket = "week"
	}
	if p.Dimension == "" {
		p.Dimension = "session"
	}
	if p.TZ == "" {
		p.TZ = "UTC"
	}
	if p.WeekStart == "" {
		p.WeekStart = "monday"
	}
	if p.Unit == "" {
		p.Unit = "lb"
	}
	return p
}

// buckets lists every bucket in the range, empty or not, clipped to it.
func (s *ReportStore) buckets(ctx context.Context, r reportRange) ([]ReportBucket, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT GREATEST(gs::date, $1::date)::text,
		        LEAST((gs + ('1 ' || $3::text)::interval - interval '1 day')::date, $2::date)::text
		 FROM generate_series((`+reportBucketSQL("$1::date", "$3", "$4")+`)::timestamp, $2::date::timestamp, ('1 ' || $3::text)::interval) gs
		 ORDER BY gs`,
		r.from, r.to, r.bucket, r.shift,
	)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ReportBucket, error) {
		var b ReportBucket
		err := row.Scan(&b.Start, &b.End)
		return b, err
	})
}

// assembleReport fills every bucket of every series and of the totals, counts
// each bucket's distinct series, and keeps the ReportMaxSeries series with the
// most sets.
func assembleReport(buckets []ReportBucket, totalRows, seriesRows []reportRow, sessionDimension bool) ([]ReportSeries, []ReportTotal) {
	type acc struct {
		key, name string
		sets      int
		byBucket  map[string]ReportMetrics
	}
	byKey := map[string]*acc{}
	distinct := map[string]int{}
	for _, row := range seriesRows {
		if row.key == nil {
			continue
		}
		a, ok := byKey[*row.key]
		if !ok {
			a = &acc{key: *row.key, byBucket: map[string]ReportMetrics{}}
			byKey[*row.key] = a
		}
		// Rows arrive in no particular order; the latest bucket's name wins.
		if latest := latestBucket(a.byBucket); latest == "" || row.bucket >= latest {
			a.name = row.name
		}
		a.byBucket[row.bucket] = row.ReportMetrics
		a.sets += row.Sets
		distinct[row.bucket]++
	}
	if sessionDimension && len(byKey) == 0 {
		byKey["all"] = &acc{key: "all", name: "Sessions", byBucket: map[string]ReportMetrics{}}
	}

	accs := make([]*acc, 0, len(byKey))
	for _, a := range byKey {
		accs = append(accs, a)
	}
	sort.Slice(accs, func(i, j int) bool {
		if accs[i].sets != accs[j].sets {
			return accs[i].sets > accs[j].sets
		}
		return accs[i].key < accs[j].key
	})
	if len(accs) > ReportMaxSeries {
		accs = accs[:ReportMaxSeries]
	}

	series := make([]ReportSeries, 0, len(accs))
	for _, a := range accs {
		values := make([]ReportValue, 0, len(buckets))
		for _, b := range buckets {
			m := a.byBucket[b.Start]
			m.round()
			values = append(values, ReportValue{Bucket: b.Start, ReportMetrics: m})
		}
		series = append(series, ReportSeries{Key: a.key, Name: a.name, Values: values})
	}

	totalsByBucket := map[string]ReportMetrics{}
	for _, row := range totalRows {
		totalsByBucket[row.bucket] = row.ReportMetrics
	}
	totals := make([]ReportTotal, 0, len(buckets))
	for _, b := range buckets {
		m := totalsByBucket[b.Start]
		m.round()
		totals = append(totals, ReportTotal{Bucket: b.Start, ReportMetrics: m, Distinct: distinct[b.Start]})
	}
	return series, totals
}

func latestBucket(byBucket map[string]ReportMetrics) string {
	latest := ""
	for b := range byBucket {
		latest = max(latest, b)
	}
	return latest
}

// summarize fills the summary fields that are not sums of the totals.
func (s *ReportStore) summarize(ctx context.Context, r reportRange, sum *ReportSummary) error {
	err := s.pool.QueryRow(ctx,
		`WITH `+reportLogsCTE+`
		 SELECT COUNT(DISTINCT local_date),
		        AVG(session_rpe)::float8, COUNT(session_rpe),
		        AVG(readiness_sleep)::float8, COUNT(readiness_sleep),
		        AVG(readiness_soreness)::float8, COUNT(readiness_soreness),
		        AVG(readiness_energy)::float8, COUNT(readiness_energy)
		 FROM bucketed_logs`,
		r.userID, r.tz, r.from, r.to, r.bucket, r.shift,
	).Scan(&sum.TrainingDays,
		&sum.AvgSessionRPE, &sum.SessionRPECount,
		&sum.AvgReadiness.Sleep, &sum.ReadinessCounts.Sleep,
		&sum.AvgReadiness.Soreness, &sum.ReadinessCounts.Soreness,
		&sum.AvgReadiness.Energy, &sum.ReadinessCounts.Energy)
	if err != nil {
		return err
	}
	for _, avg := range []*float64{sum.AvgSessionRPE, sum.AvgReadiness.Sleep, sum.AvgReadiness.Soreness, sum.AvgReadiness.Energy} {
		if avg != nil {
			*avg = math.Round(*avg*100) / 100
		}
	}
	return s.pool.QueryRow(ctx,
		`SELECT COUNT(*),
		        COUNT(*) FILTER (WHERE EXISTS (
		            SELECT 1 FROM workout_logs wl WHERE wl.scheduled_workout_id = sw.id AND wl.created_by = $1))
		 FROM scheduled_workouts sw
		 WHERE sw.user_id = $1 AND sw.date BETWEEN $2::date AND $3::date`,
		r.userID, r.from, r.to,
	).Scan(&sum.Scheduled, &sum.CompletedScheduled)
}

// ReportSet is one logged set in the raw export. Weights are in the export's
// unit and distances in metres; the right-side fields are set only for a
// unilateral set. Workout is empty for a free-form session.
type ReportSet struct {
	LocalDate         string
	LocalTime         string
	Workout           string
	Exercise          string
	Movement          string
	BodyAreas         string
	SetNumber         int
	SetType           string
	Weight            *float64
	Reps              *int
	RIR               *int
	RPE               *int
	DurationSeconds   *int
	DistanceM         *float64
	WeightRight       *float64
	RepsRight         *int
	RIRRight          *int
	RPERight          *int
	DurationRight     *int
	DistanceRightM    *float64
	TerminationReason string
	Gym               string
	Notes             string
}

// ReportSetExport streams the sets of a resolved range. Each must be called
// once to read the rows and release the connection.
type ReportSetExport struct {
	From, To, TZ, Unit string
	rows               pgx.Rows
}

func (e *ReportSetExport) Each(fn func(ReportSet) error) error {
	defer e.rows.Close()
	for e.rows.Next() {
		var rs ReportSet
		if err := e.rows.Scan(&rs.LocalDate, &rs.LocalTime, &rs.Workout, &rs.Exercise, &rs.Movement, &rs.BodyAreas,
			&rs.SetNumber, &rs.SetType, &rs.Weight, &rs.Reps, &rs.RIR, &rs.RPE, &rs.DurationSeconds, &rs.DistanceM,
			&rs.WeightRight, &rs.RepsRight, &rs.RIRRight, &rs.RPERight, &rs.DurationRight, &rs.DistanceRightM,
			&rs.TerminationReason, &rs.Gym, &rs.Notes); err != nil {
			return err
		}
		if err := fn(rs); err != nil {
			return err
		}
	}
	return e.rows.Err()
}

// Sets returns every set userID logged in the range, oldest first. Exercise is
// the chosen exercise when the set filled a slot and the report's exercise
// name otherwise; movement and body areas resolve as in the report. Only
// From, To, TZ and Unit apply; invalid ones wrap ErrInvalidReportParams.
func (s *ReportStore) Sets(ctx context.Context, userID string, p ReportParams) (*ReportSetExport, error) {
	p, shift, _, err := s.resolveReportParams(ctx, ReportParams{From: p.From, To: p.To, TZ: p.TZ, Unit: p.Unit})
	if err != nil {
		return nil, err
	}
	r := reportRange{userID: userID, tz: p.TZ, from: p.From.Format(time.DateOnly), to: p.To.Format(time.DateOnly),
		bucket: p.Bucket, unit: p.Unit, shift: shift}
	const toUnit = `CASE WHEN COALESCE(sl.weight_unit, 'lb') = $7::text THEN 1 WHEN $7::text = 'kg' THEN 0.45359237 ELSE 1 / 0.45359237 END`
	const toMetres = `CASE sl.distance_unit WHEN 'km' THEN 1000 WHEN 'miles' THEN 1609.344 WHEN 'mi' THEN 1609.344 ELSE 1 END`
	rows, err := s.pool.Query(ctx,
		`WITH `+reportLogsCTE+`
		 SELECT bl.local_date::text, to_char(bl.date AT TIME ZONE $2::text, 'HH24:MI'),
		        COALESCE(w.name, ''), COALESCE(ce.name, `+movementNameSQL+`, ''), COALESCE(mv.name, ''),
		        COALESCE((SELECT string_agg(DISTINCT mu.muscle_group, ';' ORDER BY mu.muscle_group)
		                  FROM movement_muscles mm JOIN muscles mu ON mu.id = mm.muscle_id
		                  WHERE mm.movement_id = mv.id AND mm.is_primary AND mu.muscle_group <> ''), ''),
		        sl.set_number, COALESCE(sl.set_type, ''),
		        ROUND((sl.weight * `+toUnit+`)::numeric, 2)::float8, sl.reps, sl.rir, sl.rpe, sl.duration_seconds,
		        ROUND((sl.distance * `+toMetres+`)::numeric, 1)::float8,
		        ROUND((sl.weight_right * `+toUnit+`)::numeric, 2)::float8, sl.reps_right, sl.rir_right, sl.rpe_right,
		        sl.duration_seconds_right, ROUND((sl.distance_right * `+toMetres+`)::numeric, 1)::float8,
		        COALESCE(sl.termination_reason, ''), COALESCE(g.name, ''), COALESCE(bl.notes, '')
		 FROM bucketed_logs bl
		 JOIN set_logs sl ON sl.workout_log_id = bl.id
		 LEFT JOIN workout_exercises we ON we.id = sl.exercise_id
		 LEFT JOIN exercises ce ON ce.id = sl.chosen_exercise_id
		 LEFT JOIN movements mv ON mv.id = `+reportMovementIDSQL+`
		 LEFT JOIN workouts w ON w.id = bl.workout_id
		 LEFT JOIN gyms g ON g.id = bl.gym_id
		 ORDER BY bl.date, bl.id, sl.set_number, sl.created_at`,
		r.args()...,
	)
	if err != nil {
		return nil, err
	}
	return &ReportSetExport{From: r.from, To: r.to, TZ: p.TZ, Unit: p.Unit, rows: rows}, nil
}
