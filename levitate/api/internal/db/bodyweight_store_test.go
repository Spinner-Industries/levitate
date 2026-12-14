package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestBodyweightStore_List_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	entries, err := db.NewBodyweightStore(pool).List(ctx, userID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if entries == nil || len(entries) != 0 {
		t.Errorf("List: got %v, want empty non-nil slice", entries)
	}
}

func TestBodyweightStore_Create_DefaultsMeasuredAtToNow(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	before := time.Now().Add(-time.Minute)
	e, err := db.NewBodyweightStore(pool).Create(ctx, userID, nil, 180.5, "lb")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if e.ID == "" || e.UserID != userID {
		t.Errorf("Create: got id=%q user=%q", e.ID, e.UserID)
	}
	if e.Weight != 180.5 || e.Unit != "lb" {
		t.Errorf("Create: got %v %s, want 180.5 lb", e.Weight, e.Unit)
	}
	if e.MeasuredAt.Before(before) {
		t.Errorf("Create: MeasuredAt %v, want now", e.MeasuredAt)
	}
}

func TestBodyweightStore_Create_Invalid(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewBodyweightStore(pool)
	if _, err := store.Create(ctx, userID, nil, 0, "kg"); !errors.Is(err, db.ErrInvalidBodyweight) {
		t.Errorf("Create zero weight: got %v, want ErrInvalidBodyweight", err)
	}
	if _, err := store.Create(ctx, userID, nil, 80, "stone"); !errors.Is(err, db.ErrInvalidBodyweightUnit) {
		t.Errorf("Create bad unit: got %v, want ErrInvalidBodyweightUnit", err)
	}
}

func TestBodyweightStore_List_NewestMeasurementFirstAndScopedToUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userID, otherID}) })

	store := db.NewBodyweightStore(pool)
	older := time.Date(2026, 9, 1, 8, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 9, 8, 8, 0, 0, 0, time.UTC)
	if _, err := store.Create(ctx, userID, &newer, 81, "kg"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, userID, &older, 82, "kg"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, otherID, nil, 70, "kg"); err != nil {
		t.Fatal(err)
	}

	entries, err := store.List(ctx, userID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("List: got %d entries, want 2", len(entries))
	}
	if !entries[0].MeasuredAt.Equal(newer) || !entries[1].MeasuredAt.Equal(older) {
		t.Errorf("List order: got %v, %v", entries[0].MeasuredAt, entries[1].MeasuredAt)
	}
}

func TestBodyweightStore_Update(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userID, otherID}) })

	store := db.NewBodyweightStore(pool)
	measured := time.Date(2026, 9, 1, 8, 0, 0, 0, time.UTC)
	e, err := store.Create(ctx, userID, &measured, 180, "lb")
	if err != nil {
		t.Fatal(err)
	}

	// A nil measured_at keeps the original timestamp.
	updated, err := store.Update(ctx, e.ID, userID, nil, 82.5, "kg")
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Weight != 82.5 || updated.Unit != "kg" || !updated.MeasuredAt.Equal(measured) {
		t.Errorf("Update: got %v %s at %v", updated.Weight, updated.Unit, updated.MeasuredAt)
	}

	moved := time.Date(2026, 9, 2, 7, 0, 0, 0, time.UTC)
	updated, err = store.Update(ctx, e.ID, userID, &moved, 82.5, "kg")
	if err != nil || !updated.MeasuredAt.Equal(moved) {
		t.Errorf("Update measured_at: got %v err=%v", updated.MeasuredAt, err)
	}

	if _, err := store.Update(ctx, e.ID, otherID, nil, 70, "kg"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Update by other user: got %v, want ErrNoRows", err)
	}
	if _, err := store.Update(ctx, e.ID, userID, nil, -1, "kg"); !errors.Is(err, db.ErrInvalidBodyweight) {
		t.Errorf("Update negative weight: got %v, want ErrInvalidBodyweight", err)
	}
}

func TestBodyweightStore_Delete(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userID, otherID}) })

	store := db.NewBodyweightStore(pool)
	e, err := store.Create(ctx, userID, nil, 180, "lb")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, e.ID, otherID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Delete by other user: got %v, want ErrNoRows", err)
	}
	if err := store.Delete(ctx, e.ID, userID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := store.Delete(ctx, e.ID, userID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Delete twice: got %v, want ErrNoRows", err)
	}
}
