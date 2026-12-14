package handlers_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

// A workout added from the Marketplace with "Add to My Routines" must be
// openable (and therefore runnable) by the user who added it; another user's
// private workout must stay hidden.
func TestMyWorkoutDetail_LibraryAndCatalogAccess(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_workout_library", "workouts", "user_profiles", "users")
	ctx := context.Background()
	authorID := testutil.UserWithProfile(t, pool, "user")
	readerID := testutil.UserWithProfile(t, pool, "user")
	reader := testutil.SignedToken(t, readerID, testSecret)

	insert := func(q string, args ...any) (id, root string) {
		t.Helper()
		if err := pool.QueryRow(ctx, q+" RETURNING id, root_id", args...).Scan(&id, &root); err != nil {
			t.Fatal(err)
		}
		return
	}
	approved, _ := insert(`INSERT INTO workouts (name, workout_type, catalog_status, created_by) VALUES ('Catalog', 'professional', 'approved', $1)`, authorID)
	pending, _ := insert(`INSERT INTO workouts (name, workout_type, catalog_status, created_by) VALUES ('Pending', 'professional', 'pending', $1)`, authorID)
	private, _ := insert(`INSERT INTO workouts (name, created_by) VALUES ('Private', $1)`, authorID)
	libraryItem, libraryRoot := insert(`INSERT INTO workouts (name, workout_type, catalog_status, created_by) VALUES ('In library', 'professional', 'rejected', $1)`, authorID)
	if _, err := pool.Exec(ctx, `INSERT INTO user_workout_library (user_id, workout_root_id) VALUES ($1, $2)`, readerID, libraryRoot); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, id string
		want     int
	}{
		{"approved catalog workout", approved, http.StatusOK},
		{"workout in the reader's library", libraryItem, http.StatusOK},
		{"pending catalog workout", pending, http.StatusNotFound},
		{"another user's private workout", private, http.StatusNotFound},
	} {
		r := doRequest(t, "GET", srv.URL+"/levitate/v1/my-workouts/"+tc.id, reader, "")
		r.Body.Close()
		if r.StatusCode != tc.want {
			t.Errorf("%s: GET /my-workouts/{id} = %d, want %d", tc.name, r.StatusCode, tc.want)
		}
	}
}
