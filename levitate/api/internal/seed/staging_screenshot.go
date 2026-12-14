package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/config"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const screenshotPersonaID = "00000000-0000-0000-0000-000000000001"

var screenshotWorkoutIDs = []string{
	"12080000-0000-0000-0001-000000000001",
	"12080000-0000-0000-0001-000000000002",
	"12080000-0000-0000-0001-000000000003",
}

// RunStagingScreenshotFixture replaces only the deterministic screenshot
// fixture rows for the fixed Free persona. It is intentionally not called by
// the server; operators invoke it with an explicit capture date and timezone.
func RunStagingScreenshotFixture(ctx context.Context, pool *pgxpool.Pool, anchor time.Time, timezone string) error {
	if !config.IsStaging() {
		return fmt.Errorf("screenshot fixture is restricted to APP_ENV=staging")
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return fmt.Errorf("load timezone: %w", err)
	}
	localDate := anchor.In(location)
	localDate = time.Date(localDate.Year(), localDate.Month(), localDate.Day(), 12, 0, 0, 0, location)
	weekday := int(localDate.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	monday := localDate.AddDate(0, 0, -(weekday - 1))

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := verifyScreenshotOwnership(ctx, tx); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO gyms(id,name,address,catalog_status,created_by) VALUES
		('12080000-0000-0000-0000-000000000003','Harbor Strength Club','42 Beacon Way','private',$1)
		ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,address=EXCLUDED.address,updated_at=now()`, screenshotPersonaID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_gyms(user_id,gym_id,notes) VALUES
		($1,'12080000-0000-0000-0000-000000000003','Fictional screenshot gym')
		ON CONFLICT(user_id,gym_id) DO UPDATE SET notes=EXCLUDED.notes`, screenshotPersonaID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO band_types(id,company,color,resistance_level,swatch_hex,is_custom,catalog_status,created_by) VALUES
		('12080000-0000-0000-0000-000000000001','Northstar Athletics','Blue','Medium','#2F6FED',true,'private',$1)
		ON CONFLICT(id) DO UPDATE SET company=EXCLUDED.company,color=EXCLUDED.color,resistance_level=EXCLUDED.resistance_level,swatch_hex=EXCLUDED.swatch_hex,updated_at=now()`, screenshotPersonaID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO machine_types(id,name,brand,base_weight_kg,notes,is_custom,catalog_status,created_by) VALUES
		('12080000-0000-0000-0000-000000000002','Cable Station','Northstar',5,'Dual adjustable pulley',true,'private',$1)
		ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,brand=EXCLUDED.brand,base_weight_kg=EXCLUDED.base_weight_kg,notes=EXCLUDED.notes,updated_at=now()`, screenshotPersonaID); err != nil {
		return err
	}

	names := []string{"Foundation A", "Foundation B", "Full Body Friday"}
	for i, id := range screenshotWorkoutIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO workouts(id,root_id,version,name,workout_type,default_session_mode,default_rest_duration,notes,created_by,edit_permission,catalog_status)
			VALUES($1,$1,1,$2,'personalized','youLead',75,'Full-body strength, three days a week.',$3,'full','private')
			ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,notes=EXCLUDED.notes,default_rest_duration=EXCLUDED.default_rest_duration,updated_at=now()`, id, names[i], screenshotPersonaID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO workout_sections(id,workout_id,name,sort_order) VALUES($1,$2,'Main',0)
			ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,sort_order=EXCLUDED.sort_order,updated_at=now()`, fixtureID(6, i+1), id); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM workout_exercises WHERE id::text LIKE '12080000-0000-0000-0002-%'`); err != nil {
		return err
	}
	// Catalog family names (insertFixtureSlot).
	exercises := [][]string{{"Goblet Squat", "Bench Press", "Seated Row"}, {"Romanian Deadlift", "Overhead Press", "Lat Pulldown"}, {"Leg Press", "Incline Bench Press", "Face Pull"}}
	for wi, workoutID := range screenshotWorkoutIDs {
		for ei, name := range exercises[wi] {
			if err := insertFixtureSlot(ctx, tx, fixtureID(2, wi*3+ei+1), workoutID, fixtureID(6, wi+1), name, ei); err != nil {
				return err
			}
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM workout_logs WHERE id::text LIKE '12080000-0000-0000-0003-%'`); err != nil {
		return err
	}
	logIndex := 0
	// Week 0 is the capture week: only the sessions before the capture day, so
	// the week reads as under way without anything logged in the future.
	for week := 6; week >= 0; week-- {
		for wi, workoutID := range screenshotWorkoutIDs {
			performed := monday.AddDate(0, 0, -7*week+wi*2).Add(time.Duration(6+wi) * time.Hour)
			if !performed.Before(localDate.Add(-12 * time.Hour)) {
				continue
			}
			logIndex++
			logID := fixtureID(3, logIndex)
			if _, err := tx.Exec(ctx, `INSERT INTO workout_logs(id,workout_id,created_by,date,duration_seconds,session_mode,notes,gym_id)
				VALUES($1,$2,$3,$4,$5,'youLead','Steady progress.','12080000-0000-0000-0000-000000000003')`, logID, workoutID, screenshotPersonaID, performed.UTC(), 2700+wi*240); err != nil {
				return err
			}
			for ei, movement := range exercises[wi] {
				for set := 1; set <= 3; set++ {
					setID := fixtureID(4, (logIndex-1)*9+ei*3+set)
					exerciseID := fixtureID(2, wi*3+ei+1)
					weight := 15.0 + float64(wi*8+ei*5+(5-week)*2)
					if _, err := tx.Exec(ctx, `INSERT INTO set_logs(id,workout_log_id,exercise_id,movement_name,set_number,weight,weight_unit,reps,rpe,rir)
						VALUES($1,$2,$3,$4,$5,$6,'kg',$7,$8,$9)`, setID, logID, exerciseID, movement, set, weight, 10-set, 6+set, db.RPEToRIR(6+set)); err != nil {
						return err
					}
				}
			}
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM scheduled_workouts WHERE id::text LIKE '12080000-0000-0000-0005-%'`); err != nil {
		return err
	}
	// Today and two later days, never an earlier one: a scheduled day already
	// past shows as missed. The note is left empty because Home prints it.
	for i, daysAhead := range []int{0, 2, 4} {
		date := localDate.AddDate(0, 0, daysAhead)
		if _, err := tx.Exec(ctx, `INSERT INTO scheduled_workouts(id,user_id,workout_id,date) VALUES($1,$2,$3,$4)`, fixtureID(5, i+1), screenshotPersonaID, screenshotWorkoutIDs[i], date.Format("2006-01-02")); err != nil {
			return err
		}
	}
	// A weigh-in each Monday, drifting down, so Progress draws a bodyweight line.
	if _, err := tx.Exec(ctx, `DELETE FROM bodyweight_entries WHERE id::text LIKE '12080000-0000-0000-0007-%'`); err != nil {
		return err
	}
	for week := 6; week >= 0; week-- {
		measured := monday.AddDate(0, 0, -7*week).Add(-5 * time.Hour)
		if _, err := tx.Exec(ctx, `INSERT INTO bodyweight_entries(id,user_id,measured_at,weight,unit) VALUES($1,$2,$3,$4,'kg')`,
			fixtureID(7, 7-week), screenshotPersonaID, measured.UTC(), 77.2+0.2*float64(week)); err != nil {
			return err
		}
	}
	// The persona seed names this user "Staging Free" at every API start; the
	// captures greet a fictional person instead.
	if _, err := tx.Exec(ctx, `UPDATE user_profiles SET handle=NULL, updated_at=now() WHERE lower(handle)='alexrivera' AND id<>$1`, screenshotPersonaID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE user_profiles SET name='Alex Rivera', display_name='Alex Rivera', handle='alexrivera', board_opt_in=true, updated_at=now() WHERE id=$1`, screenshotPersonaID); err != nil {
		return err
	}
	if err := seedScreenshotFriends(ctx, tx, localDate, time.Now()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// insertFixtureSlot adds a workout slot by catalog family name, so it links
// to its family and shows the family's figure and muscles. A name the
// catalog lacks still seeds, as a plain weighted exercise with no figure.
func insertFixtureSlot(ctx context.Context, tx pgx.Tx, id, workoutID, sectionID, name string, sortOrder int) error {
	_, err := tx.Exec(ctx, `INSERT INTO workout_exercises(id,workout_id,movement_name,exercise_name,exercise_type,section,section_id,sort_order,suggested_sets,suggested_reps,rest_duration,family_id,movement_id,slot_kind,resistance_type,weight_type)
		SELECT $1,$2,COALESCE(m.name,$3),$3,'set','main',$4,$5,3,8,75,f.id,m.id,CASE WHEN f.id IS NULL THEN 'exercise' ELSE 'family' END,
			CASE WHEN f.id IS NULL THEN 'weight' END,CASE WHEN f.id IS NULL THEN 'total' END
		FROM (SELECT 1) one
		LEFT JOIN exercise_families f ON f.id=(SELECT id FROM exercise_families WHERE name=$3 AND NOT is_custom AND deleted_at IS NULL ORDER BY id LIMIT 1)
		LEFT JOIN movements m ON m.id=f.movement_id AND m.deleted_at IS NULL`, id, workoutID, name, sectionID, sortOrder)
	return err
}

func fixtureID(group, n int) string {
	return fmt.Sprintf("12080000-0000-0000-%04x-%012x", group, n)
}

func verifyScreenshotOwnership(ctx context.Context, tx pgx.Tx) error {
	var personaEmail string
	if err := tx.QueryRow(ctx, `SELECT email FROM users WHERE id=$1`, screenshotPersonaID).Scan(&personaEmail); err != nil {
		return fmt.Errorf("Free staging persona is missing: %w", err)
	}
	if personaEmail != "persona.free@staging.internal" {
		return fmt.Errorf("fixed Free persona UUID has unexpected identity")
	}
	checks := []struct{ table, owner string }{
		{"gyms", "created_by"}, {"workouts", "created_by"}, {"workout_logs", "created_by"}, {"scheduled_workouts", "user_id"}, {"bodyweight_entries", "user_id"},
	}
	for _, check := range checks {
		var count int
		query := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE id::text LIKE '12080000-0000-0000-%%' AND %s IS DISTINCT FROM $1`, check.table, check.owner)
		if err := tx.QueryRow(ctx, query, screenshotPersonaID).Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("screenshot fixture ID in %s is owned by another user", check.table)
		}
	}
	for _, table := range []string{"band_types", "machine_types"} {
		var count int
		query := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE id::text LIKE '12080000-0000-0000-%%' AND created_by IS DISTINCT FROM $1`, table)
		if err := tx.QueryRow(ctx, query, screenshotPersonaID).Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("screenshot fixture ID in %s is owned by another user", table)
		}
	}
	childChecks := []string{
		`SELECT COUNT(*) FROM workout_exercises we LEFT JOIN workouts w ON w.id=we.workout_id WHERE we.id::text LIKE '12080000-0000-0000-0002-%' AND w.created_by IS DISTINCT FROM $1`,
		`SELECT COUNT(*) FROM set_logs sl LEFT JOIN workout_logs wl ON wl.id=sl.workout_log_id WHERE sl.id::text LIKE '12080000-0000-0000-0004-%' AND wl.created_by IS DISTINCT FROM $1`,
	}
	for _, query := range childChecks {
		var count int
		if err := tx.QueryRow(ctx, query, screenshotPersonaID).Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("screenshot child fixture ID is attached to another user")
		}
	}
	return nil
}
