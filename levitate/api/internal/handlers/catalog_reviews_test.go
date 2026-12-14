package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

var catalogReviewTables = []string{
	"catalog_reviews", "catalog_suggestions",
	"workout_exercise_alternatives", "workout_exercises", "workout_sections", "workouts",
	"exercises", "movement_muscles", "movements", "user_profiles", "users",
}

type catalogReviewQueueItem struct {
	EntityType     string  `json:"entity_type"`
	ID             string  `json:"id"`
	LastReviewedAt *string `json:"last_reviewed_at"`
}

var catalogReviewRowSeq int

// insertCatalogReviewRow inserts a live catalog row of the given type with
// created_at and updated_at the given number of days in the past.
func insertCatalogReviewRow(t *testing.T, pool *pgxpool.Pool, entityType, ownerID string, createdDaysAgo, updatedDaysAgo int) string {
	t.Helper()
	catalogReviewRowSeq++
	name := fmt.Sprintf("review queue %s %d", entityType, catalogReviewRowSeq)
	var query string
	args := []any{name, createdDaysAgo, updatedDaysAgo}
	switch entityType {
	case "movement":
		query = `INSERT INTO movements (name, created_at, updated_at)
		         VALUES ($1, now() - make_interval(days => $2), now() - make_interval(days => $3)) RETURNING id`
	case "exercise":
		query = `INSERT INTO exercises (name, movement_name, catalog_status, created_at, updated_at)
		         VALUES ($1, '', 'approved', now() - make_interval(days => $2), now() - make_interval(days => $3)) RETURNING id`
	case "workout":
		query = `INSERT INTO workouts (name, workout_type, created_by, edit_permission, created_at, updated_at)
		         VALUES ($1, 'professional', $4, 'full', now() - make_interval(days => $2), now() - make_interval(days => $3)) RETURNING id`
		args = append(args, ownerID)
	default:
		t.Fatalf("unknown entity type %q", entityType)
	}
	var id string
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&id); err != nil {
		t.Fatalf("insert %s: %v", entityType, err)
	}
	return id
}

func insertCatalogReview(t *testing.T, pool *pgxpool.Pool, entityType, entityID string, daysAgo int) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO catalog_reviews (entity_type, entity_id, model, outcome, reviewed_at)
		 VALUES ($1, $2, 'claude-test', 'no_change', now() - make_interval(days => $3))`,
		entityType, entityID, daysAgo); err != nil {
		t.Fatalf("insert catalog review: %v", err)
	}
}

func getCatalogReviewQueue(t *testing.T, srvURL, token, query string) []catalogReviewQueueItem {
	t.Helper()
	resp := doRequest(t, "GET", srvURL+"/levitate/v1/admin/catalog-reviews/queue"+query, token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/catalog-reviews/queue%s: got %d, want 200", query, resp.StatusCode)
	}
	var items []catalogReviewQueueItem
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatalf("decode queue: %v", err)
	}
	return items
}

func TestCatalogReviews_Unauthorized(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	for _, req := range []struct{ method, path, body string }{
		{"GET", "/levitate/v1/admin/catalog-reviews/queue", ""},
		{"POST", "/levitate/v1/admin/catalog-reviews", `{}`},
		{"GET", "/levitate/v1/admin/catalog-reviews/recent?entity_type=family", ""},
	} {
		resp := doRequest(t, req.method, srv.URL+req.path, "", req.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s (no token): got %d, want 401", req.method, req.path, resp.StatusCode)
		}
	}
}

func TestCatalogReviews_RequiresAdmin(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-reviews/queue", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("GET /admin/catalog-reviews/queue (non-admin): got %d, want 403", resp.StatusCode)
	}
}

func TestCatalogReviews_QueueOrderingAndExclusion(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, catalogReviewTables...)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()

	neverOlder := insertCatalogReviewRow(t, pool, "movement", adminID, 10, 10)
	neverNewer := insertCatalogReviewRow(t, pool, "movement", adminID, 5, 5)

	changed := insertCatalogReviewRow(t, pool, "movement", adminID, 300, 1)
	insertCatalogReview(t, pool, "movement", changed, 3)

	staleOldest := insertCatalogReviewRow(t, pool, "movement", adminID, 400, 400)
	insertCatalogReview(t, pool, "movement", staleOldest, 200)
	stale := insertCatalogReviewRow(t, pool, "movement", adminID, 400, 400)
	insertCatalogReview(t, pool, "movement", stale, 100)

	// Reviewed within D days and unchanged since: excluded, even with an
	// older review on record.
	fresh := insertCatalogReviewRow(t, pool, "movement", adminID, 400, 400)
	insertCatalogReview(t, pool, "movement", fresh, 200)
	insertCatalogReview(t, pool, "movement", fresh, 10)

	// Not live: soft-deleted, or not the latest version of a workout.
	deleted := insertCatalogReviewRow(t, pool, "movement", adminID, 50, 50)
	if _, err := pool.Exec(ctx, `UPDATE movements SET deleted_at = now() WHERE id = $1`, deleted); err != nil {
		t.Fatal(err)
	}
	oldVersion := insertCatalogReviewRow(t, pool, "workout", adminID, 20, 20)
	var latestVersion string
	if err := pool.QueryRow(ctx,
		`INSERT INTO workouts (name, workout_type, created_by, edit_permission, root_id, version, created_at, updated_at)
		 SELECT name, workout_type, created_by, edit_permission, root_id, version + 1,
		        now() - interval '2 days', now() - interval '2 days'
		 FROM workouts WHERE id = $1 RETURNING id`, oldVersion).Scan(&latestVersion); err != nil {
		t.Fatalf("insert workout version: %v", err)
	}

	items := getCatalogReviewQueue(t, srv.URL, token, "?limit=50&reReviewAfterDays=90")
	want := []string{neverOlder, neverNewer, latestVersion, changed, staleOldest, stale}
	got := make([]string, len(items))
	for i, item := range items {
		got[i] = item.ID
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("queue order:\n got  %v\n want %v\n(neverOlder, neverNewer, latestVersion, changed, staleOldest, stale)", got, want)
	}
	for i, item := range items {
		wantType := "movement"
		if item.ID == latestVersion {
			wantType = "workout"
		}
		if item.EntityType != wantType {
			t.Errorf("item %d entity_type: got %q, want %q", i, item.EntityType, wantType)
		}
		reviewed := item.ID == changed || item.ID == staleOldest || item.ID == stale
		if reviewed != (item.LastReviewedAt != nil) {
			t.Errorf("item %d (%s) last_reviewed_at: got %v, reviewed=%v", i, item.ID, item.LastReviewedAt, reviewed)
		}
	}

	// A shorter re-review window brings the fresh movement back as stale.
	items = getCatalogReviewQueue(t, srv.URL, token, "?limit=50&reReviewAfterDays=5")
	found := false
	for _, item := range items {
		found = found || item.ID == fresh
	}
	if !found {
		t.Errorf("reReviewAfterDays=5: movement reviewed 10 days ago missing from queue")
	}
}

func TestCatalogReviews_QueueSkipsPrivateUntilApproved(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, catalogReviewTables...)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)
	ctx := context.Background()

	public := insertCatalogReviewRow(t, pool, "movement", adminID, 10, 10)
	movement := insertCatalogReviewRow(t, pool, "movement", adminID, 10, 10)
	exercise := insertCatalogReviewRow(t, pool, "exercise", adminID, 10, 10)
	pending := insertCatalogReviewRow(t, pool, "workout", adminID, 10, 10)
	personal := insertCatalogReviewRow(t, pool, "workout", adminID, 10, 10)
	// Reviewed while private (before reviews were limited to public rows).
	insertCatalogReview(t, pool, "movement", movement, 3)
	for _, stmt := range []struct{ query, id string }{
		{`UPDATE movements SET is_custom = true, catalog_status = 'private', updated_at = now() - interval '10 days' WHERE id = $1`, movement},
		{`UPDATE exercises SET is_custom = true, catalog_status = 'private', updated_at = now() - interval '10 days' WHERE id = $1`, exercise},
		{`UPDATE workouts SET catalog_status = 'pending', updated_at = now() - interval '10 days' WHERE id = $1`, pending},
		{`UPDATE workouts SET workout_type = 'personalized', updated_at = now() - interval '10 days' WHERE id = $1`, personal},
	} {
		if _, err := pool.Exec(ctx, stmt.query, stmt.id); err != nil {
			t.Fatal(err)
		}
	}

	ids := func() map[string]bool {
		got := map[string]bool{}
		for _, item := range getCatalogReviewQueue(t, srv.URL, token, "?limit=50&reReviewAfterDays=90") {
			got[item.ID] = true
		}
		return got
	}
	if got := ids(); len(got) != 1 || !got[public] {
		t.Fatalf("queue with private rows: got %v, want only the public movement %s", got, public)
	}

	// Approving into the catalog bumps updated_at, so each one is due.
	for _, stmt := range []struct{ query, id string }{
		{`UPDATE movements SET is_custom = false, catalog_status = 'approved', updated_at = now() WHERE id = $1`, movement},
		{`UPDATE exercises SET is_custom = false, catalog_status = 'approved', updated_at = now() WHERE id = $1`, exercise},
		{`UPDATE workouts SET catalog_status = 'approved', updated_at = now() WHERE id = $1`, pending},
	} {
		if _, err := pool.Exec(ctx, stmt.query, stmt.id); err != nil {
			t.Fatal(err)
		}
	}
	got := ids()
	for _, id := range []string{public, movement, exercise, pending} {
		if !got[id] {
			t.Errorf("after approval: %s missing from queue", id)
		}
	}
	if got[personal] {
		t.Errorf("personalized workout %s in queue", personal)
	}
}

func TestCatalogReviews_QueueMix(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, catalogReviewTables...)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	var movements []string
	for entityType, count := range map[string]int{"exercise": 14, "workout": 4, "movement": 2} {
		for i := 0; i < count; i++ {
			id := insertCatalogReviewRow(t, pool, entityType, adminID, 10+i, 10+i)
			if entityType == "movement" {
				movements = append(movements, id)
			}
		}
	}

	countTypes := func(items []catalogReviewQueueItem) map[string]int {
		counts := map[string]int{}
		for _, item := range items {
			counts[item.EntityType]++
		}
		return counts
	}

	got := countTypes(getCatalogReviewQueue(t, srv.URL, token, "?limit=10"))
	if fmt.Sprint(got) != fmt.Sprint(map[string]int{"exercise": 7, "movement": 1, "workout": 2}) {
		t.Errorf("mix at limit=10: got %v, want 7 exercise / 2 workout / 1 movement", got)
	}

	got = countTypes(getCatalogReviewQueue(t, srv.URL, token, "?limit=3"))
	if fmt.Sprint(got) != fmt.Sprint(map[string]int{"exercise": 1, "movement": 1, "workout": 1}) {
		t.Errorf("mix at limit=3: got %v, want one of each type", got)
	}

	// With every movement freshly reviewed, its share passes to the others.
	for _, id := range movements {
		insertCatalogReview(t, pool, "movement", id, 0)
	}
	got = countTypes(getCatalogReviewQueue(t, srv.URL, token, "?limit=10"))
	if fmt.Sprint(got) != fmt.Sprint(map[string]int{"exercise": 8, "workout": 2}) {
		t.Errorf("mix with no eligible movements: got %v, want 8 exercise / 2 workout", got)
	}
}

func TestCatalogReviews_QueueInvalidParams(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	for _, query := range []string{"?limit=abc", "?limit=0", "?limit=101", "?reReviewAfterDays=-1", "?reReviewAfterDays=x"} {
		resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-reviews/queue"+query, token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("GET queue%s: got %d, want 400", query, resp.StatusCode)
		}
	}
}

func TestCatalogReviews_Record(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, catalogReviewTables...)
	serviceToken := serviceAgentToken(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	movementID := insertCatalogReviewRow(t, pool, "movement", adminID, 10, 10)
	otherMovementID := insertCatalogReviewRow(t, pool, "movement", adminID, 10, 10)
	exerciseID := insertCatalogReviewRow(t, pool, "exercise", adminID, 10, 10)

	suggestion := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"movement","operation":"modify","entity_id":"`+movementID+`","payload":{"notes":"x"},"rationale":"clearer notes","confidence":"judgment"}`)
	suggestionID := suggestion["id"].(string)

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/catalog-reviews", serviceToken,
		`{"entity_type":"movement","entity_id":"`+movementID+`","model":"claude-opus-5-5","outcome":"suggested","suggestion_id":"`+suggestionID+`"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/catalog-reviews: got %d, want 201", resp.StatusCode)
	}
	var review map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&review); err != nil {
		t.Fatalf("decode review: %v", err)
	}
	if review["id"] == nil || review["entity_type"] != "movement" || review["entity_id"] != movementID ||
		review["model"] != "claude-opus-5-5" || review["outcome"] != "suggested" ||
		review["suggestion_id"] != suggestionID || review["reviewed_at"] == nil {
		t.Errorf("recorded review: got %#v", review)
	}

	resp = doRequest(t, "POST", srv.URL+"/levitate/v1/admin/catalog-reviews", serviceToken,
		`{"entity_type":"exercise","entity_id":"`+exerciseID+`","model":"claude-opus-5-5","outcome":"dry_run"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /admin/catalog-reviews (no suggestion): got %d, want 201", resp.StatusCode)
	}

	// Both recorded items have left the queue; the other movement remains.
	items := getCatalogReviewQueue(t, srv.URL, serviceToken, "?limit=10")
	if len(items) != 1 || items[0].ID != otherMovementID {
		t.Errorf("queue after recording reviews: got %v, want only %s", items, otherMovementID)
	}
}

func TestCatalogReviews_RecordValidation(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, catalogReviewTables...)
	serviceToken := serviceAgentToken(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	movementID := insertCatalogReviewRow(t, pool, "movement", adminID, 10, 10)
	otherMovementID := insertCatalogReviewRow(t, pool, "movement", adminID, 10, 10)
	exerciseID := insertCatalogReviewRow(t, pool, "exercise", adminID, 10, 10)

	otherSuggestion := createCatalogSuggestion(t, srv.URL, serviceToken,
		`{"entity_type":"movement","operation":"modify","entity_id":"`+otherMovementID+`","payload":{"notes":"x"},"rationale":"clearer notes","confidence":"judgment"}`)
	otherSuggestionID := otherSuggestion["id"].(string)

	const missing = "00000000-0000-0000-0000-000000000000"
	for name, body := range map[string]string{
		"malformed body":                `{`,
		"unknown entity_type":           `{"entity_type":"progression","entity_id":"` + movementID + `","model":"m","outcome":"no_change"}`,
		"unknown outcome":               `{"entity_type":"movement","entity_id":"` + movementID + `","model":"m","outcome":"approved"}`,
		"missing model":                 `{"entity_type":"movement","entity_id":"` + movementID + `","outcome":"no_change"}`,
		"malformed entity_id":           `{"entity_type":"movement","entity_id":"not-a-uuid","model":"m","outcome":"no_change"}`,
		"entity not found":              `{"entity_type":"movement","entity_id":"` + missing + `","model":"m","outcome":"no_change"}`,
		"entity of another type":        `{"entity_type":"workout","entity_id":"` + exerciseID + `","model":"m","outcome":"no_change"}`,
		"suggestion not found":          `{"entity_type":"movement","entity_id":"` + movementID + `","model":"m","outcome":"suggested","suggestion_id":"` + missing + `"}`,
		"suggestion for another entity": `{"entity_type":"movement","entity_id":"` + movementID + `","model":"m","outcome":"suggested","suggestion_id":"` + otherSuggestionID + `"}`,
		"malformed suggestion_id":       `{"entity_type":"movement","entity_id":"` + movementID + `","model":"m","outcome":"suggested","suggestion_id":"nope"}`,
	} {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/catalog-reviews", serviceToken, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", name, resp.StatusCode)
		}
	}

	var count int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM catalog_reviews`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("rejected requests recorded %d reviews, want 0", count)
	}
}

// ADR 068: the alias pass records the families it asked and reads back the
// ones asked recently; family reviews never enter the review queue.
func TestCatalogReviews_RecentFamilies(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, catalogReviewTables...)
	serviceToken := serviceAgentToken(t, pool)
	ctx := context.Background()
	family := func(name string) string {
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO exercise_families (name, is_custom, catalog_status) VALUES ($1, false, 'approved') RETURNING id`, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	asked, stale := family("Recent Alias Family"), family("Stale Alias Family")

	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/catalog-reviews", serviceToken,
		`{"entity_type":"family","entity_id":"`+asked+`","model":"claude-opus-5-5","outcome":"no_change"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST family review: got %d, want 201", resp.StatusCode)
	}
	insertCatalogReview(t, pool, "family", stale, 120)
	resp = doRequest(t, "POST", srv.URL+"/levitate/v1/admin/catalog-reviews", serviceToken,
		`{"entity_type":"family","entity_id":"00000000-0000-0000-0000-000000000000","model":"m","outcome":"no_change"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("POST review of a missing family: got %d, want 400", resp.StatusCode)
	}

	resp = doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-reviews/recent?entity_type=family&withinDays=90", serviceToken, "")
	defer resp.Body.Close()
	var recent []struct {
		EntityID       string `json:"entity_id"`
		LastReviewedAt string `json:"last_reviewed_at"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&recent); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || len(recent) != 1 || recent[0].EntityID != asked || recent[0].LastReviewedAt == "" {
		t.Errorf("recent families: got %d %+v, want only %s", resp.StatusCode, recent, asked)
	}

	for _, query := range []string{"", "?entity_type=progression", "?entity_type=family&withinDays=-1", "?entity_type=family&withinDays=x"} {
		bad := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-reviews/recent"+query, serviceToken, "")
		bad.Body.Close()
		if bad.StatusCode != http.StatusBadRequest {
			t.Errorf("GET recent%s: got %d, want 400", query, bad.StatusCode)
		}
	}

	if items := getCatalogReviewQueue(t, srv.URL, serviceToken, "?limit=10"); len(items) != 0 {
		t.Errorf("queue with only family reviews: got %v, want none", items)
	}
}

// #3261: the figure pass records its verdicts as movement_figure and
// family_figure reviews, which take only a verdict outcome, read back through
// recent, and stay out of the review queue and the alias pass's family list.
func TestCatalogReviews_FigureReviews(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, catalogReviewTables...)
	serviceToken := serviceAgentToken(t, pool)
	adminID := testutil.UserWithProfile(t, pool, "admin")
	movementID := insertCatalogReviewRow(t, pool, "movement", adminID, 10, 10)
	var familyID string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO exercise_families (name, is_custom, catalog_status) VALUES ('Figure Review Family', false, 'approved') RETURNING id`,
	).Scan(&familyID); err != nil {
		t.Fatal(err)
	}

	for _, body := range []string{
		`{"entity_type":"family_figure","entity_id":"` + familyID + `","model":"claude-opus-5-5","outcome":"needs_drawing"}`,
		`{"entity_type":"movement_figure","entity_id":"` + movementID + `","model":"claude-opus-5-5","outcome":"fits"}`,
	} {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/catalog-reviews", serviceToken, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST %s: got %d, want 201", body, resp.StatusCode)
		}
	}
	for name, body := range map[string]string{
		"a figure review with a review outcome": `{"entity_type":"family_figure","entity_id":"` + familyID + `","model":"m","outcome":"no_change"}`,
		"a verdict on a family review":          `{"entity_type":"family","entity_id":"` + familyID + `","model":"m","outcome":"fits"}`,
		"a family figure for a movement":        `{"entity_type":"family_figure","entity_id":"` + movementID + `","model":"m","outcome":"fits"}`,
	} {
		resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/catalog-reviews", serviceToken, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", name, resp.StatusCode)
		}
	}
	resp := doRequest(t, "POST", srv.URL+"/levitate/v1/admin/catalog-reviews", "",
		`{"entity_type":"family_figure","entity_id":"`+familyID+`","model":"m","outcome":"fits"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("POST figure review without a token: got %d, want 401", resp.StatusCode)
	}

	recent := func(entityType string) []string {
		t.Helper()
		resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/catalog-reviews/recent?entity_type="+entityType, serviceToken, "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET recent %s: got %d, want 200", entityType, resp.StatusCode)
		}
		var rows []struct {
			EntityID string `json:"entity_id"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
			t.Fatal(err)
		}
		ids := []string{}
		for _, row := range rows {
			ids = append(ids, row.EntityID)
		}
		return ids
	}
	if got := recent("family_figure"); len(got) != 1 || got[0] != familyID {
		t.Errorf("recent family figures = %v, want %s", got, familyID)
	}
	if got := recent("family"); len(got) != 0 {
		t.Errorf("recent families = %v, want none: a figure review is not an alias review", got)
	}
	if items := getCatalogReviewQueue(t, srv.URL, serviceToken, "?limit=10"); len(items) != 1 || items[0].ID != movementID {
		t.Errorf("queue = %v, want the movement still due: a figure review is not a content review", items)
	}
}
