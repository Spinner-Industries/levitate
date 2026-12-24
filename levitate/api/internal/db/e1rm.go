package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RIR-corrected estimated 1RM, computed only here so every
// client shares one definition. Effective reps = reps + rir, and
// e1RM = weight × (1 + effective_reps / 30). Correcting for closeness to failure
// is the point: an uncorrected estimate is biased by how hard a set was pushed,
// and that bias drifts with fatigue. It reads rir (populated from RPE writes
// too), never rpe.
const (
	E1RMMaxRIR           = 4
	E1RMMaxEffectiveReps = 12
)

// Sides of an estimate: a bilateral set is one estimate; a unilateral set is
// estimated per side, since each side carries its own load and reps.
const (
	SideBoth  = "both"
	SideLeft  = "left"
	SideRight = "right"
)

func EstimateE1RM(weight float64, reps, rir int) float64 {
	return weight * (1 + float64(reps+rir)/30)
}

// QualifyingE1RM estimates one side of a set, or reports false when it does not
// qualify: rir present and ≤ 4, at least one rep, effective reps ≤ 12, and a
// weight above zero. A set that fails is excluded, never clamped into range.
func QualifyingE1RM(weight *float64, reps, rir *int) (float64, bool) {
	if weight == nil || *weight <= 0 || reps == nil || *reps < 1 || rir == nil || *rir < 0 || *rir > E1RMMaxRIR {
		return 0, false
	}
	if *reps+*rir > E1RMMaxEffectiveReps {
		return 0, false
	}
	return EstimateE1RM(*weight, *reps, *rir), true
}

// E1RMSet is a logged set's e1RM inputs, with weights in one unit.
type E1RMSet struct {
	// SetType nil (not recorded) reads as working, the prescription default.
	SetType     *string
	Weight      *float64
	Reps        *int
	RIR         *int
	WeightRight *float64
	RepsRight   *int
	RIRRight    *int
	// TwoDumbbells is a lift done with a dumbbell in each hand, whose two
	// logged sides are one set (twoDumbbellsSQL).
	TwoDumbbells bool
}

// Joined is a two-dumbbell set logged each side at the same reps as the one
// set it is, at the two weights added: 40 and 40 counts as 80. Its RIR is the
// side nearer failure. Any other set is returned as it is, so different reps
// keep their per-side figures.
func (s E1RMSet) Joined() E1RMSet {
	if !s.TwoDumbbells || s.Weight == nil || s.WeightRight == nil || s.Reps == nil || s.RepsRight == nil || *s.Reps != *s.RepsRight {
		return s
	}
	total := *s.Weight + *s.WeightRight
	rir := s.RIR
	if rir == nil || (s.RIRRight != nil && *s.RIRRight < *rir) {
		rir = s.RIRRight
	}
	return E1RMSet{SetType: s.SetType, Weight: &total, Reps: s.Reps, RIR: rir, TwoDumbbells: true}
}

type SideE1RM struct {
	Side string
	E1RM float64
}

// Estimates returns the qualifying estimates of a set: one for a bilateral set
// or a joined two-dumbbell set, up to one per side for a unilateral set, none
// for anything but a working set.
func (s E1RMSet) Estimates() []SideE1RM {
	s = s.Joined()
	if s.SetType != nil && *s.SetType != "working" {
		return nil
	}
	if s.WeightRight == nil && s.RepsRight == nil && s.RIRRight == nil {
		if e, ok := QualifyingE1RM(s.Weight, s.Reps, s.RIR); ok {
			return []SideE1RM{{SideBoth, e}}
		}
		return nil
	}
	var out []SideE1RM
	if e, ok := QualifyingE1RM(s.Weight, s.Reps, s.RIR); ok {
		out = append(out, SideE1RM{SideLeft, e})
	}
	if e, ok := QualifyingE1RM(s.WeightRight, s.RepsRight, s.RIRRight); ok {
		out = append(out, SideE1RM{SideRight, e})
	}
	return out
}

// E1RMEstimate is the best qualifying e1RM of a group of sets on one side. It
// always carries how many sets qualified, so callers can judge sparsity.
type E1RMEstimate struct {
	Side           string  `json:"side"`
	E1RM           float64 `json:"e1rm"`
	QualifyingSets int     `json:"qualifying_sets"`
}

// BestE1RMs reduces sets to the best estimate per side (both, left, right),
// omitting sides with no qualifying set.
func BestE1RMs(sets []E1RMSet) []E1RMEstimate {
	bySide := map[string]*E1RMEstimate{}
	for _, set := range sets {
		for _, e := range set.Estimates() {
			best := bySide[e.Side]
			if best == nil {
				best = &E1RMEstimate{Side: e.Side}
				bySide[e.Side] = best
			}
			best.QualifyingSets++
			best.E1RM = max(best.E1RM, e.E1RM)
		}
	}
	out := []E1RMEstimate{}
	for _, side := range []string{SideBoth, SideLeft, SideRight} {
		if best := bySide[side]; best != nil {
			out = append(out, *best)
		}
	}
	return out
}

const kgPerLb = 0.45359237

// ConvertWeight converts between lb and kg.
func ConvertWeight(weight float64, from, to string) float64 {
	switch {
	case from == to:
		return weight
	case from == "lb" && to == "kg":
		return weight * kgPerLb
	case from == "kg" && to == "lb":
		return weight / kgPerLb
	}
	return weight
}

// SessionE1RM is one session's best estimate on one side.
type SessionE1RM struct {
	WorkoutLogID string    `json:"workout_log_id"`
	Date         time.Time `json:"date"`
	E1RMEstimate
}

// MovementE1RM is a movement's per-session estimates, oldest first, in Unit.
type MovementE1RM struct {
	HistoryKey   string        `json:"history_key"`
	MovementName string        `json:"movement_name"`
	Unit         string        `json:"unit"`
	Sessions     []SessionE1RM `json:"sessions"`
}

type E1RMStore struct {
	pool *pgxpool.Pool
}

func NewE1RMStore(pool *pgxpool.Pool) *E1RMStore {
	return &E1RMStore{pool: pool}
}

// ByMovement returns, for every movement with at least one qualifying set, the
// best qualifying e1RM of each session per side, in unit. Movements are keyed
// like LatestSetsPerExercise so history spans all of the user's workouts.
func (s *E1RMStore) ByMovement(ctx context.Context, userID, unit string) ([]MovementE1RM, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+historyKeySQL+` AS history_key,
		        `+movementNameSQL+`,
		        wl.id, wl.date, sl.set_type, COALESCE(sl.weight_unit, 'lb'),
		        sl.weight, sl.reps, sl.rir, sl.weight_right, sl.reps_right, sl.rir_right,
		        `+twoDumbbellsSQL+`
		 FROM set_logs sl
		 JOIN workout_logs wl ON wl.id = sl.workout_log_id
		 LEFT JOIN workout_exercises we ON we.id = sl.exercise_id
		 WHERE wl.created_by = $1 AND (sl.rir IS NOT NULL OR sl.rir_right IS NOT NULL)
		   AND `+historyKeySQL+` IS NOT NULL
		 ORDER BY history_key, wl.date, wl.id`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type session struct {
		id   string
		date time.Time
		sets []E1RMSet
	}
	type movement struct {
		key, name string
		sessions  []*session
	}
	var movements []*movement
	for rows.Next() {
		var key *string
		var name, logID, weightUnit string
		var date time.Time
		var set E1RMSet
		if err := rows.Scan(&key, &name, &logID, &date, &set.SetType, &weightUnit,
			&set.Weight, &set.Reps, &set.RIR, &set.WeightRight, &set.RepsRight, &set.RIRRight, &set.TwoDumbbells); err != nil {
			return nil, err
		}
		if key == nil {
			continue
		}
		for _, w := range []*float64{set.Weight, set.WeightRight} {
			if w != nil {
				*w = ConvertWeight(*w, weightUnit, unit)
			}
		}
		if len(movements) == 0 || movements[len(movements)-1].key != *key {
			movements = append(movements, &movement{key: *key, name: name})
		}
		m := movements[len(movements)-1]
		if len(m.sessions) == 0 || m.sessions[len(m.sessions)-1].id != logID {
			m.sessions = append(m.sessions, &session{id: logID, date: date})
		}
		cur := m.sessions[len(m.sessions)-1]
		cur.sets = append(cur.sets, set)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := []MovementE1RM{}
	for _, m := range movements {
		result := MovementE1RM{HistoryKey: m.key, MovementName: m.name, Unit: unit}
		for _, sess := range m.sessions {
			for _, e := range BestE1RMs(sess.sets) {
				result.Sessions = append(result.Sessions, SessionE1RM{WorkoutLogID: sess.id, Date: sess.date, E1RMEstimate: e})
			}
		}
		if len(result.Sessions) > 0 {
			out = append(out, result)
		}
	}
	return out, nil
}
