package handlers_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestUserReports_CreateContentTargetAuthorization(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_reports", "coach_client_relationships", "workouts", "user_profiles", "users")
	reporterID := testutil.UserWithProfile(t, pool, "user")
	reportedID := testutil.UserWithProfile(t, pool, "user")
	otherID := testutil.UserWithProfile(t, pool, "user")
	var relationshipID, workoutID, otherWorkoutID string
	if err := pool.QueryRow(context.Background(), `INSERT INTO coach_client_relationships (coach_user_id,client_user_id,status,accepted_at) VALUES ($1,$2,'active',now()) RETURNING id`, reportedID, reporterID).Scan(&relationshipID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(context.Background(), `INSERT INTO workouts (name,created_by) VALUES ('shared',$1) RETURNING id`, reportedID).Scan(&workoutID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(context.Background(), `INSERT INTO workouts (name,created_by) VALUES ('other',$1) RETURNING id`, otherID).Scan(&otherWorkoutID); err != nil {
		t.Fatal(err)
	}
	token := testutil.SignedToken(t, reporterID, testSecret)

	tests := []struct {
		name, body string
		want       int
		before     func()
	}{
		{"valid", fmt.Sprintf(`{"reported_user_id":%q,"coach_client_relationship_id":%q,"content_type":"workout","content_id":%q,"reason":"reason"}`, reportedID, relationshipID, workoutID), http.StatusCreated, nil},
		{"unsupported", fmt.Sprintf(`{"reported_user_id":%q,"coach_client_relationship_id":%q,"content_type":"movement","content_id":%q,"reason":"reason"}`, reportedID, relationshipID, workoutID), http.StatusBadRequest, nil},
		{"missing relationship", fmt.Sprintf(`{"reported_user_id":%q,"content_type":"workout","content_id":%q,"reason":"reason"}`, reportedID, workoutID), http.StatusBadRequest, nil},
		{"mismatched owner", fmt.Sprintf(`{"reported_user_id":%q,"coach_client_relationship_id":%q,"content_type":"workout","content_id":%q,"reason":"reason"}`, reportedID, relationshipID, otherWorkoutID), http.StatusBadRequest, nil},
		{"unpaired target", fmt.Sprintf(`{"reported_user_id":%q,"coach_client_relationship_id":%q,"content_type":"workout","reason":"reason"}`, reportedID, relationshipID), http.StatusBadRequest, nil},
		{"inactive relationship", fmt.Sprintf(`{"reported_user_id":%q,"coach_client_relationship_id":%q,"content_type":"workout","content_id":%q,"reason":"reason"}`, reportedID, relationshipID, workoutID), http.StatusBadRequest, func() {
			if _, err := pool.Exec(context.Background(), `UPDATE coach_client_relationships SET status='removed' WHERE id=$1`, relationshipID); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.before != nil {
				tt.before()
			}
			resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/user-reports", token, tt.body)
			defer resp.Body.Close()
			if resp.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tt.want)
			}
		})
	}
}
