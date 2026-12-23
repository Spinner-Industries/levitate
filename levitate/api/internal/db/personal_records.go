package db

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Units of a PersonalRecord value.
const (
	RecordUnitKg      = "kg"
	RecordUnitSeconds = "s"
	RecordUnitMetres  = "m"
)

// PersonalRecord is one best (ADR 052). Set records name the set that holds
// them; the session-volume record names the workout log.
type PersonalRecord struct {
	Value        float64   `json:"value"`
	Unit         string    `json:"unit"`
	SetID        string    `json:"set_id,omitempty"`
	WorkoutLogID string    `json:"workout_log_id,omitempty"`
	AchievedAt   time.Time `json:"achieved_at"`
	// logID is the workout log the record was set in, for SetByLog.
	logID string
}

// RepLadderEntry is the most reps logged on one side at one kg weight.
type RepLadderEntry struct {
	WeightKg float64 `json:"weight_kg"`
	Reps     int     `json:"reps"`
}

// ExerciseRecords is every record the app recognises for one history_key.
// A record the user has no eligible history for is omitted.
type ExerciseRecords struct {
	HistoryKey   string           `json:"history_key"`
	MovementName string           `json:"movement_name"`
	Weight       *PersonalRecord  `json:"weight,omitempty"`
	E1RM         *PersonalRecord  `json:"e1rm,omitempty"`
	Volume       *PersonalRecord  `json:"volume,omitempty"`
	Duration     *PersonalRecord  `json:"duration,omitempty"`
	Distance     *PersonalRecord  `json:"distance,omitempty"`
	RepLadder    []RepLadderEntry `json:"rep_ladder"`
}

type PersonalRecordStore struct {
	pool *pgxpool.Pool
}

func NewPersonalRecordStore(pool *pgxpool.Pool) *PersonalRecordStore {
	return &PersonalRecordStore{pool: pool}
}

// ByExercise returns the user's records per history_key, keyed like
// BestSetsPerExercise. Weights are in kg and distances in metres; a distance in
// an unknown unit is excluded. Intensity records (weight, e1RM, duration,
// distance) take the better side of a unilateral set; volume sums both sides
// per workout log. A two-dumbbell set logged each side at the same reps counts
// as one set at its total (E1RMSet.Joined). The earliest set to reach a record
// holds it.
func (s *PersonalRecordStore) ByExercise(ctx context.Context, userID string) ([]ExerciseRecords, error) {
	return s.byExercise(ctx, userID, "", false)
}

// LogRecord is a record one workout log set: its best of Kind for the
// movement beat every earlier log's (ADR 060).
type LogRecord struct {
	HistoryKey   string  `json:"history_key"`
	MovementName string  `json:"movement_name"`
	Kind         string  `json:"kind"`
	Value        float64 `json:"value"`
	Unit         string  `json:"unit"`
}

// SetByLog returns the records userID's workout log logID set, as they stood
// when it was logged: for each movement, every weight, e1RM, volume, duration
// or distance record the log holds counting only it and the logs before it,
// where an earlier log already had one to beat. A first attempt at a
// movement sets nothing, as the in-workout record card does not fire for it.
func (s *PersonalRecordStore) SetByLog(ctx context.Context, userID, logID string) ([]LogRecord, error) {
	before, err := s.byExercise(ctx, userID, logID, false)
	if err != nil {
		return nil, err
	}
	through, err := s.byExercise(ctx, userID, logID, true)
	if err != nil {
		return nil, err
	}
	prior := make(map[string]ExerciseRecords, len(before))
	for _, ex := range before {
		prior[ex.HistoryKey] = ex
	}
	records := []LogRecord{}
	for _, ex := range through {
		p, ok := prior[ex.HistoryKey]
		if !ok {
			continue
		}
		for _, k := range []struct {
			kind      string
			now, then *PersonalRecord
		}{
			{"weight", ex.Weight, p.Weight},
			{"e1rm", ex.E1RM, p.E1RM},
			{"volume", ex.Volume, p.Volume},
			{"duration", ex.Duration, p.Duration},
			{"distance", ex.Distance, p.Distance},
		} {
			if k.now != nil && k.then != nil && k.now.logID == logID {
				records = append(records, LogRecord{HistoryKey: ex.HistoryKey, MovementName: ex.MovementName,
					Kind: k.kind, Value: k.now.Value, Unit: k.now.Unit})
			}
		}
	}
	return records, nil
}

// byExercise is ByExercise over the logs before throughLogID in (date, id)
// order, and throughLogID itself when inclusive; every log when it is "".
func (s *PersonalRecordStore) byExercise(ctx context.Context, userID, throughLogID string, inclusive bool) ([]ExerciseRecords, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+historyKeySQL+` AS history_key,
		        `+movementNameSQL+`,
		        sl.id, wl.id, wl.date, sl.set_type,
		        COALESCE(we.exercise_type, 'set') = 'set' AND sl.band_color IS NULL,
		        we.exercise_type = 'timer' OR (we.id IS NULL AND sl.weight IS NULL AND sl.weight_right IS NULL),
		        CASE WHEN sl.weight_unit = 'lb' THEN sl.weight * 0.45359237 ELSE sl.weight END,
		        CASE WHEN sl.weight_unit = 'lb' THEN sl.weight_right * 0.45359237 ELSE sl.weight_right END,
		        sl.reps, sl.reps_right, sl.rir, sl.rir_right,
		        sl.duration_seconds, sl.duration_seconds_right,
		        sl.distance * m.metres, sl.distance_right * m.metres,
		        `+setPoseLoadSQL+` IS NOT DISTINCT FROM 'dumbbells'
		 FROM set_logs sl
		 JOIN workout_logs wl ON wl.id = sl.workout_log_id
		 LEFT JOIN workout_exercises we ON we.id = sl.exercise_id
		 LEFT JOIN (VALUES ('m', 1.0::float8), ('km', 1000.0), ('mi', 1609.344), ('yd', 0.9144), ('ft', 0.3048))
		      AS m(unit, metres) ON m.unit = LOWER(BTRIM(sl.distance_unit))
		 WHERE wl.created_by = $1 AND `+historyKeySQL+` IS NOT NULL
		   AND ($2::text = ''
		        OR (wl.date, wl.id) < (SELECT c.date, c.id FROM workout_logs c WHERE c.id = NULLIF($2, '')::uuid)
		        OR ($3 AND wl.id = NULLIF($2, '')::uuid))
		 ORDER BY history_key, wl.date, wl.id, sl.set_number`,
		userID, throughLogID, inclusive,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []ExerciseRecords{}
	var cur *ExerciseRecords
	var ladder map[float64]int
	var volumeLogID string
	var volumeDate time.Time
	var volume float64
	flushVolume := func() {
		if cur != nil && volume > 0 && (cur.Volume == nil || volume > cur.Volume.Value) {
			cur.Volume = &PersonalRecord{Value: volume, Unit: RecordUnitKg, WorkoutLogID: volumeLogID, AchievedAt: volumeDate, logID: volumeLogID}
		}
		volume = 0
	}
	flush := func() {
		flushVolume()
		if cur == nil {
			return
		}
		for w, reps := range ladder {
			cur.RepLadder = append(cur.RepLadder, RepLadderEntry{WeightKg: w, Reps: reps})
		}
		slices.SortFunc(cur.RepLadder, func(a, b RepLadderEntry) int { return cmp.Compare(a.WeightKg, b.WeightKg) })
		if cur.Weight != nil || cur.E1RM != nil || cur.Volume != nil || cur.Duration != nil || cur.Distance != nil || len(cur.RepLadder) > 0 {
			out = append(out, *cur)
		}
	}

	for rows.Next() {
		var key *string
		var name, setID, logID string
		var date time.Time
		var weightEligible, timerEligible *bool
		var set E1RMSet
		var duration, durationRight *int
		var distance, distanceRight *float64
		if err := rows.Scan(&key, &name, &setID, &logID, &date, &set.SetType,
			&weightEligible, &timerEligible,
			&set.Weight, &set.WeightRight, &set.Reps, &set.RepsRight, &set.RIR, &set.RIRRight,
			&duration, &durationRight, &distance, &distanceRight, &set.TwoDumbbells); err != nil {
			return nil, err
		}
		if key == nil {
			continue
		}
		if cur == nil || cur.HistoryKey != *key {
			flush()
			cur = &ExerciseRecords{HistoryKey: *key, RepLadder: []RepLadderEntry{}}
			ladder = map[float64]int{}
			volumeLogID = ""
		}
		cur.MovementName = name
		if logID != volumeLogID {
			flushVolume()
			volumeLogID, volumeDate = logID, date
		}
		better := func(rec **PersonalRecord, value float64, unit string) {
			if value > 0 && (*rec == nil || value > (*rec).Value) {
				*rec = &PersonalRecord{Value: value, Unit: unit, SetID: setID, AchievedAt: date, logID: logID}
			}
		}

		if weightEligible != nil && *weightEligible {
			// Volume is the same either way; the rest count a pair as its total.
			joined := set.Joined()
			better(&cur.Weight, max(deref(joined.Weight), deref(joined.WeightRight)), RecordUnitKg)
			for _, e := range joined.Estimates() {
				better(&cur.E1RM, e.E1RM, RecordUnitKg)
			}
			for _, side := range []struct {
				weight *float64
				reps   *int
			}{{joined.Weight, joined.Reps}, {joined.WeightRight, joined.RepsRight}} {
				if side.weight != nil && *side.weight >= 0 && side.reps != nil && *side.reps >= 1 {
					// Rounded so an lb weight converts to one rung, not float noise.
					k := math.Round(*side.weight*100) / 100
					ladder[k] = max(ladder[k], *side.reps)
				}
			}
			volume += deref(set.Weight)*float64(deref(set.Reps)) + deref(set.WeightRight)*float64(deref(set.RepsRight))
		}
		if timerEligible != nil && *timerEligible {
			better(&cur.Duration, float64(max(deref(duration), deref(durationRight))), RecordUnitSeconds)
		}
		better(&cur.Distance, max(deref(distance), deref(distanceRight)), RecordUnitMetres)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	flush()
	return out, nil
}

func deref[T int | float64](p *T) T {
	if p == nil {
		return 0
	}
	return *p
}
