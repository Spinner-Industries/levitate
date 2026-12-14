package db_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

const noMovementMigration = "../migrations/20261204010213_no_figure_for_families_without_movement.sql"

// The no_figure_for_families_without_movement migration (#3156), run twice: a
// catalog family with no movement, or only a deleted one, and no figure of its
// own ("Rest and Reflect") gets no figure; one with its own figure, one under
// a movement, a reviewed one and a custom one are left alone.
func TestNoFigureForFamiliesWithoutMovement(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	migration, err := os.ReadFile(noMovementMigration)
	if err != nil {
		t.Fatal(err)
	}
	up, _, ok := strings.Cut(string(migration), "-- +goose Down")
	if !ok {
		t.Fatal("migration has no Down section")
	}

	const v1 = `{"v":1,"frames":[{"h":[80,26],"s":[80,39],"e":[80,59],"w":[80,78],"p":[80,77],"k":[80,111],"a":[80,145],"hl":[75,150],"t":[92,150]},{"h":[80,26],"s":[80,39],"e":[80,59],"w":[80,78],"p":[80,77],"k":[80,111],"a":[80,145],"hl":[75,150],"t":[92,150]}],"load":false,"trace":[]}`
	movement := func(name string, deleted bool) string {
		t.Helper()
		var id string
		if err := tx.QueryRow(ctx,
			`INSERT INTO movements (name, category, is_custom, pose, generated_pose, pose_status, deleted_at)
			 VALUES ($1, 'Other', false, $2::jsonb, $2::jsonb, 'generated', CASE WHEN $3 THEN now() END) RETURNING id`,
			name, v1, deleted,
		).Scan(&id); err != nil {
			t.Fatalf("movement %s: %v", name, err)
		}
		return id
	}
	family := func(name string, movementID, pose *string, status string, custom bool) string {
		t.Helper()
		var id string
		if err := tx.QueryRow(ctx,
			`INSERT INTO exercise_families (name, movement_id, is_custom, catalog_status, pose, generated_pose, pose_status)
			 VALUES ($1, $2, $3, 'approved', $4::jsonb, $5::jsonb, $6) RETURNING id`,
			name, movementID, custom, pose, v1, status,
		).Scan(&id); err != nil {
			t.Fatalf("family %s: %v", name, err)
		}
		return id
	}
	live := movement("Hip Hinge", false)
	gone := movement("Retired Pattern", true)
	old := v1
	rest := family("Rest and Reflect", nil, nil, "generated", false)
	orphan := family("Orphaned Hinge", &gone, nil, "generated", false)
	ownFigure := family("Loose Carry", nil, &old, "generated", false)
	inherits := family("Good Morning", &live, nil, "generated", false)
	reviewed := family("Reviewed Stretch", nil, nil, "reviewed", false)
	custom := family("My Rest Day", nil, nil, "generated", true)

	for range 2 {
		if _, err := tx.Exec(ctx, up); err != nil {
			t.Fatalf("migration: %v", err)
		}
	}

	check := func(id string, pose *string, status string) {
		t.Helper()
		var poseMatch, generatedMatch bool
		var gotStatus string
		if err := tx.QueryRow(ctx,
			`SELECT pose IS NOT DISTINCT FROM $2::jsonb, generated_pose IS NOT DISTINCT FROM $3::jsonb, pose_status
			 FROM exercise_families WHERE id = $1`, id, pose, v1,
		).Scan(&poseMatch, &generatedMatch, &gotStatus); err != nil {
			t.Fatal(err)
		}
		if !poseMatch || !generatedMatch || gotStatus != status {
			t.Errorf("family %s: pose matches %v, generated_pose matches %v, status %q; want status %q",
				id, poseMatch, generatedMatch, gotStatus, status)
		}
	}
	check(rest, nil, "none")
	check(orphan, nil, "none")
	check(ownFigure, &old, "generated")
	check(inherits, nil, "generated")
	check(reviewed, nil, "reviewed")
	check(custom, nil, "generated")
}
