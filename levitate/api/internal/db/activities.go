package db

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrActivityNameRequired  = errors.New("name is required")
	ErrActivityStartRequired = errors.New("started_at is required")
	ErrInvalidActivitySport  = errors.New("sport must be one of the sports list's names")
	ErrInvalidActivityDate   = errors.New("local_date must be YYYY-MM-DD")
	ErrInvalidActivityMetric = errors.New("durations, distance and elevation cannot be negative")
)

// Activity is something done outside a workout: a ride, a day of climbing.
// Source is manual for one entered in the app; an imported one keeps its
// origin's id in ExternalID. LocalDate (YYYY-MM-DD) is the day in the user's
// time zone, which the week counts it in. Activities are private: only their
// owner's routes read them.
type Activity struct {
	ID                  string    `json:"id"`
	UserID              string    `json:"user_id"`
	Sport               string    `json:"sport"`
	Name                string    `json:"name"`
	StartedAt           time.Time `json:"started_at"`
	LocalDate           string    `json:"local_date"`
	DurationSeconds     *int      `json:"duration_seconds"`
	MovingSeconds       *int      `json:"moving_seconds"`
	DistanceMeters      *float64  `json:"distance_meters"`
	ElevationGainMeters *float64  `json:"elevation_gain_meters"`
	Notes               *string   `json:"notes"`
	Source              string    `json:"source"`
	ExternalID          *string   `json:"external_id"`
	ExternalURL         *string   `json:"external_url"`
	// ClientID is the creating client's own id for a manual activity, if it
	// sent one; a second create with it returns this row.
	ClientID  *string   `json:"client_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	// Climbs are a day of climbing's routes, in order; empty for any other.
	Climbs []ActivityClimb `json:"climbs"`
}

// ActivityInput is a manual entry. An empty LocalDate is StartedAt's date in
// the offset it was given in.
type ActivityInput struct {
	Sport               string
	Name                string
	StartedAt           time.Time
	LocalDate           string
	DurationSeconds     *int
	MovingSeconds       *int
	DistanceMeters      *float64
	ElevationGainMeters *float64
	Notes               *string
	// ClientID, when set, makes the create idempotent: a second create with
	// the same id returns the first's row unchanged.
	ClientID *string
}

// ActivityPatch is the fields an edit may change; nil keeps the stored value.
type ActivityPatch struct {
	Name            *string
	Notes           *string
	DurationSeconds *int
	Sport           *string
}

// ActivityFilter narrows List. From and To are inclusive local dates.
type ActivityFilter struct {
	From, To *time.Time
	Sport    string
	Limit    int
	Offset   int
}

type ActivityStore struct {
	pool *pgxpool.Pool
}

func NewActivityStore(pool *pgxpool.Pool) *ActivityStore {
	return &ActivityStore{pool: pool}
}

const activityCols = `id, user_id, sport, name, started_at, local_date::text, duration_seconds, moving_seconds,
	distance_meters, elevation_gain_meters, notes, source, external_id, external_url, client_id::text, created_at, updated_at`

func scanActivity(row interface{ Scan(...any) error }, a *Activity) error {
	return row.Scan(&a.ID, &a.UserID, &a.Sport, &a.Name, &a.StartedAt, &a.LocalDate, &a.DurationSeconds, &a.MovingSeconds,
		&a.DistanceMeters, &a.ElevationGainMeters, &a.Notes, &a.Source, &a.ExternalID, &a.ExternalURL, &a.ClientID,
		&a.CreatedAt, &a.UpdatedAt)
}

// translateActivityErr maps the sports foreign key to a client error.
func translateActivityErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" && strings.Contains(pgErr.ConstraintName, "sport") {
		return ErrInvalidActivitySport
	}
	return err
}

func negativeInt(v *int) bool       { return v != nil && *v < 0 }
func negativeFloat(v *float64) bool { return v != nil && *v < 0 }

// List returns the user's activities, newest first.
func (s *ActivityStore) List(ctx context.Context, userID string, f ActivityFilter) ([]Activity, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+activityCols+` FROM activities
		 WHERE user_id=$1
		   AND ($2::date IS NULL OR local_date >= $2)
		   AND ($3::date IS NULL OR local_date <= $3)
		   AND ($4 = '' OR sport = $4)
		 ORDER BY started_at DESC, id DESC
		 LIMIT $5 OFFSET $6`,
		userID, f.From, f.To, f.Sport, f.Limit, f.Offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	activities := []Activity{}
	for rows.Next() {
		var a Activity
		if err := scanActivity(rows, &a); err != nil {
			return nil, err
		}
		activities = append(activities, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return activities, s.withClimbs(ctx, activities)
}

func (s *ActivityStore) Get(ctx context.Context, id, userID string) (Activity, error) {
	var a Activity
	err := scanActivity(s.pool.QueryRow(ctx,
		`SELECT `+activityCols+` FROM activities WHERE id=$1 AND user_id=$2`, id, userID,
	), &a)
	if err != nil {
		return a, err
	}
	return a, s.withClimbOne(ctx, &a)
}

// withClimbOne fills a single activity's Climbs.
func (s *ActivityStore) withClimbOne(ctx context.Context, a *Activity) error {
	one := []Activity{*a}
	if err := s.withClimbs(ctx, one); err != nil {
		return err
	}
	*a = one[0]
	return nil
}

// Create records a manual entry; its source is always manual, and its sport
// one the sports list still offers. With a ClientID it is idempotent: a
// retry that finds its row already made returns that row.
func (s *ActivityStore) Create(ctx context.Context, userID string, in ActivityInput) (Activity, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return Activity{}, ErrActivityNameRequired
	}
	if in.StartedAt.IsZero() {
		return Activity{}, ErrActivityStartRequired
	}
	if in.LocalDate == "" {
		in.LocalDate = in.StartedAt.Format(time.DateOnly)
	} else if _, err := time.Parse(time.DateOnly, in.LocalDate); err != nil {
		return Activity{}, ErrInvalidActivityDate
	}
	if negativeInt(in.DurationSeconds) || negativeInt(in.MovingSeconds) ||
		negativeFloat(in.DistanceMeters) || negativeFloat(in.ElevationGainMeters) {
		return Activity{}, ErrInvalidActivityMetric
	}
	var active bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sports WHERE name=$1 AND is_active)`, in.Sport).Scan(&active)
	if err != nil {
		return Activity{}, err
	}
	if !active {
		return Activity{}, ErrInvalidActivitySport
	}
	var a Activity
	err = scanActivity(s.pool.QueryRow(ctx,
		`INSERT INTO activities (user_id, sport, name, started_at, local_date, duration_seconds, moving_seconds,
		                         distance_meters, elevation_gain_meters, notes, source, client_id)
		 VALUES ($1, $2, $3, $4, $5::date, $6, $7, $8, $9, $10, 'manual', $11::uuid)
		 ON CONFLICT (user_id, client_id) WHERE client_id IS NOT NULL DO NOTHING
		 RETURNING `+activityCols,
		userID, in.Sport, in.Name, in.StartedAt, in.LocalDate, in.DurationSeconds, in.MovingSeconds,
		in.DistanceMeters, in.ElevationGainMeters, in.Notes, in.ClientID,
	), &a)
	if errors.Is(err, pgx.ErrNoRows) && in.ClientID != nil {
		// Made by an earlier try whose reply was lost.
		err = scanActivity(s.pool.QueryRow(ctx,
			`SELECT `+activityCols+` FROM activities WHERE user_id=$1 AND client_id=$2::uuid`, userID, *in.ClientID,
		), &a)
	}
	a.Climbs = []ActivityClimb{}
	return a, translateActivityErr(err)
}

// Update edits the fields a user may change. An imported activity keeps its
// source and external fields.
func (s *ActivityStore) Update(ctx context.Context, id, userID string, p ActivityPatch) (Activity, error) {
	if p.Name != nil {
		name := strings.TrimSpace(*p.Name)
		if name == "" {
			return Activity{}, ErrActivityNameRequired
		}
		p.Name = &name
	}
	if negativeInt(p.DurationSeconds) {
		return Activity{}, ErrInvalidActivityMetric
	}
	var a Activity
	err := scanActivity(s.pool.QueryRow(ctx,
		`UPDATE activities SET name=COALESCE($3, name), notes=COALESCE($4, notes),
		        duration_seconds=COALESCE($5, duration_seconds), sport=COALESCE($6, sport), updated_at=now()
		 WHERE id=$1 AND user_id=$2
		 RETURNING `+activityCols,
		id, userID, p.Name, p.Notes, p.DurationSeconds, p.Sport,
	), &a)
	if err != nil {
		return a, translateActivityErr(err)
	}
	return a, s.withClimbOne(ctx, &a)
}

// Delete removes an activity. Deleting an imported one records a tombstone so
// the next import does not bring it back.
func (s *ActivityStore) Delete(ctx context.Context, id, userID string) error {
	var deleted int
	err := s.pool.QueryRow(ctx,
		`WITH gone AS (
		     DELETE FROM activities WHERE id=$1 AND user_id=$2
		     RETURNING user_id, source, external_id
		 ), tombstone AS (
		     INSERT INTO activity_tombstones (user_id, source, external_id)
		     SELECT user_id, source, external_id FROM gone WHERE external_id IS NOT NULL
		     ON CONFLICT DO NOTHING
		 )
		 SELECT count(*) FROM gone`,
		id, userID,
	).Scan(&deleted)
	if err != nil {
		return err
	}
	if deleted == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// ImportedActivityInput is an activity as another service has it, imported
// under (Source, ExternalID).
type ImportedActivityInput struct {
	Source              string
	ExternalID          string
	ExternalURL         *string
	Sport               string
	Name                string
	StartedAt           time.Time
	LocalDate           string
	DurationSeconds     *int
	MovingSeconds       *int
	DistanceMeters      *float64
	ElevationGainMeters *float64
}

// UpsertImported creates or updates userID's import of in. The fields the
// source owns follow it; the user's notes are kept. pgx.ErrNoRows when the
// user deleted the activity here: it stays deleted.
func (s *ActivityStore) UpsertImported(ctx context.Context, userID string, in ImportedActivityInput) (Activity, error) {
	var a Activity
	err := scanActivity(s.pool.QueryRow(ctx,
		`INSERT INTO activities (user_id, sport, name, started_at, local_date, duration_seconds, moving_seconds,
		                         distance_meters, elevation_gain_meters, source, external_id, external_url)
		 SELECT $1::uuid, $2::text, $3::text, $4::timestamptz, $5::date, $6::int, $7::int, $8::float8, $9::float8,
		        $10::text, $11::text, $12::text
		 WHERE NOT EXISTS (SELECT 1 FROM activity_tombstones WHERE user_id=$1::uuid AND source=$10::text AND external_id=$11::text)
		 ON CONFLICT (user_id, source, external_id) WHERE external_id IS NOT NULL DO UPDATE SET
		     sport=EXCLUDED.sport, name=EXCLUDED.name, started_at=EXCLUDED.started_at, local_date=EXCLUDED.local_date,
		     duration_seconds=EXCLUDED.duration_seconds, moving_seconds=EXCLUDED.moving_seconds,
		     distance_meters=EXCLUDED.distance_meters, elevation_gain_meters=EXCLUDED.elevation_gain_meters,
		     external_url=EXCLUDED.external_url, updated_at=now()
		 RETURNING `+activityCols,
		userID, in.Sport, in.Name, in.StartedAt, in.LocalDate, in.DurationSeconds, in.MovingSeconds,
		in.DistanceMeters, in.ElevationGainMeters, in.Source, in.ExternalID, in.ExternalURL,
	), &a)
	return a, translateActivityErr(err)
}

// DeleteImported removes userID's import of (source, externalID), as when it
// is deleted at its source. It records no tombstone. pgx.ErrNoRows when there
// is none.
func (s *ActivityStore) DeleteImported(ctx context.Context, userID, source, externalID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM activities WHERE user_id=$1 AND source=$2 AND external_id=$3`,
		userID, source, externalID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// DeleteFromSource removes every activity userID imported from source, as a
// disconnect that asks to. It records no tombstones, so connecting again
// imports them again. It returns how many it removed.
func (s *ActivityStore) DeleteFromSource(ctx context.Context, userID, source string) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM activities WHERE user_id=$1 AND source=$2 AND external_id IS NOT NULL`, userID, source)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
