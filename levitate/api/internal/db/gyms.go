package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Gym struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Address       *string   `json:"address"`
	City          *string   `json:"city"`
	Region        *string   `json:"region"`
	Country       *string   `json:"country"`
	Latitude      *float64  `json:"latitude"`
	Longitude     *float64  `json:"longitude"`
	Website       *string   `json:"website"`
	CatalogStatus string    `json:"catalog_status"`
	CatalogNote   *string   `json:"catalog_note"`
	CreatedBy     *string   `json:"created_by"`
	UserID        string    `json:"user_id"`
	Notes         *string   `json:"notes"`
	MemberCount   int       `json:"member_count"`
	IsMember      bool      `json:"is_member"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type GymStore struct {
	pool *pgxpool.Pool
}

type AdminGym struct {
	Gym
	MemberCount     int    `json:"member_count"`
	WorkoutLogCount int    `json:"workout_log_count"`
	CreatorName     string `json:"creator_name"`
}

func NewGymStore(pool *pgxpool.Pool) *GymStore {
	return &GymStore{pool: pool}
}

const gymCols = `id, name, address, city, region, country, latitude, longitude, website,
	catalog_status, catalog_note, created_by, created_at, updated_at`

const selectedGymCols = `g.id, g.name, g.address, g.city, g.region, g.country, g.latitude, g.longitude, g.website,
	g.catalog_status, g.catalog_note, g.created_by, ug.user_id, ug.notes, g.created_at, g.updated_at`

func scanGym(row interface{ Scan(...any) error }, g *Gym) error {
	return row.Scan(&g.ID, &g.Name, &g.Address, &g.City, &g.Region, &g.Country,
		&g.Latitude, &g.Longitude, &g.Website, &g.CatalogStatus, &g.CatalogNote,
		&g.CreatedBy, &g.UserID, &g.Notes, &g.CreatedAt, &g.UpdatedAt)
}

func scanGymCatalog(row interface{ Scan(...any) error }, g *Gym) error {
	return row.Scan(&g.ID, &g.Name, &g.Address, &g.City, &g.Region, &g.Country,
		&g.Latitude, &g.Longitude, &g.Website, &g.CatalogStatus, &g.CatalogNote,
		&g.CreatedBy, &g.UserID, &g.Notes, &g.CreatedAt, &g.UpdatedAt, &g.MemberCount, &g.IsMember)
}

func (s *GymStore) List(ctx context.Context, userID string) ([]Gym, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+selectedGymCols+`
		 FROM gyms g
		 JOIN user_gyms ug ON ug.gym_id=g.id
		 WHERE ug.user_id=$1
		 ORDER BY g.name`,
		userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Gym
	for rows.Next() {
		var g Gym
		if err := scanGym(rows, &g); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *GymStore) Create(ctx context.Context, userID, name string, address, notes *string) (*Gym, error) {
	var g Gym
	row := s.pool.QueryRow(ctx,
		`WITH new_gym AS (
			INSERT INTO gyms (name, address, created_by)
			VALUES ($1, $2, $4)
			RETURNING `+gymCols+`
		), membership AS (
			INSERT INTO user_gyms (user_id, gym_id, notes)
			SELECT $4, id, $3 FROM new_gym
		)
		SELECT id, name, address, city, region, country, latitude, longitude, website,
		       catalog_status, catalog_note, created_by, $4::text, $3::text, created_at, updated_at
		FROM new_gym`,
		name, address, notes, userID)
	if err := scanGym(row, &g); err != nil {
		return nil, err
	}
	return &g, nil
}

func (s *GymStore) Update(ctx context.Context, id, userID, name string, address, notes *string) (*Gym, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var g Gym
	result, err := tx.Exec(ctx, `UPDATE user_gyms SET notes=$3 WHERE user_id=$1 AND gym_id=$2`, userID, id, notes)
	if err != nil { return nil, err }
	if result.RowsAffected() == 0 { return nil, pgx.ErrNoRows }
	if _, err := tx.Exec(ctx,
		`UPDATE gyms SET name=$3, address=$4, updated_at=NOW()
		 WHERE id=$1 AND created_by=$2 AND catalog_status IN ('private','rejected')`,
		id, userID, name, address); err != nil { return nil, err }
	row := tx.QueryRow(ctx, `SELECT `+selectedGymCols+` FROM gyms g JOIN user_gyms ug ON ug.gym_id=g.id WHERE g.id=$1 AND ug.user_id=$2`, id, userID)
	if err := scanGym(row, &g); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &g, nil
}

func (s *GymStore) Delete(ctx context.Context, id, userID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil { return err }
	defer tx.Rollback(ctx)
	left, err := tx.Exec(ctx, `DELETE FROM user_gyms WHERE gym_id=$1 AND user_id=$2`, id, userID)
	if err != nil { return err }
	deleted, err := tx.Exec(ctx, `DELETE FROM gyms g WHERE g.id=$1 AND g.created_by=$2 AND g.catalog_status IN ('private','rejected') AND NOT EXISTS (SELECT 1 FROM user_gyms ug WHERE ug.gym_id=g.id)`, id, userID)
	if err != nil { return err }
	if left.RowsAffected() == 0 && deleted.RowsAffected() == 0 { return pgx.ErrNoRows }
	return tx.Commit(ctx)
}

func (s *GymStore) Join(ctx context.Context, id, userID string, notes *string) (*Gym, error) {
	result, err := s.pool.Exec(ctx, `INSERT INTO user_gyms(user_id,gym_id,notes)
		SELECT $2,id,$3 FROM gyms WHERE id=$1 AND (catalog_status='approved' OR created_by=$2)
		ON CONFLICT(user_id,gym_id) DO UPDATE SET notes=COALESCE(EXCLUDED.notes,user_gyms.notes)`, id, userID, notes)
	if err != nil { return nil, err }
	if result.RowsAffected() == 0 { return nil, pgx.ErrNoRows }
	var g Gym
	if err := scanGym(s.pool.QueryRow(ctx, `SELECT `+selectedGymCols+` FROM gyms g JOIN user_gyms ug ON ug.gym_id=g.id WHERE g.id=$1 AND ug.user_id=$2`, id, userID), &g); err != nil { return nil, err }
	return &g, nil
}

func (s *GymStore) Submit(ctx context.Context, id, userID string) (*Gym, error) {
	var g Gym
	row := s.pool.QueryRow(ctx, `UPDATE gyms SET catalog_status='pending', updated_at=now()
		WHERE id=$1 AND created_by=$2 AND catalog_status IN ('private','rejected')
		RETURNING id,name,address,city,region,country,latitude,longitude,website,catalog_status,catalog_note,created_by,
		$2::text,(SELECT notes FROM user_gyms WHERE user_id=$2 AND gym_id=$1),created_at,updated_at`, id, userID)
	if err := scanGym(row, &g); err != nil { return nil, err }
	return &g, nil
}

func (s *GymStore) Catalog(ctx context.Context, userID, query string, nearLat, nearLng *float64, limit int) ([]Gym, error) {
	rows, err := s.pool.Query(ctx, `SELECT g.id,g.name,g.address,g.city,g.region,g.country,g.latitude,g.longitude,g.website,
		g.catalog_status,g.catalog_note,g.created_by,$1::text,NULL::text,g.created_at,g.updated_at,
		(SELECT count(*)::int FROM user_gyms m WHERE m.gym_id=g.id),
		EXISTS(SELECT 1 FROM user_gyms m WHERE m.gym_id=g.id AND m.user_id=$1::uuid)
		FROM gyms g WHERE (g.catalog_status='approved' OR g.created_by=$1::uuid)
		AND ($2='' OR g.name ILIKE '%'||$2||'%' OR g.city ILIKE '%'||$2||'%')
		ORDER BY CASE WHEN $3::double precision IS NOT NULL AND $4::double precision IS NOT NULL AND g.latitude IS NOT NULL AND g.longitude IS NOT NULL
		THEN power(g.latitude-$3,2)+power(g.longitude-$4,2) END NULLS LAST, lower(g.name) LIMIT $5`, userID, query, nearLat, nearLng, limit)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []Gym
	for rows.Next() {
		var g Gym
		if err := scanGymCatalog(rows, &g); err != nil { return nil, err }
		out = append(out, g)
	}
	return out, rows.Err()
}

var ErrGymNotAccessible = errors.New("gym is not accessible")
var ErrGymConflict = errors.New("gym conflict")

const adminGymSelect = `SELECT g.id,g.name,g.address,g.city,g.region,g.country,g.latitude,g.longitude,g.website,
		g.catalog_status,g.catalog_note,g.created_by,''::text,NULL::text,g.created_at,g.updated_at,
		(SELECT count(*)::int FROM user_gyms ug WHERE ug.gym_id=g.id),
		(SELECT count(*)::int FROM workout_logs wl WHERE wl.gym_id=g.id),COALESCE(up.name,'')`

const gymReturning = `RETURNING id,name,address,city,region,country,latitude,longitude,website,catalog_status,catalog_note,created_by,created_at,updated_at`

func scanAdminGym(row interface{ Scan(...any) error }, item *AdminGym) error {
	return row.Scan(&item.ID,&item.Name,&item.Address,&item.City,&item.Region,&item.Country,&item.Latitude,&item.Longitude,&item.Website,
		&item.CatalogStatus,&item.CatalogNote,&item.CreatedBy,&item.UserID,&item.Notes,&item.CreatedAt,&item.UpdatedAt,
		&item.MemberCount,&item.WorkoutLogCount,&item.CreatorName)
}

func (s *GymStore) AdminList(ctx context.Context, status string) ([]AdminGym, error) {
	rows, err := s.pool.Query(ctx, adminGymSelect+`
		FROM gyms g LEFT JOIN user_profiles up ON up.id=g.created_by
		WHERE g.catalog_status<>'private' AND ($1='' OR g.catalog_status=$1) ORDER BY lower(g.name)`, status)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []AdminGym
	for rows.Next() {
		var item AdminGym
		if err := scanAdminGym(rows,&item); err != nil { return nil, err }
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *GymStore) AdminCreate(ctx context.Context, name string, address, city, region, country *string, latitude, longitude *float64, website *string) (*AdminGym, error) {
	var g AdminGym
	row := s.pool.QueryRow(ctx, `WITH g AS (INSERT INTO gyms(name,address,city,region,country,latitude,longitude,website,catalog_status)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,'approved') `+gymReturning+`)
		`+adminGymSelect+` FROM g LEFT JOIN user_profiles up ON up.id=g.created_by`, name,address,city,region,country,latitude,longitude,website)
	if err := scanAdminGym(row,&g); err != nil { return nil, err }
	return &g,nil
}

func (s *GymStore) AdminUpdate(ctx context.Context, id, name string, address, city, region, country *string, latitude, longitude *float64, website *string) (*AdminGym, error) {
	var g AdminGym
	row := s.pool.QueryRow(ctx, `WITH g AS (UPDATE gyms SET name=$2,address=$3,city=$4,region=$5,country=$6,latitude=$7,longitude=$8,website=$9,updated_at=now()
		WHERE id=$1 `+gymReturning+`)
		`+adminGymSelect+` FROM g LEFT JOIN user_profiles up ON up.id=g.created_by`, id,name,address,city,region,country,latitude,longitude,website)
	if err := scanAdminGym(row,&g); err != nil { return nil, err }
	return &g,nil
}

func (s *GymStore) AdminReview(ctx context.Context, id, status string, note *string) (*AdminGym, error) {
	var g AdminGym
	row := s.pool.QueryRow(ctx, `WITH g AS (UPDATE gyms SET catalog_status=$2,catalog_note=$3,updated_at=now() WHERE id=$1 AND catalog_status='pending'
		`+gymReturning+`)
		`+adminGymSelect+` FROM g LEFT JOIN user_profiles up ON up.id=g.created_by`, id,status,note)
	if err := scanAdminGym(row,&g); err != nil { if errors.Is(err,pgx.ErrNoRows) { return nil,ErrGymConflict }; return nil,err }
	return &g,nil
}

func (s *GymStore) AdminMerge(ctx context.Context, fromID, intoID string) (*Gym, error) {
	if fromID == intoID { return nil, ErrGymConflict }
	tx, err := s.pool.Begin(ctx)
	if err != nil { return nil,err }
	defer tx.Rollback(ctx)
	locked, err := tx.Query(ctx, `SELECT catalog_status FROM gyms WHERE id IN ($1,$2) AND catalog_status<>'private' FOR UPDATE`, fromID,intoID)
	if err != nil { return nil,err }
	count := 0
	for locked.Next() { count++ }
	if err := locked.Err(); err != nil { locked.Close(); return nil,err }
	locked.Close()
	if count != 2 { return nil,ErrGymConflict }
	_, err = tx.Exec(ctx, `INSERT INTO user_gyms(user_id,gym_id,notes,created_at)
		SELECT user_id,$2,notes,created_at FROM user_gyms WHERE gym_id=$1
		ON CONFLICT(user_id,gym_id) DO UPDATE SET notes=concat_ws(E'\n',NULLIF(user_gyms.notes,''),NULLIF(EXCLUDED.notes,''))`, fromID,intoID)
	if err != nil { return nil,err }
	if _,err = tx.Exec(ctx,`DELETE FROM user_gyms WHERE gym_id=$1`,fromID); err != nil { return nil,err }
	if _,err = tx.Exec(ctx,`UPDATE workout_logs SET gym_id=$2 WHERE gym_id=$1`,fromID,intoID); err != nil { return nil,err }
	if _,err = tx.Exec(ctx,`INSERT INTO gym_inventory(gym_id,kind,item_id,status,submitted_by,reviewed_by,created_at)
		SELECT $2,kind,item_id,status,submitted_by,reviewed_by,created_at FROM gym_inventory WHERE gym_id=$1
		ON CONFLICT(gym_id,kind,item_id) DO UPDATE SET
			status=EXCLUDED.status,submitted_by=EXCLUDED.submitted_by,reviewed_by=EXCLUDED.reviewed_by
		WHERE EXCLUDED.status='approved' AND gym_inventory.status<>'approved'`,fromID,intoID); err != nil { return nil,err }
	if _,err = tx.Exec(ctx,`DELETE FROM gyms WHERE id=$1`,fromID); err != nil { return nil,err }
	var g Gym
	if err := scanGym(tx.QueryRow(ctx,`SELECT g.id,g.name,g.address,g.city,g.region,g.country,g.latitude,g.longitude,g.website,g.catalog_status,g.catalog_note,g.created_by,''::text,NULL::text,g.created_at,g.updated_at FROM gyms g WHERE id=$1`,intoID),&g); err != nil { return nil,err }
	if err := tx.Commit(ctx); err != nil { return nil,err }
	return &g,nil
}

func (s *GymStore) AdminDelete(ctx context.Context, id string) error {
	var referenced bool
	if err := s.pool.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM user_gyms WHERE gym_id=$1) OR EXISTS(SELECT 1 FROM workout_logs WHERE gym_id=$1)`,id).Scan(&referenced); err != nil { return err }
	if referenced { return ErrGymConflict }
	result,err := s.pool.Exec(ctx,`DELETE FROM gyms WHERE id=$1`,id)
	if err != nil { return err }
	if result.RowsAffected()==0 { return pgx.ErrNoRows }
	return nil
}
