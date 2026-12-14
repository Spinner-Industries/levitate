package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func restrictRoot(t *testing.T, q testutil.DBTX, kind, rootID, ownerID string) {
	t.Helper()
	_, err := q.Exec(context.Background(), `
		INSERT INTO content_access_restrictions (content_type, root_id, owner_user_id, provenance)
		VALUES ($1, $2, $3, 'test')`, kind, rootID, ownerID)
	if err != nil {
		t.Fatalf("restrict %s root: %v", kind, err)
	}
}

func TestRestrictedWorkoutRoot_AllVersionsOwnerOnly(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.DBTX(pool)
	ctx := context.Background()
	ownerID := testutil.User(t, tx)
	otherID := testutil.User(t, tx)
	store := db.NewWorkoutStore(pool)

	var rootID, oldID, newID string
	err := tx.QueryRow(ctx, `
		WITH root AS (SELECT gen_random_uuid() AS id), rows AS (
			INSERT INTO workouts (name, workout_type, created_by, root_id, version, catalog_status)
			SELECT 'Persist old', 'professional', $1::uuid, id, 1, 'approved' FROM root
			UNION ALL
			SELECT 'Persist new', 'professional', $1::uuid, id, 2, 'approved' FROM root
			RETURNING root_id, id, version)
		SELECT root_id,
		       max(id::text) FILTER (WHERE version=1),
		       max(id::text) FILTER (WHERE version=2) FROM rows GROUP BY root_id`, ownerID).Scan(&rootID, &oldID, &newID)
	if err != nil { t.Fatalf("seed versions: %v", err) }
	restrictRoot(t, tx, "workout", rootID, ownerID)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM content_access_restrictions WHERE root_id=$1`, rootID)
		pool.Exec(ctx, `DELETE FROM workouts WHERE root_id=$1`, rootID)
		pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2)`, ownerID, otherID)
	})

	if _, err := store.GetPublic(ctx, oldID, otherID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("other GetPublic(old): got %v, want no rows", err)
	}
	if _, err := store.GetPublic(ctx, newID, ownerID); err != nil {
		t.Fatalf("owner GetPublic(new): %v", err)
	}
	if _, err := store.Clone(ctx, oldID, otherID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("other Clone(old): got %v, want no rows", err)
	}
	if _, err := store.AddToLibrary(ctx, otherID, newID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("other AddToLibrary(new): got %v, want no rows", err)
	}
}

func TestRestrictedProgressionEnrollmentAndNestedScheduleOwnerOnly(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.DBTX(pool)
	ctx := context.Background()
	ownerID := testutil.User(t, tx)
	otherID := testutil.User(t, tx)

	var workoutID, workoutRootID, progressionID, progressionRootID string
	if err := tx.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by)
		VALUES ('Persist day', 'personalized', $1) RETURNING id, root_id`, ownerID).Scan(&workoutID, &workoutRootID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO progressions (name, created_by, structure)
		VALUES ('Persist program', $1, '{}') RETURNING id, root_id`, ownerID).Scan(&progressionID, &progressionRootID); err != nil {
		t.Fatal(err)
	}
	restrictRoot(t, tx, "workout", workoutRootID, ownerID)
	restrictRoot(t, tx, "progression", progressionRootID, ownerID)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM content_access_restrictions WHERE root_id IN ($1,$2)`, workoutRootID, progressionRootID)
		pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2)`, ownerID, otherID)
	})

	enrollments := db.NewProgressionEnrollmentStore(pool)
	if _, _, err := enrollments.Create(ctx, otherID, progressionID, "2026-09-07"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("other enrollment: got %v, want no rows", err)
	}
	ownerEnrollment, _, err := enrollments.Create(ctx, ownerID, progressionID, "2026-09-07")
	if err != nil { t.Fatalf("owner enrollment: %v", err) }

	schedules := db.NewScheduledWorkoutStore(pool)
	assignments := []db.WeekAssignment{{WorkoutRootID: workoutRootID, Version: 1, DayInWeek: 1, Date: "2026-09-07"}}
	if _, err := schedules.ScheduleWeek(ctx, otherID, ownerEnrollment.ID, 1, assignments); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("other nested schedule: got %v, want no rows", err)
	}
	if _, err := schedules.ScheduleWeek(ctx, ownerID, ownerEnrollment.ID, 1, assignments); err != nil {
		t.Fatalf("owner nested schedule: %v", err)
	}

	queue := db.NewWeeklyQueueStore(pool)
	week := time.Date(2026, 9, 7, 0, 0, 0, 0, time.UTC)
	if _, err := queue.Add(ctx, otherID, &workoutID, week); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("other queue add: got %v, want no rows", err)
	}
}

func TestUnrestrictedApprovedWorkoutRemainsShareable(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.DBTX(pool)
	ctx := context.Background()
	creatorID := testutil.User(t, tx)
	userID := testutil.User(t, tx)
	var workoutID string
	if err := tx.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by, catalog_status)
		VALUES ('Unrelated coaching workout', 'professional', $1, 'approved') RETURNING id`, creatorID).Scan(&workoutID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE id=$1`, workoutID)
		pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2)`, creatorID, userID)
	})
	store := db.NewWorkoutStore(pool)
	if _, err := store.GetPublic(ctx, workoutID, userID); err != nil {
		t.Fatalf("GetPublic unrestricted: %v", err)
	}
	if _, err := store.Clone(ctx, workoutID, userID); err != nil {
		t.Fatalf("Clone unrestricted: %v", err)
	}
}

func TestWorkoutStore_Clone_OtherUsersPersonalRefused(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	store := db.NewWorkoutStore(pool)

	var workoutID, rootID string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by)
		VALUES ('Private clone source', 'personalized', $1) RETURNING id, root_id`, ownerID).Scan(&workoutID, &rootID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM user_workout_library WHERE workout_root_id=$1`, rootID)
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by IN ($1,$2)`, ownerID, otherID)
		pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2)`, ownerID, otherID)
	})

	if _, err := store.Clone(ctx, workoutID, otherID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("other Clone(personal): got %v, want no rows", err)
	}
	if _, err := store.Clone(ctx, workoutID, ownerID); err != nil {
		t.Fatalf("owner Clone(personal): %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO user_workout_library (user_id, workout_root_id, source)
		VALUES ($1, $2, 'assigned')`, otherID, rootID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Clone(ctx, workoutID, otherID); err != nil {
		t.Fatalf("Clone(personal in caller's library): %v", err)
	}
}

func TestWorkoutStore_Clone_UnapprovedProfessionalRefused(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	store := db.NewWorkoutStore(pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by IN ($1,$2)`, ownerID, otherID)
		pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2)`, ownerID, otherID)
	})

	for _, status := range []string{"private", "pending", "rejected"} {
		var workoutID string
		if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by, catalog_status)
			VALUES ($1, 'professional', $2, $3) RETURNING id`, "Draft listing "+status, ownerID, status).Scan(&workoutID); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Clone(ctx, workoutID, otherID); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("other Clone(%s professional): got %v, want no rows", status, err)
		}
		if _, err := store.Clone(ctx, workoutID, ownerID); err != nil {
			t.Errorf("owner Clone(%s professional): %v", status, err)
		}
	}
}

func TestWorkoutStore_GetPublic_UnapprovedProfessionalOwnerOnly(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	store := db.NewWorkoutStore(pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by IN ($1,$2)`, ownerID, otherID)
		pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2)`, ownerID, otherID)
	})

	for _, status := range []string{"private", "pending", "rejected"} {
		var workoutID string
		if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by, catalog_status)
			VALUES ($1, 'professional', $2, $3) RETURNING id`, "Unreviewed listing "+status, ownerID, status).Scan(&workoutID); err != nil {
			t.Fatal(err)
		}
		if _, err := store.GetPublic(ctx, workoutID, otherID); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("other GetPublic(%s professional): got %v, want no rows", status, err)
		}
		if _, err := store.GetPublic(ctx, workoutID, ownerID); err != nil {
			t.Errorf("owner GetPublic(%s professional): %v", status, err)
		}
	}
}

func TestSchedulingWrites_OtherUsersPersonalWorkoutRefused(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.UserWithProfile(t, pool, "user")
	otherID := testutil.UserWithProfile(t, pool, "user")

	var personalID, professionalID string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by)
		VALUES ('Private schedule source', 'personalized', $1) RETURNING id`, ownerID).Scan(&personalID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by, catalog_status)
		VALUES ('Listed schedule source', 'professional', $1, 'approved') RETURNING id`, ownerID).Scan(&professionalID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, table := range []string{"scheduled_workouts", "queued_workouts", "recurring_workouts", "weekly_queue_items"} {
			pool.Exec(ctx, `DELETE FROM `+table+` WHERE user_id IN ($1,$2)`, ownerID, otherID)
		}
		pool.Exec(ctx, `DELETE FROM coach_client_relationships WHERE coach_user_id IN ($1,$2)`, ownerID, otherID)
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by IN ($1,$2)`, ownerID, otherID)
		pool.Exec(ctx, `DELETE FROM user_profiles WHERE id IN ($1,$2)`, ownerID, otherID)
		pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2)`, ownerID, otherID)
	})

	scheduled := db.NewScheduledWorkoutStore(pool)
	queued := db.NewQueuedWorkoutStore(pool)
	recurring := db.NewRecurringWorkoutStore(pool)
	weekly := db.NewWeeklyQueueStore(pool)
	week := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

	if _, err := scheduled.Create(ctx, otherID, &personalID, "2026-12-01", nil); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("other scheduled Create(personal): got %v, want no rows", err)
	}
	if _, err := queued.Create(ctx, otherID, &personalID, "x", false, 1, nil, week); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("other queued Create(personal): got %v, want no rows", err)
	}
	if _, err := recurring.Create(ctx, otherID, &personalID, 1, 0); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("other recurring Create(personal): got %v, want no rows", err)
	}
	if _, err := weekly.Add(ctx, otherID, &personalID, week); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("other weekly Add(personal): got %v, want no rows", err)
	}
	own, err := recurring.Create(ctx, otherID, &professionalID, 1, 0)
	if err != nil {
		t.Fatalf("other recurring Create(approved professional): %v", err)
	}
	if _, err := recurring.Update(ctx, own.ID, otherID, &personalID, 1, 0); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("other recurring Update(personal): got %v, want no rows", err)
	}

	sw, err := scheduled.Create(ctx, ownerID, &personalID, "2026-12-01", nil)
	if err != nil {
		t.Fatalf("owner scheduled Create(personal): %v", err)
	}
	if sw.WorkoutName != "Private schedule source" {
		t.Errorf("owner workout_name = %q", sw.WorkoutName)
	}
	if _, err := queued.Create(ctx, ownerID, &personalID, "x", false, 1, nil, week); err != nil {
		t.Errorf("owner queued Create(personal): %v", err)
	}
	if _, err := weekly.Add(ctx, ownerID, &personalID, week); err != nil {
		t.Errorf("owner weekly Add(personal): %v", err)
	}

	// A coach's workout on a client's calendar (assigned before ADR 069 took
	// assigning out of the free app): the client may queue it too.
	if _, err := pool.Exec(ctx, `INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
		VALUES ($1, $2, 'active', now())`, ownerID, otherID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO scheduled_workouts (user_id, workout_id, date)
		VALUES ($1, $2, '2026-12-02')`, otherID, personalID); err != nil {
		t.Fatal(err)
	}
	if _, err := weekly.Add(ctx, otherID, &personalID, week); err != nil {
		t.Errorf("client weekly Add(scheduled for them): %v", err)
	}
}

func TestScheduledRowGrantsAccessOnlyFromCoachOrProgression(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.UserWithProfile(t, pool, "user")
	otherID := testutil.UserWithProfile(t, pool, "user")
	thirdID := testutil.UserWithProfile(t, pool, "user")
	store := db.NewWorkoutStore(pool)
	schedules := db.NewScheduledWorkoutStore(pool)
	enrollments := db.NewProgressionEnrollmentStore(pool)

	var workoutID, rootID, listingID string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by)
		VALUES ('Private scheduled source', 'personalized', $1) RETURNING id, root_id`, ownerID).Scan(&workoutID, &rootID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by, catalog_status)
		VALUES ('Draft listing', 'professional', $1, 'pending') RETURNING id`, ownerID).Scan(&listingID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ids := []string{ownerID, otherID, thirdID}
		pool.Exec(ctx, `DELETE FROM scheduled_workouts WHERE user_id = ANY($1::uuid[])`, ids)
		pool.Exec(ctx, `DELETE FROM user_workout_library WHERE user_id = ANY($1::uuid[])`, ids)
		pool.Exec(ctx, `DELETE FROM progression_enrollments WHERE user_id = ANY($1::uuid[])`, ids)
		pool.Exec(ctx, `DELETE FROM progressions WHERE created_by = ANY($1::uuid[])`, ids)
		pool.Exec(ctx, `DELETE FROM coach_client_relationships WHERE coach_user_id = ANY($1::uuid[])`, ids)
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by = ANY($1::uuid[])`, ids)
		pool.Exec(ctx, `DELETE FROM user_profiles WHERE id = ANY($1::uuid[])`, ids)
		pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1::uuid[])`, ids)
	})
	progression := func(owner, structure string, marketplace bool) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO progressions (name, created_by, structure, is_marketplace)
			VALUES ('Program', $1, $2, $3) RETURNING id`, owner, structure, marketplace).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	enroll := func(progressionID string) string {
		t.Helper()
		e, _, err := enrollments.Create(ctx, otherID, progressionID, "2026-12-07")
		if err != nil {
			t.Fatalf("enroll: %v", err)
		}
		return e.ID
	}
	week := []db.WeekAssignment{{WorkoutRootID: rootID, Version: 1, DayInWeek: 1, Date: "2026-12-07"}}
	refused := func(what string) {
		t.Helper()
		if _, err := store.GetWithExercises(ctx, workoutID, otherID); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("%s: GetWithExercises got %v, want no rows", what, err)
		}
		if _, err := store.Clone(ctx, workoutID, otherID); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("%s: Clone got %v, want no rows", what, err)
		}
	}
	// Each copy takes the "Copy of" name, so drop it before the next clone.
	dropCopies := func() {
		t.Helper()
		if _, err := pool.Exec(ctx, `DELETE FROM workouts WHERE created_by=$1`, otherID); err != nil {
			t.Fatal(err)
		}
	}
	listsRoot := `{"weeks":[{"days":[{"workoutRootId":"` + rootID + `"}]}]}`

	// A row written before scheduling was scoped, naming someone else's workout.
	if _, err := pool.Exec(ctx, `INSERT INTO scheduled_workouts (user_id, workout_id, date)
		VALUES ($1, $2, '2026-12-01'), ($1, $3, '2026-12-01')`, otherID, workoutID, listingID); err != nil {
		t.Fatal(err)
	}
	refused("stray row")
	if _, _, err := store.SetAdaptive(ctx, listingID, otherID, true, true); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("stray row: SetAdaptive(draft listing) got %v, want no rows", err)
	}

	// ScheduleWeek refuses a foreign root on the caller's own progression,
	// including one that lists the root without being by its author.
	for _, structure := range []string{"{}", listsRoot} {
		if _, err := schedules.ScheduleWeek(ctx, otherID, enroll(progression(otherID, structure, false)), 1, week); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("ScheduleWeek(foreign root, own progression %s): got %v, want no rows", structure, err)
		}
	}
	// A third user's private progression cannot be enrolled in (#3239); an
	// enrollment that predates that rule still grants no foreign root.
	thirdProgression := progression(thirdID, listsRoot, false)
	if _, _, err := enrollments.Create(ctx, otherID, thirdProgression, "2026-12-07"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Create(third user's private progression): got %v, want no rows", err)
	}
	var thirdEnrollment string
	if err := pool.QueryRow(ctx, `INSERT INTO progression_enrollments (user_id, progression_id, start_date)
		VALUES ($1, $2, '2026-12-07') RETURNING id`, otherID, thirdProgression).Scan(&thirdEnrollment); err != nil {
		t.Fatal(err)
	}
	if _, err := schedules.ScheduleWeek(ctx, otherID, thirdEnrollment, 1, week); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("ScheduleWeek(root listed by a third user's progression): got %v, want no rows", err)
	}

	// The author's marketplace progression that lists the workout lets its
	// enrollee schedule, see and copy it.
	if _, err := schedules.ScheduleWeek(ctx, otherID, enroll(progression(ownerID, listsRoot, true)), 1, week); err != nil {
		t.Fatalf("ScheduleWeek(author's progression): %v", err)
	}
	if _, err := store.GetWithExercises(ctx, workoutID, otherID); err != nil {
		t.Errorf("GetWithExercises(progression workout): %v", err)
	}
	if _, err := store.Clone(ctx, workoutID, otherID); err != nil {
		t.Errorf("Clone(progression workout): %v", err)
	}
	dropCopies()
	if _, err := pool.Exec(ctx, `DELETE FROM scheduled_workouts WHERE user_id=$1`, otherID); err != nil {
		t.Fatal(err)
	}

	// A client cannot schedule their coach's unscheduled workout themselves.
	if _, err := pool.Exec(ctx, `INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
		VALUES ($1, $2, 'active', now())`, ownerID, otherID); err != nil {
		t.Fatal(err)
	}
	refused("coach's unscheduled workout")
	if _, err := schedules.Create(ctx, otherID, &workoutID, "2026-12-01", nil); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("client Create(coach's workout): got %v, want no rows", err)
	}
	if _, err := schedules.ScheduleWeek(ctx, otherID, enroll(progression(otherID, "{}", false)), 1, week); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("client ScheduleWeek(coach's workout): got %v, want no rows", err)
	}

	// Once the coach's workout is on the client's calendar, the client may see
	// and copy it, and still may after the relationship ends.
	if _, err := pool.Exec(ctx, `INSERT INTO scheduled_workouts (user_id, workout_id, date)
		VALUES ($1, $2, '2026-12-01')`, otherID, workoutID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Clone(ctx, workoutID, otherID); err != nil {
		t.Fatalf("Clone(coach's workout scheduled for client): %v", err)
	}
	dropCopies()
	if _, err := pool.Exec(ctx, `UPDATE coach_client_relationships SET status='removed'
		WHERE coach_user_id=$1 AND client_user_id=$2`, ownerID, otherID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetWithExercises(ctx, workoutID, otherID); err != nil {
		t.Errorf("GetWithExercises(former coach's workout): %v", err)
	}
	if _, err := store.Clone(ctx, workoutID, otherID); err != nil {
		t.Errorf("Clone(former coach's workout): %v", err)
	}
}

func TestScheduledRow_CoachLibraryWorkoutVisibleToClient(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	authorID := testutil.UserWithProfile(t, pool, "user")
	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	store := db.NewWorkoutStore(pool)

	var workoutID, rootID string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, workout_type, created_by, catalog_status)
		VALUES ('Coach library pick', 'professional', $1, 'private') RETURNING id, root_id`, authorID).Scan(&workoutID, &rootID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ids := []string{authorID, coachID, clientID}
		pool.Exec(ctx, `DELETE FROM scheduled_workouts WHERE user_id = ANY($1::uuid[])`, ids)
		pool.Exec(ctx, `DELETE FROM user_workout_library WHERE user_id = ANY($1::uuid[])`, ids)
		pool.Exec(ctx, `DELETE FROM coach_client_relationships WHERE coach_user_id = ANY($1::uuid[])`, ids)
		pool.Exec(ctx, `DELETE FROM workouts WHERE created_by = ANY($1::uuid[])`, ids)
		pool.Exec(ctx, `DELETE FROM user_profiles WHERE id = ANY($1::uuid[])`, ids)
		pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1::uuid[])`, ids)
	})
	if _, err := pool.Exec(ctx, `INSERT INTO user_workout_library (user_id, workout_root_id, source)
		VALUES ($1, $2, 'assigned')`, coachID, rootID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
		VALUES ($1, $2, 'active', now())`, coachID, clientID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO scheduled_workouts (user_id, workout_id, date)
		VALUES ($1, $2, '2026-12-01')`, clientID, workoutID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetWithExercises(ctx, workoutID, clientID); err != nil {
		t.Errorf("GetWithExercises(coach's library workout): %v", err)
	}
	if _, err := store.Clone(ctx, workoutID, clientID); err != nil {
		t.Errorf("Clone(coach's library workout): %v", err)
	}
}
