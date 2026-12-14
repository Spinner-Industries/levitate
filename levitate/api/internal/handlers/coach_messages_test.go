package handlers_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestCoachMessages_ExchangeOrderingUnreadAndMarkRead(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_messages", "coach_client_relationships", "user_profiles", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	var relationshipID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
		 VALUES ($1, $2, 'active', now()) RETURNING id`, coachID, clientID,
	).Scan(&relationshipID); err != nil {
		t.Fatal(err)
	}
	coachToken := testutil.SignedToken(t, coachID, testSecret)
	clientToken := testutil.SignedToken(t, clientID, testSecret)
	base := srv.URL + "/levitate/v1/coach-client-relationships/" + relationshipID + "/messages"

	var messageIDs []string
	for _, tc := range []struct{ token, body string }{
		{coachToken, `{"body":"First"}`},
		{clientToken, `{"body":"Second"}`},
	} {
		resp := doRequest(t, "POST", base, tc.token, tc.body)
		if resp.StatusCode != http.StatusCreated {
			resp.Body.Close()
			t.Fatalf("POST message: got %d, want 201", resp.StatusCode)
		}
		var message map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&message); err != nil {
			resp.Body.Close()
			t.Fatalf("decode sent message: %v", err)
		}
		resp.Body.Close()
		messageIDs = append(messageIDs, message["id"].(string))
	}
	if _, err := pool.Exec(context.Background(),
		`UPDATE coach_messages SET created_at = created_at - INTERVAL '1 minute' WHERE id = $1`, messageIDs[0]); err != nil {
		t.Fatalf("order first message: %v", err)
	}

	resp := doRequest(t, "GET", base+"?limit=1&offset=0", coachToken, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET messages: got %d, want 200", resp.StatusCode)
	}
	var page struct {
		Messages    []map[string]any `json:"messages"`
		UnreadCount int              `json:"unread_count"`
		Limit       int              `json:"limit"`
		Offset      int              `json:"offset"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(page.Messages) != 1 || page.Messages[0]["body"] != "Second" || page.UnreadCount != 1 || page.Limit != 1 {
		t.Fatalf("message page: %+v", page)
	}

	read := doRequest(t, "PUT", base+"/read", coachToken, `{}`)
	defer read.Body.Close()
	if read.StatusCode != http.StatusOK {
		t.Fatalf("PUT messages/read: got %d, want 200", read.StatusCode)
	}
	var result map[string]any
	json.NewDecoder(read.Body).Decode(&result)
	if result["marked_read"] != float64(1) || result["unread_count"] != float64(0) {
		t.Fatalf("mark read result: %+v", result)
	}
}

func TestCoachMessages_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	base := srv.URL + "/levitate/v1/coach-client-relationships/00000000-0000-0000-0000-000000000000/messages"
	for _, tc := range []struct{ method, path, body string }{
		{"GET", base, ""},
		{"POST", base, `{"body":"Hello"}`},
		{"PUT", base + "/read", `{}`},
	} {
		resp := doRequest(t, tc.method, tc.path, "", tc.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s without token: got %d, want 401", tc.method, resp.StatusCode)
		}
	}
}

func TestCoachMessages_RejectsInactiveRelationshipAndInvalidInput(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_messages", "coach_client_relationships", "user_profiles", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	var relationshipID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status) VALUES ($1,$2,'pending') RETURNING id`,
		coachID, clientID).Scan(&relationshipID); err != nil {
		t.Fatal(err)
	}
	base := srv.URL + "/levitate/v1/coach-client-relationships/" + relationshipID + "/messages"
	token := testutil.SignedToken(t, coachID, testSecret)

	for _, tc := range []struct{ method, path, body string }{
		{"GET", base, ""},
		{"POST", base, `{"body":"Hello"}`},
		{"PUT", base + "/read", `{}`},
	} {
		resp := doRequest(t, tc.method, tc.path, token, tc.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s inactive relationship: got %d, want 404", tc.method, resp.StatusCode)
		}
	}

	badPage := doRequest(t, "GET", base+"?limit=0", token, "")
	badPage.Body.Close()
	if badPage.StatusCode != http.StatusBadRequest {
		t.Fatalf("GET invalid limit: got %d, want 400", badPage.StatusCode)
	}
	empty := doRequest(t, "POST", base, token, `{"body":"   "}`)
	empty.Body.Close()
	if empty.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST empty body: got %d, want 400", empty.StatusCode)
	}
}

// A message body goes through the UGC filter (#3405); the test server's deny
// list is "objectionable", matched through spacing and case.
func TestCoachMessages_RejectsProhibitedText(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_messages", "coach_client_relationships", "user_profiles", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	var relationshipID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
		 VALUES ($1, $2, 'active', now()) RETURNING id`, coachID, clientID,
	).Scan(&relationshipID); err != nil {
		t.Fatal(err)
	}
	base := srv.URL + "/levitate/v1/coach-client-relationships/" + relationshipID + "/messages"
	token := testutil.SignedToken(t, clientID, testSecret)

	for _, body := range []string{`{"body":"that was OBJECTIONABLE"}`, `{"body":"o b j e c t i o n a b l e"}`} {
		resp := doRequest(t, "POST", base, token, body)
		msg, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(msg), "prohibited content") {
			t.Fatalf("POST %s: got %d %q, want 400 prohibited content", body, resp.StatusCode, msg)
		}
	}
	var stored int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM coach_messages`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != 0 {
		t.Fatalf("refused messages stored: %d", stored)
	}

	ok := doRequest(t, "POST", base, token, `{"body":"great snatch and clean and jerk today"}`)
	ok.Body.Close()
	if ok.StatusCode != http.StatusCreated {
		t.Fatalf("POST allowed message: got %d, want 201", ok.StatusCode)
	}
}

func TestCoachMessages_RejectsUnrelatedUser(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "coach_messages", "coach_client_relationships", "user_profiles", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	coachID := testutil.UserWithProfile(t, pool, "user")
	clientID := testutil.UserWithProfile(t, pool, "user")
	otherID := testutil.UserWithProfile(t, pool, "user")
	var relationshipID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO coach_client_relationships (coach_user_id, client_user_id, status, accepted_at)
		 VALUES ($1,$2,'active',now()) RETURNING id`, coachID, clientID,
	).Scan(&relationshipID); err != nil {
		t.Fatal(err)
	}
	base := srv.URL + "/levitate/v1/coach-client-relationships/" + relationshipID + "/messages"
	token := testutil.SignedToken(t, otherID, testSecret)
	for _, tc := range []struct{ method, path, body string }{
		{"GET", base, ""},
		{"POST", base, `{"body":"Hello"}`},
		{"PUT", base + "/read", `{}`},
	} {
		resp := doRequest(t, tc.method, tc.path, token, tc.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s unrelated user: got %d, want 404", tc.method, resp.StatusCode)
		}
	}
}
