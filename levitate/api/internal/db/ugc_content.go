package db

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/ugc"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrObjectionableUGC = errors.New("content contains prohibited text")
var jsonUUID = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

type UGCContentValidator struct {
	pool   *pgxpool.Pool
	filter *ugc.Filter
}

func NewUGCContentValidator(pool *pgxpool.Pool, filter *ugc.Filter) *UGCContentValidator {
	return &UGCContentValidator{pool: pool, filter: filter}
}

func (v *UGCContentValidator) ValidateWorkout(ctx context.Context, workoutID string) error {
	return v.validateQuery(ctx, `
		WITH selected AS (SELECT id FROM workouts WHERE id=$1 OR root_id=$1)
		SELECT name FROM workouts WHERE id IN (SELECT id FROM selected)
		UNION ALL SELECT COALESCE(notes,'') FROM workouts WHERE id IN (SELECT id FROM selected)
		UNION ALL SELECT movement_name FROM workout_exercises WHERE workout_id IN (SELECT id FROM selected)
		UNION ALL SELECT exercise_name FROM workout_exercises WHERE workout_id IN (SELECT id FROM selected)
		UNION ALL SELECT COALESCE(notes,'') FROM workout_exercises WHERE workout_id IN (SELECT id FROM selected)
		UNION ALL SELECT COALESCE(s.notes,'') FROM workout_exercise_sets s JOIN workout_exercises e ON e.id=s.workout_exercise_id WHERE e.workout_id IN (SELECT id FROM selected)
		UNION ALL SELECT a.movement_name FROM workout_exercise_alternatives a JOIN workout_exercises e ON e.id=a.workout_exercise_id WHERE e.workout_id IN (SELECT id FROM selected)
		UNION ALL SELECT COALESCE(a.notes,'') FROM workout_exercise_alternatives a JOIN workout_exercises e ON e.id=a.workout_exercise_id WHERE e.workout_id IN (SELECT id FROM selected)
		UNION ALL SELECT COALESCE(i.notes,'') FROM workout_exercise_intervals i JOIN workout_exercises e ON e.id=i.workout_exercise_id WHERE e.workout_id IN (SELECT id FROM selected)
		UNION ALL SELECT COALESCE(c.notes,'') FROM workout_exercise_cardio c JOIN workout_exercises e ON e.id=c.workout_exercise_id WHERE e.workout_id IN (SELECT id FROM selected)
		UNION ALL SELECT m.name FROM movements m JOIN workout_exercises e ON e.movement_id=m.id WHERE e.workout_id IN (SELECT id FROM selected)
		UNION ALL SELECT COALESCE(m.notes,'') FROM movements m JOIN workout_exercises e ON e.movement_id=m.id WHERE e.workout_id IN (SELECT id FROM selected)
		UNION ALL SELECT COALESCE(m.instructions::text,'') FROM movements m JOIN workout_exercises e ON e.movement_id=m.id WHERE e.workout_id IN (SELECT id FROM selected)`, workoutID)
}

func (v *UGCContentValidator) ValidateProgression(ctx context.Context, progressionID string) error {
	var name string
	var description, goal *string
	var structure string
	if err := v.pool.QueryRow(ctx, `SELECT name, description, goal, structure FROM progressions WHERE id=$1`, progressionID).
		Scan(&name, &description, &goal, &structure); err != nil {
		return err
	}
	for _, text := range []string{name, stringValue(description), stringValue(goal)} {
		if v.filter.Rejects(text) {
			return ErrObjectionableUGC
		}
	}
	var graph any
	if json.Unmarshal([]byte(structure), &graph) == nil {
		if v.rejectJSONStrings(graph) {
			return ErrObjectionableUGC
		}
		for _, workoutID := range jsonUUID.FindAllString(structure, -1) {
			if err := v.ValidateWorkout(ctx, workoutID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (v *UGCContentValidator) ValidateEnrollment(ctx context.Context, enrollmentID string) error {
	var progressionID string
	if err := v.pool.QueryRow(ctx, `SELECT progression_id FROM progression_enrollments WHERE id=$1`, enrollmentID).Scan(&progressionID); err != nil {
		return err
	}
	return v.ValidateProgression(ctx, progressionID)
}

func (v *UGCContentValidator) ValidateRelationship(ctx context.Context, coachID, clientID string) error {
	if err := v.validateQuery(ctx, `
		SELECT name FROM workouts WHERE created_by IN ($1,$2)
		UNION ALL SELECT COALESCE(notes,'') FROM workouts WHERE created_by IN ($1,$2)
		UNION ALL SELECT name FROM progressions WHERE created_by IN ($1,$2)
		UNION ALL SELECT COALESCE(description,'') FROM progressions WHERE created_by IN ($1,$2)
		UNION ALL SELECT COALESCE(goal,'') FROM progressions WHERE created_by IN ($1,$2)
		UNION ALL SELECT structure FROM progressions WHERE created_by IN ($1,$2)
		UNION ALL SELECT name FROM movements WHERE created_by IN ($1,$2)
		UNION ALL SELECT COALESCE(notes,'') FROM movements WHERE created_by IN ($1,$2)
		UNION ALL SELECT COALESCE(instructions::text,'') FROM movements WHERE created_by IN ($1,$2)
		UNION ALL SELECT name FROM exercises WHERE created_by IN ($1,$2)
		UNION ALL SELECT movement_name FROM exercises WHERE created_by IN ($1,$2)
		UNION ALL SELECT COALESCE(notes,'') FROM exercises WHERE created_by IN ($1,$2)
		UNION ALL SELECT COALESCE(notes,'') FROM workout_logs WHERE created_by IN ($1,$2)
		UNION ALL SELECT COALESCE(notes,'') FROM scheduled_workouts WHERE user_id IN ($1,$2)
		UNION ALL SELECT sl.movement_name FROM set_logs sl JOIN workout_logs wl ON wl.id=sl.workout_log_id WHERE wl.created_by IN ($1,$2)
		UNION ALL SELECT eln.movement_name FROM exercise_log_notes eln JOIN workout_logs wl ON wl.id=eln.workout_log_id WHERE wl.created_by IN ($1,$2)
		UNION ALL SELECT eln.notes FROM exercise_log_notes eln JOIN workout_logs wl ON wl.id=eln.workout_log_id WHERE wl.created_by IN ($1,$2)`, coachID, clientID); err != nil {
		return err
	}
	rows, err := v.pool.Query(ctx, `SELECT id FROM workouts WHERE created_by IN ($1,$2)`, coachID, clientID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		if err := v.ValidateWorkout(ctx, id); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (v *UGCContentValidator) validateQuery(ctx context.Context, query string, args ...any) error {
	rows, err := v.pool.Query(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return err
		}
		if v.filter.Rejects(text) {
			return ErrObjectionableUGC
		}
	}
	return rows.Err()
}

func (v *UGCContentValidator) rejectJSONStrings(value any) bool {
	switch x := value.(type) {
	case string:
		return v.filter.Rejects(x)
	case []any:
		for _, item := range x {
			if v.rejectJSONStrings(item) {
				return true
			}
		}
	case map[string]any:
		for _, item := range x {
			if v.rejectJSONStrings(item) {
				return true
			}
		}
	}
	return false
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
