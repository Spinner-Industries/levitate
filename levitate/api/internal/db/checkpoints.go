package db

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Fixed-load AMRAP checkpoints (ADR 031 Task 13). Every 6–8 weeks a user may
// test one lift per slot at a load held constant across checkpoints, so results
// compare as reps achieved with no formula in between. Checkpoints live in
// their own table, never in set_logs.
const (
	CheckpointSlotLower     = "lower"
	CheckpointSlotUpperPush = "upper_push"
	CheckpointSlotUpperPull = "upper_pull"

	CheckpointStatusScheduled = "scheduled"
	CheckpointStatusCompleted = "completed"

	// CheckpointMinInterval is the shortest gap after a completed checkpoint
	// before the next may be scheduled or recorded; CheckpointDueInterval is
	// when it is due.
	CheckpointMinInterval = 42 * 24 * time.Hour
	CheckpointDueInterval = 56 * 24 * time.Hour
	// CheckpointRestWindow is the rest required since the muscle was trained.
	CheckpointRestWindow = 48 * time.Hour
	// checkpointSameSession excludes the checkpoint's own session (warm-up sets
	// logged just before it) from the rest check.
	checkpointSameSession = 3 * time.Hour
	// CheckpointTimeOfDayTolerance is how far, in minutes of local clock time,
	// a checkpoint may drift from the slot's previous one.
	CheckpointTimeOfDayTolerance = 120
)

// CheckpointSlots lists the slots in display order: at most one lift each.
var CheckpointSlots = []string{CheckpointSlotLower, CheckpointSlotUpperPush, CheckpointSlotUpperPull}

// Standardisation conditions a result can fail. A result recorded with any of
// them is kept but marked not comparable.
const (
	CheckpointWarnNotFirstExercise          = "not_first_exercise"
	CheckpointWarnInsufficientRest          = "insufficient_rest"
	CheckpointWarnDifferentTimeOfDay        = "different_time_of_day"
	CheckpointWarnDifferentWarmup           = "different_warmup"
	CheckpointWarnDifferentEquipmentSetting = "different_equipment_setting"
	CheckpointWarnNoVolumeReduction         = "no_volume_reduction"
)

var (
	ErrInvalidCheckpointSlot      = errors.New("slot must be lower, upper_push or upper_pull")
	ErrInvalidCheckpointMovement  = errors.New("movement_name is required")
	ErrInvalidCheckpointLoad      = errors.New("load must be greater than zero")
	ErrInvalidCheckpointUnit      = errors.New("load_unit must be lb or kg")
	ErrInvalidCheckpointDate      = errors.New("scheduled_for is required")
	ErrInvalidCheckpointReps      = errors.New("reps must be zero or more")
	ErrInvalidCheckpointMinute    = errors.New("local_minute must be between 0 and 1439")
	ErrCheckpointProtocolChanged  = errors.New("a slot's movement, load, equipment setting and warm-up are held constant across checkpoints")
	ErrCheckpointTooSoon          = errors.New("a checkpoint needs at least six weeks since the previous one")
	ErrCheckpointAlreadyScheduled = errors.New("a checkpoint is already scheduled for this slot")
)

// CheckpointConditionsError reports unmet standardisation conditions on a
// result that was not acknowledged; nothing was recorded.
type CheckpointConditionsError struct {
	Warnings []string
}

func (e *CheckpointConditionsError) Error() string {
	return "standardisation conditions not met: " + strings.Join(e.Warnings, ", ")
}

type Checkpoint struct {
	ID                   string     `json:"id"`
	UserID               string     `json:"user_id"`
	Slot                 string     `json:"slot"`
	MovementName         string     `json:"movement_name"`
	Load                 float64    `json:"load"`
	LoadUnit             string     `json:"load_unit"`
	EquipmentSetting     string     `json:"equipment_setting"`
	Warmup               string     `json:"warmup"`
	ScheduledFor         time.Time  `json:"scheduled_for"`
	Status               string     `json:"status"`
	PerformedAt          *time.Time `json:"performed_at"`
	PerformedLocalMinute *int       `json:"performed_local_minute"`
	Reps                 *int       `json:"reps"`
	Warnings             []string   `json:"warnings"`
	// Comparable is false for a result recorded with unmet conditions.
	Comparable bool      `json:"comparable"`
	CreatedAt  time.Time `json:"created_at"`
}

// CheckpointSlot is one slot's state: what is scheduled, the completed
// history (newest first), and when the next checkpoint may be offered.
type CheckpointSlot struct {
	Slot      string       `json:"slot"`
	Scheduled *Checkpoint  `json:"scheduled"`
	History   []Checkpoint `json:"history"`
	// NextEligibleAt and DueAt are nil before the first completed checkpoint.
	NextEligibleAt *time.Time `json:"next_eligible_at"`
	DueAt          *time.Time `json:"due_at"`
	// Offered: nothing is scheduled and six weeks have passed (or none yet).
	Offered bool `json:"offered"`
}

// CheckpointRequest schedules a checkpoint. When the slot has a completed
// checkpoint its protocol is inherited; any protocol field given must match.
type CheckpointRequest struct {
	Slot             string    `json:"slot"`
	MovementName     string    `json:"movement_name"`
	Load             float64   `json:"load"`
	LoadUnit         string    `json:"load_unit"`
	EquipmentSetting *string   `json:"equipment_setting"`
	Warmup           *string   `json:"warmup"`
	ScheduledFor     time.Time `json:"scheduled_for"`
}

// CheckpointResult records a checkpoint. The booleans are the user's answers
// to the protocol questions; false (or omitted) is an unmet condition.
type CheckpointResult struct {
	Reps                 int       `json:"reps"`
	PerformedAt          time.Time `json:"performed_at"`
	LocalMinute          int       `json:"local_minute"`
	FirstExercise        bool      `json:"first_exercise"`
	SameWarmup           bool      `json:"same_warmup"`
	SameEquipmentSetting bool      `json:"same_equipment_setting"`
	VolumeReduced        bool      `json:"volume_reduced"`
	// AcknowledgeWarnings records a result despite unmet conditions.
	AcknowledgeWarnings bool `json:"acknowledge_warnings"`
}

func validCheckpointSlot(slot string) bool {
	for _, s := range CheckpointSlots {
		if s == slot {
			return true
		}
	}
	return false
}

// NextCheckpointEligible is the earliest time a checkpoint may follow last.
func NextCheckpointEligible(last Checkpoint) time.Time {
	return last.PerformedAt.Add(CheckpointMinInterval)
}

// BuildCheckpointSlots groups checkpoints by slot, in CheckpointSlots order.
func BuildCheckpointSlots(checkpoints []Checkpoint, now time.Time) []CheckpointSlot {
	out := make([]CheckpointSlot, 0, len(CheckpointSlots))
	for _, slot := range CheckpointSlots {
		s := CheckpointSlot{Slot: slot, History: []Checkpoint{}}
		for _, c := range checkpoints {
			if c.Slot != slot {
				continue
			}
			if c.Status == CheckpointStatusScheduled {
				c := c
				s.Scheduled = &c
			} else {
				s.History = append(s.History, c)
			}
		}
		// Newest first.
		for i := 1; i < len(s.History); i++ {
			for j := i; j > 0 && s.History[j].PerformedAt.After(*s.History[j-1].PerformedAt); j-- {
				s.History[j], s.History[j-1] = s.History[j-1], s.History[j]
			}
		}
		s.Offered = s.Scheduled == nil
		if len(s.History) > 0 {
			next := NextCheckpointEligible(s.History[0])
			due := s.History[0].PerformedAt.Add(CheckpointDueInterval)
			s.NextEligibleAt, s.DueAt = &next, &due
			s.Offered = s.Offered && !now.Before(next)
		}
		out = append(out, s)
	}
	return out
}

// minutesApart is the distance between two local clock times, wrapping at
// midnight.
func minutesApart(a, b int) int {
	d := a - b
	if d < 0 {
		d = -d
	}
	return min(d, 1440-d)
}

// CheckpointWarnings lists the unmet standardisation conditions of a result.
// previous is the slot's last completed checkpoint, if any.
func CheckpointWarnings(r CheckpointResult, previous *Checkpoint, insufficientRest bool) []string {
	warnings := []string{}
	if !r.FirstExercise {
		warnings = append(warnings, CheckpointWarnNotFirstExercise)
	}
	if insufficientRest {
		warnings = append(warnings, CheckpointWarnInsufficientRest)
	}
	if previous != nil && previous.PerformedLocalMinute != nil &&
		minutesApart(r.LocalMinute, *previous.PerformedLocalMinute) > CheckpointTimeOfDayTolerance {
		warnings = append(warnings, CheckpointWarnDifferentTimeOfDay)
	}
	if !r.SameWarmup {
		warnings = append(warnings, CheckpointWarnDifferentWarmup)
	}
	if !r.SameEquipmentSetting {
		warnings = append(warnings, CheckpointWarnDifferentEquipmentSetting)
	}
	if !r.VolumeReduced {
		warnings = append(warnings, CheckpointWarnNoVolumeReduction)
	}
	return warnings
}

type CheckpointStore struct {
	pool *pgxpool.Pool
}

func NewCheckpointStore(pool *pgxpool.Pool) *CheckpointStore {
	return &CheckpointStore{pool: pool}
}

const checkpointCols = `id, user_id, slot, movement_name, load, load_unit, equipment_setting, warmup,
	scheduled_for, status, performed_at, performed_local_minute, reps, warnings, created_at`

func scanCheckpoint(row interface{ Scan(...any) error }, c *Checkpoint) error {
	var minute *int16
	if err := row.Scan(&c.ID, &c.UserID, &c.Slot, &c.MovementName, &c.Load, &c.LoadUnit, &c.EquipmentSetting,
		&c.Warmup, &c.ScheduledFor, &c.Status, &c.PerformedAt, &minute, &c.Reps, &c.Warnings, &c.CreatedAt); err != nil {
		return err
	}
	if minute != nil {
		m := int(*minute)
		c.PerformedLocalMinute = &m
	}
	if c.Warnings == nil {
		c.Warnings = []string{}
	}
	c.Comparable = c.Status == CheckpointStatusCompleted && len(c.Warnings) == 0
	return nil
}

func (s *CheckpointStore) List(ctx context.Context, userID string) ([]Checkpoint, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+checkpointCols+` FROM amrap_checkpoints WHERE user_id=$1 ORDER BY scheduled_for DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	checkpoints := []Checkpoint{}
	for rows.Next() {
		var c Checkpoint
		if err := scanCheckpoint(rows, &c); err != nil {
			return nil, err
		}
		checkpoints = append(checkpoints, c)
	}
	return checkpoints, rows.Err()
}

// lastCompleted returns the slot's most recent completed checkpoint, or nil.
func lastCompleted(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, userID, slot string) (*Checkpoint, error) {
	var c Checkpoint
	err := scanCheckpoint(q.QueryRow(ctx,
		`SELECT `+checkpointCols+` FROM amrap_checkpoints
		 WHERE user_id=$1 AND slot=$2 AND status='completed'
		 ORDER BY performed_at DESC LIMIT 1`,
		userID, slot,
	), &c)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// Schedule creates a scheduled checkpoint. A slot with a completed checkpoint
// keeps that protocol and cannot be scheduled within six weeks of it.
func (s *CheckpointStore) Schedule(ctx context.Context, userID string, req CheckpointRequest) (Checkpoint, error) {
	if !validCheckpointSlot(req.Slot) {
		return Checkpoint{}, ErrInvalidCheckpointSlot
	}
	if req.ScheduledFor.IsZero() {
		return Checkpoint{}, ErrInvalidCheckpointDate
	}
	last, err := lastCompleted(ctx, s.pool, userID, req.Slot)
	if err != nil {
		return Checkpoint{}, err
	}
	movement := strings.TrimSpace(req.MovementName)
	equipment, warmup := "", ""
	if req.EquipmentSetting != nil {
		equipment = strings.TrimSpace(*req.EquipmentSetting)
	}
	if req.Warmup != nil {
		warmup = strings.TrimSpace(*req.Warmup)
	}
	if last != nil {
		if (movement != "" && !strings.EqualFold(movement, last.MovementName)) ||
			(req.Load != 0 && (req.Load != last.Load || req.LoadUnit != last.LoadUnit)) ||
			(req.EquipmentSetting != nil && equipment != last.EquipmentSetting) ||
			(req.Warmup != nil && warmup != last.Warmup) {
			return Checkpoint{}, ErrCheckpointProtocolChanged
		}
		if req.ScheduledFor.Before(NextCheckpointEligible(*last)) {
			return Checkpoint{}, ErrCheckpointTooSoon
		}
		movement, equipment, warmup = last.MovementName, last.EquipmentSetting, last.Warmup
		req.Load, req.LoadUnit = last.Load, last.LoadUnit
	}
	switch {
	case movement == "":
		return Checkpoint{}, ErrInvalidCheckpointMovement
	case req.Load <= 0:
		return Checkpoint{}, ErrInvalidCheckpointLoad
	case req.LoadUnit != "lb" && req.LoadUnit != "kg":
		return Checkpoint{}, ErrInvalidCheckpointUnit
	}

	var c Checkpoint
	err = scanCheckpoint(s.pool.QueryRow(ctx,
		`INSERT INTO amrap_checkpoints (user_id, slot, movement_name, load, load_unit, equipment_setting, warmup, scheduled_for)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		 RETURNING `+checkpointCols,
		userID, req.Slot, movement, req.Load, req.LoadUnit, equipment, warmup, req.ScheduledFor,
	), &c)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Checkpoint{}, ErrCheckpointAlreadyScheduled
	}
	return c, err
}

// Cancel deletes a scheduled checkpoint; completed ones are permanent.
func (s *CheckpointStore) Cancel(ctx context.Context, id, userID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM amrap_checkpoints WHERE id=$1 AND user_id=$2 AND status='scheduled'`,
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

// TrainedRecently reports whether, in the rest window before at, the user
// logged a set of the same movement or of any movement sharing one of its
// primary muscles. Sets in the hours just before at are the checkpoint's own
// session (its warm-up) and are ignored.
func (s *CheckpointStore) TrainedRecently(ctx context.Context, userID, movementName string, at time.Time) (bool, error) {
	var trained bool
	err := s.pool.QueryRow(ctx,
		`WITH target AS (
		     SELECT mm.muscle_id
		     FROM movements m
		     JOIN movement_muscles mm ON mm.movement_id = m.id AND mm.is_primary
		     WHERE LOWER(BTRIM(m.name)) = LOWER(BTRIM($2))
		 )
		 SELECT EXISTS (
		     SELECT 1
		     FROM set_logs sl
		     JOIN workout_logs wl ON wl.id = sl.workout_log_id
		     LEFT JOIN workout_exercises we ON we.id = sl.exercise_id
		     WHERE wl.created_by = $1
		       AND wl.date > $3::timestamptz - make_interval(hours => $4)
		       AND wl.date <= $3::timestamptz - make_interval(hours => $5)
		       AND (
		           LOWER(BTRIM(COALESCE(NULLIF(BTRIM(sl.movement_name), ''), we.exercise_name, we.movement_name, ''))) = LOWER(BTRIM($2))
		           OR EXISTS (
		               SELECT 1
		               FROM movement_muscles mm
		               LEFT JOIN movements m ON m.id = mm.movement_id
		               WHERE mm.is_primary
		                 AND mm.muscle_id IN (SELECT muscle_id FROM target)
		                 AND (mm.movement_id = we.movement_id
		                      OR LOWER(BTRIM(m.name)) = LOWER(BTRIM(COALESCE(NULLIF(BTRIM(sl.movement_name), ''), we.exercise_name, we.movement_name, ''))))
		           )
		       )
		 )`,
		userID, movementName, at, int(CheckpointRestWindow.Hours()), int(checkpointSameSession.Hours()),
	).Scan(&trained)
	return trained, err
}

// Record completes a scheduled checkpoint with the reps achieved. It refuses a
// result within six weeks of the slot's previous one, and returns a
// *CheckpointConditionsError, recording nothing, when conditions are unmet and
// the result was not acknowledged. An acknowledged result keeps its warnings.
func (s *CheckpointStore) Record(ctx context.Context, id, userID string, r CheckpointResult) (Checkpoint, error) {
	switch {
	case r.Reps < 0:
		return Checkpoint{}, ErrInvalidCheckpointReps
	case r.LocalMinute < 0 || r.LocalMinute > 1439:
		return Checkpoint{}, ErrInvalidCheckpointMinute
	}
	if r.PerformedAt.IsZero() {
		r.PerformedAt = time.Now()
	}
	var c Checkpoint
	err := scanCheckpoint(s.pool.QueryRow(ctx,
		`SELECT `+checkpointCols+` FROM amrap_checkpoints WHERE id=$1 AND user_id=$2 AND status='scheduled'`,
		id, userID,
	), &c)
	if err != nil {
		return Checkpoint{}, err
	}
	last, err := lastCompleted(ctx, s.pool, userID, c.Slot)
	if err != nil {
		return Checkpoint{}, err
	}
	if last != nil && r.PerformedAt.Before(NextCheckpointEligible(*last)) {
		return Checkpoint{}, ErrCheckpointTooSoon
	}
	trained, err := s.TrainedRecently(ctx, userID, c.MovementName, r.PerformedAt)
	if err != nil {
		return Checkpoint{}, err
	}
	warnings := CheckpointWarnings(r, last, trained)
	if len(warnings) > 0 && !r.AcknowledgeWarnings {
		return Checkpoint{}, &CheckpointConditionsError{Warnings: warnings}
	}
	err = scanCheckpoint(s.pool.QueryRow(ctx,
		`UPDATE amrap_checkpoints
		 SET status='completed', performed_at=$3, performed_local_minute=$4, reps=$5, warnings=$6
		 WHERE id=$1 AND user_id=$2 AND status='scheduled'
		 RETURNING `+checkpointCols,
		id, userID, r.PerformedAt, r.LocalMinute, r.Reps, warnings,
	), &c)
	return c, err
}
