package handlers_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/auth-kit/apple"
	authkitdb "github.com/Spinner-Industries/levitate/auth-kit/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

type fakeAppleRevoker struct {
	calls            int
	err              error
	exchangeToken    string
	onRevoke         func()
	exchangedClients []string
	revokedClients   []string
	revokedTokens    []string
}

func TestDeleteAccountExhaustiveForeignKeyActions(t *testing.T) {
	pool := testutil.Connect(t)
	// The users delete cascades through the entire graph, so clearing users is sufficient.
	testutil.Truncate(t, pool, "users")
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherUserID := testutil.User(t, pool)
	if _, err := pool.Exec(ctx, `UPDATE users SET apple_id = NULL, password_hash = 'hash' WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{userID, otherUserID} {
		if _, err := pool.Exec(ctx, `INSERT INTO user_profiles (id, name, email) VALUES ($1, 'User', 'user@example.com')`, id); err != nil {
			t.Fatal(err)
		}
	}

	insertID := func(query string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, query+" RETURNING id", args...).Scan(&id); err != nil {
			t.Fatalf("seed %s: %v", strings.Fields(query)[2], err)
		}
		return id
	}
	movementID := insertID(`INSERT INTO movements (name, created_by) VALUES ('Authored movement', $1)`, userID)
	otherMovementID := insertID(`INSERT INTO movements (name) VALUES ('Related movement')`)
	exerciseID := insertID(`INSERT INTO exercises (name, movement_id, created_by) VALUES ('Authored exercise', $1, $2)`, movementID, userID)
	// Catalog contributions survive anonymized; the user's private training data
	// is covered by TestDeleteAccountRemovesPrivateTrainingData.
	workoutID := insertID(`INSERT INTO workouts (name, workout_type, created_by) VALUES ('Authored workout', 'professional', $1)`, userID)
	mainSectionID := testWorkoutSectionID(t, pool, workoutID, "Main")
	workoutExerciseID := insertID(`INSERT INTO workout_exercises (workout_id, exercise_name, section_id) VALUES ($1, 'Logged exercise', $2)`, workoutID, mainSectionID)
	progressionID := insertID(`INSERT INTO progressions (name, created_by) VALUES ('Authored progression', $1)`, userID)
	workoutLogID := insertID(`INSERT INTO workout_logs (workout_id, created_by) VALUES ($1, $2)`, workoutID, userID)
	otherWorkoutLogID := insertID(`INSERT INTO workout_logs (workout_id, created_by) VALUES ($1, $2)`, workoutID, otherUserID)
	gymID := insertID(`INSERT INTO gyms (name, created_by, catalog_status) VALUES ('Gym', $1, 'approved')`, userID)
	aliasedFamilyID := insertID(`INSERT INTO exercise_families (name, is_custom, catalog_status) VALUES ('Aliased exercise', false, 'approved')`)
	preserved := map[string]string{
		"movements.created_by":                        movementID,
		"exercises.created_by":                        exerciseID,
		"exercise_families.created_by":                insertID(`INSERT INTO exercise_families (name, is_custom, catalog_status, created_by) VALUES ('Authored exercise', true, 'private', $1)`, userID),
		"exercise_family_aliases.created_by":          insertID(`INSERT INTO exercise_family_aliases (family_id, alias, alias_key, created_by) VALUES ($1, 'Authored alias', 'authoredalias', $2)`, aliasedFamilyID, userID),
		"workouts.created_by":                         workoutID,
		"progressions.created_by":                     progressionID,
		"gyms.created_by":                             gymID,
		"band_types.created_by":                       insertID(`INSERT INTO band_types (company, color, resistance_level, created_by) VALUES ('Test', 'Blue', 'medium', $1)`, userID),
		"machine_types.created_by":                    insertID(`INSERT INTO machine_types (name, created_by) VALUES ('Test machine', $1)`, userID),
		"movement_revisions.created_by":               insertID(`INSERT INTO movement_revisions (movement_id, version, created_by) VALUES ($1, 1, $2)`, movementID, userID),
		"movement_revisions.reviewed_by":              insertID(`INSERT INTO movement_revisions (movement_id, version, reviewed_by) VALUES ($1, 2, $2)`, movementID, userID),
		"movement_sources.added_by":                   insertID(`INSERT INTO movement_sources (movement_id, type, title, added_by) VALUES ($1, 'article', 'Source', $2)`, movementID, userID),
		"user_workout_library.assigned_by":            insertID(`INSERT INTO user_workout_library (user_id, workout_root_id, source, assigned_by) VALUES ($1, gen_random_uuid(), 'assigned', $2)`, otherUserID, userID),
		"progression_enrollments.assigned_by_user_id": insertID(`INSERT INTO progression_enrollments (user_id, progression_id, assigned_by_user_id) VALUES ($1, $2, $3)`, otherUserID, progressionID, userID),
		"coach_profiles.approved_by":                  insertID(`INSERT INTO coach_profiles (id, approved_at, approved_by) VALUES ($1, now(), $2)`, otherUserID, userID),
		"studies.reviewed_by":                         insertID(`INSERT INTO studies (doi, title, published_on, article_url, reviewed_by) VALUES ('10.1/account-deletion', 'Reviewed study', '2024-01-01', 'https://doi.org/10.1/account-deletion', $1)`, userID),
		"studies.draft_requested_by":                  insertID(`INSERT INTO studies (doi, title, published_on, article_url, draft_state, draft_requested_by) VALUES ('10.1/account-deletion-queued', 'Queued study', '2024-01-01', 'https://doi.org/10.1/account-deletion-queued', 'queued', $1)`, userID),
	}
	cascade := []string{
		"apple_credentials.user_id", "google_credentials.user_id", "user_profiles.id", "user_gyms.user_id", "scheduled_workouts.user_id",
		"catalog_flags.flagged_by", "coach_client_relationships.coach_user_id", "coach_client_relationships.client_user_id",
		"contributor_reputation.user_id", "movement_votes.user_id", "movement_relations.created_by", "weekly_goals.user_id",
		"fitness_goals.user_id", "fitness_plans.user_id", "home_daily_messages.user_id", "user_entitlements.user_id",
		"ai_usage.user_id", "ai_conversations.user_id", "ai_pending_actions.user_id", "injuries.user_id",
		"exercise_pain_logs.user_id", "queued_workouts.user_id", "recurring_workouts.user_id", "weekly_queue_items.user_id",
		"weekly_queue_seeded.user_id", "user_documents.user_id", "user_workout_library.user_id", "progression_enrollments.user_id",
		"weekly_training_targets.user_id",
		"user_blocks.blocker_user_id", "user_blocks.blocked_user_id", "user_reports.reporter_user_id", "user_reports.reported_user_id",
		"coach_profiles.id",
		"coach_client_relationships.initiated_by",
		"coach_messages.sender_id",
		"bodyweight_entries.user_id",
		"user_exercise_sides.user_id",
		"amrap_checkpoints.user_id",
		"deloads.user_id", "volume_escalations.user_id", "pain_substitution_suggestions.user_id",
		"engine_suggestions.user_id", "suggestion_decisions.user_id",
		"bug_reports.user_id",
		"crash_reports.user_id",
		"user_badges.user_id",
		"user_avatars.user_id",
		"user_follows.follower_id", "user_follows.followee_id",
		"activity_posts.user_id", "activity_post_reactions.user_id", "activity_post_comments.user_id",
		"invites.inviter_id", "invite_redemptions.redeemer_id",
		"workout_shares.from_user_id", "workout_shares.to_user_id",
		"together_sessions.host_user_id", "together_participants.user_id",
		"together_set_events.user_id", "together_set_bumps.user_id",
		"device_tokens.user_id", "notification_outbox.user_id", "notification_outbox.actor_id",
		"personal_access_tokens.user_id",
		"coach_notes.user_id",
		"activities.user_id", "activity_tombstones.user_id",
		"integration_connections.user_id", "integration_oauth_states.user_id",
	}
	expectedActions := make(map[string]string, len(cascade)+len(preserved))
	for _, relation := range cascade {
		expectedActions[relation] = "c"
	}
	for relation := range preserved {
		expectedActions[relation] = "n"
	}
	expectedActions["media_reviews.reviewed_by"] = "n"
	// SET NULL in the schema, but the handler deletes the user's own logs first.
	expectedActions["workout_logs.created_by"] = "n"
	expectedActions["gym_inventory.submitted_by"] = "n"
	expectedActions["gym_inventory.reviewed_by"] = "n"
	// The archive outlives the admin who deleted the media — it may be the only
	// remaining copy, so closing their account anonymizes rather than removes it.
	expectedActions["deleted_media.deleted_by"] = "n"
	rows, err := pool.Query(ctx, `
		SELECT child.relname || '.' || attribute.attname, fk.confdeltype::text
		FROM pg_constraint fk
		JOIN pg_class child ON child.oid = fk.conrelid
		JOIN pg_class referenced ON referenced.oid = fk.confrelid
		JOIN unnest(fk.conkey) key(attnum) ON true
		JOIN pg_attribute attribute ON attribute.attrelid = child.oid AND attribute.attnum = key.attnum
		WHERE fk.contype = 'f' AND referenced.relname IN ('users', 'user_profiles')`)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for rows.Next() {
		var relation, action string
		if err := rows.Scan(&relation, &action); err != nil {
			t.Fatal(err)
		}
		if expectedActions[relation] != action {
			t.Errorf("unclassified or incorrect FK %s action %q", relation, action)
		}
		seen[relation] = true
	}
	rows.Close()
	for relation := range expectedActions {
		if !seen[relation] {
			t.Errorf("classified FK %s missing from PostgreSQL metadata", relation)
		}
	}

	statements := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO apple_credentials (user_id, encrypted_refresh_token) VALUES ($1, '\x01')`, []any{userID}},
		{`INSERT INTO google_credentials (user_id, client_id, encrypted_refresh_token) VALUES ($1, 'test-client', '\x01')`, []any{userID}},
		{`INSERT INTO user_gyms (user_id, gym_id) VALUES ($1, $2)`, []any{userID, gymID}},
		{`INSERT INTO scheduled_workouts (user_id, workout_id, date) VALUES ($1, $2, CURRENT_DATE)`, []any{userID, workoutID}},
		{`INSERT INTO catalog_flags (item_type, item_id, flagged_by, reason) VALUES ('movement', $1, $2, 'test')`, []any{movementID, userID}},
		{`INSERT INTO coach_client_relationships (coach_user_id, client_user_id) VALUES ($1, $2)`, []any{userID, otherUserID}},
		{`INSERT INTO coach_client_relationships (coach_user_id, client_user_id) VALUES ($1, $2)`, []any{otherUserID, userID}},
		{`INSERT INTO contributor_reputation (user_id) VALUES ($1)`, []any{userID}},
		{`INSERT INTO movement_votes (movement_id, user_id, value) VALUES ($1, $2, 1)`, []any{movementID, userID}},
		{`INSERT INTO movement_relations (parent_movement_id, child_movement_id, type, created_by) VALUES ($1, $2, 'variation', $3)`, []any{movementID, otherMovementID, userID}},
		{`INSERT INTO weekly_goals (user_id, name) VALUES ($1, 'Goal')`, []any{userID}},
		{`INSERT INTO fitness_goals (user_id, title, category, target_date) VALUES ($1, 'Goal', 'strength', CURRENT_DATE)`, []any{userID}},
		{`INSERT INTO fitness_plans (user_id, plan_summary, goal_ids) VALUES ($1, 'Plan', '[]')`, []any{userID}},
		{`INSERT INTO home_daily_messages (user_id, date, message) VALUES ($1, CURRENT_DATE, 'Message')`, []any{userID}},
		{`INSERT INTO user_entitlements (user_id, axis, tier, source) VALUES ($1, 'features', 'plus', 'test')`, []any{userID}},
		{`INSERT INTO ai_usage (user_id, month) VALUES ($1, date_trunc('month', CURRENT_DATE)::date)`, []any{userID}},
		{`INSERT INTO ai_conversations (user_id) VALUES ($1)`, []any{userID}},
		{`INSERT INTO ai_pending_actions (user_id, action_type, action_data, description) VALUES ($1, 'test', '{}', 'test')`, []any{userID}},
		{`INSERT INTO injuries (user_id, name, body_part, injury_type) VALUES ($1, 'Injury', 'knee', 'strain')`, []any{userID}},
		{`INSERT INTO media_reviews (entity_type, entity_id, kind, fingerprint, status, reviewed_by) VALUES ('movement', $1, 'photo', 'test', 'owner_created', $2)`, []any{movementID, userID}},
		{`INSERT INTO deleted_media (entity_type, entity_id, name, kind, url, fingerprint, deleted_by) VALUES ('movement', $1, 'Archived', 'video', 'https://example.com/v', 'test', $2)`, []any{movementID, userID}},
		{`INSERT INTO exercise_pain_logs (user_id, injury_id, exercise_id, pain_level) SELECT $1, id, $2, 5 FROM injuries WHERE user_id = $1`, []any{userID, workoutExerciseID}},
		{`INSERT INTO queued_workouts (user_id, workout_id, workout_name, week_start) VALUES ($1, $2, 'Workout', CURRENT_DATE)`, []any{userID, workoutID}},
		{`INSERT INTO recurring_workouts (user_id, workout_id) VALUES ($1, $2)`, []any{userID, workoutID}},
		{`INSERT INTO weekly_queue_items (user_id, workout_id, week_start) VALUES ($1, $2, CURRENT_DATE)`, []any{userID, workoutID}},
		{`INSERT INTO weekly_queue_seeded (user_id, week_start) VALUES ($1, CURRENT_DATE)`, []any{userID}},
		{`INSERT INTO user_documents (user_id, name, file_name, content_type, data, size) VALUES ($1, 'Doc', 'doc.txt', 'text/plain', '\x01', 1)`, []any{userID}},
		{`INSERT INTO user_workout_library (user_id, workout_root_id) VALUES ($1, gen_random_uuid())`, []any{userID}},
		{`INSERT INTO progression_enrollments (user_id, progression_id) VALUES ($1, $2)`, []any{userID, progressionID}},
		{`INSERT INTO coach_profiles (id) VALUES ($1)`, []any{userID}},
		{`INSERT INTO bodyweight_entries (user_id, weight, unit) VALUES ($1, 180.5, 'lb')`, []any{userID}},
		{`INSERT INTO user_exercise_sides (user_id, exercise_name, laterality) VALUES ($1, 'plank', 'left')`, []any{userID}},
		{`INSERT INTO user_avatars (user_id, content_type, data) VALUES ($1, 'image/png', '\x01')`, []any{userID}},
		{`INSERT INTO user_follows (follower_id, followee_id, status) VALUES ($1, $2, 'active')`, []any{userID, otherUserID}},
		{`INSERT INTO user_follows (follower_id, followee_id, status) VALUES ($1, $2, 'pending')`, []any{otherUserID, userID}},
		{`INSERT INTO activity_posts (user_id, workout_log_id) VALUES ($1, $2)`, []any{userID, workoutLogID}},
		{`INSERT INTO activity_posts (user_id, workout_log_id) VALUES ($1, $2)`, []any{otherUserID, otherWorkoutLogID}},
		{`INSERT INTO activity_post_reactions (post_id, user_id) SELECT id, $1 FROM activity_posts WHERE user_id = $2`, []any{userID, otherUserID}},
		{`INSERT INTO activity_post_comments (post_id, user_id, body) SELECT id, $1, 'Nice' FROM activity_posts WHERE user_id = $2`, []any{userID, otherUserID}},
		{`INSERT INTO invites (code, inviter_id, expires_at) VALUES ('DELETEME', $1, now() + interval '1 day')`, []any{userID}},
		{`INSERT INTO invites (code, inviter_id, expires_at) VALUES ('KEEPTHEM', $1, now() + interval '1 day')`, []any{otherUserID}},
		{`INSERT INTO invite_redemptions (invite_code, redeemer_id) VALUES ('KEEPTHEM', $1)`, []any{userID}},
		{`INSERT INTO workout_shares (workout_id, from_user_id, to_user_id) VALUES ($1, $2, $3)`, []any{workoutID, userID, otherUserID}},
		{`INSERT INTO workout_shares (workout_id, from_user_id, to_user_id) VALUES ($1, $2, $3)`, []any{workoutID, otherUserID, userID}},
		{`INSERT INTO device_tokens (token, user_id) VALUES ('0123456789abcdef0123456789abcdef', $1)`, []any{userID}},
		{`INSERT INTO notification_outbox (user_id, actor_id, kind) VALUES ($1, $2, 'fist_bump')`, []any{userID, otherUserID}},
		{`INSERT INTO notification_outbox (user_id, actor_id, kind) VALUES ($1, $2, 'comment')`, []any{otherUserID, userID}},
		{`INSERT INTO personal_access_tokens (user_id, name, token_hash) VALUES ($1, 'mcp', 'account-deletion-test')`, []any{userID}},
		{`INSERT INTO coach_notes (user_id, kind, body) VALUES ($1, 'memory', 'Trains at home')`, []any{userID}},
		{`INSERT INTO activities (user_id, sport, name, started_at, local_date) VALUES ($1, 'cycling', 'Ride', now(), CURRENT_DATE)`, []any{userID}},
		{`INSERT INTO activity_tombstones (user_id, source, external_id) VALUES ($1, 'strava', '1')`, []any{userID}},
		{`INSERT INTO integration_connections (user_id, provider, external_account_id, access_token_encrypted) VALUES ($1, 'strava', '1', '\x01')`, []any{userID}},
		{`INSERT INTO integration_oauth_states (nonce, user_id, expires_at) VALUES ('account-deletion', $1, now() + interval '10 minutes')`, []any{userID}},
		{`INSERT INTO user_badges (user_id, badge_key, tier, earned_at) VALUES ($1, 'workouts', 10, now())`, []any{userID}},
		{`INSERT INTO amrap_checkpoints (user_id, slot, movement_name, load, load_unit, scheduled_for) VALUES ($1, 'lower', 'Squat', 100, 'kg', now())`, []any{userID}},
	}
	for _, statement := range statements {
		if _, err := pool.Exec(ctx, statement.query, statement.args...); err != nil {
			t.Fatalf("seed %s: %v", statement.query, err)
		}
	}

	token := testutil.SignedToken(t, userID, testSecret)
	srv := testutil.NewServer(t, pool, testSecret)
	resp := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/users/me", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /users/me = %d, want 204", resp.StatusCode)
	}

	for _, relation := range cascade {
		parts := strings.Split(relation, ".")
		var count int
		query := fmt.Sprintf(`SELECT count(*) FROM %s WHERE %s = $1`, parts[0], parts[1])
		if err := pool.QueryRow(ctx, query, userID).Scan(&count); err != nil || count != 0 {
			t.Errorf("%s retained %d private rows: %v", relation, count, err)
		}
	}
	for relation, id := range preserved {
		parts := strings.Split(relation, ".")
		var count int
		query := fmt.Sprintf(`SELECT count(*) FROM %s WHERE id = $1 AND %s IS NULL`, parts[0], parts[1])
		if err := pool.QueryRow(ctx, query, id).Scan(&count); err != nil || count != 1 {
			t.Errorf("%s was not preserved and anonymized: count=%d err=%v", relation, count, err)
		}
	}
	var logCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM workout_logs WHERE id = $1`, workoutLogID).Scan(&logCount); err != nil || logCount != 0 {
		t.Errorf("the user's own workout log was retained: count=%d err=%v", logCount, err)
	}
	var preservedReviewCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM media_reviews WHERE entity_type='movement' AND entity_id=$1 AND kind='photo' AND reviewed_by IS NULL`, movementID).Scan(&preservedReviewCount); err != nil || preservedReviewCount != 1 {
		t.Errorf("media_reviews.reviewed_by was not preserved and anonymized: count=%d err=%v", preservedReviewCount, err)
	}
	var preservedArchiveCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM deleted_media WHERE entity_id=$1 AND url='https://example.com/v' AND deleted_by IS NULL`, movementID).Scan(&preservedArchiveCount); err != nil || preservedArchiveCount != 1 {
		t.Errorf("deleted_media archive was not preserved and anonymized: count=%d err=%v", preservedArchiveCount, err)
	}
}

func (f *fakeAppleRevoker) ExchangeAuthorizationCode(_ context.Context, clientID, _ string) (apple.CodeExchange, error) {
	f.exchangedClients = append(f.exchangedClients, clientID)
	return apple.CodeExchange{RefreshToken: f.exchangeToken}, f.err
}

func (f *fakeAppleRevoker) Revoke(_ context.Context, clientID, refreshToken string) error {
	f.calls++
	f.revokedClients = append(f.revokedClients, clientID)
	f.revokedTokens = append(f.revokedTokens, refreshToken)
	if f.onRevoke != nil {
		f.onRevoke()
	}
	return f.err
}

func TestDeleteAccountRequiresAuthentication(t *testing.T) {
	pool := testutil.Connect(t)
	srv := testutil.NewServer(t, pool, testSecret)

	resp := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/users/me", "", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("DELETE /users/me = %d, want 401", resp.StatusCode)
	}
}

func TestDeletePasswordAccountAndSecondRequest(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "users")
	revoker := &fakeAppleRevoker{}
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{AppleClient: revoker})
	userID := testutil.User(t, pool)
	if _, err := pool.Exec(context.Background(), `UPDATE users SET apple_id = NULL, password_hash = 'hash' WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/users/me", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("first DELETE /users/me = %d, want 204", resp.StatusCode)
	}
	if revoker.calls != 0 {
		t.Fatalf("password deletion made %d Apple calls", revoker.calls)
	}
	// The user is gone, so their token no longer authenticates.
	resp = doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/users/me", token, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("second DELETE /users/me = %d, want 401", resp.StatusCode)
	}
}

func TestDeleteAppleAccountRequiresCredential(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "apple_credentials", "users")
	srv := testutil.NewServer(t, pool, testSecret)
	userID := testutil.User(t, pool)
	if _, err := pool.Exec(context.Background(), `UPDATE users SET apple_id = 'missing-credential-user', password_hash = NULL WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/users/me", token, "")
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(body), "reauthenticate") {
		t.Fatalf("DELETE /users/me = %d %q, want reauthentication conflict", resp.StatusCode, body)
	}
	var count int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM users WHERE id = $1`, userID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("user changed after missing credential: count=%d err=%v", count, err)
	}
}

func TestAppleCredentialEncryptedReplacedAndDeleted(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "apple_credentials", "users")
	cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	revoker := &fakeAppleRevoker{}
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		AppleSDKStub: true, AppleClient: revoker, AppleTokenCipher: cipher,
	})

	for _, code := range []string{"first", "second"} {
		body := `{"identity_token":"` + apple.LocalSDKStubToken + `","authorization_code":"` + code + `"}`
		resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/auth/apple", "", body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("sign in with %s code = %d", code, resp.StatusCode)
		}
	}

	var userID string
	var encrypted []byte
	if err := pool.QueryRow(context.Background(),
		`SELECT u.id, c.encrypted_refresh_token FROM users u JOIN apple_credentials c ON c.user_id = u.id WHERE u.apple_id = 'local-apple-sdk-user'`,
	).Scan(&userID, &encrypted); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encrypted, []byte("local-apple-sdk-refresh-token-second")) {
		t.Fatal("refresh token stored as plaintext")
	}
	plaintext, err := cipher.Decrypt(encrypted)
	if err != nil || plaintext != "local-apple-sdk-refresh-token-second" {
		t.Fatalf("decrypted credential = %q, %v", plaintext, err)
	}

	token := testutil.SignedToken(t, userID, testSecret)
	resp := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/users/me", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent || revoker.calls != 1 {
		t.Fatalf("DELETE = %d, revoke calls=%d", resp.StatusCode, revoker.calls)
	}
	var count int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM apple_credentials WHERE user_id = $1`, userID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("credential count after delete = %d, %v", count, err)
	}
}

func TestAppleRevocationFailureLeavesDatabaseForRetry(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "apple_credentials", "users")
	cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := cipher.Encrypt("refresh-token")
	if err != nil {
		t.Fatal(err)
	}
	userID := testutil.User(t, pool)
	if _, err := pool.Exec(context.Background(), `UPDATE users SET apple_id = 'retry-user', password_hash = NULL WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO apple_credentials (user_id, client_id, encrypted_refresh_token) VALUES ($1, 'ScotSpinner.Levitate', $2)`,
		userID, encrypted); err != nil {
		t.Fatal(err)
	}
	revoker := &fakeAppleRevoker{err: errors.New("temporary Apple failure")}
	revoker.onRevoke = func() {
		var count int
		if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM users WHERE id = $1`, userID).Scan(&count); err != nil || count != 1 {
			t.Errorf("user missing before Apple revocation completed: count=%d err=%v", count, err)
		}
	}
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{AppleClient: revoker, AppleTokenCipher: cipher})
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/users/me", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable || revoker.calls != 1 {
		t.Fatalf("failed DELETE = %d, calls=%d", resp.StatusCode, revoker.calls)
	}
	var count int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM users WHERE id = $1`, userID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("user changed after failed revoke: count=%d err=%v", count, err)
	}

	revoker.err = nil
	resp = doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/users/me", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent || revoker.calls != 2 {
		t.Fatalf("retry DELETE = %d, calls=%d", resp.StatusCode, revoker.calls)
	}
}

// A user who signs in on both iOS and the web holds one credential per Apple
// client. Apple only honours a revocation from the client that issued the
// token, so deletion must revoke each with its own client.
func TestDeleteAppleAccountRevokesEveryClientCredential(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "apple_credentials", "users")
	cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{3}, 32))
	if err != nil {
		t.Fatal(err)
	}
	userID := testutil.User(t, pool)
	if _, err := pool.Exec(context.Background(), `UPDATE users SET apple_id = 'multi-client-user', password_hash = NULL WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	credentials := map[string]string{
		"ScotSpinner.Levitate": "ios-refresh-token",
		"com.example.levitate.web": "web-refresh-token",
	}
	for clientID, refreshToken := range credentials {
		encrypted, err := cipher.Encrypt(refreshToken)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO apple_credentials (user_id, client_id, encrypted_refresh_token) VALUES ($1, $2, $3)`,
			userID, clientID, encrypted); err != nil {
			t.Fatal(err)
		}
	}

	revoker := &fakeAppleRevoker{}
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{AppleClient: revoker, AppleTokenCipher: cipher})
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/users/me", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent || revoker.calls != 2 {
		t.Fatalf("DELETE /users/me = %d, revoke calls=%d, want 204 and 2", resp.StatusCode, revoker.calls)
	}
	for i, clientID := range revoker.revokedClients {
		if want := credentials[clientID]; want == "" || revoker.revokedTokens[i] != want {
			t.Errorf("client %q revoked token %q, want %q", clientID, revoker.revokedTokens[i], want)
		}
	}
	if len(revoker.revokedClients) != len(credentials) {
		t.Fatalf("revoked clients = %v, want one call per stored credential", revoker.revokedClients)
	}
}

// Credentials written before apple_credentials carried a client ID land on the
// ” sentinel. Only the iOS app could have created them, so the startup
// backfill attributes them to the native client and they stay revocable.
func TestBackfillAttributesLegacyAppleCredentialsToNativeClient(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "apple_credentials", "users")
	ctx := context.Background()
	legacyUserID := testutil.User(t, pool)
	resignedUserID := testutil.User(t, pool)
	for _, userID := range []string{legacyUserID, resignedUserID} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO apple_credentials (user_id, client_id, encrypted_refresh_token) VALUES ($1, '', $2)`,
			userID, []byte("legacy")); err != nil {
			t.Fatal(err)
		}
	}
	// This user already signed in again after the migration, so a current
	// native-client row exists alongside the unattributed one.
	if _, err := pool.Exec(ctx,
		`INSERT INTO apple_credentials (user_id, client_id, encrypted_refresh_token) VALUES ($1, 'ScotSpinner.Levitate', $2)`,
		resignedUserID, []byte("current")); err != nil {
		t.Fatal(err)
	}

	for range 2 { // idempotent: a restart must not undo or duplicate the work
		if err := authkitdb.BackfillAppleCredentialClientIDs(ctx, pool, "ScotSpinner.Levitate"); err != nil {
			t.Fatalf("backfill: %v", err)
		}
	}

	var unattributed int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM apple_credentials WHERE client_id = ''`).Scan(&unattributed); err != nil || unattributed != 0 {
		t.Fatalf("unattributed credentials remain: count=%d err=%v", unattributed, err)
	}
	var legacyToken []byte
	if err := pool.QueryRow(ctx,
		`SELECT encrypted_refresh_token FROM apple_credentials WHERE user_id = $1 AND client_id = 'ScotSpinner.Levitate'`,
		legacyUserID).Scan(&legacyToken); err != nil || string(legacyToken) != "legacy" {
		t.Fatalf("legacy credential = %q, %v", legacyToken, err)
	}
	var resignedToken []byte
	if err := pool.QueryRow(ctx,
		`SELECT encrypted_refresh_token FROM apple_credentials WHERE user_id = $1`,
		resignedUserID).Scan(&resignedToken); err != nil || string(resignedToken) != "current" {
		t.Fatalf("re-signed-in credential = %q, %v — the newer row must win", resignedToken, err)
	}
}

// The privacy policy promises that deleting an account removes the user's
// workouts, logs and equipment. Those tables use SET NULL so shared catalog
// content survives, so the handler deletes private rows explicitly, while
// keeping anything another user depends on.
func TestDeleteAccountRemovesPrivateTrainingData(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "users")
	ctx := context.Background()
	userID := testutil.User(t, pool)
	otherUserID := testutil.User(t, pool)
	if _, err := pool.Exec(ctx, `UPDATE users SET apple_id = NULL, password_hash = 'hash' WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	insertID := func(query string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, query+" RETURNING id", args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}

	personal := insertID(`INSERT INTO workouts (name, created_by) VALUES ('My workout', $1)`, userID)
	personalLog := insertID(`INSERT INTO workout_logs (workout_id, created_by) VALUES ($1, $2)`, personal, userID)
	shared := insertID(`INSERT INTO workouts (name, created_by) VALUES ('Shared workout', $1)`, userID)
	othersLog := insertID(`INSERT INTO workout_logs (workout_id, created_by) VALUES ($1, $2)`, shared, otherUserID)
	professional := insertID(`INSERT INTO workouts (name, workout_type, created_by) VALUES ('Catalog workout', 'professional', $1)`, userID)
	privateProgression := insertID(`INSERT INTO progressions (name, created_by) VALUES ('My plan', $1)`, userID)
	insertID(`INSERT INTO progression_enrollments (user_id, progression_id) VALUES ($1, $2)`, userID, privateProgression)
	publishedProgression := insertID(`INSERT INTO progressions (name, created_by, is_marketplace) VALUES ('Published plan', $1, true)`, userID)
	enrolledProgression := insertID(`INSERT INTO progressions (name, created_by) VALUES ('Coached plan', $1)`, userID)
	insertID(`INSERT INTO progression_enrollments (user_id, progression_id) VALUES ($1, $2)`, otherUserID, enrolledProgression)
	privateGym := insertID(`INSERT INTO gyms (name, created_by, catalog_status) VALUES ('Garage', $1, 'private')`, userID)
	if _, err := pool.Exec(ctx, `INSERT INTO user_gyms (user_id, gym_id) VALUES ($1, $2)`, userID, privateGym); err != nil {
		t.Fatal(err)
	}
	sharedGym := insertID(`INSERT INTO gyms (name, created_by, catalog_status) VALUES ('Club', $1, 'private')`, userID)
	if _, err := pool.Exec(ctx, `INSERT INTO user_gyms (user_id, gym_id) VALUES ($1, $2)`, otherUserID, sharedGym); err != nil {
		t.Fatal(err)
	}
	privateBand := insertID(`INSERT INTO band_types (company, color, resistance_level, is_custom, catalog_status, created_by)
		VALUES ('Mine', 'Red', 'medium', true, 'private', $1)`, userID)
	approvedBand := insertID(`INSERT INTO band_types (company, color, resistance_level, catalog_status, created_by)
		VALUES ('Shared', 'Blue', 'heavy', 'approved', $1)`, userID)
	privateMachine := insertID(`INSERT INTO machine_types (name, is_custom, catalog_status, created_by)
		VALUES ('My machine', true, 'private', $1)`, userID)
	approvedMachine := insertID(`INSERT INTO machine_types (name, catalog_status, created_by)
		VALUES ('Catalog machine', 'approved', $1)`, userID)

	srv := testutil.NewServer(t, pool, testSecret)
	resp := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/users/me", testutil.SignedToken(t, userID, testSecret), "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /users/me = %d, want 204", resp.StatusCode)
	}

	exists := func(table, id string) bool {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s WHERE id = $1`, table), id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}
	for _, gone := range []struct{ table, id, what string }{
		{"workouts", personal, "personal workout"},
		{"workout_logs", personalLog, "the user's own log"},
		{"progressions", privateProgression, "private progression"},
		{"gyms", privateGym, "private gym"},
		{"band_types", privateBand, "private custom band"},
		{"machine_types", privateMachine, "private custom machine"},
	} {
		if exists(gone.table, gone.id) {
			t.Errorf("%s was retained", gone.what)
		}
	}
	for _, kept := range []struct{ table, id, what string }{
		{"workouts", shared, "personal workout another user logged"},
		{"workout_logs", othersLog, "another user's log"},
		{"workouts", professional, "catalog workout"},
		{"progressions", publishedProgression, "Marketplace progression"},
		{"progressions", enrolledProgression, "progression another user is enrolled in"},
		{"gyms", sharedGym, "gym another user belongs to"},
		{"band_types", approvedBand, "approved catalog band"},
		{"machine_types", approvedMachine, "approved catalog machine"},
	} {
		if !exists(kept.table, kept.id) {
			t.Errorf("%s was deleted", kept.what)
		}
	}
}

// On a copy that sends nothing outward, deleting an Apple user
// deletes them without revoking: the stored token is the real user's, and a
// copy must never revoke it with Apple, even with a client configured.
func TestDeleteAppleAccountWithSendsOffDoesNotRevoke(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "apple_credentials", "users")
	cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{3}, 32))
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := cipher.Encrypt("refresh-token")
	if err != nil {
		t.Fatal(err)
	}
	userID := testutil.User(t, pool)
	if _, err := pool.Exec(context.Background(), `UPDATE users SET apple_id = 'copy-user', password_hash = NULL WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO apple_credentials (user_id, client_id, encrypted_refresh_token) VALUES ($1, 'ScotSpinner.Levitate', $2)`,
		userID, encrypted); err != nil {
		t.Fatal(err)
	}
	revoker := &fakeAppleRevoker{}
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		AppleClient: revoker, AppleTokenCipher: cipher, SendsOff: true,
	})
	token := testutil.SignedToken(t, userID, testSecret)

	resp := doRequest(t, http.MethodDelete, srv.URL+"/levitate/v1/users/me", token, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /users/me = %d, want 204", resp.StatusCode)
	}
	if revoker.calls != 0 {
		t.Fatalf("revoke calls = %d with sends off, want 0", revoker.calls)
	}
	var count int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM users WHERE id = $1`, userID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("user count after delete = %d, %v", count, err)
	}
}

// With sends off, Apple sign-in is refused before Apple is reached, even with
// a client configured.
func TestSignInWithAppleWithSendsOffReachesNoClient(t *testing.T) {
	pool := testutil.Connect(t)
	cipher, err := apple.NewTokenCipher(bytes.Repeat([]byte{4}, 32))
	if err != nil {
		t.Fatal(err)
	}
	revoker := &fakeAppleRevoker{}
	srv := testutil.NewServerWithOptions(t, pool, testSecret, testutil.ServerOptions{
		AppleClient: revoker, AppleTokenCipher: cipher, SendsOff: true,
		AppleVerifier: func(context.Context, string, []string) (apple.TokenResult, error) {
			t.Error("identity token verified with sends off")
			return apple.TokenResult{}, errors.New("unreachable")
		},
	})
	resp := doRequest(t, http.MethodPost, srv.URL+"/levitate/v1/auth/apple", "", `{"identity_token":"token","authorization_code":"code"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("POST /auth/apple = %d, want 503", resp.StatusCode)
	}
	if len(revoker.exchangedClients) != 0 {
		t.Fatalf("code exchanged with sends off: %v", revoker.exchangedClients)
	}
}
