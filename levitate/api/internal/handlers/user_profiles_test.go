package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/handlers"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

var testSecret = []byte("test-secret-for-unit-tests")

func TestGetUserProfile_NoProfile_CreatesDefaultPro(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	req, _ := http.NewRequest("GET", srv.URL+"/levitate/v1/user-profile", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /user-profile: got %d, want 200", resp.StatusCode)
	}

	var profile struct {
		ID   string `json:"id"`
		Role string `json:"role"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&profile); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if profile.ID != userID {
		t.Errorf("id: got %q, want %q", profile.ID, userID)
	}
	if profile.Role != "user" {
		t.Errorf("role: got %q, want %q (default)", profile.Role, "user")
	}
}

// A failed email read is a 500, not a new profile with an empty email.
func TestGetUserProfile_EmailReadFails(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "user_profiles", "users")
	userID := testutil.User(t, pool)
	closed := testutil.Connect(t)
	closed.Close()

	r := httptest.NewRequest("GET", "/levitate/v1/user-profile", nil)
	w := httptest.NewRecorder()
	handlers.NewUserProfileHandler(db.NewUserProfileStore(pool), closed).
		Get(w, r.WithContext(authmiddleware.WithUserID(r.Context(), userID)))

	if w.Code != http.StatusInternalServerError || strings.TrimSpace(w.Body.String()) != "database error" {
		t.Errorf("got %d %q, want 500 database error", w.Code, w.Body.String())
	}
	var profiles int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM user_profiles WHERE id = $1`, userID).Scan(&profiles); err != nil {
		t.Fatal(err)
	}
	if profiles != 0 {
		t.Error("a profile was created without the account's email")
	}
}

func TestGetUserProfile_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	req, _ := http.NewRequest("GET", srv.URL+"/levitate/v1/user-profile", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /user-profile without token: got %d, want 401", resp.StatusCode)
	}
}

func TestUpsertUserProfile_UpdatesName(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, userID, testSecret)

	body := `{"name":"Alice","email":"alice@example.com"}`
	req, _ := http.NewRequest("PUT", srv.URL+"/levitate/v1/user-profile", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /user-profile: got %d, want 200", resp.StatusCode)
	}

	var profile struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&profile); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if profile.Name != "Alice" {
		t.Errorf("name: got %q, want %q", profile.Name, "Alice")
	}
}

func TestAcceptTerms_ReturnsUpdatedProfileAndRoundTrips(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	userID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)

	req, _ := http.NewRequest("POST", srv.URL+"/levitate/v1/user-profile/accept-terms", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /user-profile/accept-terms: got %d, want 200", resp.StatusCode)
	}

	var accepted struct {
		ID              string  `json:"id"`
		TermsAcceptedAt *string `json:"terms_accepted_at"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&accepted); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if accepted.ID != userID {
		t.Errorf("id: got %q, want %q", accepted.ID, userID)
	}
	if accepted.TermsAcceptedAt == nil {
		t.Fatal("terms_accepted_at: got nil, want timestamp")
	}

	putBody := `{"name":"Accepted User","email":"accepted@example.com"}`
	putReq, _ := http.NewRequest("PUT", srv.URL+"/levitate/v1/user-profile", strings.NewReader(putBody))
	putReq.Header.Set("Authorization", "Bearer "+token)
	putReq.Header.Set("Content-Type", "application/json")
	putResp, err := http.DefaultClient.Do(putReq)
	if err != nil {
		t.Fatal(err)
	}
	defer putResp.Body.Close()
	if putResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /user-profile: got %d, want 200", putResp.StatusCode)
	}

	var updated struct {
		TermsAcceptedAt *string `json:"terms_accepted_at"`
	}
	if err := json.NewDecoder(putResp.Body).Decode(&updated); err != nil {
		t.Fatalf("decode PUT response: %v", err)
	}
	if updated.TermsAcceptedAt == nil {
		t.Fatal("PUT terms_accepted_at: got nil, want timestamp")
	}

	getReq, _ := http.NewRequest("GET", srv.URL+"/levitate/v1/user-profile", nil)
	getReq.Header.Set("Authorization", "Bearer "+token)
	getResp, err := http.DefaultClient.Do(getReq)
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /user-profile: got %d, want 200", getResp.StatusCode)
	}

	var fetched struct {
		TermsAcceptedAt *string `json:"terms_accepted_at"`
	}
	if err := json.NewDecoder(getResp.Body).Decode(&fetched); err != nil {
		t.Fatalf("decode GET response: %v", err)
	}
	if fetched.TermsAcceptedAt == nil {
		t.Fatal("GET terms_accepted_at: got nil, want timestamp")
	}
}

func TestSuspendedUserCanReadProfileAndAcceptTerms(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	if _, err := pool.Exec(context.Background(),
		`UPDATE user_profiles SET suspended_at=now(), suspension_reason='abuse' WHERE id=$1`, userID,
	); err != nil {
		t.Fatalf("suspend user: %v", err)
	}
	token := testutil.SignedToken(t, userID, testSecret)

	profile := doRequest(t, "GET", srv.URL+"/levitate/v1/user-profile", token, "")
	defer profile.Body.Close()
	if profile.StatusCode != http.StatusOK {
		t.Fatalf("GET /user-profile: got %d, want 200", profile.StatusCode)
	}
	var body struct {
		SuspensionReason *string `json:"suspension_reason"`
	}
	if err := json.NewDecoder(profile.Body).Decode(&body); err != nil {
		t.Fatalf("decode profile: %v", err)
	}
	if body.SuspensionReason == nil || *body.SuspensionReason != "abuse" {
		t.Fatalf("suspension_reason: got %v, want abuse", body.SuspensionReason)
	}

	accepted := doRequest(t, "POST", srv.URL+"/levitate/v1/user-profile/accept-terms", token, "")
	defer accepted.Body.Close()
	if accepted.StatusCode != http.StatusOK {
		t.Fatalf("POST /user-profile/accept-terms: got %d, want 200", accepted.StatusCode)
	}

	blocked := doRequest(t, "GET", srv.URL+"/levitate/v1/home", token, "")
	defer blocked.Body.Close()
	if blocked.StatusCode != http.StatusForbidden {
		t.Fatalf("GET /home: got %d, want 403", blocked.StatusCode)
	}
}

func TestAcceptTerms_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	req, _ := http.NewRequest("POST", srv.URL+"/levitate/v1/user-profile/accept-terms", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /user-profile/accept-terms without token: got %d, want 401", resp.StatusCode)
	}
}

func TestAcceptTerms_ProfileNotFound(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")

	userID := testutil.User(t, pool)
	token := testutil.SignedToken(t, userID, testSecret)

	req, _ := http.NewRequest("POST", srv.URL+"/levitate/v1/user-profile/accept-terms", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("POST /user-profile/accept-terms without profile: got %d, want 404", resp.StatusCode)
	}
}

type onboardingProfile struct {
	OnboardingCompletedAt *string `json:"onboarding_completed_at"`
	TrainingFocus         *string `json:"training_focus"`
}

func decodeOnboarding(t *testing.T, resp *http.Response) onboardingProfile {
	t.Helper()
	var p onboardingProfile
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		t.Fatalf("decode profile: %v", err)
	}
	return p
}

func TestSetOnboarding_RoundTrips(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)

	before := doRequest(t, "GET", srv.URL+"/levitate/v1/user-profile", token, "")
	defer before.Body.Close()
	if p := decodeOnboarding(t, before); p.OnboardingCompletedAt != nil || p.TrainingFocus != nil {
		t.Fatalf("new profile: got %+v, want both null", p)
	}

	put := doRequest(t, "PUT", srv.URL+"/levitate/v1/user-profile/onboarding", token,
		`{"training_focus":"hypertrophy","completed":true}`)
	defer put.Body.Close()
	if put.StatusCode != http.StatusOK {
		t.Fatalf("PUT /user-profile/onboarding: got %d, want 200", put.StatusCode)
	}
	saved := decodeOnboarding(t, put)
	if saved.TrainingFocus == nil || *saved.TrainingFocus != "hypertrophy" {
		t.Errorf("PUT training_focus: got %v, want hypertrophy", saved.TrainingFocus)
	}
	if saved.OnboardingCompletedAt == nil {
		t.Fatal("PUT onboarding_completed_at: got nil, want timestamp")
	}

	// A later focus change keeps the first completion time.
	again := doRequest(t, "PUT", srv.URL+"/levitate/v1/user-profile/onboarding", token,
		`{"training_focus":"sport","completed":true}`)
	defer again.Body.Close()
	if again.StatusCode != http.StatusOK {
		t.Fatalf("second PUT: got %d, want 200", again.StatusCode)
	}

	get := doRequest(t, "GET", srv.URL+"/levitate/v1/user-profile", token, "")
	defer get.Body.Close()
	fetched := decodeOnboarding(t, get)
	if fetched.TrainingFocus == nil || *fetched.TrainingFocus != "sport" {
		t.Errorf("GET training_focus: got %v, want sport", fetched.TrainingFocus)
	}
	if fetched.OnboardingCompletedAt == nil || *fetched.OnboardingCompletedAt != *saved.OnboardingCompletedAt {
		t.Errorf("GET onboarding_completed_at: got %v, want %s", fetched.OnboardingCompletedAt, *saved.OnboardingCompletedAt)
	}
}

func TestSetOnboarding_NotCompletedAndNullFocus(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/user-profile/onboarding", token,
		`{"training_focus":"strength"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: got %d, want 200", resp.StatusCode)
	}
	if p := decodeOnboarding(t, resp); p.OnboardingCompletedAt != nil {
		t.Errorf("onboarding_completed_at: got %v, want null without completed", *p.OnboardingCompletedAt)
	}

	cleared := doRequest(t, "PUT", srv.URL+"/levitate/v1/user-profile/onboarding", token,
		`{"training_focus":null,"completed":true}`)
	defer cleared.Body.Close()
	if cleared.StatusCode != http.StatusOK {
		t.Fatalf("PUT null focus: got %d, want 200", cleared.StatusCode)
	}
	p := decodeOnboarding(t, cleared)
	if p.TrainingFocus != nil {
		t.Errorf("training_focus: got %q, want null", *p.TrainingFocus)
	}
	if p.OnboardingCompletedAt == nil {
		t.Error("onboarding_completed_at: got nil, want timestamp")
	}
}

func TestSetOnboarding_InvalidInput(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)

	for _, body := range []string{
		`{"training_focus":"cardio","completed":true}`,
		`{"training_focus":"","completed":true}`,
		`{"training_focus":"Strength"}`,
		`not json`,
	} {
		resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/user-profile/onboarding", token, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("PUT %s: got %d, want 400", body, resp.StatusCode)
		}
	}

	get := doRequest(t, "GET", srv.URL+"/levitate/v1/user-profile", token, "")
	defer get.Body.Close()
	if p := decodeOnboarding(t, get); p.OnboardingCompletedAt != nil || p.TrainingFocus != nil {
		t.Errorf("after rejected PUTs: got %+v, want both null", p)
	}
}

func TestSetOnboarding_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, "PUT", srv.URL+"/levitate/v1/user-profile/onboarding", "",
		`{"training_focus":"general","completed":true}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PUT /user-profile/onboarding without token: got %d, want 401", resp.StatusCode)
	}
}
