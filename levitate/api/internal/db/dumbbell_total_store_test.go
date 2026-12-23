package db_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// dumbbellFixture is a user with one workout exercise of a movement whose pose
// holds load (nil for no pose).
type dumbbellFixture struct {
	t          *testing.T
	ctx        context.Context
	userID     string
	workoutID  string
	exerciseID string
}

func newDumbbellFixture(t *testing.T, load *string) (*dumbbellFixture, *db.E1RMStore, *db.PersonalRecordStore, *db.WorkoutLogStore) {
	t.Helper()
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	name := fmt.Sprint("Dumbbell Press ", time.Now().UnixNano())
	var pose []byte
	if load != nil {
		pose = testPoseJSON(t, setLoad(*load))
	}
	var movementID string
	if err := pool.QueryRow(ctx, `INSERT INTO movements (name, pose) VALUES ($1, $2::jsonb) RETURNING id`, name, pose).Scan(&movementID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
		pool.Exec(ctx, `DELETE FROM movements WHERE id = $1`, movementID)
	})
	w, err := db.NewWorkoutStore(pool).CreateWithOrigin(ctx, userID, "Push", "personalized", "youLead", "full", "ai", 90, 0, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var exerciseID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO workout_exercises (workout_id, movement_id, movement_name, exercise_name, exercise_type, section, section_id, sort_order)
		SELECT $1, $2, $3, $3, 'set', 'main', id, 0
		FROM workout_sections WHERE workout_id = $1 AND name = 'Main' RETURNING id`, w.ID, movementID, name).Scan(&exerciseID); err != nil {
		t.Fatal(err)
	}
	f := &dumbbellFixture{t: t, ctx: ctx, userID: userID, workoutID: w.ID, exerciseID: exerciseID}
	return f, db.NewE1RMStore(pool), db.NewPersonalRecordStore(pool), db.NewWorkoutLogStore(pool)
}

// log saves one set of the fixture's exercise in its own workout log.
func (f *dumbbellFixture) log(logs *db.WorkoutLogStore, set db.SetLogInput) {
	f.t.Helper()
	set.ExerciseID, set.SetNumber, set.WeightUnit = f.exerciseID, 1, "kg"
	if _, err := logs.Create(f.ctx, &f.workoutID, f.userID, "youLead", 600, nil, nil, db.Readiness{}, nil, nil, []db.SetLogInput{set}, nil); err != nil {
		f.t.Fatalf("Create: %v", err)
	}
}

// #155: on a two-dumbbell lift, 40 and 40 for the same reps is the same set as
// 80, for the estimated max and every record.
func TestTwoDumbbells_PerSideCountsAsTheTotal(t *testing.T) {
	dumbbells := "dumbbells"
	f, e1rms, records, logs := newDumbbellFixture(t, &dumbbells)
	f.log(logs, db.SetLogInput{Weight: f64(80), Reps: intPtr(8), RIR: intPtr(1)})
	f.log(logs, db.SetLogInput{Weight: f64(40), Reps: intPtr(8), RIR: intPtr(1), WeightRight: f64(40), RepsRight: intPtr(8), RIRRight: intPtr(1)})

	got, err := e1rms.ByMovement(f.ctx, f.userID, "kg")
	if err != nil {
		t.Fatalf("ByMovement: %v", err)
	}
	if len(got) != 1 || len(got[0].Sessions) != 2 {
		t.Fatalf("ByMovement = %+v, want one movement with two sessions", got)
	}
	for _, s := range got[0].Sessions {
		if s.Side != db.SideBoth || !approx(s.E1RM, 80*(1+9.0/30)) {
			t.Errorf("session = %+v, want %q at 80 × (1 + 9/30)", s, db.SideBoth)
		}
	}

	byKey, err := records.ByExercise(f.ctx, f.userID)
	if err != nil || len(byKey) != 1 {
		t.Fatalf("ByExercise = %+v, %v; want one movement", byKey, err)
	}
	r := byKey[0]
	wantRecord(t, "weight", r.Weight, 80, "kg")
	wantRecord(t, "e1rm", r.E1RM, 80*(1+9.0/30), "kg")
	wantRecord(t, "volume", r.Volume, 640, "kg")
	wantLadder(t, "ladder", r.RepLadder, []db.RepLadderEntry{{WeightKg: 80, Reps: 8}})
}

func TestTwoDumbbells_DifferentRepsKeepSides(t *testing.T) {
	dumbbells := "dumbbells"
	f, e1rms, records, logs := newDumbbellFixture(t, &dumbbells)
	f.log(logs, db.SetLogInput{Weight: f64(40), Reps: intPtr(8), RIR: intPtr(1), WeightRight: f64(40), RepsRight: intPtr(6), RIRRight: intPtr(1)})

	got, err := e1rms.ByMovement(f.ctx, f.userID, "kg")
	if err != nil || len(got) != 1 || len(got[0].Sessions) != 2 {
		t.Fatalf("ByMovement = %+v, %v; want a left and a right estimate", got, err)
	}
	byKey, err := records.ByExercise(f.ctx, f.userID)
	if err != nil || len(byKey) != 1 {
		t.Fatalf("ByExercise = %+v, %v", byKey, err)
	}
	wantRecord(t, "weight", byKey[0].Weight, 40, "kg")
	wantLadder(t, "ladder", byKey[0].RepLadder, []db.RepLadderEntry{{WeightKg: 40, Reps: 8}})
}

// One dumbbell, or no pose at all, keeps today's per-side figures.
func TestTwoDumbbells_SingleAndNoPoseUnchanged(t *testing.T) {
	single := "single"
	for name, load := range map[string]*string{"single": &single, "no pose": nil} {
		t.Run(name, func(t *testing.T) {
			f, e1rms, records, logs := newDumbbellFixture(t, load)
			f.log(logs, db.SetLogInput{Weight: f64(40), Reps: intPtr(8), RIR: intPtr(1), WeightRight: f64(40), RepsRight: intPtr(8), RIRRight: intPtr(1)})

			got, err := e1rms.ByMovement(f.ctx, f.userID, "kg")
			if err != nil || len(got) != 1 || len(got[0].Sessions) != 2 || got[0].Sessions[0].Side != db.SideLeft {
				t.Fatalf("ByMovement = %+v, %v; want a left and a right estimate", got, err)
			}
			byKey, err := records.ByExercise(f.ctx, f.userID)
			if err != nil || len(byKey) != 1 {
				t.Fatalf("ByExercise = %+v, %v", byKey, err)
			}
			wantRecord(t, "weight", byKey[0].Weight, 40, "kg")
			wantRecord(t, "e1rm", byKey[0].E1RM, 40*(1+9.0/30), "kg")
		})
	}
}
