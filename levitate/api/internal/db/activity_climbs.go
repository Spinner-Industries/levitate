package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ActivityClimb is one route climbed on a day of climbing, in the order the
// day's ticks came. Grade is as the source wrote it (5.10b, V4); Style and
// LeadStyle are as the source gave them; Location is the area path as text.
type ActivityClimb struct {
	ID           string   `json:"id"`
	ActivityID   string   `json:"activity_id"`
	Position     int      `json:"position"`
	RouteName    string   `json:"route_name"`
	Grade        *string  `json:"grade"`
	RouteType    string   `json:"route_type"`
	Style        *string  `json:"style"`
	LeadStyle    *string  `json:"lead_style"`
	Pitches      int      `json:"pitches"`
	LengthMeters *float64 `json:"length_meters"`
	Location     *string  `json:"location"`
	Notes        *string  `json:"notes"`
	Stars        *int     `json:"stars"`
	ExternalURL  *string  `json:"external_url"`
}

// ActivityClimbInput is a climb an import brings. Row is its row in the
// imported file (the header is row 1).
type ActivityClimbInput struct {
	Row          int      `json:"row"`
	RouteName    string   `json:"route_name"`
	Grade        *string  `json:"grade"`
	RouteType    string   `json:"route_type"`
	Style        *string  `json:"style"`
	LeadStyle    *string  `json:"lead_style"`
	Pitches      int      `json:"pitches"`
	LengthMeters *float64 `json:"length_meters"`
	Location     *string  `json:"location"`
	Notes        *string  `json:"notes"`
	Stars        *int     `json:"stars"`
	ExternalURL  *string  `json:"external_url"`
}

// climbMatchKey is what a re-import knows a climb by: its route URL, or its route
// name when it has none.
func climbMatchKey(url *string, routeName string) string {
	if url != nil {
		return *url
	}
	return routeName
}

// ActivityImport is one imported activity and its climbs, named at its
// source by ExternalID.
type ActivityImport struct {
	ExternalID string
	Sport      string
	Name       string
	StartedAt  time.Time
	LocalDate  string
	Climbs     []ActivityClimbInput
}

// ImportSkip is a row of an imported file that was not imported, and why.
type ImportSkip struct {
	Row    int    `json:"row"`
	Reason string `json:"reason"`
}

// ActivityImportDay is an activity an import created or added climbs to.
// ActivityID is null for one a dry run would create.
type ActivityImportDay struct {
	ActivityID *string              `json:"activity_id"`
	ExternalID string               `json:"external_id"`
	Name       string               `json:"name"`
	LocalDate  string               `json:"local_date"`
	Created    bool                 `json:"created"`
	Climbs     []ActivityClimbInput `json:"climbs"`
}

// ActivityImportResult reports what an import did, or in a dry run would do.
// From and To are the first and last dates the file covers.
type ActivityImportResult struct {
	DryRun        bool                `json:"dry_run"`
	From          *string             `json:"from"`
	To            *string             `json:"to"`
	DaysCreated   int                 `json:"days_created"`
	DaysUpdated   int                 `json:"days_updated"`
	DaysUnchanged int                 `json:"days_unchanged"`
	ClimbsAdded   int                 `json:"climbs_added"`
	Days          []ActivityImportDay `json:"days"`
	Skipped       []ImportSkip        `json:"skipped"`
}

const deletedImportReason = "this day's activity was deleted, so it is not imported again"

const climbCols = `id, activity_id, position, route_name, grade, route_type, style, lead_style, pitches,
	length_meters, location, notes, stars, external_url`

// withClimbs fills each activity's Climbs, in position order.
func (s *ActivityStore) withClimbs(ctx context.Context, activities []Activity) error {
	ids := make([]string, len(activities))
	for i, a := range activities {
		ids[i] = a.ID
	}
	climbs, err := climbsOf(ctx, s.pool, ids)
	if err != nil {
		return err
	}
	for i := range activities {
		activities[i].Climbs = climbs[activities[i].ID]
	}
	return nil
}

// climbsOf is each of the activities' climbs, in position order; an empty
// list for one without any.
func climbsOf(ctx context.Context, pool *pgxpool.Pool, activityIDs []string) (map[string][]ActivityClimb, error) {
	climbs := make(map[string][]ActivityClimb, len(activityIDs))
	for _, id := range activityIDs {
		climbs[id] = []ActivityClimb{}
	}
	if len(activityIDs) == 0 {
		return climbs, nil
	}
	rows, err := pool.Query(ctx,
		`SELECT `+climbCols+` FROM activity_climbs WHERE activity_id = ANY($1::uuid[]) ORDER BY activity_id, position, id`, activityIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c ActivityClimb
		if err := rows.Scan(&c.ID, &c.ActivityID, &c.Position, &c.RouteName, &c.Grade, &c.RouteType, &c.Style, &c.LeadStyle,
			&c.Pitches, &c.LengthMeters, &c.Location, &c.Notes, &c.Stars, &c.ExternalURL); err != nil {
			return nil, err
		}
		climbs[c.ActivityID] = append(climbs[c.ActivityID], c)
	}
	return climbs, rows.Err()
}

// Import records imported activities from source, one per ActivityImport,
// matched to rows already imported by ExternalID. An activity already there
// keeps its name, notes and duration (the user may have edited them) and gets
// only the climbs it lacks: a climb is matched by its route URL, so the n-th
// tick of a route on a day matches the n-th climb of it there. An activity the
// user deleted is not brought back; its rows are reported skipped. A dry run
// does the same work and rolls it back.
func (s *ActivityStore) Import(ctx context.Context, userID, source string, imports []ActivityImport, dryRun bool) (ActivityImportResult, error) {
	res := ActivityImportResult{DryRun: dryRun, Days: []ActivityImportDay{}, Skipped: []ImportSkip{}}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer tx.Rollback(ctx)

	// One import per user at a time, so two at once cannot add a climb twice.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('activity-import:' || $1::text))`, userID); err != nil {
		return res, err
	}
	for _, in := range imports {
		var deleted bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM activity_tombstones WHERE user_id=$1 AND source=$2 AND external_id=$3)`,
			userID, source, in.ExternalID,
		).Scan(&deleted); err != nil {
			return res, err
		}
		if deleted {
			for _, c := range in.Climbs {
				res.Skipped = append(res.Skipped, ImportSkip{Row: c.Row, Reason: deletedImportReason})
			}
			continue
		}

		day := ActivityImportDay{ExternalID: in.ExternalID, Name: in.Name, LocalDate: in.LocalDate, Climbs: []ActivityClimbInput{}}
		var id string
		err := tx.QueryRow(ctx,
			`SELECT id, name, local_date::text FROM activities WHERE user_id=$1 AND source=$2 AND external_id=$3`,
			userID, source, in.ExternalID,
		).Scan(&id, &day.Name, &day.LocalDate)
		if errors.Is(err, pgx.ErrNoRows) {
			day.Created = true
			err = tx.QueryRow(ctx,
				`INSERT INTO activities (user_id, sport, name, started_at, local_date, source, external_id)
				 VALUES ($1, $2, $3, $4, $5::date, $6, $7)
				 RETURNING id`,
				userID, in.Sport, in.Name, in.StartedAt, in.LocalDate, source, in.ExternalID,
			).Scan(&id)
		}
		if err != nil {
			return res, translateActivityErr(err)
		}

		day.Climbs, err = addClimbs(ctx, tx, id, in.Climbs)
		if err != nil {
			return res, err
		}
		switch {
		case day.Created:
			res.DaysCreated++
		case len(day.Climbs) > 0:
			res.DaysUpdated++
			if _, err := tx.Exec(ctx, `UPDATE activities SET updated_at=now() WHERE id=$1`, id); err != nil {
				return res, err
			}
		default:
			res.DaysUnchanged++
			continue
		}
		if !(dryRun && day.Created) {
			day.ActivityID = &id
		}
		res.ClimbsAdded += len(day.Climbs)
		res.Days = append(res.Days, day)
	}
	if dryRun {
		return res, nil
	}
	return res, tx.Commit(ctx)
}

// addClimbs appends to activityID, after its last climb, those of climbs it
// does not have yet, and returns them.
func addClimbs(ctx context.Context, tx pgx.Tx, activityID string, climbs []ActivityClimbInput) ([]ActivityClimbInput, error) {
	rows, err := tx.Query(ctx, `SELECT COALESCE(external_url, route_name), position FROM activity_climbs WHERE activity_id=$1`, activityID)
	if err != nil {
		return nil, err
	}
	have := map[string]int{}
	next := 0
	for rows.Next() {
		var key string
		var position int
		if err := rows.Scan(&key, &position); err != nil {
			rows.Close()
			return nil, err
		}
		have[key]++
		next = max(next, position+1)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	added := []ActivityClimbInput{}
	for _, c := range climbs {
		key := climbMatchKey(c.ExternalURL, c.RouteName)
		if have[key] > 0 {
			have[key]--
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO activity_climbs (activity_id, position, route_name, grade, route_type, style, lead_style, pitches,
			                              length_meters, location, notes, stars, external_url)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
			activityID, next, c.RouteName, c.Grade, c.RouteType, c.Style, c.LeadStyle, c.Pitches,
			c.LengthMeters, c.Location, c.Notes, c.Stars, c.ExternalURL,
		); err != nil {
			return nil, err
		}
		next++
		added = append(added, c)
	}
	return added, nil
}
