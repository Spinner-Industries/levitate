package seed

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The staging personas' posted sessions: GET /posts/{id}/public answers for
// Pro's and is a 404 for Basic's, whose public cards are off. Free's is for
// the free level's feed.
const (
	PublicPostPro    = "20600000-0000-0000-0003-000000000003"
	PrivatePostBasic = "20600000-0000-0000-0003-000000000002"
	PostFree         = "20600000-0000-0000-0003-000000000001"
)

// The workout Basic (the Plus persona) sent Free, and the share, pending on
// every boot so a received workout can always be checked signed in as free.
const (
	SharedWorkoutBasic = "20600000-0000-0000-0004-000000000002"
	PendingShareToFree = "20600000-0000-0000-0007-000000000001"
)

// TrainingPartnerID is the staging training partner (ADR 063, #2673): a
// mutual follow of the QA agent, played by the partner bot when
// TOGETHER_QA_BOT_USER names it, so one simulator can run a together
// session with two people in it.
const TrainingPartnerID = "00000000-0000-0000-0000-000000000006"

// qaAgentEmail is the QA agent's primary user (handlers/qa_login.go), whose
// id may differ in a database restored from elsewhere.
const qaAgentEmail = "qa-agent@levitate.internal"

// RunStagingPersonas creates (or updates) the 5 staging persona users, their
// profiles (with handles and three avatars), their entitlements, and a small
// follow graph. Free, Basic (Plus) and Coach are one persona per level
// (ADR 064); Free is social, with a post, mutual follows with Basic and
// Coach, and a pending share from Basic. All statements are idempotent. Must
// only be called when IsStaging() is true — the caller is responsible for the
// guard.
func RunStagingPersonas(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Free the persona emails from any row that is not the fixed-UUID persona.
	//
	// auth-kit's partial index `users_email_password_unique_v2 (email) WHERE
	// apple_id IS NULL AND google_id IS NULL AND email != ''` covers these rows
	// (personas have no apple_id or google_id), so a leftover under a different
	// UUID — an earlier iteration of this seed, a hand-made test user — makes
	// the INSERT below fail, the tx roll back, and main.go's log.Fatalf take the
	// whole server down on boot.
	//
	// Rename rather than delete: user_profiles and everything else hanging off
	// users.id cascade on delete, and whoever created that row may still be
	// using its data. Suffixing with the row's own id keeps the result unique.
	_, err = tx.Exec(ctx, `
		UPDATE users
		   SET email = email || '.displaced-' || id::text
		 WHERE email IN (
		           'persona.free@staging.internal',
		           'persona.basic@staging.internal',
		           'persona.pro@staging.internal',
		           'persona.admin@staging.internal',
		           'persona.coach@staging.internal')
		   AND id NOT IN (
		           '00000000-0000-0000-0000-000000000001',
		           '00000000-0000-0000-0000-000000000002',
		           '00000000-0000-0000-0000-000000000003',
		           '00000000-0000-0000-0000-000000000004',
		           '00000000-0000-0000-0000-000000000005')`)
	if err != nil {
		return err
	}

	// DO UPDATE, not DO NOTHING: a persona row whose email drifted (or which
	// the statement above just renamed, if it somehow held a persona id) is
	// repaired rather than left inconsistent with user_profiles below.
	_, err = tx.Exec(ctx, `
		INSERT INTO users (id, email) VALUES
		    ('00000000-0000-0000-0000-000000000001', 'persona.free@staging.internal'),
		    ('00000000-0000-0000-0000-000000000002', 'persona.basic@staging.internal'),
		    ('00000000-0000-0000-0000-000000000003', 'persona.pro@staging.internal'),
		    ('00000000-0000-0000-0000-000000000004', 'persona.admin@staging.internal'),
		    ('00000000-0000-0000-0000-000000000005', 'persona.coach@staging.internal')
		ON CONFLICT (id) DO UPDATE SET email = EXCLUDED.email`)
	if err != nil {
		return err
	}

	// Free the persona handles the same way, for the same reason: another
	// profile holding one fails the upsert below on the unique lower(handle)
	// index. That profile just loses its handle and can pick another.
	_, err = tx.Exec(ctx, `
		UPDATE user_profiles
		   SET handle = NULL, updated_at = now()
		 WHERE lower(handle) IN ('persona_free', 'persona_basic', 'persona_pro', 'persona_admin', 'persona_coach')
		   AND id NOT IN (
		           '00000000-0000-0000-0000-000000000001',
		           '00000000-0000-0000-0000-000000000002',
		           '00000000-0000-0000-0000-000000000003',
		           '00000000-0000-0000-0000-000000000004',
		           '00000000-0000-0000-0000-000000000005')`)
	if err != nil {
		return err
	}

	// Every persona has a public identity (ADR 060). Pro is the "expert" with
	// follow approval off; the rest keep the default, approval on. Free,
	// Basic and Pro are on the weekly board.
	_, err = tx.Exec(ctx, `
		INSERT INTO user_profiles (id, name, email, role, handle, display_name, bio, follow_approval, board_opt_in) VALUES
		    ('00000000-0000-0000-0000-000000000001', 'Staging Free',  'persona.free@staging.internal',  'user',  'persona_free',  'Fran Free',   'Free level. Friends with Bea and Cody.', true, true),
		    ('00000000-0000-0000-0000-000000000002', 'Staging Plus',  'persona.basic@staging.internal', 'user',  'persona_basic', 'Bea Basic',   'Plus level. Friends with Pat and Fran.', true, true),
		    ('00000000-0000-0000-0000-000000000003', 'Staging Pro',   'persona.pro@staging.internal',   'user',  'persona_pro',   'Pat Pro',     'Anyone can follow me.',               false, true),
		    ('00000000-0000-0000-0000-000000000004', 'Staging Admin', 'persona.admin@staging.internal', 'admin', 'persona_admin', 'Ada Admin',   'Has a follow request waiting.',       true, false),
		    ('00000000-0000-0000-0000-000000000005', 'Staging Coach', 'persona.coach@staging.internal', 'user',  'persona_coach', 'Cody Coach',  'Coach level, coaching only.',         true, false)
		ON CONFLICT (id) DO UPDATE SET
		    name            = EXCLUDED.name,
		    email           = EXCLUDED.email,
		    role            = EXCLUDED.role,
		    handle          = EXCLUDED.handle,
		    display_name    = EXCLUDED.display_name,
		    bio             = EXCLUDED.bio,
		    follow_approval = EXCLUDED.follow_approval,
		    board_opt_in    = EXCLUDED.board_opt_in`)
	if err != nil {
		return err
	}

	// Free, Basic and Pro have avatars; the others show the placeholder. Rewritten
	// only when the bytes differ, so avatar_updated_at stays put across boots.
	for _, a := range []struct {
		id  string
		rgb color.RGBA
	}{
		{"00000000-0000-0000-0000-000000000001", color.RGBA{0x27, 0xae, 0x60, 0xff}},
		{"00000000-0000-0000-0000-000000000002", color.RGBA{0x2e, 0x86, 0xde, 0xff}},
		{"00000000-0000-0000-0000-000000000003", color.RGBA{0xe6, 0x7e, 0x22, 0xff}},
	} {
		data, err := solidPNG(a.rgb)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_avatars (user_id, content_type, data) VALUES ($1, 'image/png', $2)
			ON CONFLICT (user_id) DO UPDATE SET
			    content_type = EXCLUDED.content_type,
			    data         = EXCLUDED.data,
			    updated_at   = now()
			WHERE user_avatars.data IS DISTINCT FROM EXCLUDED.data`,
			a.id, data,
		); err != nil {
			return err
		}
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO user_entitlements (user_id, axis, tier, source) VALUES
		    ('00000000-0000-0000-0000-000000000002', 'features', 'plus',    'seed'),
		    ('00000000-0000-0000-0000-000000000002', 'ai',       'limited', 'seed'),
		    ('00000000-0000-0000-0000-000000000003', 'features', 'plus',    'seed'),
		    ('00000000-0000-0000-0000-000000000003', 'ai',       'full',    'seed'),
		    ('00000000-0000-0000-0000-000000000003', 'coaching', '5',       'seed'),
		    ('00000000-0000-0000-0000-000000000004', 'features', 'plus',    'seed'),
		    ('00000000-0000-0000-0000-000000000004', 'ai',       'full',    'seed'),
		    ('00000000-0000-0000-0000-000000000005', 'coaching', '10',      'seed')
		ON CONFLICT (user_id, axis, source) DO UPDATE SET tier = EXCLUDED.tier`)
	if err != nil {
		return err
	}
	// The level personas hold only the rows above, whatever QA granted or
	// redeemed since: Free none, Basic plus, Coach coaching alone, which
	// proves Coach carries Plus.
	_, err = tx.Exec(ctx, `
		DELETE FROM user_entitlements
		 WHERE user_id IN ('00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000005')
		   AND (user_id, axis, source) NOT IN (
		           ('00000000-0000-0000-0000-000000000002'::uuid, 'features', 'seed'),
		           ('00000000-0000-0000-0000-000000000002'::uuid, 'ai',       'seed'),
		           ('00000000-0000-0000-0000-000000000005'::uuid, 'coaching', 'seed'))`)
	if err != nil {
		return err
	}

	// The follow graph: Basic and Pro follow each other (friends), Free is
	// friends with Basic and Coach, Admin follows Pro, and Basic's request to
	// Admin waits for approval. A block between personas would contradict it,
	// so those go first.
	_, err = tx.Exec(ctx, `
		DELETE FROM user_blocks
		 WHERE blocker_user_id BETWEEN '00000000-0000-0000-0000-000000000001' AND '00000000-0000-0000-0000-000000000005'
		   AND blocked_user_id BETWEEN '00000000-0000-0000-0000-000000000001' AND '00000000-0000-0000-0000-000000000005'`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO user_follows (follower_id, followee_id, status, accepted_at) VALUES
		    ('00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000003', 'active',  now()),
		    ('00000000-0000-0000-0000-000000000003', '00000000-0000-0000-0000-000000000002', 'active',  now()),
		    ('00000000-0000-0000-0000-000000000004', '00000000-0000-0000-0000-000000000003', 'active',  now()),
		    ('00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000002', 'active',  now()),
		    ('00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000001', 'active',  now()),
		    ('00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000005', 'active',  now()),
		    ('00000000-0000-0000-0000-000000000005', '00000000-0000-0000-0000-000000000001', 'active',  now()),
		    ('00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000004', 'pending', NULL)
		ON CONFLICT (follower_id, followee_id) DO UPDATE SET
		    status      = EXCLUDED.status,
		    accepted_at = EXCLUDED.accepted_at
		WHERE user_follows.status IS DISTINCT FROM EXCLUDED.status`)
	if err != nil {
		return err
	}

	// One posted session each for Pro, whose public cards are on, and Basic,
	// whose are off, at fixed ids, so the share-card page /w/<id> can be
	// checked in both states (ADR 060, #2566): see PublicPostPro and
	// PrivatePostBasic. Free posts one too (PostFree).
	_, err = tx.Exec(ctx, `
		UPDATE user_profiles SET public_cards = (id = '00000000-0000-0000-0000-000000000003')
		 WHERE id IN ('00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000003')`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO workout_logs (id, workout_id, created_by, duration_seconds, session_mode, date) VALUES
		    ('20600000-0000-0000-0001-000000000001', NULL, '00000000-0000-0000-0000-000000000001', 1800, 'youLead', now() - interval '1 day'),
		    ('20600000-0000-0000-0001-000000000002', NULL, '00000000-0000-0000-0000-000000000002', 1500, 'youLead', now() - interval '1 day'),
		    ('20600000-0000-0000-0001-000000000003', NULL, '00000000-0000-0000-0000-000000000003', 2700, 'youLead', now() - interval '1 day')
		ON CONFLICT (id) DO UPDATE SET created_by = EXCLUDED.created_by
		WHERE workout_logs.created_by IS DISTINCT FROM EXCLUDED.created_by`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO set_logs (id, workout_log_id, movement_name, set_number, weight, weight_unit, reps) VALUES
		    ('20600000-0000-0000-0002-000000000011', '20600000-0000-0000-0001-000000000001', 'Deadlift',    1, 185, 'lb', 5),
		    ('20600000-0000-0000-0002-000000000012', '20600000-0000-0000-0001-000000000001', 'Deadlift',    2, 185, 'lb', 5),
		    ('20600000-0000-0000-0002-000000000021', '20600000-0000-0000-0001-000000000002', 'Bench Press', 1, 95,  'lb', 8),
		    ('20600000-0000-0000-0002-000000000022', '20600000-0000-0000-0001-000000000002', 'Bench Press', 2, 95,  'lb', 8),
		    ('20600000-0000-0000-0002-000000000031', '20600000-0000-0000-0001-000000000003', 'Back Squat',  1, 225, 'lb', 5),
		    ('20600000-0000-0000-0002-000000000032', '20600000-0000-0000-0001-000000000003', 'Back Squat',  2, 225, 'lb', 5)
		ON CONFLICT (id) DO NOTHING`)
	if err != nil {
		return err
	}
	// A post QA deleted and re-made from the app holds the log under another
	// id; it goes, so the fixed one can come back.
	_, err = tx.Exec(ctx, `
		DELETE FROM activity_posts
		 WHERE workout_log_id IN ('20600000-0000-0000-0001-000000000001', '20600000-0000-0000-0001-000000000002', '20600000-0000-0000-0001-000000000003')
		   AND id NOT IN ('`+PostFree+`', '`+PrivatePostBasic+`', '`+PublicPostPro+`')`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO activity_posts (id, user_id, workout_log_id) VALUES
		    ('`+PostFree+`',         '00000000-0000-0000-0000-000000000001', '20600000-0000-0000-0001-000000000001'),
		    ('`+PrivatePostBasic+`', '00000000-0000-0000-0000-000000000002', '20600000-0000-0000-0001-000000000002'),
		    ('`+PublicPostPro+`',    '00000000-0000-0000-0000-000000000003', '20600000-0000-0000-0001-000000000003')
		ON CONFLICT DO NOTHING`)
	if err != nil {
		return err
	}

	// Basic's workout and its share to Free. A workout QA deleted comes back;
	// one QA edited keeps its edits as later versions.
	_, err = tx.Exec(ctx, `
		INSERT INTO workouts (id, root_id, version, name, workout_type, default_session_mode, default_rest_duration, notes, created_by, edit_permission, catalog_status)
		VALUES ('`+SharedWorkoutBasic+`', '`+SharedWorkoutBasic+`', 1, 'Bea''s Push Day', 'personalized', 'youLead', 90,
		        'Sent to Fran so a received workout can be checked.', '00000000-0000-0000-0000-000000000002', 'full', 'private')
		ON CONFLICT (id) DO UPDATE SET deleted_at = NULL, created_by = EXCLUDED.created_by
		WHERE workouts.deleted_at IS NOT NULL OR workouts.created_by IS DISTINCT FROM EXCLUDED.created_by`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO workout_sections (id, workout_id, name, sort_order)
		VALUES ('20600000-0000-0000-0005-000000000002', '`+SharedWorkoutBasic+`', 'Main', 0)
		ON CONFLICT (id) DO NOTHING`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO workout_exercises (id, workout_id, movement_name, exercise_name, exercise_type, section, section_id, sort_order, suggested_sets, suggested_reps, resistance_type, weight_type, rest_duration) VALUES
		    ('20600000-0000-0000-0006-000000000001', '`+SharedWorkoutBasic+`', 'Bench Press',    'Bench Press',    'set', 'main', '20600000-0000-0000-0005-000000000002', 0, 3, 8,  'weight', 'total', 90),
		    ('20600000-0000-0000-0006-000000000002', '`+SharedWorkoutBasic+`', 'Overhead Press', 'Overhead Press', 'set', 'main', '20600000-0000-0000-0005-000000000002', 1, 3, 10, 'weight', 'total', 90)
		ON CONFLICT (id) DO NOTHING`)
	if err != nil {
		return err
	}
	// Re-pending the fixed share would collide with any other pending share
	// of the workout between the two, so those go first.
	_, err = tx.Exec(ctx, `
		DELETE FROM workout_shares
		 WHERE workout_id = '`+SharedWorkoutBasic+`' AND status = 'pending' AND id <> '`+PendingShareToFree+`'`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO workout_shares (id, workout_id, from_user_id, to_user_id, message)
		VALUES ('`+PendingShareToFree+`', '`+SharedWorkoutBasic+`', '00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000001', 'Try this one!')
		ON CONFLICT (id) DO UPDATE SET status = 'pending', responded_at = NULL, accepted_workout_id = NULL
		WHERE workout_shares.status <> 'pending'`)
	if err != nil {
		return err
	}

	if err := seedTrainingPartner(ctx, tx); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// seedTrainingPartner creates (or repairs) the training partner and, if the
// QA agent has signed in before, makes the two friends. The QA login makes
// them friends too, for a first sign-in after this ran.
func seedTrainingPartner(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `
		UPDATE users SET email = email || '.displaced-' || id::text
		 WHERE email = 'persona.partner@staging.internal' AND id <> $1`, TrainingPartnerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO users (id, email) VALUES ($1, 'persona.partner@staging.internal')
		ON CONFLICT (id) DO UPDATE SET email = EXCLUDED.email`, TrainingPartnerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE user_profiles SET handle = NULL, updated_at = now()
		 WHERE lower(handle) = 'persona_partner' AND id <> $1`, TrainingPartnerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_profiles (id, name, email, role, handle, display_name, bio, follow_approval, terms_accepted_at)
		VALUES ($1, 'Staging Partner', 'persona.partner@staging.internal', 'user', 'persona_partner', 'Tess Partner',
		        'Trains with the QA agent. Joins when invited.', true, now())
		ON CONFLICT (id) DO UPDATE SET
		    name         = EXCLUDED.name,
		    email        = EXCLUDED.email,
		    role         = EXCLUDED.role,
		    handle       = EXCLUDED.handle,
		    display_name = EXCLUDED.display_name,
		    bio          = EXCLUDED.bio`, TrainingPartnerID); err != nil {
		return err
	}
	var qaID string
	err := tx.QueryRow(ctx,
		`SELECT p.id FROM user_profiles p JOIN users u ON u.id = p.id WHERE u.email = $1`, qaAgentEmail,
	).Scan(&qaID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return BefriendTrainingPartner(ctx, tx, qaID)
}

// BefriendTrainingPartner makes userID and the training partner mutual
// follows, clearing any block between them. It does nothing when either has
// no profile, as outside staging.
func BefriendTrainingPartner(ctx context.Context, q interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, userID string) error {
	if _, err := q.Exec(ctx, `
		DELETE FROM user_blocks
		 WHERE (blocker_user_id = $1 AND blocked_user_id = $2) OR (blocker_user_id = $2 AND blocked_user_id = $1)`,
		userID, TrainingPartnerID); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `
		INSERT INTO user_follows (follower_id, followee_id, status, accepted_at)
		SELECT v.follower, v.followee, 'active', now()
		FROM (VALUES ($1::uuid, $2::uuid), ($2::uuid, $1::uuid)) v(follower, followee)
		WHERE $1::uuid <> $2::uuid
		  AND EXISTS (SELECT 1 FROM user_profiles WHERE id = $1)
		  AND EXISTS (SELECT 1 FROM user_profiles WHERE id = $2)
		ON CONFLICT (follower_id, followee_id) DO UPDATE SET status = 'active', accepted_at = now()
		WHERE user_follows.status <> 'active'`,
		userID, TrainingPartnerID)
	return err
}

// solidPNG is a 128 px square of one colour: a valid, tiny avatar.
func solidPNG(c color.RGBA) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: c}, image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
