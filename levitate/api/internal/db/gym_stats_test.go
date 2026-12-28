package db_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

// gymStatsNow is a Wednesday, so the window is Monday 2 November to Sunday
// 27 December and Monday 28 December is in the week in progress.
var gymStatsNow = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

// inWindow is a time inside gymStatsNow's window, at 18:00 UTC.
var inWindow = time.Date(2026, 12, 9, 18, 0, 0, 0, time.UTC)

type gymStatsFixture struct {
	t     *testing.T
	ctx   context.Context
	tx    pgx.Tx
	gymID string
}

// newGymStatsFixture makes an approved gym on the Greenwich meridian.
func newGymStatsFixture(t *testing.T) *gymStatsFixture {
	t.Helper()
	f := &gymStatsFixture{t: t, ctx: context.Background(), tx: testutil.WithTx(t, testutil.Connect(t))}
	f.gymID = f.insert(`INSERT INTO gyms (name, catalog_status, longitude) VALUES ('Stats Gym', 'approved', 0) RETURNING id`)
	return f
}

func (f *gymStatsFixture) insert(sql string, args ...any) string {
	f.t.Helper()
	var id string
	if err := f.tx.QueryRow(f.ctx, sql, args...).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *gymStatsFixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.tx.Exec(f.ctx, sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *gymStatsFixture) members(n int) []string {
	f.t.Helper()
	ids := make([]string, n)
	for i := range ids {
		ids[i] = testutil.UserWithProfile(f.t, f.tx, "user")
		f.exec(`INSERT INTO user_gyms (user_id, gym_id) VALUES ($1, $2)`, ids[i], f.gymID)
	}
	return ids
}

// session logs a free-form session at the gym; a nil user leaves created_by
// NULL.
func (f *gymStatsFixture) session(userID any, date time.Time) string {
	f.t.Helper()
	return f.insert(`INSERT INTO workout_logs (created_by, gym_id, date) VALUES ($1, $2, $3) RETURNING id`, userID, f.gymID, date)
}

// catalogExercise makes an approved catalog exercise, on a machine unless
// machineID is nil.
func (f *gymStatsFixture) catalogExercise(name string, machineID any) string {
	f.t.Helper()
	return f.insert(`INSERT INTO exercises (name, is_custom, catalog_status, machine_type_id) VALUES ($1, false, 'approved', $2) RETURNING id`, name, machineID)
}

// chosenSet logs a set that names its exercise in chosen_exercise_id.
func (f *gymStatsFixture) chosenSet(logID, exerciseID string) {
	f.t.Helper()
	f.exec(`INSERT INTO set_logs (workout_log_id, set_number, chosen_exercise_id) VALUES ($1, 1, $2)`, logID, exerciseID)
}

// namedSet logs a set of a workout exercise that only carries a name.
func (f *gymStatsFixture) namedSet(logID, exerciseName, slotKind string) {
	f.t.Helper()
	workoutID := f.insert(`INSERT INTO workouts (name) VALUES ('Stats workout') RETURNING id`)
	sectionID := f.insert(`INSERT INTO workout_sections (workout_id, name, sort_order) VALUES ($1, 'main', 0) RETURNING id`, workoutID)
	exerciseID := f.insert(`INSERT INTO workout_exercises (workout_id, section, section_id, exercise_name, slot_kind) VALUES ($1, 'main', $2, $3, $4) RETURNING id`,
		workoutID, sectionID, exerciseName, slotKind)
	f.exec(`INSERT INTO set_logs (workout_log_id, set_number, exercise_id) VALUES ($1, 1, $2)`, logID, exerciseID)
}

func (f *gymStatsFixture) stats(userID string) *db.GymStats {
	f.t.Helper()
	stats, err := db.NewGymStore(f.tx).Stats(f.ctx, f.gymID, userID, gymStatsNow)
	if err != nil {
		f.t.Fatalf("Stats: %v", err)
	}
	return stats
}

func wantCount(t *testing.T, got db.GymStatsCount, want int) {
	t.Helper()
	if got.State != "ok" || got.Count == nil || *got.Count != want {
		t.Errorf("members = %s, want ok %d", describe(got.State, got.Count), want)
	}
}

func wantValue(t *testing.T, got db.GymStatsValue, want float64) {
	t.Helper()
	if got.State != "ok" || got.Value == nil || *got.Value != want {
		t.Errorf("sessions_per_week = %s, want ok %v", describe(got.State, got.Value), want)
	}
}

func describe[T any](state string, v *T) string {
	if v == nil {
		return state + " without a value"
	}
	return fmt.Sprintf("%s %v", state, *v)
}

// wantDayParts and wantItems take no names to mean insufficient.
func wantDayParts(t *testing.T, got db.GymStatsDayParts, want ...string) {
	t.Helper()
	wantList(t, "busiest_times", got.State, got.DayParts, want)
}

func wantItems(t *testing.T, figure string, got db.GymStatsItems, want ...string) {
	t.Helper()
	var names []string
	for _, item := range got.Items {
		names = append(names, item.Name)
	}
	if got.Items == nil {
		t.Errorf("%s items is nil, want a list", figure)
	}
	wantList(t, figure, got.State, names, want)
}

func wantList(t *testing.T, figure, state string, got, want []string) {
	t.Helper()
	wantState := "ok"
	if len(want) == 0 {
		wantState = "insufficient"
	}
	if state != wantState || !slices.Equal(got, want) {
		t.Errorf("%s = %s %v, want %s %v", figure, state, got, wantState, want)
	}
}

func wantAllInsufficient(t *testing.T, s *db.GymStats) {
	t.Helper()
	if s.Members.State != "insufficient" || s.Members.Count != nil {
		t.Errorf("members = %s, want insufficient without a value", describe(s.Members.State, s.Members.Count))
	}
	wantNoSessions(t, s)
}

// wantNoSessions is every figure but members being insufficient.
func wantNoSessions(t *testing.T, s *db.GymStats) {
	t.Helper()
	if s.SessionsPerWeek.State != "insufficient" || s.SessionsPerWeek.Value != nil {
		t.Errorf("sessions_per_week = %s, want insufficient without a value", describe(s.SessionsPerWeek.State, s.SessionsPerWeek.Value))
	}
	wantDayParts(t, s.BusiestTimes)
	wantItems(t, "top_exercises", s.TopExercises)
	wantItems(t, "top_machines", s.TopMachines)
}

// machine makes a machine type with an inventory row of the given status at
// the gym; an empty status makes no row.
func (f *gymStatsFixture) machine(brand, name, status string) string {
	f.t.Helper()
	id := f.insert(`INSERT INTO machine_types (brand, name) VALUES ($1, $2) RETURNING id`, brand, name)
	if status != "" {
		f.exec(`INSERT INTO gym_inventory (gym_id, kind, item_id, status) VALUES ($1, 'machine_type', $2, $3)`, f.gymID, id, status)
	}
	return id
}

func TestGymStats_ThresholdOfFive(t *testing.T) {
	f := newGymStatsFixture(t)
	press := f.catalogExercise("Stats Leg Press", f.machine("Acme", "Leg Press", "approved"))
	members := f.members(4)
	for _, id := range members {
		f.chosenSet(f.session(id, inWindow), press)
		f.session(id, inWindow.AddDate(0, 0, 1))
		f.session(id, inWindow.AddDate(0, 0, 2))
	}
	s := f.stats(members[0])
	wantAllInsufficient(t, s)
	if s.GymID != f.gymID || s.MinimumMembers != 5 {
		t.Errorf("gym_id %s, minimum_members %d; want %s, 5", s.GymID, s.MinimumMembers, f.gymID)
	}
	if want := (db.GymStatsWindow{Weeks: 8, From: "2026-11-02", To: "2026-12-27"}); s.Window != want {
		t.Errorf("window = %+v, want %+v", s.Window, want)
	}

	fifth := f.members(1)[0]
	f.chosenSet(f.session(fifth, inWindow), press)
	s = f.stats(members[0])
	wantCount(t, s.Members, 5)
	wantValue(t, s.SessionsPerWeek, 1.6) // 13 sessions over 8 weeks is 1.625
	wantDayParts(t, s.BusiestTimes, "evening")
	wantItems(t, "top_exercises", s.TopExercises, "Stats Leg Press")
	wantItems(t, "top_machines", s.TopMachines, "Acme Leg Press")
	if s.TopExercises.Items[0].ID != press {
		t.Errorf("top exercise id = %s, want %s", s.TopExercises.Items[0].ID, press)
	}
}

func TestGymStats_OptOut(t *testing.T) {
	f := newGymStatsFixture(t)
	press := f.catalogExercise("Stats Leg Press", f.machine("Acme", "Leg Press", "approved"))
	curl := f.catalogExercise("Stats Curl", nil)
	members := f.members(6)
	for i, id := range members {
		log := f.session(id, inWindow)
		f.chosenSet(log, curl)
		if i < 5 {
			f.chosenSet(log, press)
			f.session(id, inWindow.Add(-8*time.Hour))
		}
	}
	check := func(when string, wantMembers int, wantSessions float64, dayParts, exercises, machines []string) {
		t.Helper()
		t.Log(when)
		s := f.stats(members[0])
		wantCount(t, s.Members, wantMembers)
		wantValue(t, s.SessionsPerWeek, wantSessions)
		wantDayParts(t, s.BusiestTimes, dayParts...)
		wantItems(t, "top_exercises", s.TopExercises, exercises...)
		wantItems(t, "top_machines", s.TopMachines, machines...)
	}
	before := func(when string) {
		t.Helper()
		check(when, 6, 1.4, []string{"evening", "morning"}, []string{"Stats Curl", "Stats Leg Press"}, []string{"Acme Leg Press"})
	}
	before("everyone is counted")

	// The caller opts out: they still read the stats, without their sessions.
	f.exec(`UPDATE user_profiles SET include_in_gym_stats = false WHERE id = $1`, members[0])
	check("one of the five opted out", 5, 1.1, []string{"evening"}, []string{"Stats Curl"}, nil)

	f.exec(`UPDATE user_profiles SET include_in_gym_stats = false WHERE id = $1`, members[1])
	wantAllInsufficient(t, f.stats(members[0]))

	f.exec(`UPDATE user_profiles SET include_in_gym_stats = true WHERE id = ANY($1)`, members[:2])
	before("both opted back in")
}

func TestGymStats_FiguresAreJudgedSeparately(t *testing.T) {
	f := newGymStatsFixture(t)
	shared := f.catalogExercise("Stats Shared Lift", nil)
	rare := f.catalogExercise("Stats Rare Lift", nil)
	members := f.members(6)
	for i, id := range members {
		log := f.session(id, inWindow)
		if i < 5 {
			f.chosenSet(log, shared)
		}
		if i < 4 {
			// More sets and sessions than the shared lift, by fewer members.
			f.chosenSet(log, rare)
			f.chosenSet(f.session(id, inWindow), rare)
		}
	}
	s := f.stats(members[0])
	wantCount(t, s.Members, 6)
	wantItems(t, "top_exercises", s.TopExercises, "Stats Shared Lift")
	wantItems(t, "top_machines", s.TopMachines)
}

func TestGymStats_MembersWithoutSessions(t *testing.T) {
	f := newGymStatsFixture(t)
	members := f.members(5)
	for _, id := range members[:4] {
		f.session(id, inWindow)
	}
	s := f.stats(members[4])
	wantCount(t, s.Members, 5)
	wantNoSessions(t, s)
}

func TestGymStats_OnlyContributingMembersCount(t *testing.T) {
	for name, remove := range map[string]string{
		"left the gym": `DELETE FROM user_gyms WHERE user_id = $1`,
		"suspended":    `UPDATE user_profiles SET suspended_at = now() WHERE id = $1`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newGymStatsFixture(t)
			members := f.members(6)
			for _, id := range members {
				f.session(id, inWindow)
			}
			f.exec(remove, members[5])
			s := f.stats(members[0])
			wantCount(t, s.Members, 5)
			wantValue(t, s.SessionsPerWeek, 0.6)
			f.exec(remove, members[4])
			wantAllInsufficient(t, f.stats(members[0]))
		})
	}

	t.Run("log without an owner", func(t *testing.T) {
		f := newGymStatsFixture(t)
		members := f.members(5)
		for _, id := range members[:4] {
			f.session(id, inWindow)
		}
		for range 5 {
			f.session(nil, inWindow)
		}
		wantNoSessions(t, f.stats(members[0]))
		f.session(members[4], inWindow)
		wantValue(t, f.stats(members[0]).SessionsPerWeek, 0.6)
	})

	t.Run("another gym's sessions", func(t *testing.T) {
		f := newGymStatsFixture(t)
		members := f.members(5)
		other := f.insert(`INSERT INTO gyms (name, catalog_status) VALUES ('Other Gym', 'approved') RETURNING id`)
		for _, id := range members {
			f.exec(`INSERT INTO workout_logs (created_by, gym_id, date) VALUES ($1, $2, $3), ($1, NULL, $3)`, id, other, inWindow)
		}
		wantNoSessions(t, f.stats(members[0]))
	})
}

func TestGymStats_Window(t *testing.T) {
	from := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		date    time.Time
		counted bool
	}{
		"first moment":         {from, true},
		"last moment":          {to.Add(-time.Second), true},
		"just before":          {from.Add(-time.Second), false},
		"nine weeks old":       {gymStatsNow.AddDate(0, 0, -9*7), false},
		"week in progress":     {to, false},
		"earlier today":        {gymStatsNow.Add(-time.Hour), false},
		"in another time zone": {time.Date(2026, 12, 28, 1, 0, 0, 0, time.FixedZone("", 2*3600)), true},
	} {
		t.Run(name, func(t *testing.T) {
			f := newGymStatsFixture(t)
			members := f.members(5)
			for _, id := range members {
				f.session(id, tc.date)
			}
			s := f.stats(members[0])
			wantCount(t, s.Members, 5)
			if tc.counted {
				wantValue(t, s.SessionsPerWeek, 0.6)
			} else {
				wantNoSessions(t, s)
			}
		})
	}
}

// On a Monday the week that has just ended is the window's last.
func TestGymStats_WindowMovesOnMonday(t *testing.T) {
	f := newGymStatsFixture(t)
	caller := f.members(1)[0]
	for now, want := range map[time.Time]db.GymStatsWindow{
		time.Date(2026, 12, 27, 23, 59, 59, 0, time.UTC): {Weeks: 8, From: "2026-10-26", To: "2026-12-20"},
		time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC):    {Weeks: 8, From: "2026-11-02", To: "2026-12-27"},
	} {
		s, err := db.NewGymStore(f.tx).Stats(f.ctx, f.gymID, caller, now)
		if err != nil {
			t.Fatal(err)
		}
		if s.Window != want {
			t.Errorf("window at %s = %+v, want %+v", now, s.Window, want)
		}
	}
}

func TestGymStats_DayPartEdges(t *testing.T) {
	const newYork, tokyo = -74.0, 139.7 // UTC-5 and UTC+9
	for _, tc := range []struct {
		longitude float64
		utc       string
		want      string
	}{
		{0, "03:59", "evening"},
		{0, "04:00", "morning"},
		{0, "11:59", "morning"},
		{0, "12:00", "afternoon"},
		{0, "16:59", "afternoon"},
		{0, "17:00", "evening"},
		{newYork, "08:59", "evening"},
		{newYork, "09:00", "morning"},
		{newYork, "17:00", "afternoon"},
		{newYork, "22:00", "evening"},
		{tokyo, "18:59", "evening"},
		{tokyo, "19:00", "morning"},
		{tokyo, "03:00", "afternoon"},
		{tokyo, "08:00", "evening"},
	} {
		t.Run(fmt.Sprintf("%v %s", tc.longitude, tc.utc), func(t *testing.T) {
			f := newGymStatsFixture(t)
			f.exec(`UPDATE gyms SET longitude = $2 WHERE id = $1`, f.gymID, tc.longitude)
			at, err := time.Parse("2006-01-02 15:04", "2026-12-09 "+tc.utc)
			if err != nil {
				t.Fatal(err)
			}
			members := f.members(5)
			for _, id := range members {
				f.session(id, at)
			}
			wantDayParts(t, f.stats(members[0]).BusiestTimes, tc.want)
		})
	}
}

func TestGymStats_DayParts(t *testing.T) {
	f := newGymStatsFixture(t)
	members := f.members(5)
	morning := time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC)
	for i, id := range members {
		f.session(id, morning)
		f.session(id, morning.Add(6*time.Hour))
		if i < 4 {
			// The most sessions, by one member too few.
			for range 3 {
				f.session(id, morning.Add(12*time.Hour))
			}
		}
	}
	wantDayParts(t, f.stats(members[0]).BusiestTimes, "morning", "afternoon")

	f.session(members[4], morning.Add(12*time.Hour))
	f.session(members[4], morning.Add(6*time.Hour))
	wantDayParts(t, f.stats(members[0]).BusiestTimes, "evening", "afternoon", "morning")

	f.exec(`UPDATE gyms SET longitude = NULL WHERE id = $1`, f.gymID)
	s := f.stats(members[0])
	wantDayParts(t, s.BusiestTimes)
	if s.BusiestTimes.DayParts == nil {
		t.Error("day_parts is nil, want a list")
	}
	wantValue(t, s.SessionsPerWeek, 3) // 24 sessions over 8 weeks
}

func TestGymStats_PersonalExercisesAreNotCounted(t *testing.T) {
	f := newGymStatsFixture(t)
	machine := f.machine("Acme", "Row", "approved")
	members := f.members(5)
	for i, id := range members {
		personal := f.insert(`INSERT INTO exercises (name, is_custom, catalog_status, created_by, machine_type_id) VALUES ('Stats Secret Lift', true, 'private', $1, $2) RETURNING id`, id, machine)
		log := f.session(id, inWindow)
		if i%2 == 0 {
			f.chosenSet(log, personal)
		} else {
			f.namedSet(log, "Stats Secret Lift", "exercise")
		}
		f.exec(`INSERT INTO set_logs (workout_log_id, set_number, movement_name, exercise_name) VALUES ($1, 2, 'Stats Free Text', 'Stats Free Text')`, log)
	}
	s := f.stats(members[0])
	wantValue(t, s.SessionsPerWeek, 0.6)
	wantItems(t, "top_exercises", s.TopExercises)
	wantItems(t, "top_machines", s.TopMachines)
}

func TestGymStats_ExerciseMustBeInTheCatalog(t *testing.T) {
	for name, change := range map[string]string{
		"pending": `UPDATE exercises SET catalog_status = 'pending' WHERE id = $1`,
		"deleted": `UPDATE exercises SET deleted_at = now() WHERE id = $1`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newGymStatsFixture(t)
			lift := f.catalogExercise("Stats Lift", nil)
			members := f.members(5)
			for _, id := range members {
				f.chosenSet(f.session(id, inWindow), lift)
			}
			wantItems(t, "top_exercises", f.stats(members[0]).TopExercises, "Stats Lift")
			f.exec(change, lift)
			wantItems(t, "top_exercises", f.stats(members[0]).TopExercises)
		})
	}
}

// A set without a chosen exercise takes the catalog exercise its workout
// exercise names; one member's personal exercise of that name does not hide
// it from the others.
func TestGymStats_ExerciseByName(t *testing.T) {
	f := newGymStatsFixture(t)
	f.catalogExercise("Stats Named Lift", nil)
	f.catalogExercise("Stats Slot Lift", nil)
	members := f.members(5)
	f.exec(`INSERT INTO exercises (name, is_custom, catalog_status, created_by) VALUES ('Stats Named Lift', true, 'private', $1)`, testutil.User(t, f.tx))
	for _, id := range members {
		log := f.session(id, inWindow)
		f.namedSet(log, "stats named LIFT", "exercise")
		f.namedSet(log, "Stats Slot Lift", "movement")
	}
	wantItems(t, "top_exercises", f.stats(members[0]).TopExercises, "Stats Named Lift")
}

func TestGymStats_TopExercisesOrder(t *testing.T) {
	f := newGymStatsFixture(t)
	members := f.members(6)
	// By members, then sessions, then name; the sixth is cut.
	for _, lift := range []struct {
		name              string
		members, sessions int
	}{
		{"Stats F", 5, 1},
		{"Stats E", 5, 1},
		{"Stats D", 5, 1},
		{"Stats C", 5, 2},
		{"Stats B", 6, 1},
		{"Stats A", 5, 1},
	} {
		id := f.catalogExercise(lift.name, nil)
		for _, member := range members[:lift.members] {
			for range lift.sessions {
				f.chosenSet(f.session(member, inWindow), id)
			}
		}
	}
	// Extra sets of one session are not extra sessions.
	f.exec(`INSERT INTO set_logs (workout_log_id, set_number, chosen_exercise_id)
		SELECT sl.workout_log_id, n, x.id FROM set_logs sl JOIN exercises x ON x.id = sl.chosen_exercise_id, generate_series(2, 9) n
		WHERE x.name = 'Stats F'`)
	wantItems(t, "top_exercises", f.stats(members[0]).TopExercises, "Stats B", "Stats C", "Stats A", "Stats D", "Stats E")
}

func TestGymStats_MachineMustBeApprovedAtThisGym(t *testing.T) {
	f := newGymStatsFixture(t)
	approved := f.machine("Acme", "Approved", "approved")
	pending := f.machine("Acme", "Pending", "pending")
	missing := f.machine("Acme", "Missing", "")
	other := f.insert(`INSERT INTO gyms (name, catalog_status) VALUES ('Other Gym', 'approved') RETURNING id`)
	f.exec(`INSERT INTO gym_inventory (gym_id, kind, item_id, status) VALUES ($1, 'machine_type', $2, 'approved')`, other, missing)
	// Two exercises on the approved machine: its members add up across them.
	exercises := []string{
		f.catalogExercise("Stats Approved One", approved),
		f.catalogExercise("Stats Approved Two", approved),
	}
	members := f.members(5)
	for i, id := range members {
		log := f.session(id, inWindow)
		f.chosenSet(log, exercises[i%2])
	}
	for _, machine := range []string{pending, missing} {
		exercise := f.catalogExercise("Stats On "+machine, machine)
		for _, id := range members {
			f.chosenSet(f.session(id, inWindow), exercise)
		}
	}
	s := f.stats(members[0])
	wantItems(t, "top_machines", s.TopMachines, "Acme Approved")
	if s.TopMachines.Items[0].ID != approved {
		t.Errorf("top machine id = %s, want %s", s.TopMachines.Items[0].ID, approved)
	}
	f.exec(`UPDATE gym_inventory SET status = 'approved' WHERE item_id = $1`, pending)
	wantItems(t, "top_machines", f.stats(members[0]).TopMachines, "Acme Approved", "Acme Pending")
}

func TestGymStats_OnlyForMembers(t *testing.T) {
	f := newGymStatsFixture(t)
	f.members(5)
	outsider := testutil.UserWithProfile(t, f.tx, "user")
	store := db.NewGymStore(f.tx)
	if _, err := store.Stats(f.ctx, f.gymID, outsider, gymStatsNow); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Stats for a non-member: got %v, want ErrNoRows", err)
	}
	if _, err := store.Stats(f.ctx, "00000000-0000-0000-0000-000000000000", outsider, gymStatsNow); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Stats of an unknown gym: got %v, want ErrNoRows", err)
	}
}

func TestGymStore_CatalogCountsContributingMembers(t *testing.T) {
	f := newGymStatsFixture(t)
	members := f.members(3)
	count := func() int {
		t.Helper()
		gyms, err := db.NewGymStore(f.tx).Catalog(f.ctx, members[0], "Stats Gym", nil, nil, 1)
		if err != nil || len(gyms) != 1 {
			t.Fatalf("Catalog: %d gyms, %v", len(gyms), err)
		}
		if !gyms[0].IsMember {
			t.Error("is_member = false")
		}
		return gyms[0].MemberCount
	}
	if got := count(); got != 3 {
		t.Errorf("member_count = %d, want 3", got)
	}
	f.exec(`UPDATE user_profiles SET include_in_gym_stats = false WHERE id = $1`, members[0])
	if got := count(); got != 2 {
		t.Errorf("member_count after an opt-out = %d, want 2", got)
	}
	f.exec(`UPDATE user_profiles SET suspended_at = now() WHERE id = $1`, members[1])
	if got := count(); got != 1 {
		t.Errorf("member_count after a suspension = %d, want 1", got)
	}
}
