package db

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PlanSession is the session object stored in fitness_plan_weeks.sessions JSONB.
type PlanSession struct {
	ID                 string   `json:"id"`
	SuggestedDayOfWeek string   `json:"suggested_day_of_week"`
	Title              string   `json:"title"`
	Description        string   `json:"description"`
	DurationMinutes    int      `json:"duration_minutes"`
	GoalIDs            []string `json:"goal_ids"`
	// WorkoutRootID is the AI workout created for this session (ADR 031 Task
	// 15); sessions with the same title share one workout. WorkoutID is its
	// latest version, resolved on read so the engine's adjustments show up.
	WorkoutRootID string `json:"workout_root_id,omitempty"`
	WorkoutID     string `json:"workout_id,omitempty"`
	// Exercises is the generator's prescription, consumed when the workout is
	// created and not stored on the plan.
	Exercises []GeneratedExercise `json:"exercises,omitempty"`
}

// GeneratedExercise is one exercise in a generated resistance session.
type GeneratedExercise struct {
	Name        string `json:"name"`
	Sets        int    `json:"sets"`
	RepsLo      int    `json:"reps_lo"`
	RepsHi      int    `json:"reps_hi"`
	TargetRirLo *int   `json:"target_rir_lo"`
	TargetRirHi *int   `json:"target_rir_hi"`
	RestSec     *int   `json:"rest_sec"`
}

// FitnessPlanWeek is a single week row in fitness_plan_weeks.
type FitnessPlanWeek struct {
	ID         string        `json:"id"`
	PlanID     string        `json:"plan_id"`
	WeekNumber int           `json:"week_number"`
	WeekStart  string        `json:"week_start"` // "YYYY-MM-DD"
	Focus      string        `json:"focus"`
	Rationale  string        `json:"rationale"`
	Sessions   []PlanSession `json:"sessions"`
	ApprovedAt *time.Time    `json:"approved_at,omitempty"`
}

// FitnessPlan is the full plan with its weeks.
type FitnessPlan struct {
	ID          string            `json:"id"`
	UserID      string            `json:"user_id"`
	GeneratedAt time.Time         `json:"generated_at"`
	PlanSummary string            `json:"plan_summary"`
	Feedback    string            `json:"feedback"`
	Status      string            `json:"status"`
	Error       string            `json:"error,omitempty"` // set when Status == "failed"
	GoalIDs     []string          `json:"goal_ids"`
	Weeks       []FitnessPlanWeek `json:"weeks"`
}

type FitnessPlanStore struct {
	pool *pgxpool.Pool
}

func NewFitnessPlanStore(pool *pgxpool.Pool) *FitnessPlanStore {
	return &FitnessPlanStore{pool: pool}
}

// GetCurrent returns the most recently generated plan for the user with all its
// weeks. Returns pgx.ErrNoRows if none exists.
func (s *FitnessPlanStore) GetCurrent(ctx context.Context, userID string) (FitnessPlan, error) {
	var plan FitnessPlan
	var goalIDsJSON []byte
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, generated_at, plan_summary, feedback, status, COALESCE(error, ''), goal_ids
		 FROM fitness_plans
		 WHERE user_id = $1 AND status != 'superseded'
		 ORDER BY generated_at DESC
		 LIMIT 1`,
		userID,
	).Scan(&plan.ID, &plan.UserID, &plan.GeneratedAt, &plan.PlanSummary,
		&plan.Feedback, &plan.Status, &plan.Error, &goalIDsJSON)
	if err != nil {
		return FitnessPlan{}, err
	}
	if err := json.Unmarshal(goalIDsJSON, &plan.GoalIDs); err != nil {
		return FitnessPlan{}, fmt.Errorf("unmarshal goal_ids: %w", err)
	}
	if plan.GoalIDs == nil {
		plan.GoalIDs = []string{}
	}

	weeks, err := s.listWeeks(ctx, plan.ID)
	if err != nil {
		return FitnessPlan{}, err
	}
	plan.Weeks = weeks
	return plan, nil
}

// GetPlanByID returns the plan with the given ID, scoped to userID, with all
// its weeks. Returns pgx.ErrNoRows if not found or owned by a different user.
func (s *FitnessPlanStore) GetPlanByID(ctx context.Context, planID, userID string) (FitnessPlan, error) {
	var plan FitnessPlan
	var goalIDsJSON []byte
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, generated_at, plan_summary, feedback, status, COALESCE(error, ''), goal_ids
		 FROM fitness_plans
		 WHERE id = $1 AND user_id = $2`,
		planID, userID,
	).Scan(&plan.ID, &plan.UserID, &plan.GeneratedAt, &plan.PlanSummary,
		&plan.Feedback, &plan.Status, &plan.Error, &goalIDsJSON)
	if err != nil {
		return FitnessPlan{}, err
	}
	if err := json.Unmarshal(goalIDsJSON, &plan.GoalIDs); err != nil {
		return FitnessPlan{}, fmt.Errorf("unmarshal goal_ids: %w", err)
	}
	if plan.GoalIDs == nil {
		plan.GoalIDs = []string{}
	}
	weeks, err := s.listWeeks(ctx, plan.ID)
	if err != nil {
		return FitnessPlan{}, err
	}
	plan.Weeks = weeks
	return plan, nil
}

// CurrentPlan returns the most recent non-superseded plan for the user with all
// its weeks, or nil if no such plan exists.
func (s *FitnessPlanStore) CurrentPlan(ctx context.Context, userID string) (*FitnessPlan, error) {
	var plan FitnessPlan
	var goalIDsJSON []byte
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, generated_at, plan_summary, feedback, status, COALESCE(error, ''), goal_ids
		 FROM fitness_plans
		 WHERE user_id = $1 AND status != 'superseded'
		 ORDER BY generated_at DESC
		 LIMIT 1`,
		userID,
	).Scan(&plan.ID, &plan.UserID, &plan.GeneratedAt, &plan.PlanSummary,
		&plan.Feedback, &plan.Status, &plan.Error, &goalIDsJSON)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(goalIDsJSON, &plan.GoalIDs); err != nil {
		return nil, fmt.Errorf("unmarshal goal_ids: %w", err)
	}
	if plan.GoalIDs == nil {
		plan.GoalIDs = []string{}
	}
	weeks, err := s.listWeeks(ctx, plan.ID)
	if err != nil {
		return nil, err
	}
	plan.Weeks = weeks
	return &plan, nil
}

// SavePlan marks any existing active/draft plan as superseded, then inserts the
// new plan and its weeks in a single transaction.
func (s *FitnessPlanStore) SavePlan(ctx context.Context, userID, summary, feedback string, goalIDs []string, weeks []FitnessPlanWeek) (FitnessPlan, error) {
	if goalIDs == nil {
		goalIDs = []string{}
	}
	goalIDsJSON, err := json.Marshal(goalIDs)
	if err != nil {
		return FitnessPlan{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return FitnessPlan{}, err
	}
	defer tx.Rollback(ctx)

	if _, err = tx.Exec(ctx,
		`UPDATE fitness_plans SET status = 'superseded'
		 WHERE user_id = $1 AND status IN ('active', 'draft')`,
		userID,
	); err != nil {
		return FitnessPlan{}, err
	}

	var plan FitnessPlan
	var goalIDsRaw []byte
	err = tx.QueryRow(ctx,
		`INSERT INTO fitness_plans (user_id, plan_summary, feedback, goal_ids)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, user_id, generated_at, plan_summary, feedback, status, COALESCE(error, ''), goal_ids`,
		userID, summary, feedback, goalIDsJSON,
	).Scan(&plan.ID, &plan.UserID, &plan.GeneratedAt, &plan.PlanSummary,
		&plan.Feedback, &plan.Status, &plan.Error, &goalIDsRaw)
	if err != nil {
		return FitnessPlan{}, err
	}
	if err := json.Unmarshal(goalIDsRaw, &plan.GoalIDs); err != nil {
		return FitnessPlan{}, fmt.Errorf("unmarshal goal_ids: %w", err)
	}
	if plan.GoalIDs == nil {
		plan.GoalIDs = []string{}
	}

	planWeeks, err := insertPlanWeeks(ctx, tx, plan.ID, userID, weeks)
	if err != nil {
		return FitnessPlan{}, err
	}
	plan.Weeks = planWeeks

	if err := tx.Commit(ctx); err != nil {
		return FitnessPlan{}, err
	}
	return plan, nil
}

// insertPlanWeeks writes the plan's weeks (assigning session UUIDs and computing
// each week's start date from next Monday) within the given transaction, and
// creates an AI workout for each distinct session title that carries exercises.
// Used by SavePlan.
func insertPlanWeeks(ctx context.Context, tx pgx.Tx, planID, userID string, weeks []FitnessPlanWeek) ([]FitnessPlanWeek, error) {
	weekStart := nextPlanMonday(time.Now())
	type planWorkout struct{ id, rootID string }
	workoutsByTitle := map[string]planWorkout{}
	var planWeeks []FitnessPlanWeek
	for _, w := range weeks {
		ws := weekStart.AddDate(0, 0, (w.WeekNumber-1)*7).Format("2006-01-02")
		sessions := make([]PlanSession, len(w.Sessions))
		for i, sess := range w.Sessions {
			sgIDs := sess.GoalIDs
			if sgIDs == nil {
				sgIDs = []string{}
			}
			sessions[i] = PlanSession{
				ID:                 newUUID(),
				SuggestedDayOfWeek: sess.SuggestedDayOfWeek,
				Title:              sess.Title,
				Description:        sess.Description,
				DurationMinutes:    sess.DurationMinutes,
				GoalIDs:            sgIDs,
			}
			titleKey := strings.ToLower(strings.TrimSpace(sess.Title))
			pw, ok := workoutsByTitle[titleKey]
			if !ok && len(sess.Exercises) > 0 {
				id, rootID, err := createAIWorkout(ctx, tx, userID, sess.Title, sess.Description, sess.Exercises)
				if err != nil {
					return nil, err
				}
				if id != "" {
					pw = planWorkout{id: id, rootID: rootID}
					workoutsByTitle[titleKey] = pw
					ok = true
				}
			}
			if ok {
				sessions[i].WorkoutID = pw.id
				sessions[i].WorkoutRootID = pw.rootID
			}
		}
		sessionsJSON, err := json.Marshal(sessions)
		if err != nil {
			return nil, err
		}
		var pw FitnessPlanWeek
		var sessionsRaw []byte
		err = tx.QueryRow(ctx,
			`INSERT INTO fitness_plan_weeks (plan_id, week_number, week_start, focus, rationale, sessions)
			 VALUES ($1, $2, $3::date, $4, $5, $6)
			 RETURNING id, plan_id, week_number, week_start::text, focus, rationale, sessions, approved_at`,
			planID, w.WeekNumber, ws, w.Focus, w.Rationale, sessionsJSON,
		).Scan(&pw.ID, &pw.PlanID, &pw.WeekNumber, &pw.WeekStart,
			&pw.Focus, &pw.Rationale, &sessionsRaw, &pw.ApprovedAt)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(sessionsRaw, &pw.Sessions); err != nil {
			return nil, fmt.Errorf("unmarshal sessions: %w", err)
		}
		if pw.Sessions == nil {
			pw.Sessions = []PlanSession{}
		}
		planWeeks = append(planWeeks, pw)
	}
	if planWeeks == nil {
		planWeeks = []FitnessPlanWeek{}
	}
	return planWeeks, nil
}

// ApproveWeek sets approved_at = now() on the specified week, scoped to the
// plan owner via a join on fitness_plans.
func (s *FitnessPlanStore) ApproveWeek(ctx context.Context, planID string, weekNumber int, userID string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE fitness_plan_weeks fw
		 SET approved_at = now()
		 FROM fitness_plans fp
		 WHERE fw.plan_id = fp.id
		   AND fw.plan_id = $1
		   AND fw.week_number = $2
		   AND fp.user_id = $3`,
		planID, weekNumber, userID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (s *FitnessPlanStore) listWeeks(ctx context.Context, planID string) ([]FitnessPlanWeek, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, plan_id, week_number, week_start::text, focus, rationale, sessions, approved_at
		 FROM fitness_plan_weeks
		 WHERE plan_id = $1
		 ORDER BY week_number`,
		planID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var weeks []FitnessPlanWeek
	for rows.Next() {
		var w FitnessPlanWeek
		var sessionsRaw []byte
		if err := rows.Scan(&w.ID, &w.PlanID, &w.WeekNumber, &w.WeekStart,
			&w.Focus, &w.Rationale, &sessionsRaw, &w.ApprovedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(sessionsRaw, &w.Sessions); err != nil {
			return nil, fmt.Errorf("unmarshal sessions week %d: %w", w.WeekNumber, err)
		}
		if w.Sessions == nil {
			w.Sessions = []PlanSession{}
		}
		weeks = append(weeks, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if weeks == nil {
		weeks = []FitnessPlanWeek{}
	}
	if err := s.resolveSessionWorkouts(ctx, weeks); err != nil {
		return nil, err
	}
	return weeks, nil
}

// resolveSessionWorkouts points each session at the latest version of its AI
// workout, or clears the link if the user deleted it.
func (s *FitnessPlanStore) resolveSessionWorkouts(ctx context.Context, weeks []FitnessPlanWeek) error {
	var rootIDs []string
	for _, w := range weeks {
		for _, sess := range w.Sessions {
			if sess.WorkoutRootID != "" {
				rootIDs = append(rootIDs, sess.WorkoutRootID)
			}
		}
	}
	if len(rootIDs) == 0 {
		return nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT ON (root_id) root_id::text, id::text FROM workouts
		 WHERE root_id = ANY($1::uuid[]) AND deleted_at IS NULL
		 ORDER BY root_id, version DESC`, rootIDs)
	if err != nil {
		return err
	}
	defer rows.Close()
	latest := map[string]string{}
	for rows.Next() {
		var rootID, id string
		if err := rows.Scan(&rootID, &id); err != nil {
			return err
		}
		latest[rootID] = id
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range weeks {
		for j := range weeks[i].Sessions {
			sess := &weeks[i].Sessions[j]
			if sess.WorkoutRootID == "" {
				continue
			}
			sess.WorkoutID = latest[sess.WorkoutRootID]
			if sess.WorkoutID == "" {
				sess.WorkoutRootID = ""
			}
		}
	}
	return nil
}

// nextPlanMonday returns the Monday of next week from the given time, used as
// the start date for week 1 of a generated plan.
func nextPlanMonday(now time.Time) time.Time {
	t := now.UTC().Truncate(24 * time.Hour).AddDate(0, 0, 1)
	for t.Weekday() != time.Monday {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

// newUUID generates a random UUID v4 string.
func newUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
