package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type ContentAccessStore struct{ pool *pgxpool.Pool }

func NewContentAccessStore(pool *pgxpool.Pool) *ContentAccessStore { return &ContentAccessStore{pool: pool} }

func (s *ContentAccessStore) Restrict(ctx context.Context, contentType, rootID, ownerUserID, provenance string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO content_access_restrictions (content_type, root_id, owner_user_id, provenance)
		VALUES ($1, $2::uuid, $3::uuid, $4)
		ON CONFLICT (content_type, root_id) DO NOTHING`,
		contentType, rootID, ownerUserID, provenance)
	return err
}

// workoutVisibleTo is the condition, on workouts aliased w, that the user
// bound to viewer (a placeholder such as "$1") may see the workout: their own,
// an approved professional listing, one in their library, or one on their
// calendar that came to them legitimately. A calendar row alone is not enough —
// rows written before scheduling was scoped can name anyone's workout — so it
// counts only for a workout their coach (current or former) wrote or keeps in
// their library, or one their enrolled progression lists, written by the
// progression's author or in a Marketplace progression.
func workoutVisibleTo(viewer string) string {
	return `(w.created_by = ` + viewer + `::uuid
		        OR (w.workout_type = 'professional' AND w.catalog_status = 'approved')
		        OR EXISTS (SELECT 1 FROM scheduled_workouts sw
		                   JOIN workouts sw_w ON sw_w.id = sw.workout_id
		                   WHERE sw.user_id = ` + viewer + `::uuid AND sw_w.root_id = w.root_id
		                     AND (EXISTS (SELECT 1 FROM coach_client_relationships ccr
		                                  WHERE ccr.client_user_id = sw.user_id
		                                    AND (ccr.status = 'active' OR ccr.accepted_at IS NOT NULL)
		                                    AND (ccr.coach_user_id = sw_w.created_by
		                                         OR EXISTS (SELECT 1 FROM user_workout_library cl
		                                                    WHERE cl.user_id = ccr.coach_user_id AND cl.workout_root_id = w.root_id)))
		                          OR EXISTS (SELECT 1 FROM progression_enrollments e
		                                     JOIN progressions p ON p.id = e.progression_id
		                                     WHERE e.id = sw.enrollment_id
		                                       AND (p.created_by = sw_w.created_by OR p.is_marketplace)
		                                       AND EXISTS (SELECT 1 FROM ` + progressionWorkoutRefs + ` m
		                                                   WHERE lower(m[1]) = w.root_id::text))))
		        OR EXISTS (SELECT 1 FROM user_workout_library l
		                   WHERE l.user_id = ` + viewer + `::uuid AND l.workout_root_id = w.root_id))`
}

