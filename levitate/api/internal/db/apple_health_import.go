package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// AppleHealthSource is the activities the iOS app reads from Apple Health,
// which holds workouts from any app or watch.
const AppleHealthSource = "apple_health"

// AppleHealthMaxBatch is the most workouts, and the most deleted ids, one
// batch may carry.
const AppleHealthMaxBatch = 200

var (
	ErrAppleHealthBatchTooLarge   = fmt.Errorf("a batch carries at most %d workouts and %d deleted ids", AppleHealthMaxBatch, AppleHealthMaxBatch)
	ErrActivityExternalIDRequired = errors.New("external_id is required")
	ErrActivityEndsBeforeStart    = errors.New("ended_at cannot be before started_at")
)

// AppleHealthWorkout is one Health workout as the app sends it. ExternalID is
// the HealthKit workout's UUID. Sport is a sports list name the app mapped
// HealthKit's activity type to; one the list lacks is stored as other. A nil
// DurationSeconds is EndedAt less StartedAt.
type AppleHealthWorkout struct {
	ExternalID          string     `json:"external_id"`
	Sport               string     `json:"sport"`
	Name                string     `json:"name"`
	StartedAt           time.Time  `json:"started_at"`
	EndedAt             *time.Time `json:"ended_at"`
	LocalDate           string     `json:"local_date"`
	DurationSeconds     *int       `json:"duration_seconds"`
	DistanceMeters      *float64   `json:"distance_meters"`
	ElevationGainMeters *float64   `json:"elevation_gain_meters"`
}

// AppleHealthBatch is what the app sends: workouts Health added or changed,
// and the ids of ones Health deleted.
type AppleHealthBatch struct {
	Workouts []AppleHealthWorkout `json:"workouts"`
	Deleted  []string             `json:"deleted"`
}

// AppleHealthImportResult counts what a batch did. SkippedDuplicate are
// workouts a direct source already has; SkippedDeleted, ones the user deleted
// here; Removed, deleted ids that had a row.
type AppleHealthImportResult struct {
	Imported         int `json:"imported"`
	Updated          int `json:"updated"`
	SkippedDuplicate int `json:"skipped_duplicate"`
	SkippedDeleted   int `json:"skipped_deleted"`
	Removed          int `json:"removed"`
}

// directSourceSQL is true for an activity from a direct source: one a
// provider recorded itself, which wins over the same activity from Apple
// Health. Manual entries and Mountain Project's days are not.
const directSourceSQL = `source NOT IN ('manual', 'apple_health', 'mountain_project')`

func directSource(source string) bool {
	return source != "manual" && source != AppleHealthSource && source != "mountain_project"
}

// overlapsSQL is true for an activity whose span (started_at plus
// duration_seconds) overlaps the span from start to end, the query's
// parameters with those numbers. When either span is missing it compares
// the starts, within ten minutes.
func overlapsSQL(start, end int) string {
	return fmt.Sprintf(`CASE WHEN $%[2]d::timestamptz IS NOT NULL AND duration_seconds IS NOT NULL
	        THEN started_at < $%[2]d::timestamptz AND started_at + duration_seconds * interval '1 second' > $%[1]d::timestamptz
	        ELSE started_at BETWEEN $%[1]d::timestamptz - interval '10 minutes' AND $%[1]d::timestamptz + interval '10 minutes' END`,
		start, end)
}

// spanEnd is when an activity starting at start and lasting duration ends;
// nil without a duration.
func spanEnd(start time.Time, duration *int) *time.Time {
	if duration == nil {
		return nil
	}
	end := start.Add(time.Duration(*duration) * time.Second)
	return &end
}

func validAppleHealthWorkout(w *AppleHealthWorkout) error {
	w.ExternalID = strings.TrimSpace(w.ExternalID)
	if w.ExternalID == "" {
		return ErrActivityExternalIDRequired
	}
	w.Name = strings.TrimSpace(w.Name)
	if w.Name == "" {
		return ErrActivityNameRequired
	}
	if w.StartedAt.IsZero() {
		return ErrActivityStartRequired
	}
	if w.EndedAt != nil && w.EndedAt.Before(w.StartedAt) {
		return ErrActivityEndsBeforeStart
	}
	if w.LocalDate == "" {
		w.LocalDate = w.StartedAt.Format(time.DateOnly)
	} else if _, err := time.Parse(time.DateOnly, w.LocalDate); err != nil {
		return ErrInvalidActivityDate
	}
	if negativeInt(w.DurationSeconds) || negativeFloat(w.DistanceMeters) || negativeFloat(w.ElevationGainMeters) {
		return ErrInvalidActivityMetric
	}
	if w.DurationSeconds == nil && w.EndedAt != nil {
		seconds := int(w.EndedAt.Sub(w.StartedAt).Seconds())
		w.DurationSeconds = &seconds
	}
	return nil
}

// ImportAppleHealth applies a batch from the app for userID, all or nothing:
// each workout is upserted under (apple_health, external_id) unless a direct
// source already has an activity overlapping it, or the user deleted it here;
// each deleted id's row is removed. A batch with an invalid workout writes
// nothing, and its error names the workout. The batch also records the
// user's apple_health connection, made by their first, with its time as the
// last sync.
func (s *ActivityStore) ImportAppleHealth(ctx context.Context, userID string, batch AppleHealthBatch) (AppleHealthImportResult, error) {
	var result AppleHealthImportResult
	if len(batch.Workouts) > AppleHealthMaxBatch || len(batch.Deleted) > AppleHealthMaxBatch {
		return result, ErrAppleHealthBatchTooLarge
	}
	for i := range batch.Workouts {
		if err := validAppleHealthWorkout(&batch.Workouts[i]); err != nil {
			return result, fmt.Errorf("workouts[%d]: %w", i, err)
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)
	for _, w := range batch.Workouts {
		end := w.EndedAt
		if end == nil {
			end = spanEnd(w.StartedAt, w.DurationSeconds)
		}
		var duplicate bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM activities WHERE user_id=$1 AND `+directSourceSQL+` AND `+overlapsSQL(2, 3)+`)`,
			userID, w.StartedAt, end,
		).Scan(&duplicate); err != nil {
			return result, err
		}
		if duplicate {
			result.SkippedDuplicate++
			continue
		}
		var inserted bool
		err := tx.QueryRow(ctx,
			`INSERT INTO activities (user_id, sport, name, started_at, local_date, duration_seconds,
			                         distance_meters, elevation_gain_meters, source, external_id)
			 SELECT $1::uuid, COALESCE((SELECT name FROM sports WHERE name=$2::text AND is_active), 'other'), $3::text,
			        $4::timestamptz, $5::date, $6::int, $7::float8, $8::float8, 'apple_health', $9::text
			 WHERE NOT EXISTS (SELECT 1 FROM activity_tombstones WHERE user_id=$1::uuid AND source='apple_health' AND external_id=$9::text)
			 ON CONFLICT (user_id, source, external_id) WHERE external_id IS NOT NULL DO UPDATE SET
			     sport=EXCLUDED.sport, name=EXCLUDED.name, started_at=EXCLUDED.started_at, local_date=EXCLUDED.local_date,
			     duration_seconds=EXCLUDED.duration_seconds, distance_meters=EXCLUDED.distance_meters,
			     elevation_gain_meters=EXCLUDED.elevation_gain_meters, updated_at=now()
			 RETURNING xmax = 0`,
			userID, w.Sport, w.Name, w.StartedAt, w.LocalDate, w.DurationSeconds, w.DistanceMeters,
			w.ElevationGainMeters, w.ExternalID,
		).Scan(&inserted)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			result.SkippedDeleted++
		case err != nil:
			return result, err
		case inserted:
			result.Imported++
		default:
			result.Updated++
		}
	}
	if len(batch.Deleted) > 0 {
		tag, err := tx.Exec(ctx,
			`DELETE FROM activities WHERE user_id=$1 AND source='apple_health' AND external_id = ANY($2)`,
			userID, batch.Deleted)
		if err != nil {
			return result, err
		}
		result.Removed = int(tag.RowsAffected())
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO integration_connections (user_id, provider, external_account_id, last_sync_at)
		 VALUES ($1, 'apple_health', '', now())
		 ON CONFLICT (user_id, provider) DO UPDATE SET last_sync_at=now(), last_error=NULL, updated_at=now()`,
		userID); err != nil {
		return result, err
	}
	return result, tx.Commit(ctx)
}

// removeOverlappingAppleHealth removes userID's Apple Health activities that
// overlap a direct-source activity from start lasting duration, and
// tombstones them so the next batch does not bring them back.
func removeOverlappingAppleHealth(ctx context.Context, tx pgx.Tx, userID string, start time.Time, duration *int) error {
	_, err := tx.Exec(ctx,
		`WITH gone AS (
		     DELETE FROM activities WHERE user_id=$1 AND source='apple_health' AND `+overlapsSQL(2, 3)+`
		     RETURNING user_id, source, external_id
		 )
		 INSERT INTO activity_tombstones (user_id, source, external_id)
		 SELECT user_id, source, external_id FROM gone WHERE external_id IS NOT NULL
		 ON CONFLICT DO NOTHING`,
		userID, start, spanEnd(start, duration))
	return err
}
