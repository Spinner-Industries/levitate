package handlers_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestAdminMedia_ReviewAndVisibility(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "movements", "workouts", "machine_types", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	ctx := context.Background()
	admin := testutil.UserWithProfile(t, pool, "admin")
	user := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, admin, testSecret)
	userToken := testutil.SignedToken(t, user, testSecret)
	id := insertAdminPendingMovement(t, pool, "Media review", "media-review")
	photo, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")
	if _, err := pool.Exec(ctx, `UPDATE movements SET photo=$2, video_url='https://example.com/video', catalog_status='approved' WHERE id=$1`, id, photo); err != nil {
		t.Fatal(err)
	}
	workout := createTestWorkout(t, pool, user, "Media workout")
	exercise := createTestWorkoutExercise(t, pool, workout, "Media exercise")
	if _, err := pool.Exec(ctx, `UPDATE workout_exercises SET photo=$2, video_url='https://example.com/workout' WHERE id=$1`, exercise, photo); err != nil {
		t.Fatal(err)
	}
	machine := insertAdminPendingMachineType(t, pool, user)
	if _, err := pool.Exec(ctx, `UPDATE machine_types SET image_url='https://example.com/machine' WHERE id=$1`, machine); err != nil {
		t.Fatal(err)
	}
	base := srv.URL + "/levitate/v1"
	request := func(method, path, auth, body string, want int) {
		t.Helper()
		resp := doRequest(t, method, base+path, auth, body)
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("%s %s: got %d, want %d", method, path, resp.StatusCode, want)
		}
	}
	load := func() []db.MediaItem {
		t.Helper()
		resp := doRequest(t, "GET", base+"/admin/media", token, "")
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("inventory: %d", resp.StatusCode)
		}
		var items []db.MediaItem
		if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
			t.Fatal(err)
		}
		return items
	}
	path := func(item db.MediaItem) string {
		return fmt.Sprintf("/admin/media/%s/%s/%s", item.EntityType, item.EntityID, item.Kind)
	}
	body := func(item db.MediaItem, status string) string {
		return fmt.Sprintf(`{"fingerprint":%q,"status":%q}`, item.Fingerprint, status)
	}
	request("GET", "/admin/media", "", "", 401)
	request("GET", "/admin/media", userToken, "", 403)
	request("GET", "/admin/media?offset=-1", token, "", 400)
	items := load()
	if len(items) != 5 {
		t.Fatalf("inventory got %d, want 5", len(items))
	}
	for _, item := range items {
		if item.Status != "unverified" {
			t.Fatalf("new media not hidden: %+v", item)
		}
		request("PUT", path(item), userToken, body(item, "owner_created"), 403)
		request("PUT", path(item), "", body(item, "owner_created"), 401)
		if item.Kind == "photo" {
			preview := path(item) + "/preview?fingerprint=" + item.Fingerprint
			request("GET", preview, "", "", 401)
			request("GET", preview, userToken, "", 403)
			request("GET", preview, token, "", 200)
		}
	}
	request("GET", "/movements/"+id+"/photo", "", "", 404)
	request("GET", "/workout-exercises/"+exercise+"/photo", userToken, "", 404)
	checkOtherMedia := func(verified bool) {
		t.Helper()
		machines, err := db.NewMachineTypeStore(pool).ListMine(ctx, user)
		if err != nil || len(machines) != 1 || (machines[0].ImageURL != nil) != verified {
			t.Fatalf("machine visibility (verified=%v): %+v %v", verified, machines, err)
		}
		resp := doRequest(t, "GET", base+"/my-workouts/"+workout, userToken, "")
		defer resp.Body.Close()
		var detail struct {
			Exercises []db.WorkoutExercise `json:"exercises"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != 200 || len(detail.Exercises) != 1 || (detail.Exercises[0].VideoURL != nil) != verified || detail.Exercises[0].HasPhoto != verified {
			t.Fatalf("workout visibility (verified=%v): %+v status=%d", verified, detail, resp.StatusCode)
		}
	}
	checkOtherMedia(false)
	m, err := db.NewMovementStore(pool).GetByID(ctx, id)
	if err != nil || m.VideoURL != nil || m.HasPhoto {
		t.Fatalf("unverified movement exposed: %+v %v", m, err)
	}
	for _, item := range items {
		request("PUT", path(item), token, body(item, "owner_created"), 204)
	}
	request("GET", "/movements/"+id+"/photo", "", "", 200)
	request("GET", "/workout-exercises/"+exercise+"/photo", userToken, "", 200)
	checkOtherMedia(true)
	m, err = db.NewMovementStore(pool).GetByID(ctx, id)
	if err != nil || m.VideoURL == nil || !m.HasPhoto {
		t.Fatalf("verified movement missing: %+v %v", m, err)
	}
	for _, item := range load() {
		if item.Status != "owner_created" || item.ReviewedBy == nil || *item.ReviewedBy != admin || item.ReviewedAt == nil {
			t.Fatalf("missing decision audit: %+v", item)
		}
	}
	// A replaced video is hidden while its separately verified photo remains visible.
	if _, err := pool.Exec(ctx, `UPDATE movements SET video_url='https://example.com/replacement' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	m, err = db.NewMovementStore(pool).GetByID(ctx, id)
	if err != nil || m.VideoURL != nil || !m.HasPhoto {
		t.Fatalf("replacement inherited review: %+v %v", m, err)
	}
	for _, item := range items {
		if item.EntityType == "movement" && item.Kind == "video" {
			request("PUT", path(item), token, body(item, "owner_created"), 409)
		}
	}
	for _, item := range load() {
		request("PUT", path(item), token, body(item, "unverified"), 204)
	}
	request("GET", "/movements/"+id+"/photo", "", "", 404)
	request("GET", "/workout-exercises/"+exercise+"/photo", userToken, "", 404)
	request("PUT", path(items[0]), token, body(items[0], "approved"), 400)
	checkOtherMedia(false)
	request("PUT", "/admin/media/movement/not-a-uuid/photo", token, body(items[0], "owner_created"), 400)
	// Hiding preserves bytes for another review.
	var retained []byte
	if err := pool.QueryRow(ctx, `SELECT photo FROM movements WHERE id=$1`, id).Scan(&retained); err != nil || len(retained) != len(photo) {
		t.Fatal("hiding removed source photo", err)
	}
}

// Deleting clears the media from the entity that carries it, but only after the
// original is archived — the archive is the sole copy once the column is NULL.
func TestAdminMedia_DeleteArchivesAndClears(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "deleted_media", "movements", "workouts", "machine_types", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	ctx := context.Background()
	admin := testutil.UserWithProfile(t, pool, "admin")
	user := testutil.UserWithProfile(t, pool, "pro")
	token := testutil.SignedToken(t, admin, testSecret)
	userToken := testutil.SignedToken(t, user, testSecret)
	id := insertAdminPendingMovement(t, pool, "Delete me", "delete-me")
	photo, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")
	if _, err := pool.Exec(ctx, `UPDATE movements SET photo=$2, video_url='https://youtube.com/watch?v=x', catalog_status='approved' WHERE id=$1`, id, photo); err != nil {
		t.Fatal(err)
	}
	workout := createTestWorkout(t, pool, user, "Delete media workout")
	exercise := createTestWorkoutExercise(t, pool, workout, "Delete media exercise")
	if _, err := pool.Exec(ctx, `UPDATE workout_exercises SET photo=$2, video_url='https://example.com/workout-delete' WHERE id=$1`, exercise, photo); err != nil {
		t.Fatal(err)
	}
	machine := insertAdminPendingMachineType(t, pool, user)
	if _, err := pool.Exec(ctx, `UPDATE machine_types SET image_url='https://example.com/machine-delete' WHERE id=$1`, machine); err != nil {
		t.Fatal(err)
	}
	base := srv.URL + "/levitate/v1"
	request := func(method, path, auth string, want int) {
		t.Helper()
		resp := doRequest(t, method, base+path, auth, "")
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("%s %s: got %d, want %d", method, path, resp.StatusCode, want)
		}
	}
	load := func() []db.MediaItem {
		t.Helper()
		resp := doRequest(t, "GET", base+"/admin/media", token, "")
		defer resp.Body.Close()
		var items []db.MediaItem
		if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
			t.Fatal(err)
		}
		return items
	}

	items := load()
	if len(items) != 5 {
		t.Fatalf("inventory got %d, want all 5 media slots", len(items))
	}
	var video db.MediaItem
	for _, item := range items {
		if item.EntityType == "movement" && item.Kind == "video" {
			video = item
		}
	}
	target := fmt.Sprintf("/admin/media/movement/%s/video", id)

	// Verify every slot first, so every delete also has to clear its verdict.
	for _, item := range items {
		itemTarget := fmt.Sprintf("/admin/media/%s/%s/%s", item.EntityType, item.EntityID, item.Kind)
		reviewResp := doRequest(t, "PUT", base+itemTarget, token, fmt.Sprintf(`{"fingerprint":%q,"status":%q}`, item.Fingerprint, "owner_created"))
		reviewResp.Body.Close()
		if reviewResp.StatusCode != 204 {
			t.Fatalf("review %s/%s before delete: %d", item.EntityType, item.Kind, reviewResp.StatusCode)
		}
	}

	request("DELETE", target+"?fingerprint="+video.Fingerprint, "", 401)
	request("DELETE", target+"?fingerprint="+video.Fingerprint, userToken, 403)
	request("DELETE", target+"?fingerprint=not-hex", token, 400)
	// A fingerprint for different content must not delete whatever is there now.
	staleFingerprint := "0000000000000000000000000000000000000000000000000000000000000000"
	request("DELETE", target+"?fingerprint="+staleFingerprint, token, 409)
	var survives *string
	if err := pool.QueryRow(ctx, `SELECT video_url FROM movements WHERE id=$1`, id).Scan(&survives); err != nil || survives == nil {
		t.Fatalf("stale delete removed live media: %v %v", survives, err)
	}

	type mediaCase struct {
		entity, entityID, kind, sourceQuery, wantURL string
		wantContent                                  []byte
	}
	cases := []mediaCase{
		{"movement", id, "photo", `SELECT photo FROM movements WHERE id=$1`, "", photo},
		{"movement", id, "video", `SELECT video_url FROM movements WHERE id=$1`, "https://youtube.com/watch?v=x", nil},
		{"workout_exercise", exercise, "photo", `SELECT photo FROM workout_exercises WHERE id=$1`, "", photo},
		{"workout_exercise", exercise, "video", `SELECT video_url FROM workout_exercises WHERE id=$1`, "https://example.com/workout-delete", nil},
		{"machine_type", machine, "image", `SELECT image_url FROM machine_types WHERE id=$1`, "https://example.com/machine-delete", nil},
	}
	bySlot := make(map[[2]string]db.MediaItem, len(items))
	for _, item := range items {
		bySlot[[2]string{item.EntityType, item.Kind}] = item
	}
	for i, tc := range cases {
		item, ok := bySlot[[2]string{tc.entity, tc.kind}]
		if !ok || item.EntityID != tc.entityID {
			t.Fatalf("inventory missing %s/%s for %s", tc.entity, tc.kind, tc.entityID)
		}
		itemTarget := fmt.Sprintf("/admin/media/%s/%s/%s", tc.entity, tc.entityID, tc.kind)
		request("DELETE", itemTarget+"?fingerprint="+item.Fingerprint, token, 204)

		var cleared any
		if err := pool.QueryRow(ctx, tc.sourceQuery, tc.entityID).Scan(&cleared); err != nil || cleared != nil {
			t.Fatalf("%s/%s source = %v, want NULL: %v", tc.entity, tc.kind, cleared, err)
		}
		var archivedURL *string
		var archivedContent []byte
		var archivedBy string
		if err := pool.QueryRow(ctx,
			`SELECT url, content, deleted_by FROM deleted_media WHERE entity_type=$1 AND entity_id=$2 AND kind=$3`,
			tc.entity, tc.entityID, tc.kind,
		).Scan(&archivedURL, &archivedContent, &archivedBy); err != nil {
			t.Fatalf("%s/%s archive row missing: %v", tc.entity, tc.kind, err)
		}
		if tc.wantURL != "" && (archivedURL == nil || *archivedURL != tc.wantURL) {
			t.Errorf("%s/%s archived URL = %v, want %q", tc.entity, tc.kind, archivedURL, tc.wantURL)
		}
		if tc.wantURL == "" && archivedURL != nil {
			t.Errorf("%s/%s archived URL = %q, want NULL", tc.entity, tc.kind, *archivedURL)
		}
		if tc.wantContent != nil && !bytes.Equal(archivedContent, tc.wantContent) {
			t.Errorf("%s/%s archived content differs from source", tc.entity, tc.kind)
		}
		if tc.wantContent == nil && archivedContent != nil {
			t.Errorf("%s/%s archived content is non-NULL, want URL-only archive", tc.entity, tc.kind)
		}
		if archivedBy != admin {
			t.Errorf("%s/%s archived by %s, want %s", tc.entity, tc.kind, archivedBy, admin)
		}
		var verdicts int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM media_reviews WHERE entity_type=$1 AND entity_id=$2 AND kind=$3`, tc.entity, tc.entityID, tc.kind).Scan(&verdicts); err != nil || verdicts != 0 {
			t.Errorf("%s/%s review verdict survived deletion: count=%d err=%v", tc.entity, tc.kind, verdicts, err)
		}
		if remaining := load(); len(remaining) != len(cases)-i-1 {
			t.Fatalf("inventory after deleting %s/%s has %d items, want %d", tc.entity, tc.kind, len(remaining), len(cases)-i-1)
		}
	}
	// Deleting again is a 409, not a second archive row.
	request("DELETE", target+"?fingerprint="+video.Fingerprint, token, 409)
	var archives int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM deleted_media`).Scan(&archives); err != nil || archives != len(cases) {
		t.Errorf("archive rows = %d, want %d: %v", archives, len(cases), err)
	}
}
