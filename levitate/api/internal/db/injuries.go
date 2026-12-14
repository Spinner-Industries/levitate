package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	BodyPartNeck      = "neck"
	BodyPartShoulder  = "shoulder"
	BodyPartElbow     = "elbow"
	BodyPartForearm   = "forearm"
	BodyPartWrist     = "wrist"
	BodyPartChest     = "chest"
	BodyPartUpperBack = "upper_back"
	BodyPartLowerBack = "lower_back"
	BodyPartHip       = "hip"
	BodyPartGlute     = "glute"
	BodyPartQuad      = "quad"
	BodyPartHamstring = "hamstring"
	BodyPartCalf      = "calf"
	BodyPartKnee      = "knee"
	BodyPartAnkle     = "ankle"
	BodyPartFoot      = "foot"
	BodyPartOther     = "other"
)

const (
	InjuryTypeStrain       = "strain"
	InjuryTypeSprain       = "sprain"
	InjuryTypeTendinitis   = "tendinitis"
	InjuryTypeTendinopathy = "tendinopathy"
	InjuryTypeBursitis     = "bursitis"
	InjuryTypeFracture     = "fracture"
	InjuryTypeContusion    = "contusion"
	InjuryTypeOther        = "other"
)

var (
	ErrInvalidBodyPart   = errors.New("invalid body part")
	ErrInvalidInjuryType = errors.New("invalid injury type")
)

var validBodyParts = map[string]bool{
	BodyPartNeck:      true,
	BodyPartShoulder:  true,
	BodyPartElbow:     true,
	BodyPartForearm:   true,
	BodyPartWrist:     true,
	BodyPartChest:     true,
	BodyPartUpperBack: true,
	BodyPartLowerBack: true,
	BodyPartHip:       true,
	BodyPartGlute:     true,
	BodyPartQuad:      true,
	BodyPartHamstring: true,
	BodyPartCalf:      true,
	BodyPartKnee:      true,
	BodyPartAnkle:     true,
	BodyPartFoot:      true,
	BodyPartOther:     true,
}

var validInjuryTypes = map[string]bool{
	InjuryTypeStrain:       true,
	InjuryTypeSprain:       true,
	InjuryTypeTendinitis:   true,
	InjuryTypeTendinopathy: true,
	InjuryTypeBursitis:     true,
	InjuryTypeFracture:     true,
	InjuryTypeContusion:    true,
	InjuryTypeOther:        true,
}

type Injury struct {
	ID         string    `json:"id"`
	UserID     string    `json:"user_id"`
	Name       string    `json:"name"`
	BodyPart   string    `json:"body_part"`
	InjuryType string    `json:"injury_type"`
	Notes      string    `json:"notes"`
	CreatedAt  time.Time `json:"created_at"`
}

type ExercisePainLog struct {
	ID           string    `json:"id"`
	UserID       string    `json:"user_id"`
	InjuryID     string    `json:"injury_id"`
	ExerciseID   string    `json:"exercise_id"`
	WorkoutLogID *string   `json:"workout_log_id"`
	PainLevel    int       `json:"pain_level"`
	Notes        string    `json:"notes"`
	LoggedAt     time.Time `json:"logged_at"`
}

type ExercisePainLogWithExercise struct {
	ExercisePainLog
	ExerciseName string `json:"exercise_name"`
}

type ExercisePainLogWithInjury struct {
	ExercisePainLog
	InjuryName string `json:"injury_name"`
}

type InjuryStore struct {
	pool *pgxpool.Pool
}

func NewInjuryStore(pool *pgxpool.Pool) *InjuryStore {
	return &InjuryStore{pool: pool}
}

const injuryCols = `id, user_id, name, body_part, injury_type, notes, created_at`

func scanInjury(row interface{ Scan(...any) error }, inj *Injury) error {
	return row.Scan(&inj.ID, &inj.UserID, &inj.Name, &inj.BodyPart, &inj.InjuryType, &inj.Notes, &inj.CreatedAt)
}

const painLogCols = `id, user_id, injury_id, exercise_id, workout_log_id, pain_level, notes, logged_at`

func scanPainLog(row interface{ Scan(...any) error }, p *ExercisePainLog) error {
	var exerciseID *string
	err := row.Scan(&p.ID, &p.UserID, &p.InjuryID, &exerciseID, &p.WorkoutLogID, &p.PainLevel, &p.Notes, &p.LoggedAt)
	if err == nil && exerciseID != nil {
		p.ExerciseID = *exerciseID
	}
	return err
}

func (s *InjuryStore) List(ctx context.Context, userID string) ([]Injury, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+injuryCols+` FROM injuries WHERE user_id=$1 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	injuries := []Injury{}
	for rows.Next() {
		var inj Injury
		if err := scanInjury(rows, &inj); err != nil {
			return nil, err
		}
		injuries = append(injuries, inj)
	}
	return injuries, rows.Err()
}

func (s *InjuryStore) Create(ctx context.Context, userID, name, bodyPart, injuryType, notes string) (Injury, error) {
	if !validBodyParts[bodyPart] {
		return Injury{}, ErrInvalidBodyPart
	}
	if !validInjuryTypes[injuryType] {
		return Injury{}, ErrInvalidInjuryType
	}
	var inj Injury
	err := scanInjury(s.pool.QueryRow(ctx,
		`INSERT INTO injuries (user_id, name, body_part, injury_type, notes)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING `+injuryCols,
		userID, name, bodyPart, injuryType, notes,
	), &inj)
	return inj, err
}

func (s *InjuryStore) Update(ctx context.Context, id, userID, name, bodyPart, injuryType, notes string) (Injury, error) {
	if !validBodyParts[bodyPart] {
		return Injury{}, ErrInvalidBodyPart
	}
	if !validInjuryTypes[injuryType] {
		return Injury{}, ErrInvalidInjuryType
	}
	var inj Injury
	err := scanInjury(s.pool.QueryRow(ctx,
		`UPDATE injuries SET name=$3, body_part=$4, injury_type=$5, notes=$6
		 WHERE id=$1 AND user_id=$2
		 RETURNING `+injuryCols,
		id, userID, name, bodyPart, injuryType, notes,
	), &inj)
	return inj, err
}

func (s *InjuryStore) Delete(ctx context.Context, id, userID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM injuries WHERE id=$1 AND user_id=$2`,
		id, userID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// LogPain records an exercise pain entry. Scopes injuryID to userID via join
// so a user cannot log pain against another user's injury.
// exerciseID should be a workout_exercises.id; pass nil or "" if unavailable.
func (s *InjuryStore) LogPain(ctx context.Context, userID, injuryID string, exerciseID *string, workoutLogID *string, painLevel int, notes string) (ExercisePainLog, error) {
	var p ExercisePainLog
	// exercise_id is NULLIF'd the same way set logging does it (see
	// workout_logs.go): an exercise added mid-session has a client-generated
	// UUID with no workout_exercises row behind it, so the client sends "" and
	// we store NULL rather than violating the FK. Nullable since migration 067.
	err := scanPainLog(s.pool.QueryRow(ctx,
		`INSERT INTO exercise_pain_logs (user_id, injury_id, exercise_id, workout_log_id, pain_level, notes)
		 SELECT $1, i.id, NULLIF($3,'')::uuid, $4, $5, $6
		 FROM injuries i
		 WHERE i.id=$2 AND i.user_id=$1
		 RETURNING `+painLogCols,
		userID, injuryID, exerciseID, workoutLogID, painLevel, notes,
	), &p)
	return p, err
}

func (s *InjuryStore) PainHistory(ctx context.Context, injuryID, userID string, limit int) ([]ExercisePainLogWithExercise, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT epl.id, epl.user_id, epl.injury_id, epl.exercise_id, epl.workout_log_id,
		        epl.pain_level, epl.notes, epl.logged_at, COALESCE(we.exercise_name, '') AS exercise_name
		 FROM exercise_pain_logs epl
		 LEFT JOIN workout_exercises we ON we.id = epl.exercise_id
		 WHERE epl.injury_id=$1 AND epl.user_id=$2
		 ORDER BY epl.logged_at DESC
		 LIMIT $3`,
		injuryID, userID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []ExercisePainLogWithExercise
	for rows.Next() {
		var p ExercisePainLogWithExercise
		if err := rows.Scan(
			&p.ID, &p.UserID, &p.InjuryID, &p.ExerciseID, &p.WorkoutLogID,
			&p.PainLevel, &p.Notes, &p.LoggedAt, &p.ExerciseName,
		); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

func (s *InjuryStore) PainHistoryForExercise(ctx context.Context, exerciseID, userID string) ([]ExercisePainLogWithInjury, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT epl.id, epl.user_id, epl.injury_id, epl.exercise_id, epl.workout_log_id,
		        epl.pain_level, epl.notes, epl.logged_at, i.name
		 FROM exercise_pain_logs epl
		 JOIN injuries i ON i.id = epl.injury_id
		 WHERE epl.exercise_id=$1 AND epl.user_id=$2
		 ORDER BY epl.logged_at DESC`,
		exerciseID, userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []ExercisePainLogWithInjury
	for rows.Next() {
		var p ExercisePainLogWithInjury
		if err := rows.Scan(
			&p.ID, &p.UserID, &p.InjuryID, &p.ExerciseID, &p.WorkoutLogID,
			&p.PainLevel, &p.Notes, &p.LoggedAt, &p.InjuryName,
		); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}
