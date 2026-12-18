package db

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// WeekPlan is everything a client needs to draw one Monday-to-Sunday week:
// one entry per workout in it, and the rows that no longer have a workout.
type WeekPlan struct {
	WeekStart string           `json:"week_start"` // the Monday, "YYYY-MM-DD"
	Entries   []WeekPlanEntry  `json:"entries"`
	Orphans   []WeekPlanOrphan `json:"orphans"`
	// Catalog is what the week's totals read about its exercises; it is not
	// part of the response.
	Catalog WeekPlanCatalog `json:"-"`
	// Targets are the user's weekly training targets, measured against the
	// week by the handler; not part of the response as they are.
	Targets []WeeklyTrainingTarget `json:"-"`
	// Activities are the user's activities whose local_date is in the week,
	// oldest first.
	Activities []WeekPlanActivity `json:"activities"`
}

// WeekPlanActivity is an activity as the week shows it.
type WeekPlanActivity struct {
	ID                  string   `json:"id"`
	Sport               string   `json:"sport"`
	Name                string   `json:"name"`
	LocalDate           string   `json:"local_date"`
	DurationSeconds     *int     `json:"duration_seconds"`
	DistanceMeters      *float64 `json:"distance_meters"`
	ElevationGainMeters *float64 `json:"elevation_gain_meters"`
	Source              string   `json:"source"`
	// ExternalURL is an imported activity's page at its source.
	ExternalURL *string `json:"external_url"`
	// Climbs are a day of climbing's routes, in order; empty for any other.
	Climbs []ActivityClimb `json:"climbs"`
}

// WeekPlanEntry is one workout lineage in the week, resolved to the version
// the caller would do (latestOwnVersionJoin): the days it is scheduled on,
// the sessions still waiting in This Week without a day, and its content.
type WeekPlanEntry struct {
	WorkoutID string `json:"workout_id"`
	// Editable is true only for the caller's own workout; a trainer's or
	// professional workout is read-only.
	Editable bool `json:"editable"`
	// Archived is true for a workout archived after it was planned; it is
	// still shown where it was scheduled.
	Archived         bool          `json:"archived"`
	Days             []WeekPlanDay `json:"days"`
	UnscheduledCount int           `json:"unscheduled_count"`
	QueuedWorkoutIDs []string      `json:"queued_workout_ids"`
	Workout          WorkoutDetail `json:"workout"`
	// Logged summarises the caller's last loggedSessions sessions of the
	// workout's lineage, any version; nil when never logged.
	Logged *LoggedDurations `json:"logged"`
}

// loggedSessions is how many of the newest logs Logged reads.
const loggedSessions = 5

// LoggedDurations are logged session lengths in seconds.
type LoggedDurations struct {
	Sessions  int `json:"sessions"`
	MedianSec int `json:"median_sec"`
	LastSec   int `json:"last_sec"`
}

// SummarizeLogged summarises durations, newest first; nil when there are none.
func SummarizeLogged(durations []int) *LoggedDurations {
	if len(durations) == 0 {
		return nil
	}
	sorted := slices.Sorted(slices.Values(durations))
	median := sorted[len(sorted)/2]
	if len(sorted)%2 == 0 {
		median = (sorted[len(sorted)/2-1] + median) / 2
	}
	return &LoggedDurations{Sessions: len(durations), MedianSec: median, LastSec: durations[0]}
}

// WeekPlanDay is one scheduled_workouts row of an entry.
type WeekPlanDay struct {
	Date               string `json:"date"` // "YYYY-MM-DD"
	ScheduledWorkoutID string `json:"scheduled_workout_id"`
	// StartTime is the row's start time, "HH:MM"; nil for the day as a whole.
	StartTime *string `json:"start_time"`
	// Notes are the scheduled row's notes, so a client moving the day can
	// send them back with PUT /scheduled-workouts/{id}, which replaces them.
	Notes *string `json:"notes"`
}

// WeekPlanOrphan is a scheduled row (with its date) or a This Week entry
// (without one) whose workout was deleted or can no longer be read.
type WeekPlanOrphan struct {
	ScheduledWorkoutID *string `json:"scheduled_workout_id"`
	QueuedWorkoutID    *string `json:"queued_workout_id"`
	Date               *string `json:"date"`
	WorkoutName        string  `json:"workout_name"`
}

type WeekPlanStore struct {
	pool     *pgxpool.Pool
	workouts *WorkoutStore
}

func NewWeekPlanStore(pool *pgxpool.Pool) *WeekPlanStore {
	return &WeekPlanStore{pool: pool, workouts: NewWorkoutStore(pool)}
}

// weekPlanRow is one scheduled or queued row, its workout resolved to the
// latest own version (nil when the workout was deleted).
type weekPlanRow struct {
	scheduledID string
	notes       *string
	startTime   *string
	queuedID    string
	date        *time.Time
	workoutID   *string
	name        string
	unscheduled int
}

// Get returns userID's week starting on the Monday weekStart: scheduled rows
// dated inside it, and This Week entries stored for it. This Week anchors
// its weeks on Sunday, so an entry is the week's when its week_start falls
// on the Sunday before weekStart through the Saturday before the next Sunday.
// The workouts' content is read in a fixed number of queries however many
// there are.
func (s *WeekPlanStore) Get(ctx context.Context, userID string, weekStart time.Time) (WeekPlan, error) {
	plan := WeekPlan{WeekStart: weekStart.Format("2006-01-02"), Entries: []WeekPlanEntry{}, Orphans: []WeekPlanOrphan{}}

	var planRows []weekPlanRow
	rows, err := s.pool.Query(ctx, `
		SELECT sw.id, sw.date, COALESCE(lw.id, sw.workout_id), COALESCE(lw.name, w.name, ''), sw.notes,
		       to_char(sw.start_time, 'HH24:MI')
		FROM scheduled_workouts sw
		LEFT JOIN workouts w ON w.id = sw.workout_id`+latestOwnVersionJoin("sw.user_id")+`
		WHERE sw.user_id = $1 AND sw.date >= $2::date AND sw.date < $2::date + 7
		  AND (w.id IS NULL OR NOT EXISTS (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='workout' AND car.root_id=w.root_id AND car.owner_user_id <> $1::uuid))
		ORDER BY sw.date, sw.start_time NULLS FIRST, sw.created_at`,
		userID, weekStart,
	)
	if err != nil {
		return plan, err
	}
	for rows.Next() {
		var r weekPlanRow
		var date time.Time
		if err := rows.Scan(&r.scheduledID, &date, &r.workoutID, &r.name, &r.notes, &r.startTime); err != nil {
			rows.Close()
			return plan, err
		}
		r.date = &date
		planRows = append(planRows, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return plan, err
	}

	rows, err = s.pool.Query(ctx, `
		SELECT q.id, COALESCE(lw.id, q.workout_id), COALESCE(lw.name, w.name, q.workout_name), q.times_per_week
		FROM queued_workouts q
		LEFT JOIN workouts w ON w.id = q.workout_id`+latestOwnVersionJoin("q.user_id")+`
		WHERE q.user_id = $1 AND q.week_start >= $2::date - 1 AND q.week_start < $2::date + 6
		  AND (w.id IS NULL OR NOT EXISTS (SELECT 1 FROM content_access_restrictions car WHERE car.content_type='workout' AND car.root_id=w.root_id AND car.owner_user_id <> $1::uuid))
		ORDER BY q.sort_order, q.created_at`,
		userID, weekStart,
	)
	if err != nil {
		return plan, err
	}
	for rows.Next() {
		var r weekPlanRow
		if err := rows.Scan(&r.queuedID, &r.workoutID, &r.name, &r.unscheduled); err != nil {
			rows.Close()
			return plan, err
		}
		planRows = append(planRows, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return plan, err
	}

	var ids []string
	for _, r := range planRows {
		if r.workoutID != nil && !slices.Contains(ids, *r.workoutID) {
			ids = append(ids, *r.workoutID)
		}
	}
	details, err := s.workouts.workoutDetails(ctx, ids, userID)
	if err != nil {
		return plan, err
	}

	byWorkout := map[string]int{}
	for _, r := range planRows {
		detail, ok := WorkoutDetail{}, false
		if r.workoutID != nil {
			detail, ok = details[*r.workoutID]
		}
		if !ok {
			plan.Orphans = append(plan.Orphans, r.orphan())
			continue
		}
		i, seen := byWorkout[detail.ID]
		if !seen {
			i = len(plan.Entries)
			byWorkout[detail.ID] = i
			plan.Entries = append(plan.Entries, WeekPlanEntry{
				WorkoutID:        detail.ID,
				Editable:         detail.CreatedBy != nil && *detail.CreatedBy == userID,
				Archived:         detail.ArchivedAt != nil,
				Days:             []WeekPlanDay{},
				QueuedWorkoutIDs: []string{},
				Workout:          detail,
			})
		}
		e := &plan.Entries[i]
		if r.date != nil {
			e.Days = append(e.Days, WeekPlanDay{Date: r.date.Format("2006-01-02"), ScheduledWorkoutID: r.scheduledID, StartTime: r.startTime, Notes: r.notes})
		} else {
			e.UnscheduledCount += r.unscheduled
			e.QueuedWorkoutIDs = append(e.QueuedWorkoutIDs, r.queuedID)
		}
	}

	// By first scheduled day, then name; entries with no day go last.
	slices.SortStableFunc(plan.Entries, func(a, b WeekPlanEntry) int {
		switch {
		case len(a.Days) == 0 && len(b.Days) > 0:
			return 1
		case len(a.Days) > 0 && len(b.Days) == 0:
			return -1
		case len(a.Days) > 0:
			if c := strings.Compare(a.Days[0].Date, b.Days[0].Date); c != 0 {
				return c
			}
		}
		return strings.Compare(strings.ToLower(a.Workout.Name), strings.ToLower(b.Workout.Name))
	})

	if err := s.attachLogged(ctx, userID, plan.Entries); err != nil {
		return plan, err
	}
	if plan.Catalog, err = s.loadCatalog(ctx, plan.Entries); err != nil {
		return plan, err
	}
	if plan.Targets, err = listWeeklyTrainingTargets(ctx, s.pool, userID); err != nil {
		return plan, err
	}
	plan.Activities, err = s.weekActivities(ctx, userID, weekStart)
	return plan, err
}

// weekActivities are userID's activities whose local_date falls in the week
// starting weekStart: the day the user did them, not started_at's UTC date.
func (s *WeekPlanStore) weekActivities(ctx context.Context, userID string, weekStart time.Time) ([]WeekPlanActivity, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, sport, name, local_date::text, duration_seconds, distance_meters, elevation_gain_meters, source, external_url
		FROM activities
		WHERE user_id = $1 AND local_date >= $2::date AND local_date < $2::date + 7
		ORDER BY local_date, started_at, id`,
		userID, weekStart,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	activities := []WeekPlanActivity{}
	for rows.Next() {
		var a WeekPlanActivity
		if err := rows.Scan(&a.ID, &a.Sport, &a.Name, &a.LocalDate, &a.DurationSeconds, &a.DistanceMeters, &a.ElevationGainMeters, &a.Source, &a.ExternalURL); err != nil {
			return nil, err
		}
		activities = append(activities, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	ids := make([]string, len(activities))
	for i, a := range activities {
		ids[i] = a.ID
	}
	climbs, err := climbsOf(ctx, s.pool, ids)
	if err != nil {
		return nil, err
	}
	for i := range activities {
		activities[i].Climbs = climbs[activities[i].ID]
	}
	return activities, nil
}

// attachLogged sets each entry's Logged from userID's newest logs of its
// lineage (root_id), across every version, in one query. A log of 0 s has
// no length and is skipped.
func (s *WeekPlanStore) attachLogged(ctx context.Context, userID string, entries []WeekPlanEntry) error {
	if len(entries) == 0 {
		return nil
	}
	var roots []string
	for _, e := range entries {
		roots = append(roots, e.Workout.RootID)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT root_id, duration_seconds FROM (
		    SELECT w.root_id, wl.duration_seconds, wl.date, wl.created_at,
		           ROW_NUMBER() OVER (PARTITION BY w.root_id ORDER BY wl.date DESC, wl.created_at DESC) AS rn
		    FROM workout_logs wl
		    JOIN workouts w ON w.id = wl.workout_id
		    WHERE wl.created_by = $1 AND w.root_id = ANY($2::uuid[]) AND wl.duration_seconds > 0
		) recent
		WHERE rn <= $3
		ORDER BY root_id, date DESC, created_at DESC`,
		userID, roots, loggedSessions,
	)
	if err != nil {
		return err
	}
	defer rows.Close()
	durations := map[string][]int{}
	for rows.Next() {
		var root string
		var sec int
		if err := rows.Scan(&root, &sec); err != nil {
			return err
		}
		durations[root] = append(durations[root], sec)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range entries {
		entries[i].Logged = SummarizeLogged(durations[entries[i].Workout.RootID])
	}
	return nil
}

func (r weekPlanRow) orphan() WeekPlanOrphan {
	o := WeekPlanOrphan{WorkoutName: r.name}
	if r.date != nil {
		id, date := r.scheduledID, r.date.Format("2006-01-02")
		o.ScheduledWorkoutID, o.Date = &id, &date
	} else {
		id := r.queuedID
		o.QueuedWorkoutID = &id
	}
	return o
}

// workoutDetails reads the workouts in ids that userID may see, keyed by id,
// in the GetWithExercises shape. Each part is one query for every workout.
func (s *WorkoutStore) workoutDetails(ctx context.Context, ids []string, userID string) (map[string]WorkoutDetail, error) {
	out := map[string]WorkoutDetail{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+workoutCols+`
		 FROM workouts w
		 WHERE w.id = ANY($1::uuid[]) AND w.deleted_at IS NULL
		   AND NOT EXISTS (SELECT 1 FROM workout_exercises we JOIN movements m ON m.id=we.movement_id WHERE we.workout_id=w.id AND m.deleted_at IS NOT NULL)
		   AND NOT EXISTS (SELECT 1 FROM content_access_restrictions car
		                   WHERE car.content_type='workout' AND car.root_id=w.root_id
		                     AND car.owner_user_id <> $2::uuid)
		   AND `+workoutVisibleTo("$2"),
		ids, userID,
	)
	if err != nil {
		return nil, err
	}
	var found []string
	for rows.Next() {
		var d WorkoutDetail
		if err := scanWorkout(rows, &d.Workout); err != nil {
			rows.Close()
			return nil, err
		}
		d.Exercises, d.Supersets, d.Sections = []WorkoutExercise{}, []Superset{}, []WorkoutSection{}
		out[d.ID] = d
		found = append(found, d.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return out, nil
	}

	rows, err = s.pool.Query(ctx,
		`SELECT `+workoutExerciseCols+`
		 FROM workout_exercises
		 WHERE workout_id = ANY($1::uuid[])
		 ORDER BY section, sort_order, created_at`,
		found,
	)
	if err != nil {
		return nil, err
	}
	var exercises []WorkoutExercise
	for rows.Next() {
		var e WorkoutExercise
		if err := scanWorkoutExercise(ctx, rows, &e); err != nil {
			rows.Close()
			return nil, err
		}
		exercises = append(exercises, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := s.populateSets(ctx, exercises, found...); err != nil {
		return nil, err
	}
	if err := s.populateAlternatives(ctx, exercises, found...); err != nil {
		return nil, err
	}
	if err := s.populateExclusions(ctx, exercises, found...); err != nil {
		return nil, err
	}
	if err := s.populateIntervals(ctx, exercises, found...); err != nil {
		return nil, err
	}
	if err := s.populateCardio(ctx, exercises, found...); err != nil {
		return nil, err
	}
	if err := s.populateSlotOptions(ctx, exercises, userID); err != nil {
		return nil, err
	}
	supersets, err := s.fetchSupersets(ctx, found...)
	if err != nil {
		return nil, err
	}
	sections, err := s.fetchSections(ctx, found...)
	if err != nil {
		return nil, err
	}

	for _, e := range exercises {
		d := out[e.WorkoutID]
		d.Exercises = append(d.Exercises, e)
		d.ExerciseCount = len(d.Exercises)
		out[e.WorkoutID] = d
	}
	for _, sup := range supersets {
		d := out[sup.WorkoutID]
		d.Supersets = append(d.Supersets, sup)
		out[sup.WorkoutID] = d
	}
	for _, section := range sections {
		d := out[section.WorkoutID]
		d.Sections = append(d.Sections, section)
		out[section.WorkoutID] = d
	}
	return out, nil
}
