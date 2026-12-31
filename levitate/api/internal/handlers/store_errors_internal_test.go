package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

func TestWriteStoreError(t *testing.T) {
	const id = "00000000-0000-0000-0000-000000000000"
	for _, tc := range []struct {
		name string
		err  error
		ids  []string
		code int
		body string
	}{
		{"missing row", pgx.ErrNoRows, nil, http.StatusNotFound, "gone fishing"},
		{"wrapped missing row", fmt.Errorf("get: %w", pgx.ErrNoRows), []string{id}, http.StatusNotFound, "gone fishing"},
		{"any other error", errors.New("connection refused"), nil, http.StatusInternalServerError, "database error"},
		{"any other error with an id", errors.New("connection refused"), []string{id}, http.StatusInternalServerError, "database error"},
		{"malformed id", errors.New("invalid input syntax"), []string{id, "nope"}, http.StatusNotFound, "gone fishing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			writeStoreError(w, httptest.NewRequest("GET", "/", nil), tc.err, "Test", "gone fishing", tc.ids...)
			if w.Code != tc.code || strings.TrimSpace(w.Body.String()) != tc.body {
				t.Errorf("got %d %q, want %d %q", w.Code, w.Body.String(), tc.code, tc.body)
			}
		})
	}
}

// Every handler that used to answer 404 for any error, and every one that
// answered 500 for a missing row, against a database it cannot reach: a
// well-formed id is a 500, a malformed one is still a 404.
func TestHandlers_DatabaseFailureIsNotNotFound(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://nobody@127.0.0.1:1/none")
	if err != nil {
		t.Fatal(err)
	}
	pool.Close()

	workouts := NewWorkoutHandler(db.NewWorkoutStore(pool), "")
	exercises := NewExerciseHandler(db.NewExerciseStore(pool), "")
	movements := &MovementHandler{store: db.NewMovementStore(pool)}
	progressions := NewProgressionHandler(db.NewProgressionStore(pool))
	enrollments := NewProgressionEnrollmentHandler(db.NewProgressionEnrollmentStore(pool), db.NewScheduledWorkoutStore(pool))
	scheduled := NewScheduledWorkoutHandler(db.NewScheduledWorkoutStore(pool))
	recurring := NewRecurringWorkoutHandler(db.NewRecurringWorkoutStore(pool))
	queue := NewWeeklyQueueHandler(db.NewWeeklyQueueStore(pool), db.NewScheduledWorkoutStore(pool))
	goals := NewFitnessGoalHandler(db.NewFitnessGoalStore(pool))
	documents := NewUserDocumentHandler(db.NewUserDocumentStore(pool))
	injuries := NewInjuryHandler(db.NewInjuryStore(pool), "")
	gyms := NewGymHandler(db.NewGymStore(pool))
	bands := NewBandTypeHandler(db.NewBandTypeStore(pool))
	machines := NewMachineTypeHandler(db.NewMachineTypeStore(pool))
	resistance := NewResistanceTypeHandler(db.NewResistanceTypeStore(pool))
	weight := NewWeightTypeHandler(db.NewWeightTypeStore(pool))

	const id = "11111111-1111-1111-1111-111111111111"
	const goal = `{"title":"t","category":"strength","target_date":"2027-01-01"}`
	const label = `{"name":"n","label":"l"}`
	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		body    string
	}{
		{"WorkoutHandler.Get", workouts.Get, ``},
		{"WorkoutHandler.MyGet", workouts.MyGet, ``},
		{"WorkoutHandler.MyUpdate", workouts.MyUpdate, `{"name":"n"}`},
		{"WorkoutHandler.Clone", workouts.Clone, ``},
		{"WorkoutHandler.MyDelete", workouts.MyDelete, ``},
		{"WorkoutHandler.AddExercise", workouts.AddExercise, `{"exercise_name":"n"}`},
		{"WorkoutHandler.UpdateExercise", workouts.UpdateExercise, `{"exercise_name":"n"}`},
		{"WorkoutHandler.ReorderExercises", workouts.ReorderExercises, `{"exercise_ids":["` + id + `"]}`},
		{"WorkoutHandler.CreateSuperset", workouts.CreateSuperset, `{"name":"n"}`},
		{"WorkoutHandler.UpdateSuperset", workouts.UpdateSuperset, `{"name":"n"}`},
		{"WorkoutHandler.CreateSupersetWithExercises", workouts.CreateSupersetWithExercises, `{"name":"n","exercise_ids":["` + id + `","` + id + `"]}`},
		{"WorkoutHandler.DeleteSuperset", workouts.DeleteSuperset, ``},
		{"WorkoutHandler.CreateSection", workouts.CreateSection, `{"name":"n"}`},
		{"WorkoutHandler.UpdateSection", workouts.UpdateSection, `{"name":"n"}`},
		{"WorkoutHandler.DeleteSection", workouts.DeleteSection, ``},
		{"WorkoutHandler.ReorderSections", workouts.ReorderSections, `{"section_ids":["` + id + `"]}`},
		{"WorkoutHandler.SetExerciseAlternatives", workouts.SetExerciseAlternatives, `{"alternatives":[]}`},
		{"WorkoutHandler.SetExerciseSets", workouts.SetExerciseSets, `{"sets":[]}`},
		{"WorkoutHandler.SetExerciseInterval", workouts.SetExerciseInterval, `{"work_duration_sec":20,"rest_duration_sec":10,"rounds":8}`},
		{"WorkoutHandler.SetExerciseCardio", workouts.SetExerciseCardio, `{"modality":"run"}`},
		{"WorkoutHandler.PrependRotatorCuffWarmup", workouts.PrependRotatorCuffWarmup, ``},
		{"WorkoutHandler.LibraryAdd", workouts.LibraryAdd, `{"workout_id":"{id}"}`},
		{"WorkoutHandler.LibraryRemove", workouts.LibraryRemove, ``},
		{"ExerciseHandler.MyUpdate", exercises.MyUpdate, `{"name":"n"}`},
		{"ExerciseHandler.Clone", exercises.Clone, ``},
		{"ExerciseHandler.MySubmit", exercises.MySubmit, ``},
		{"ExerciseHandler.MyDelete", exercises.MyDelete, ``},
		{"MovementHandler.MyUpdate", movements.MyUpdate, `{"name":"n"}`},
		{"MovementHandler.MySubmit", movements.MySubmit, ``},
		{"MovementHandler.MyDelete", movements.MyDelete, ``},
		{"ProgressionHandler.MyGet", progressions.MyGet, ``},
		{"ProgressionHandler.GetByID", progressions.GetByID, ``},
		{"ProgressionHandler.MyUpdate", progressions.MyUpdate, `{"name":"n"}`},
		{"ProgressionHandler.MyDelete", progressions.MyDelete, ``},
		{"ProgressionEnrollmentHandler.Update", enrollments.Update, `{}`},
		{"ProgressionEnrollmentHandler.Delete", enrollments.Delete, ``},
		{"ScheduledWorkoutHandler.Delete", scheduled.Delete, ``},
		{"RecurringWorkoutHandler.Delete", recurring.Delete, ``},
		{"WeeklyQueueHandler.Remove", queue.Remove, ``},
		{"WeeklyQueueHandler.AssignDate", queue.AssignDate, `{"date":"2027-01-01"}`},
		{"FitnessGoalHandler.Update", goals.Update, goal},
		{"FitnessGoalHandler.Delete", goals.Delete, ``},
		{"FitnessGoalHandler.Complete", goals.Complete, ``},
		{"FitnessGoalHandler.Abandon", goals.Abandon, ``},
		{"UserDocumentHandler.Delete", documents.Delete, ``},
		{"InjuryHandler.Delete", injuries.Delete, ``},
		{"GymHandler.Update", gyms.Update, `{"name":"n"}`},
		{"GymHandler.Delete", gyms.Delete, ``},
		{"BandTypeHandler.MySubmit", bands.MySubmit, ``},
		{"BandTypeHandler.MyDelete", bands.MyDelete, ``},
		{"BandTypeHandler.AdminSoftDelete", bands.AdminSoftDelete, ``},
		{"MachineTypeHandler.MySubmit", machines.MySubmit, ``},
		{"MachineTypeHandler.AdminSoftDelete", machines.AdminSoftDelete, ``},
		{"ResistanceTypeHandler.AdminUpdate", resistance.AdminUpdate, label},
		{"ResistanceTypeHandler.AdminDelete", resistance.AdminDelete, ``},
		{"WeightTypeHandler.AdminUpdate", weight.AdminUpdate, label},
		{"WeightTypeHandler.AdminDelete", weight.AdminDelete, ``},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for given, want := range map[string]int{id: http.StatusInternalServerError, "not-a-uuid": http.StatusNotFound} {
				params := chi.NewRouteContext()
				for _, name := range []string{"id", "workoutId", "exerciseId", "supersetId", "sectionId"} {
					params.URLParams.Add(name, given)
				}
				r := httptest.NewRequest("POST", "/", strings.NewReader(strings.ReplaceAll(tc.body, "{id}", given)))
				r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, params))
				w := httptest.NewRecorder()
				tc.handler(w, r)
				if w.Code != want {
					t.Errorf("id %s: got %d %q, want %d", given, w.Code, w.Body.String(), want)
				}
				if want == http.StatusInternalServerError && strings.TrimSpace(w.Body.String()) != "database error" {
					t.Errorf("id %s: body %q, want database error", given, w.Body.String())
				}
			}
		})
	}

	// A movement page is looked up by slug or id, so its slug is never malformed.
	params := chi.NewRouteContext()
	params.URLParams.Add("slug", "bench-press")
	r := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	movements.GetBySlug(w, r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, params)))
	if w.Code != http.StatusInternalServerError {
		t.Errorf("MovementHandler.GetBySlug: got %d, want 500", w.Code)
	}
}
