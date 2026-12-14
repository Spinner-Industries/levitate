package seed

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/jackc/pgx/v5"
)

// The Basic persona (persona_basic, on the Plus tier) and the Coach persona
// play the Free persona's two friends in the captures. The persona seed puts their QA names back at the next API start.
const (
	screenshotFriendMaya   = "00000000-0000-0000-0000-000000000002"
	screenshotFriendJordan = "00000000-0000-0000-0000-000000000005"
)

// Fixed ids the App Store capture test opens (AppStoreScreenshotTests).
const (
	ScreenshotPostWithComments  = "12090000-0000-0000-0006-000000000004"
	ScreenshotTogetherSessionID = "12090000-0000-0000-0008-000000000001"
	ScreenshotTogetherCode      = "RVR246"
)

type screenshotSession struct {
	friend  string
	workout int           // index into the friend workouts
	before  time.Duration // how long before the reference time it was done
	weights []float64     // kg, one per exercise of the workout
	caption string        // posted when not empty
}

// seedScreenshotFriends gives the Free persona's friends believable names,
// this week's sessions on the weekly board, captioned posts in the feed (the
// newest with a record, two comments and fist bumps), and a together lobby
// the persona is invited to. It replaces only its own fixed-id rows. now
// keeps every session in the past when the capture runs before noon.
func seedScreenshotFriends(ctx context.Context, tx pgx.Tx, captureNoon, now time.Time) error {
	if err := verifyScreenshotSocialOwnership(ctx, tx); err != nil {
		return err
	}
	ref := captureNoon
	if now.Before(ref) {
		ref = now
	}

	if _, err := tx.Exec(ctx, `
		UPDATE user_profiles SET handle = NULL, updated_at = now()
		 WHERE lower(handle) IN ('mayachen', 'jordanbrooks') AND id NOT IN ($1, $2)`, screenshotFriendMaya, screenshotFriendJordan); err != nil {
		return err
	}
	for _, f := range []struct{ id, name, handle, bio string }{
		{screenshotFriendMaya, "Maya Chen", "mayachen", "Strength before work, coffee after."},
		{screenshotFriendJordan, "Jordan Brooks", "jordanbrooks", "Never skip leg day."},
	} {
		if _, err := tx.Exec(ctx, `
			UPDATE user_profiles SET name = $2, display_name = $2, handle = $3, bio = $4,
			       board_opt_in = true, activity_visibility = 'followers', updated_at = now()
			 WHERE id = $1`, f.id, f.name, f.handle, f.bio); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM user_blocks
		 WHERE (blocker_user_id = $1 AND blocked_user_id IN ($2, $3)) OR (blocked_user_id = $1 AND blocker_user_id IN ($2, $3))`,
		screenshotPersonaID, screenshotFriendMaya, screenshotFriendJordan); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_follows (follower_id, followee_id, status, accepted_at)
		SELECT v.follower, v.followee, 'active', now()
		FROM (VALUES ($1::uuid, $2::uuid), ($2::uuid, $1::uuid), ($1::uuid, $3::uuid), ($3::uuid, $1::uuid)) v(follower, followee)
		ON CONFLICT (follower_id, followee_id) DO UPDATE SET status = 'active', accepted_at = now()
		WHERE user_follows.status <> 'active'`,
		screenshotPersonaID, screenshotFriendMaya, screenshotFriendJordan); err != nil {
		return err
	}
	// The share the persona seed leaves pending puts a QA-named banner on
	// Train; the next API start makes it pending again.
	if _, err := tx.Exec(ctx, `
		UPDATE workout_shares SET status = 'dismissed', responded_at = now()
		 WHERE to_user_id = $1 AND status = 'pending'`, screenshotPersonaID); err != nil {
		return err
	}

	// Deleting the logs takes their sets, posts, comments and fist bumps.
	for _, stmt := range []string{
		`DELETE FROM together_sessions WHERE id::text LIKE '12090000-0000-0000-%'`,
		`DELETE FROM workout_logs WHERE id::text LIKE '12090000-0000-0000-0004-%'`,
		`DELETE FROM workout_exercises WHERE id::text LIKE '12090000-0000-0000-0003-%'`,
	} {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	// The persona seed's own posts are dated when their rows were made, which
	// can be minutes ago (a fresh database, or QA deleting one); the fixture's
	// must top the feed and the Home card, so those go back a week.
	if _, err := tx.Exec(ctx, `
		UPDATE activity_posts SET created_at = $4
		 WHERE user_id IN ($1, $2, $3) AND id::text NOT LIKE '12090000-0000-0000-%' AND created_at > $4`,
		screenshotPersonaID, screenshotFriendMaya, screenshotFriendJordan, ref.AddDate(0, 0, -7).UTC()); err != nil {
		return err
	}

	workouts := []struct {
		owner, name string
		exercises   []string
	}{
		{screenshotFriendMaya, "Upper Strength", []string{"Bench Press", "Seated Row", "Overhead Press"}},
		{screenshotFriendJordan, "Leg Day", []string{"Goblet Squat", "Romanian Deadlift", "Leg Press"}},
	}
	for wi, w := range workouts {
		workoutID, sectionID := socialFixtureID(1, wi+1), socialFixtureID(2, wi+1)
		if _, err := tx.Exec(ctx, `INSERT INTO workouts(id,root_id,version,name,workout_type,default_session_mode,default_rest_duration,created_by,edit_permission,catalog_status)
			VALUES($1,$1,1,$2,'personalized','youLead',90,$3,'full','private')
			ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,deleted_at=NULL,updated_at=now()`, workoutID, w.name, w.owner); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO workout_sections(id,workout_id,name,sort_order) VALUES($1,$2,'Main',0)
			ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,sort_order=EXCLUDED.sort_order,updated_at=now()`, sectionID, workoutID); err != nil {
			return err
		}
		for ei, name := range w.exercises {
			if err := insertFixtureSlot(ctx, tx, socialFixtureID(3, wi*3+ei+1), workoutID, sectionID, name, ei); err != nil {
				return err
			}
		}
	}

	// Oldest first. Only the bench goes up, so the newest post carries one
	// movement's records rather than a chip for every lift.
	sessions := []screenshotSession{
		{screenshotFriendMaya, 0, 3*24*time.Hour + 2*time.Hour, []float64{55, 50, 32.5}, "Getting back into a rhythm."},
		{screenshotFriendJordan, 1, 2*24*time.Hour + 5*time.Hour, []float64{30, 85, 150}, ""},
		// Six hours before noon on the capture day (or before now, if
		// earlier), so a Monday capture's board still counts it.
		{screenshotFriendJordan, 1, 6 * time.Hour, []float64{30, 85, 150}, "Early crew, heavy legs. Done for the week."},
		{screenshotFriendMaya, 0, 3 * time.Hour, []float64{57.5, 50, 32.5}, "New bench record! Slow and steady."},
	}
	var newestPost time.Time
	for si, s := range sessions {
		w := workouts[s.workout]
		logID := socialFixtureID(4, si+1)
		performed := ref.Add(-s.before)
		duration := 2400 + si*300
		if _, err := tx.Exec(ctx, `INSERT INTO workout_logs(id,workout_id,created_by,date,duration_seconds,session_mode)
			VALUES($1,$2,$3,$4,$5,'youLead')`, logID, socialFixtureID(1, s.workout+1), s.friend, performed.UTC(), duration); err != nil {
			return err
		}
		for ei, movement := range w.exercises {
			for set := 1; set <= 3; set++ {
				if _, err := tx.Exec(ctx, `INSERT INTO set_logs(id,workout_log_id,exercise_id,movement_name,set_number,weight,weight_unit,reps)
					VALUES($1,$2,$3,$4,$5,$6,'kg',$7)`, socialFixtureID(5, si*9+ei*3+set), logID, socialFixtureID(3, s.workout*3+ei+1),
					movement, set, s.weights[ei], 9-set); err != nil {
					return err
				}
			}
		}
		if s.caption == "" {
			continue
		}
		postedAt := performed.Add(time.Duration(duration) * time.Second)
		newestPost = postedAt
		if _, err := tx.Exec(ctx, `INSERT INTO activity_posts(id,user_id,workout_log_id,caption,created_at) VALUES($1,$2,$3,$4,$5)`,
			socialFixtureID(6, si+1), s.friend, logID, s.caption, postedAt.UTC()); err != nil {
			return err
		}
	}

	for _, r := range []struct{ post, user string }{
		{ScreenshotPostWithComments, screenshotPersonaID},
		{ScreenshotPostWithComments, screenshotFriendJordan},
		{socialFixtureID(6, 3), screenshotFriendMaya},
		{socialFixtureID(6, 3), screenshotPersonaID},
		{socialFixtureID(6, 1), screenshotFriendJordan},
	} {
		if _, err := tx.Exec(ctx, `INSERT INTO activity_post_reactions(post_id,user_id,kind) VALUES($1,$2,'fist_bump')`, r.post, r.user); err != nil {
			return err
		}
	}
	for i, c := range []struct {
		user, body string
		after      time.Duration
	}{
		{screenshotFriendJordan, "Huge! 60 by spring?", 20 * time.Minute},
		{screenshotPersonaID, "Nice work, Maya. Stealing this workout.", 45 * time.Minute},
	} {
		if _, err := tx.Exec(ctx, `INSERT INTO activity_post_comments(id,post_id,user_id,body,created_at) VALUES($1,$2,$3,$4,$5)`,
			socialFixtureID(7, i+1), ScreenshotPostWithComments, c.user, c.body, newestPost.Add(c.after).UTC()); err != nil {
			return err
		}
	}

	// A lobby Maya is hosting with Jordan in it, which the persona is invited
	// to. A lobby goes stale four hours after its last activity, so capture
	// within that.
	steps, err := json.Marshal([]db.TogetherStep{
		{Label: "Bench Press", RestSeconds: 90}, {Label: "Seated Row", RestSeconds: 90}, {Label: "Overhead Press", RestSeconds: 90},
	})
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO together_sessions(id,host_user_id,code,workout_id,steps,created_at) VALUES($1,$2,$3,$4,$5,$6)`,
		ScreenshotTogetherSessionID, screenshotFriendMaya, ScreenshotTogetherCode, socialFixtureID(1, 1), steps, now.Add(-4*time.Minute).UTC()); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO together_participants(session_id,user_id,status,workout_id,joined_at,last_seen_at,created_at) VALUES
		($1,$2,'joined',$4,$5,$7,$5),
		($1,$3,'joined',NULL,$6,$7,$6),
		($1,$8,'invited',NULL,NULL,NULL,$7)`,
		ScreenshotTogetherSessionID, screenshotFriendMaya, screenshotFriendJordan, socialFixtureID(1, 1),
		now.Add(-4*time.Minute).UTC(), now.Add(-2*time.Minute).UTC(), now.UTC(), screenshotPersonaID); err != nil {
		return err
	}
	return nil
}

func socialFixtureID(group, n int) string {
	return fmt.Sprintf("12090000-0000-0000-%04x-%012x", group, n)
}

// verifyScreenshotSocialOwnership refuses to touch a social fixture id that
// belongs to anyone but the persona and its two friends.
func verifyScreenshotSocialOwnership(ctx context.Context, tx pgx.Tx) error {
	for _, check := range []struct{ table, owner string }{
		{"workouts", "created_by"}, {"workout_logs", "created_by"}, {"activity_posts", "user_id"}, {"together_sessions", "host_user_id"},
	} {
		var count int
		query := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE id::text LIKE '12090000-0000-0000-%%' AND (%[2]s IS NULL OR %[2]s <> ALL($1::uuid[]))`, check.table, check.owner)
		if err := tx.QueryRow(ctx, query, []string{screenshotPersonaID, screenshotFriendMaya, screenshotFriendJordan}).Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("screenshot social fixture ID in %s is owned by another user", check.table)
		}
	}
	return nil
}
