package db_test

import (
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestInjuryStore_List_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewInjuryStore(pool)
	injuries, err := store.List(ctx, userID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if injuries == nil {
		t.Error("List: expected non-nil slice, got nil")
	}
	if len(injuries) != 0 {
		t.Errorf("List: expected 0 injuries, got %d", len(injuries))
	}
}

func TestInjuryStore_Create_HappyPath(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewInjuryStore(pool)
	inj, err := store.Create(ctx, userID, "Left knee strain", db.BodyPartKnee, db.InjuryTypeStrain, "hurts when squatting")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if inj.ID == "" {
		t.Error("Create: expected non-empty ID")
	}
	if inj.UserID != userID {
		t.Errorf("Create: UserID got %q, want %q", inj.UserID, userID)
	}
	if inj.Name != "Left knee strain" {
		t.Errorf("Create: Name got %q", inj.Name)
	}
	if inj.BodyPart != db.BodyPartKnee {
		t.Errorf("Create: BodyPart got %q, want %q", inj.BodyPart, db.BodyPartKnee)
	}
	if inj.InjuryType != db.InjuryTypeStrain {
		t.Errorf("Create: InjuryType got %q, want %q", inj.InjuryType, db.InjuryTypeStrain)
	}
	if inj.Notes != "hurts when squatting" {
		t.Errorf("Create: Notes got %q", inj.Notes)
	}
	if inj.CreatedAt.IsZero() {
		t.Error("Create: expected non-zero CreatedAt")
	}
}

func TestInjuryStore_Create_InvalidBodyPart(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewInjuryStore(pool)
	_, err := store.Create(ctx, userID, "Bad injury", "fingernail", db.InjuryTypeStrain, "")
	if err == nil {
		t.Fatal("Create: expected error for invalid body part, got nil")
	}
	if err != db.ErrInvalidBodyPart {
		t.Errorf("Create: got %v, want ErrInvalidBodyPart", err)
	}
}

func TestInjuryStore_Create_InvalidInjuryType(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewInjuryStore(pool)
	_, err := store.Create(ctx, userID, "Weird injury", db.BodyPartKnee, "papercut", "")
	if err == nil {
		t.Fatal("Create: expected error for invalid injury type, got nil")
	}
	if err != db.ErrInvalidInjuryType {
		t.Errorf("Create: got %v, want ErrInvalidInjuryType", err)
	}
}

func TestInjuryStore_List_NewestFirst(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewInjuryStore(pool)
	if _, err := store.Create(ctx, userID, "First", db.BodyPartKnee, db.InjuryTypeStrain, ""); err != nil {
		t.Fatalf("Create first: %v", err)
	}
	if _, err := store.Create(ctx, userID, "Second", db.BodyPartShoulder, db.InjuryTypeSprain, ""); err != nil {
		t.Fatalf("Create second: %v", err)
	}

	injuries, err := store.List(ctx, userID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(injuries) != 2 {
		t.Fatalf("List: got %d injuries, want 2", len(injuries))
	}
	if !injuries[0].CreatedAt.After(injuries[1].CreatedAt) && injuries[0].CreatedAt.Equal(injuries[1].CreatedAt) {
		// Allow equal timestamps (same second) but ordering should still be newest first
		// If timestamps are not equal, first must be newer
		if injuries[0].CreatedAt.Before(injuries[1].CreatedAt) {
			t.Errorf("List: expected newest first, got %v before %v", injuries[0].CreatedAt, injuries[1].CreatedAt)
		}
	}
	if injuries[0].Name != "Second" {
		t.Errorf("List: expected 'Second' first (newest), got %q", injuries[0].Name)
	}
}

func TestInjuryStore_Update_HappyPath(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewInjuryStore(pool)
	inj, err := store.Create(ctx, userID, "Original name", db.BodyPartKnee, db.InjuryTypeStrain, "original notes")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	updated, err := store.Update(ctx, inj.ID, userID, "Updated name", db.BodyPartShoulder, db.InjuryTypeSprain, "updated notes")
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.ID != inj.ID {
		t.Errorf("Update: ID changed, got %q, want %q", updated.ID, inj.ID)
	}
	if updated.Name != "Updated name" {
		t.Errorf("Update: Name got %q, want 'Updated name'", updated.Name)
	}
	if updated.BodyPart != db.BodyPartShoulder {
		t.Errorf("Update: BodyPart got %q, want %q", updated.BodyPart, db.BodyPartShoulder)
	}
	if updated.InjuryType != db.InjuryTypeSprain {
		t.Errorf("Update: InjuryType got %q, want %q", updated.InjuryType, db.InjuryTypeSprain)
	}
	if updated.Notes != "updated notes" {
		t.Errorf("Update: Notes got %q", updated.Notes)
	}
}

func TestInjuryStore_Update_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	store := db.NewInjuryStore(pool)
	inj, _ := store.Create(ctx, ownerID, "Mine", db.BodyPartKnee, db.InjuryTypeStrain, "")

	_, err := store.Update(ctx, inj.ID, otherID, "Hacked", db.BodyPartKnee, db.InjuryTypeStrain, "")
	if err != pgx.ErrNoRows {
		t.Errorf("Update wrong user: got %v, want ErrNoRows", err)
	}
}

func TestInjuryStore_Update_InvalidBodyPart(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewInjuryStore(pool)
	inj, _ := store.Create(ctx, userID, "Mine", db.BodyPartKnee, db.InjuryTypeStrain, "")

	_, err := store.Update(ctx, inj.ID, userID, "Mine", "fingernail", db.InjuryTypeStrain, "")
	if err != db.ErrInvalidBodyPart {
		t.Errorf("Update invalid body part: got %v, want ErrInvalidBodyPart", err)
	}
}

func TestInjuryStore_Delete_HappyPath(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewInjuryStore(pool)
	inj, err := store.Create(ctx, userID, "To delete", db.BodyPartKnee, db.InjuryTypeStrain, "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := store.Delete(ctx, inj.ID, userID); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	injuries, _ := store.List(ctx, userID)
	for _, i := range injuries {
		if i.ID == inj.ID {
			t.Error("Delete: injury still present after delete")
		}
	}
}

func TestInjuryStore_Delete_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	store := db.NewInjuryStore(pool)
	inj, _ := store.Create(ctx, ownerID, "Mine", db.BodyPartKnee, db.InjuryTypeStrain, "")

	if err := store.Delete(ctx, inj.ID, otherID); err != pgx.ErrNoRows {
		t.Errorf("Delete wrong user: got %v, want ErrNoRows", err)
	}
}

func TestInjuryStore_LogPain_HappyPath(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	exerciseID := insertTestExercise(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workout_exercises WHERE id=$1`, exerciseID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewInjuryStore(pool)
	inj, err := store.Create(ctx, userID, "Knee injury", db.BodyPartKnee, db.InjuryTypeStrain, "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	log, err := store.LogPain(ctx, userID, inj.ID, &exerciseID, nil, 5, "felt sharp")
	if err != nil {
		t.Fatalf("LogPain: %v", err)
	}
	if log.ID == "" {
		t.Error("LogPain: expected non-empty ID")
	}
	if log.UserID != userID {
		t.Errorf("LogPain: UserID got %q, want %q", log.UserID, userID)
	}
	if log.InjuryID != inj.ID {
		t.Errorf("LogPain: InjuryID got %q, want %q", log.InjuryID, inj.ID)
	}
	if log.ExerciseID != exerciseID {
		t.Errorf("LogPain: ExerciseID got %q, want %q", log.ExerciseID, exerciseID)
	}
	if log.WorkoutLogID != nil {
		t.Errorf("LogPain: WorkoutLogID expected nil, got %v", log.WorkoutLogID)
	}
	if log.PainLevel != 5 {
		t.Errorf("LogPain: PainLevel got %d, want 5", log.PainLevel)
	}
	if log.Notes != "felt sharp" {
		t.Errorf("LogPain: Notes got %q", log.Notes)
	}
}

// An exercise added mid-session has a client-generated UUID with no
// workout_exercises row, so the client sends "" and we must store NULL. This
// used to be sent as a real id and blew up on the FK, surfacing in the app as
// "Failed to log pain. Please try again." (#756).
func TestInjuryStore_LogPain_UnpersistedExercise(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewInjuryStore(pool)
	inj, err := store.Create(ctx, userID, "Knee injury", db.BodyPartKnee, db.InjuryTypeStrain, "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	empty := ""
	log, err := store.LogPain(ctx, userID, inj.ID, &empty, nil, 6, "hurt on the new one")
	if err != nil {
		t.Fatalf("LogPain with empty exercise id: %v", err)
	}
	if log.ID == "" {
		t.Error("LogPain: expected non-empty ID")
	}
	if log.ExerciseID != "" {
		t.Errorf("LogPain: ExerciseID got %q, want \"\" (stored as NULL)", log.ExerciseID)
	}
	if log.PainLevel != 6 {
		t.Errorf("LogPain: PainLevel got %d, want 6", log.PainLevel)
	}

	// A nil pointer must behave the same way.
	log2, err := store.LogPain(ctx, userID, inj.ID, nil, nil, 4, "")
	if err != nil {
		t.Fatalf("LogPain with nil exercise id: %v", err)
	}
	if log2.ExerciseID != "" {
		t.Errorf("LogPain(nil): ExerciseID got %q, want \"\"", log2.ExerciseID)
	}
}

func TestInjuryStore_LogPain_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	ownerID := testutil.User(t, pool)
	otherID := testutil.User(t, pool)
	exerciseID := insertTestExercise(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workout_exercises WHERE id=$1`, exerciseID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, ownerID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	store := db.NewInjuryStore(pool)
	inj, _ := store.Create(ctx, ownerID, "Knee injury", db.BodyPartKnee, db.InjuryTypeStrain, "")

	_, err := store.LogPain(ctx, otherID, inj.ID, &exerciseID, nil, 5, "")
	if err != pgx.ErrNoRows {
		t.Errorf("LogPain wrong user: got %v, want ErrNoRows", err)
	}
}

func TestInjuryStore_PainHistory_HappyPath(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	exerciseID := insertTestExercise(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workout_exercises WHERE id=$1`, exerciseID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewInjuryStore(pool)
	inj, err := store.Create(ctx, userID, "Shoulder", db.BodyPartShoulder, db.InjuryTypeTendinitis, "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, err := store.LogPain(ctx, userID, inj.ID, &exerciseID, nil, 3, "mild"); err != nil {
		t.Fatalf("LogPain 1: %v", err)
	}
	if _, err := store.LogPain(ctx, userID, inj.ID, &exerciseID, nil, 7, "severe"); err != nil {
		t.Fatalf("LogPain 2: %v", err)
	}

	history, err := store.PainHistory(ctx, inj.ID, userID, 10)
	if err != nil {
		t.Fatalf("PainHistory: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("PainHistory: got %d entries, want 2", len(history))
	}
	if history[0].ExerciseName != "Test Exercise" {
		t.Errorf("PainHistory: ExerciseName got %q, want 'Test Exercise'", history[0].ExerciseName)
	}
	if history[0].InjuryID != inj.ID {
		t.Errorf("PainHistory: InjuryID got %q, want %q", history[0].InjuryID, inj.ID)
	}
}

func TestInjuryStore_PainHistory_RespectsLimit(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	exerciseID := insertTestExercise(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workout_exercises WHERE id=$1`, exerciseID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewInjuryStore(pool)
	inj, _ := store.Create(ctx, userID, "Ankle", db.BodyPartAnkle, db.InjuryTypeSprain, "")
	for i := 0; i < 5; i++ {
		store.LogPain(ctx, userID, inj.ID, &exerciseID, nil, i+1, "") //nolint
	}

	history, err := store.PainHistory(ctx, inj.ID, userID, 3)
	if err != nil {
		t.Fatalf("PainHistory: %v", err)
	}
	if len(history) != 3 {
		t.Errorf("PainHistory with limit=3: got %d entries, want 3", len(history))
	}
}

func TestInjuryStore_PainHistoryForExercise_HappyPath(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	exerciseID := insertTestExercise(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workout_exercises WHERE id=$1`, exerciseID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewInjuryStore(pool)
	inj, err := store.Create(ctx, userID, "Hip flexor", db.BodyPartHip, db.InjuryTypeStrain, "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, err := store.LogPain(ctx, userID, inj.ID, &exerciseID, nil, 4, "ache"); err != nil {
		t.Fatalf("LogPain: %v", err)
	}

	history, err := store.PainHistoryForExercise(ctx, exerciseID, userID)
	if err != nil {
		t.Fatalf("PainHistoryForExercise: %v", err)
	}
	if len(history) != 1 {
		t.Fatalf("PainHistoryForExercise: got %d entries, want 1", len(history))
	}
	if history[0].InjuryName != "Hip flexor" {
		t.Errorf("PainHistoryForExercise: InjuryName got %q, want 'Hip flexor'", history[0].InjuryName)
	}
	if history[0].ExerciseID != exerciseID {
		t.Errorf("PainHistoryForExercise: ExerciseID got %q, want %q", history[0].ExerciseID, exerciseID)
	}
	if history[0].PainLevel != 4 {
		t.Errorf("PainHistoryForExercise: PainLevel got %d, want 4", history[0].PainLevel)
	}
}

func TestInjuryStore_PainHistoryForExercise_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.User(t, pool)
	exerciseID := insertTestExercise(t, pool)
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM workout_exercises WHERE id=$1`, exerciseID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	store := db.NewInjuryStore(pool)
	history, err := store.PainHistoryForExercise(ctx, exerciseID, userID)
	if err != nil {
		t.Fatalf("PainHistoryForExercise: %v", err)
	}
	if history != nil {
		t.Errorf("PainHistoryForExercise: expected nil slice for no entries, got %v", history)
	}
}
