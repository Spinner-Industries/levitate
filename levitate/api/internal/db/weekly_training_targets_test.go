package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestWeeklyTrainingTargets_CRUDAndOwnership(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := weekPlanUser(t, pool)
	otherID := weekPlanUser(t, pool)
	store := db.NewWeeklyTrainingTargetStore(pool)
	legs, three, four := "legs", 3, 4

	created, err := store.Create(ctx, userID, db.WeeklyTrainingTargetInput{Kind: "body_area", BodyArea: &legs, Unit: "sessions", MinPerWeek: &three})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.UserID != userID || created.Kind != "body_area" || *created.BodyArea != "legs" || *created.MinPerWeek != 3 || created.MaxPerWeek != nil || created.SubjectName != "legs" {
		t.Errorf("created = %+v", created)
	}
	if _, err := store.Create(ctx, userID, db.WeeklyTrainingTargetInput{Kind: "body_area", BodyArea: &legs, Unit: "sessions", MaxPerWeek: &four}); !errors.Is(err, db.ErrTargetDuplicate) {
		t.Errorf("second legs sessions target: err = %v, want ErrTargetDuplicate", err)
	}
	if _, err := store.Create(ctx, userID, db.WeeklyTrainingTargetInput{Kind: "body_area", BodyArea: &legs, Unit: "sets", MinPerWeek: &three}); err != nil {
		t.Errorf("legs sets is another unit: %v", err)
	}
	missing := "00000000-0000-0000-0000-000000000000"
	if _, err := store.Create(ctx, userID, db.WeeklyTrainingTargetInput{Kind: "family", FamilyID: &missing, Unit: "sets", MinPerWeek: &three}); !errors.Is(err, db.ErrTargetSubjectNotFound) {
		t.Errorf("unknown family: err = %v, want ErrTargetSubjectNotFound", err)
	}

	updated, err := store.Update(ctx, created.ID, userID, db.WeeklyTrainingTargetInput{Kind: "body_area", BodyArea: &legs, Unit: "sessions", MinPerWeek: &three, MaxPerWeek: &four})
	if err != nil || *updated.MaxPerWeek != 4 {
		t.Errorf("Update = %+v (%v), want max 4", updated, err)
	}
	if _, err := store.Update(ctx, created.ID, otherID, db.WeeklyTrainingTargetInput{Kind: "body_area", BodyArea: &legs, Unit: "sessions", MinPerWeek: &three}); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("another user's update: err = %v, want ErrNoRows", err)
	}
	if err := store.Delete(ctx, created.ID, otherID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("another user's delete: err = %v, want ErrNoRows", err)
	}
	if theirs, err := store.List(ctx, otherID); err != nil || len(theirs) != 0 {
		t.Errorf("another user's list = %v (%v), want empty", theirs, err)
	}
	if err := store.Delete(ctx, created.ID, userID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if mine, err := store.List(ctx, userID); err != nil || len(mine) != 1 || mine[0].Unit != "sets" {
		t.Errorf("list after delete = %+v (%v), want the sets target", mine, err)
	}
}

func TestWeeklyTrainingTargets_TableKeepsOneSubject(t *testing.T) {
	pool := testutil.Connect(t)
	userID := weekPlanUser(t, pool)
	// A movement target naming a body area breaks the subject check.
	if _, err := pool.Exec(context.Background(), `INSERT INTO weekly_training_targets (user_id, kind, body_area, unit, min_per_week)
		VALUES ($1, 'movement', 'legs', 'sets', 1)`, userID); err == nil {
		t.Error("a movement target without a movement was stored")
	}
	if _, err := pool.Exec(context.Background(), `INSERT INTO weekly_training_targets (user_id, kind, body_area, unit, min_per_week, max_per_week)
		VALUES ($1, 'body_area', 'legs', 'sets', 5, 2)`, userID); err == nil {
		t.Error("a target with min above max was stored")
	}
}

func TestWeekPlan_LoadsTheTargets(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := weekPlanUser(t, pool)
	area, one := "pull", 1
	if _, err := db.NewWeeklyTrainingTargetStore(pool).Create(ctx, userID, db.WeeklyTrainingTargetInput{Kind: "body_area", BodyArea: &area, Unit: "sessions", MinPerWeek: &one}); err != nil {
		t.Fatal(err)
	}
	plan, err := db.NewWeekPlanStore(pool).Get(ctx, userID, weekPlanMonday)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Targets) != 1 || *plan.Targets[0].BodyArea != "pull" {
		t.Errorf("targets = %+v, want the pull target", plan.Targets)
	}
}

func TestWeeklyTrainingTargets_NameTheirMovement(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := weekPlanUser(t, pool)
	var movementID string
	if err := pool.QueryRow(ctx, `INSERT INTO movements (name) VALUES ('Target Step-down ' || gen_random_uuid()) RETURNING id`).Scan(&movementID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM movements WHERE id=$1`, movementID) })
	two := 2
	created, err := db.NewWeeklyTrainingTargetStore(pool).Create(ctx, userID, db.WeeklyTrainingTargetInput{Kind: "movement", MovementID: &movementID, Unit: "sessions", MinPerWeek: &two})
	if err != nil {
		t.Fatal(err)
	}
	if len(created.SubjectName) < len("Target Step-down") || created.SubjectName[:16] != "Target Step-down" {
		t.Errorf("subject_name = %q, want the movement's name", created.SubjectName)
	}
}
