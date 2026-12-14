package handlers_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func decodeArchiveList(t *testing.T, resp *http.Response) []db.ArchiveRow {
	t.Helper()
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("archive list → %d, want 200", resp.StatusCode)
	}
	var rows []db.ArchiveRow
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

// The archive list is the only way the admin UI can see what a purge would
// destroy, so it has to resolve for all three entities rather than being
// swallowed by the /admin/{entity}/{id} param route.
func TestArchiveList_AllEntities(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_exercises", "deleted_movements", "deleted_workouts", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	for _, entity := range []string{"exercise", "movement", "workout"} {
		t.Run(entity, func(t *testing.T) {
			archiveID, entityID, _ := insertArchiveFixture(t, pool, entity, adminID, true)

			rows := decodeArchiveList(t, doRequest(t, "GET", srv.URL+"/levitate/v1/admin/"+entity+"s/archive", token, ""))
			if len(rows) != 1 {
				t.Fatalf("got %d archived %ss, want 1", len(rows), entity)
			}
			if rows[0].ID != archiveID {
				t.Errorf("archive id = %q, want %q", rows[0].ID, archiveID)
			}
			if rows[0].EntityID != entityID {
				t.Errorf("entity id = %q, want %q", rows[0].EntityID, entityID)
			}
			if rows[0].Name != "purge "+entity {
				t.Errorf("name = %q, want %q", rows[0].Name, "purge "+entity)
			}
			if rows[0].DeletedAt.IsZero() {
				t.Error("deleted_at is zero")
			}
			if rows[0].Detail == "" {
				t.Error("detail is empty")
			}

			// Purging is what the list exists to drive; after it the row is gone.
			resp := doRequest(t, "DELETE", srv.URL+"/levitate/v1/admin/"+entity+"s/archive/"+archiveID+"/purge", token, "")
			resp.Body.Close()
			if resp.StatusCode != http.StatusNoContent {
				t.Fatalf("purge → %d, want 204", resp.StatusCode)
			}
			if rows := decodeArchiveList(t, doRequest(t, "GET", srv.URL+"/levitate/v1/admin/"+entity+"s/archive", token, "")); len(rows) != 0 {
				t.Fatalf("got %d archived %ss after purge, want 0", len(rows), entity)
			}
		})
	}
}

func TestArchiveList_SearchAndPaging(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_exercises", "deleted_movements", "deleted_workouts", "user_profiles", "users")
	adminID := testutil.UserWithProfile(t, pool, "admin")
	token := testutil.SignedToken(t, adminID, testSecret)

	insertArchiveFixture(t, pool, "exercise", adminID, true)
	insertArchiveFixture(t, pool, "exercise", adminID, true)

	base := srv.URL + "/levitate/v1/admin/exercises/archive"
	if rows := decodeArchiveList(t, doRequest(t, "GET", base, token, "")); len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	if rows := decodeArchiveList(t, doRequest(t, "GET", base+"?q=purge", token, "")); len(rows) != 2 {
		t.Errorf("case-insensitive name search returned %d rows, want 2", len(rows))
	}
	if rows := decodeArchiveList(t, doRequest(t, "GET", base+"?q=nothing-matches-this", token, "")); len(rows) != 0 {
		t.Errorf("non-matching search returned %d rows, want 0", len(rows))
	}
	if rows := decodeArchiveList(t, doRequest(t, "GET", base+"?limit=1", token, "")); len(rows) != 1 {
		t.Errorf("limit=1 returned %d rows, want 1", len(rows))
	}
	if rows := decodeArchiveList(t, doRequest(t, "GET", base+"?limit=1&offset=2", token, "")); len(rows) != 0 {
		t.Errorf("offset past the end returned %d rows, want 0", len(rows))
	}

	for _, bad := range []string{"?limit=0", "?limit=501", "?limit=abc", "?offset=-1"} {
		resp := doRequest(t, "GET", base+bad, token, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s → %d, want 400", bad, resp.StatusCode)
		}
	}
}

// A non-admin must not be able to enumerate archived content: the archive is
// the last copy of rows removed for trademark reasons.
func TestArchiveList_RequiresAdmin(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)
	testutil.Truncate(t, pool, "catalog_deletions", "deleted_exercises", "user_profiles", "users")
	userID := testutil.UserWithProfile(t, pool, "user")
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, "GET", srv.URL+"/levitate/v1/admin/exercises/archive", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("non-admin archive list → %d, want 403", resp.StatusCode)
	}
}
