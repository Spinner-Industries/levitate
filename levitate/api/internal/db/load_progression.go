package db

import (
	"context"
	"time"
)

// FinalWorkingSet is one session's last working set of a movement, with the
// prescription it was logged against (ADR 031 Task 16). TargetWeight is in
// WeightUnit. RIR is the harder side's for a unilateral set.
type FinalWorkingSet struct {
	WorkoutLogID   string
	Date           time.Time
	ResistanceType *string
	WeightType     *string
	// Equipment is what the set was performed on: the snapshot a movement slot
	// set carries, else derived from its workout exercise (see EquipmentType).
	Equipment    string
	WeightUnit   string
	RIR          *int
	TargetRepsLo *int
	TargetRepsHi *int
	TargetRirLo  *int
	TargetRirHi  *int
	TargetWeight *float64
}

// equipmentExpr is a logged set's equipment: a movement slot set's snapshot,
// else EquipmentType of its workout exercise. A slot set logged without a
// choice has neither and comes out empty.
const equipmentExpr = `COALESCE(sl.equipment_type,
	CASE we.resistance_type
	    WHEN 'weight' THEN COALESCE(we.weight_type, '')
	    WHEN 'machine' THEN 'machine'
	    WHEN 'dumbbell' THEN 'dumbbell'
	    WHEN 'barbell' THEN 'barbell'
	    WHEN 'kettlebell' THEN 'kettlebell'
	    WHEN 'cable' THEN 'cable_pulley'
	    ELSE '' END)`

// FinalWorkingSets returns the user's most recent sessions of a movement on
// one equipment type, newest first, each reduced to its final working set on
// that equipment. The movement is matched by movement_id when there is one,
// otherwise by exercise name, across all of the user's workouts, so a plain
// exercise and a movement slot of the same movement share sessions only where
// the equipment matches.
func (s *WorkoutLogStore) FinalWorkingSets(ctx context.Context, userID string, movementID *string, exerciseName, equipment string, limit int) ([]FinalWorkingSet, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, date, resistance_type, weight_type, equipment, weight_unit, rir,
		        target_reps_lo, target_reps_hi, target_rir_lo, target_rir_hi, target_weight
		 FROM (
		     SELECT DISTINCT ON (wl.id)
		            wl.id, wl.date, wl.created_at, we.resistance_type, we.weight_type, `+equipmentExpr+` AS equipment,
		            COALESCE(sl.weight_unit, 'lb') AS weight_unit,
		            CASE WHEN sl.rir IS NULL THEN sl.rir_right
		                 WHEN sl.rir_right IS NULL THEN sl.rir
		                 ELSE LEAST(sl.rir, sl.rir_right) END AS rir,
		            sl.target_reps_lo, sl.target_reps_hi, sl.target_rir_lo, sl.target_rir_hi, sl.target_weight
		     FROM set_logs sl
		     JOIN workout_logs wl ON wl.id = sl.workout_log_id
		     JOIN workout_exercises we ON we.id = sl.exercise_id
		     WHERE wl.created_by = $1
		       AND (sl.set_type IS NULL OR sl.set_type = 'working')
		       AND (($2::uuid IS NOT NULL AND we.movement_id = $2::uuid)
		            OR ($2::uuid IS NULL AND LOWER(COALESCE(NULLIF(BTRIM(we.exercise_name), ''), BTRIM(we.movement_name))) = LOWER(BTRIM($3))))
		       AND `+equipmentExpr+` = $5
		     ORDER BY wl.id, sl.set_number DESC
		 ) final
		 ORDER BY date DESC, created_at DESC
		 LIMIT $4`,
		userID, movementID, exerciseName, limit, equipment,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FinalWorkingSet
	for rows.Next() {
		var f FinalWorkingSet
		if err := rows.Scan(&f.WorkoutLogID, &f.Date, &f.ResistanceType, &f.WeightType, &f.Equipment, &f.WeightUnit, &f.RIR,
			&f.TargetRepsLo, &f.TargetRepsHi, &f.TargetRirLo, &f.TargetRirHi, &f.TargetWeight); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
