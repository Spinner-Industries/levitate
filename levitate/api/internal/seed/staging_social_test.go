package seed_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/seed"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

const (
	personaFree  = "00000000-0000-0000-0000-000000000001"
	personaBasic = "00000000-0000-0000-0000-000000000002"
	personaPro   = "00000000-0000-0000-0000-000000000003"
	personaAdmin = "00000000-0000-0000-0000-000000000004"
	personaCoach = "00000000-0000-0000-0000-000000000005"
)

func TestRunStagingPersonas_HandlesAndAvatars(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	cleanup(t, pool)
	t.Cleanup(func() { cleanup(t, pool) })

	if err := seed.RunStagingPersonas(ctx, pool); err != nil {
		t.Fatalf("RunStagingPersonas: %v", err)
	}

	var withIdentity int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM user_profiles
		 WHERE id = ANY($1::uuid[]) AND handle IS NOT NULL AND display_name IS NOT NULL`, personaIDs,
	).Scan(&withIdentity); err != nil {
		t.Fatal(err)
	}
	if withIdentity != len(personaIDs) {
		t.Errorf("personas with handle and display name: got %d, want %d", withIdentity, len(personaIDs))
	}

	// Seeded handles pass the same validation PATCH /me applies.
	rows, err := pool.Query(ctx, `SELECT handle FROM user_profiles WHERE id = ANY($1::uuid[])`, personaIDs)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var handle string
		if err := rows.Scan(&handle); err != nil {
			t.Fatal(err)
		}
		if normalized, ok := db.NormalizeHandle(handle); !ok || normalized != handle {
			t.Errorf("seeded handle %q is not a valid normalized handle", handle)
		}
	}
	rows.Close()

	store := db.NewUserProfileStore(pool)
	for _, id := range []string{personaFree, personaBasic, personaPro} {
		avatar, err := store.GetAvatar(ctx, personaAdmin, id)
		if err != nil {
			t.Fatalf("avatar for %s: %v", id, err)
		}
		if avatar.ContentType != "image/png" || http.DetectContentType(avatar.Data) != "image/png" || len(avatar.Data) > db.AvatarMaxBytes {
			t.Errorf("avatar for %s: %s, %d bytes", id, avatar.ContentType, len(avatar.Data))
		}
	}
	var avatars int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM user_avatars WHERE user_id = ANY($1::uuid[])`, personaIDs).Scan(&avatars); err != nil {
		t.Fatal(err)
	}
	if avatars != 3 {
		t.Errorf("persona avatars: got %d, want 3", avatars)
	}

	// GET /users/search?q=persona finds every persona.
	results, err := store.SearchPublic(ctx, personaAdmin, "persona", 20)
	if err != nil {
		t.Fatalf("SearchPublic: %v", err)
	}
	found := map[string]bool{}
	for _, p := range results {
		found[p.ID] = true
	}
	for _, id := range personaIDs {
		if !found[id] {
			t.Errorf("search for persona misses %s", id)
		}
	}
}

func TestRunStagingPersonas_FollowGraph(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	cleanup(t, pool)
	t.Cleanup(func() { cleanup(t, pool) })

	if err := seed.RunStagingPersonas(ctx, pool); err != nil {
		t.Fatalf("RunStagingPersonas: %v", err)
	}
	// Drift the graph the way QA would: unfollow, accept the request, block.
	for _, q := range []string{
		`DELETE FROM user_follows WHERE follower_id = '` + personaAdmin + `' AND followee_id = '` + personaPro + `'`,
		`UPDATE user_follows SET status = 'active', accepted_at = now() WHERE follower_id = '` + personaBasic + `' AND followee_id = '` + personaAdmin + `'`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.NewUserBlockStore(pool).Block(ctx, personaPro, personaBasic); err != nil {
		t.Fatal(err)
	}
	if err := db.NewUserBlockStore(pool).Block(ctx, personaCoach, personaFree); err != nil {
		t.Fatal(err)
	}
	// A second run repairs it.
	if err := seed.RunStagingPersonas(ctx, pool); err != nil {
		t.Fatalf("second RunStagingPersonas: %v", err)
	}

	want := map[[2]string]string{
		{personaBasic, personaPro}:   "active",
		{personaPro, personaBasic}:   "active",
		{personaAdmin, personaPro}:   "active",
		{personaBasic, personaAdmin}: "pending",
		{personaFree, personaBasic}:  "active",
		{personaBasic, personaFree}:  "active",
		{personaFree, personaCoach}:  "active",
		{personaCoach, personaFree}:  "active",
	}
	rows, err := pool.Query(ctx,
		`SELECT follower_id::text, followee_id::text, status, accepted_at IS NOT NULL FROM user_follows
		 WHERE follower_id = ANY($1::uuid[]) AND followee_id = ANY($1::uuid[])`, personaIDs)
	if err != nil {
		t.Fatal(err)
	}
	got := map[[2]string]string{}
	for rows.Next() {
		var follower, followee, status string
		var accepted bool
		if err := rows.Scan(&follower, &followee, &status, &accepted); err != nil {
			t.Fatal(err)
		}
		if accepted != (status == "active") {
			t.Errorf("follow %s → %s: status %s with accepted_at set %v", follower, followee, status, accepted)
		}
		got[[2]string{follower, followee}] = status
	}
	rows.Close()
	if len(got) != len(want) {
		t.Errorf("persona follows: got %v, want %v", got, want)
	}
	for pair, status := range want {
		if got[pair] != status {
			t.Errorf("follow %s → %s: got %q, want %q", pair[0], pair[1], got[pair], status)
		}
	}

	var blocks int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM user_blocks WHERE blocker_user_id = ANY($1::uuid[]) AND blocked_user_id = ANY($1::uuid[])`, personaIDs,
	).Scan(&blocks); err != nil {
		t.Fatal(err)
	}
	if blocks != 0 {
		t.Errorf("blocks between personas after reseed: got %d, want 0", blocks)
	}
}

// Another profile holding a persona handle would fail the profile upsert on
// the unique lower(handle) index and, through main.go, stop the server
// booting; the seed takes the handle back instead.
func TestRunStagingPersonas_HandleHeldByAnotherUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	cleanup(t, pool)
	t.Cleanup(func() { cleanup(t, pool) })

	squatterID := testutil.UserWithProfile(t, pool, "user")
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, squatterID) })
	if _, err := pool.Exec(ctx, `UPDATE user_profiles SET handle = 'Persona_Pro' WHERE id = $1`, squatterID); err != nil {
		t.Fatal(err)
	}

	if err := seed.RunStagingPersonas(ctx, pool); err != nil {
		t.Fatalf("RunStagingPersonas with a squatted handle: %v", err)
	}

	var handle *string
	if err := pool.QueryRow(ctx, `SELECT handle FROM user_profiles WHERE id = $1`, squatterID).Scan(&handle); err != nil {
		t.Fatal(err)
	}
	if handle != nil {
		t.Errorf("squatter handle: got %q, want cleared", *handle)
	}
	var owner string
	if err := pool.QueryRow(ctx, `SELECT id FROM user_profiles WHERE handle = 'persona_pro'`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if owner != personaPro {
		t.Errorf("persona_pro owned by %s, want %s", owner, personaPro)
	}
}

// The share-card page needs one public and one private post on staging
// (#2566); a second run restores a post QA deleted.
func TestRunStagingPersonas_PublicAndPrivatePosts(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	cleanupPosts := func() {
		cleanup(t, pool)
		if _, err := pool.Exec(ctx, `DELETE FROM workout_logs WHERE id::text LIKE '20600000-0000-0000-0001-%'`); err != nil {
			t.Logf("cleanup posts: %v", err)
		}
	}
	cleanupPosts()
	t.Cleanup(cleanupPosts)

	if err := seed.RunStagingPersonas(ctx, pool); err != nil {
		t.Fatalf("RunStagingPersonas: %v", err)
	}
	store := db.NewActivityPostStore(pool)
	post, err := store.Public(ctx, seed.PublicPostPro)
	if err != nil {
		t.Fatalf("Pro's public post: %v", err)
	}
	if post.DisplayName == nil || *post.DisplayName != "Pat Pro" || post.WorkoutName != "Free Form" ||
		post.DurationSeconds != 2700 || post.VolumeLb != 2250 {
		t.Errorf("Pro's public post: %+v", post)
	}
	if _, err := store.Public(ctx, seed.PrivatePostBasic); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("Basic's post with public cards off: err %v, want pgx.ErrNoRows", err)
	}

	if err := store.Delete(ctx, personaPro, seed.PublicPostPro); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Create(ctx, personaPro, "20600000-0000-0000-0001-000000000003", nil, false); err != nil {
		t.Fatal(err)
	}
	if err := seed.RunStagingPersonas(ctx, pool); err != nil {
		t.Fatalf("second RunStagingPersonas: %v", err)
	}
	if _, err := store.Public(ctx, seed.PublicPostPro); err != nil {
		t.Errorf("Pro's public post after reseed: %v", err)
	}
}

// One persona per level (ADR 064): Free, Basic (Plus) and Coach, whatever QA
// granted them since the last run.
func TestRunStagingPersonas_Levels(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	cleanup(t, pool)
	t.Cleanup(func() { cleanup(t, pool) })

	if err := seed.RunStagingPersonas(ctx, pool); err != nil {
		t.Fatalf("RunStagingPersonas: %v", err)
	}
	// Drift the way QA would: an invite grant to Free, coaching for Basic,
	// features for Coach.
	for _, q := range []string{
		`INSERT INTO user_entitlements (user_id, axis, tier, source) VALUES ('` + personaFree + `', 'features', 'plus', 'invite')`,
		`INSERT INTO user_entitlements (user_id, axis, tier, source) VALUES ('` + personaBasic + `', 'coaching', '4', 'admin')`,
		`INSERT INTO user_entitlements (user_id, axis, tier, source) VALUES ('` + personaCoach + `', 'features', 'plus', 'admin')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := seed.RunStagingPersonas(ctx, pool); err != nil {
		t.Fatalf("second RunStagingPersonas: %v", err)
	}

	store := db.NewEntitlementStore(pool)
	for id, want := range map[string]string{personaBasic: "features", personaCoach: "coaching"} {
		ent, err := store.GetEntitlement(ctx, id, want)
		if err != nil {
			t.Fatalf("%s entitlement of %s: %v", want, id, err)
		}
		if ent == nil {
			t.Errorf("%s has no %s entitlement", id, want)
		}
	}
	var free, coachFeatures, pro int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM user_entitlements WHERE user_id = $1`, personaFree).Scan(&free); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM user_entitlements WHERE user_id = $1 AND axis <> 'coaching'`, personaCoach).Scan(&coachFeatures); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM user_entitlements WHERE user_id = ANY($1::uuid[]) AND axis = 'features' AND tier = 'pro'`, personaIDs).Scan(&pro); err != nil {
		t.Fatal(err)
	}
	if free != 0 || coachFeatures != 0 || pro != 0 {
		t.Errorf("free rows %d, coach non-coaching rows %d, features pro rows %d; want 0, 0, 0", free, coachFeatures, pro)
	}
}

// Free is social (ADR 064): a post on its friends' feeds and a workout Basic
// sent it, pending again after QA accepts it.
func TestRunStagingPersonas_FreeIsSocial(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	cleanup(t, pool)
	t.Cleanup(func() { cleanup(t, pool) })

	if err := seed.RunStagingPersonas(ctx, pool); err != nil {
		t.Fatalf("RunStagingPersonas: %v", err)
	}
	var postOwner string
	if err := pool.QueryRow(ctx, `SELECT user_id::text FROM activity_posts WHERE id = $1`, seed.PostFree).Scan(&postOwner); err != nil || postOwner != personaFree {
		t.Errorf("Free's post: owner %q, %v; want %s", postOwner, err, personaFree)
	}

	shares := db.NewWorkoutShareStore(pool)
	inbox, err := shares.Inbox(ctx, personaFree)
	if err != nil {
		t.Fatalf("Free's inbox: %v", err)
	}
	if len(inbox) != 1 || inbox[0].ID != seed.PendingShareToFree || inbox[0].From.ID != personaBasic || inbox[0].ExerciseCount != 2 {
		t.Fatalf("Free's inbox: %+v, want Basic's pending share of a two-exercise workout", inbox)
	}
	copied, err := shares.Accept(ctx, personaFree, seed.PendingShareToFree)
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM workouts WHERE id = $1`, copied.ID) })
	if err := seed.RunStagingPersonas(ctx, pool); err != nil {
		t.Fatalf("second RunStagingPersonas: %v", err)
	}
	if inbox, err = shares.Inbox(ctx, personaFree); err != nil || len(inbox) != 1 || inbox[0].ID != seed.PendingShareToFree {
		t.Errorf("Free's inbox after reseed: %+v, %v; want the share pending again", inbox, err)
	}
}

// The training partner (#2673) is a mutual follow of the QA agent, so a
// together session can invite it; a reseed repairs an unfollow or a block.
func TestRunStagingPersonas_TrainingPartnerBefriendsTheQAAgent(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	cleanup(t, pool)
	t.Cleanup(func() {
		cleanup(t, pool)
		pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, seed.TrainingPartnerID) //nolint:errcheck
	})
	var qaID string
	if err := pool.QueryRow(ctx, `SELECT id FROM users WHERE email = 'qa-agent@levitate.internal'`).Scan(&qaID); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal(err)
		}
		qaID = "00000000-0000-0000-0000-0000000000a1"
		if _, err := pool.Exec(ctx, `INSERT INTO users (id, email) VALUES ($1, 'qa-agent@levitate.internal')`, qaID); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, qaID) }) //nolint:errcheck
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO user_profiles (id, name, email, role) VALUES ($1, 'QA Agent', 'qa-agent@levitate.internal', 'admin')
		 ON CONFLICT (id) DO NOTHING`, qaID); err != nil {
		t.Fatal(err)
	}

	mutual := func() bool {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx,
			`SELECT count(*) FROM user_follows WHERE status = 'active'
			   AND ((follower_id = $1 AND followee_id = $2) OR (follower_id = $2 AND followee_id = $1))`,
			qaID, seed.TrainingPartnerID,
		).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 2
	}
	if err := seed.RunStagingPersonas(ctx, pool); err != nil {
		t.Fatalf("RunStagingPersonas: %v", err)
	}
	var handle, name string
	if err := pool.QueryRow(ctx, `SELECT handle, display_name FROM user_profiles WHERE id = $1`, seed.TrainingPartnerID).Scan(&handle, &name); err != nil {
		t.Fatalf("partner profile: %v", err)
	}
	if normalized, ok := db.NormalizeHandle(handle); !ok || normalized != handle || name == "" {
		t.Errorf("partner identity: %q %q", handle, name)
	}
	if !mutual() {
		t.Fatal("the partner and the QA agent are not mutual follows")
	}

	if _, err := pool.Exec(ctx, `DELETE FROM user_follows WHERE follower_id = $1 AND followee_id = $2`, qaID, seed.TrainingPartnerID); err != nil {
		t.Fatal(err)
	}
	if err := db.NewUserBlockStore(pool).Block(ctx, seed.TrainingPartnerID, qaID); err != nil {
		t.Fatal(err)
	}
	if err := seed.RunStagingPersonas(ctx, pool); err != nil {
		t.Fatalf("second RunStagingPersonas: %v", err)
	}
	if !mutual() {
		t.Error("a reseed did not repair the partner's follows")
	}
	var blocks int
	pool.QueryRow(ctx, `SELECT count(*) FROM user_blocks WHERE blocker_user_id = $1 AND blocked_user_id = $2`, seed.TrainingPartnerID, qaID).Scan(&blocks)
	if blocks != 0 {
		t.Errorf("block between the partner and the QA agent after a reseed: %d", blocks)
	}
}
