package db_test

import (
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestUserReportStore_ContentTargetsAndRemoval(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_reports", "scheduled_workouts", "workout_logs", "progression_enrollments", "progressions", "workouts", "user_profiles", "users")
	ctx := context.Background()
	reporterID := testutil.UserWithProfile(t, pool, "user")
	reportedID := testutil.UserWithProfile(t, pool, "user")
	store := db.NewUserReportStore(pool)

	tests := []struct {
		contentType string
		seed        func(*testing.T) string
		childTable  string
	}{
		{"workout", func(t *testing.T) string {
			var id, sectionID string
			if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, created_by) VALUES ('reported workout',$1) RETURNING id`, reportedID).Scan(&id); err != nil {
				t.Fatal(err)
			}
			if err := pool.QueryRow(ctx, `INSERT INTO workout_sections (workout_id, name, sort_order) VALUES ($1, 'Main', 0) RETURNING id`, id).Scan(&sectionID); err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(ctx, `INSERT INTO workout_exercises (workout_id, movement_name, section_id) VALUES ($1,'child',$2)`, id, sectionID); err != nil {
				t.Fatal(err)
			}
			return id
		}, "workout_exercises"},
		{"progression", func(t *testing.T) string {
			var id string
			if err := pool.QueryRow(ctx, `INSERT INTO progressions (name, created_by) VALUES ('reported progression',$1) RETURNING id`, reportedID).Scan(&id); err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(ctx, `INSERT INTO progression_enrollments (user_id, progression_id, start_date) VALUES ($1,$2,current_date)`, reporterID, id); err != nil {
				t.Fatal(err)
			}
			return id
		}, "progression_enrollments"},
		{"scheduled_workout", func(t *testing.T) string {
			var id string
			if err := pool.QueryRow(ctx, `INSERT INTO scheduled_workouts (user_id,date) VALUES ($1,current_date) RETURNING id`, reportedID).Scan(&id); err != nil {
				t.Fatal(err)
			}
			return id
		}, ""},
		{"workout_log", func(t *testing.T) string {
			var workoutID string
			if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, created_by) VALUES ('reported workout',$1) RETURNING id`, reportedID).Scan(&workoutID); err != nil {
				t.Fatal(err)
			}
			var id string
			if err := pool.QueryRow(ctx, `INSERT INTO workout_logs (workout_id, created_by) VALUES ($1,$2) RETURNING id`, workoutID, reportedID).Scan(&id); err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(ctx, `INSERT INTO set_logs (workout_log_id,movement_name,set_number) VALUES ($1,'child',1)`, id); err != nil {
				t.Fatal(err)
			}
			return id
		}, "set_logs"},
	}

	for _, tt := range tests {
		t.Run(tt.contentType, func(t *testing.T) {
			id := tt.seed(t)
			belongs, err := store.ContentTargetBelongsToUser(ctx, tt.contentType, id, reportedID)
			if err != nil || !belongs {
				t.Fatalf("target ownership = %v, %v", belongs, err)
			}
			if belongs, err := store.ContentTargetBelongsToUser(ctx, tt.contentType, id, reporterID); err != nil || belongs {
				t.Fatalf("mismatched ownership = %v, %v", belongs, err)
			}
			target := &db.UserReportContentTarget{Type: tt.contentType, ID: id}
			report, err := store.Create(ctx, reporterID, reportedID, nil, "coaching", "reason", target)
			if err != nil {
				t.Fatal(err)
			}
			resolved, err := store.Resolve(ctx, report.ID, "remove_content")
			if err != nil {
				t.Fatal(err)
			}
			if resolved.ResolutionAction == nil || *resolved.ResolutionAction != "remove_content" {
				t.Fatalf("resolved = %+v", resolved)
			}
			var count int
			if err := pool.QueryRow(ctx, contentCountSQL(tt.contentType), id).Scan(&count); err != nil || count != 0 {
				t.Fatalf("target count = %d, %v", count, err)
			}
			if tt.childTable != "" {
				if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM `+tt.childTable).Scan(&count); err != nil || count != 0 {
					t.Fatalf("dependent count = %d, %v", count, err)
				}
			}
		})
	}
}

func TestUserReportStore_RemoveContentAlreadyDeletedAndRollback(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_reports", "workouts", "user_profiles", "users")
	ctx := context.Background()
	reporterID := testutil.UserWithProfile(t, pool, "user")
	reportedID := testutil.UserWithProfile(t, pool, "user")
	store := db.NewUserReportStore(pool)

	target := &db.UserReportContentTarget{Type: "workout", ID: "00000000-0000-0000-0000-000000000001"}
	report, err := store.Create(ctx, reporterID, reportedID, nil, "coaching", "deleted", target)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Resolve(ctx, report.ID, "remove_content"); err != nil {
		t.Fatalf("already deleted: %v", err)
	}

	var workoutID string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, created_by) VALUES ('protected',$1) RETURNING id`, reporterID).Scan(&workoutID); err != nil {
		t.Fatal(err)
	}
	target = &db.UserReportContentTarget{Type: "workout", ID: workoutID}
	report, err = store.Create(ctx, reportedID, reporterID, nil, "coaching", "rollback", target)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `CREATE OR REPLACE FUNCTION reject_test_delete() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'reject'; END $$`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `CREATE TRIGGER reject_test_delete BEFORE DELETE ON workouts FOR EACH ROW WHEN (OLD.id = '`+workoutID+`') EXECUTE FUNCTION reject_test_delete()`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DROP TRIGGER IF EXISTS reject_test_delete ON workouts`)
		_, _ = pool.Exec(ctx, `DROP FUNCTION IF EXISTS reject_test_delete()`)
	})
	if _, err := store.Resolve(ctx, report.ID, "remove_content"); err == nil {
		t.Fatal("expected deletion failure")
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM user_reports WHERE id=$1`, report.ID).Scan(&status); err != nil || status != "open" {
		t.Fatalf("status = %q, %v", status, err)
	}
}

func TestUserReportStore_RemoveContentDoesNotDeleteAfterOwnershipChanges(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_reports", "workouts", "user_profiles", "users")
	ctx := context.Background()
	reporterID := testutil.UserWithProfile(t, pool, "user")
	reportedID := testutil.UserWithProfile(t, pool, "user")
	newOwnerID := testutil.UserWithProfile(t, pool, "user")
	store := db.NewUserReportStore(pool)

	var workoutID string
	if err := pool.QueryRow(ctx, `INSERT INTO workouts (name, created_by) VALUES ('reported workout',$1) RETURNING id`, reportedID).Scan(&workoutID); err != nil {
		t.Fatal(err)
	}
	report, err := store.Create(ctx, reporterID, reportedID, nil, "coaching", "reason", &db.UserReportContentTarget{Type: "workout", ID: workoutID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE workouts SET created_by=$2 WHERE id=$1`, workoutID, newOwnerID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Resolve(ctx, report.ID, "remove_content"); err != nil {
		t.Fatal(err)
	}

	var ownerID string
	if err := pool.QueryRow(ctx, `SELECT created_by FROM workouts WHERE id=$1`, workoutID).Scan(&ownerID); err != nil {
		t.Fatalf("content was deleted: %v", err)
	}
	if ownerID != newOwnerID {
		t.Fatalf("owner = %s, want %s", ownerID, newOwnerID)
	}
}

func contentCountSQL(contentType string) string {
	switch contentType {
	case "workout":
		return `SELECT COUNT(*) FROM workouts WHERE id=$1`
	case "progression":
		return `SELECT COUNT(*) FROM progressions WHERE id=$1`
	case "scheduled_workout":
		return `SELECT COUNT(*) FROM scheduled_workouts WHERE id=$1`
	case "workout_log":
		return `SELECT COUNT(*) FROM workout_logs WHERE id=$1`
	default:
		panic(contentType)
	}
}
