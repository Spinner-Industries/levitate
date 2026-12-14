package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// CatalogSubmissions holds all pending catalog items grouped by type.
type CatalogSubmissions struct {
	Movements    []Movement    `json:"movements"`
	BandTypes    []BandType    `json:"band_types"`
	MachineTypes []MachineType `json:"machine_types"`
	Gyms         []Gym         `json:"gyms"`
	GymInventory int           `json:"gym_inventory"`
}

type AdminStore struct {
	pool *pgxpool.Pool
}

func NewAdminStore(pool *pgxpool.Pool) *AdminStore {
	return &AdminStore{pool: pool}
}

// ListCatalogSubmissions returns all pending items across movements, band_types, and machine_types.
func (s *AdminStore) ListCatalogSubmissions(ctx context.Context) (CatalogSubmissions, error) {
	var result CatalogSubmissions

	// Movements
	mRows, err := s.pool.Query(ctx,
		movementSelect+` WHERE m.catalog_status = 'pending' ORDER BY m.created_at`,
	)
	if err != nil {
		return result, err
	}
	for mRows.Next() {
		var m Movement
		if err := scanMovement(ctx, mRows, &m); err != nil {
			mRows.Close()
			return result, err
		}
		result.Movements = append(result.Movements, m)
	}
	if err := mRows.Err(); err != nil {
		mRows.Close()
		return result, err
	}
	mRows.Close()

	// Band types
	bRows, err := s.pool.Query(ctx,
		`SELECT `+bandTypeCols+` FROM band_types WHERE catalog_status='pending' ORDER BY created_at`,
	)
	if err != nil {
		return result, err
	}
	for bRows.Next() {
		var b BandType
		if err := scanBandType(bRows, &b); err != nil {
			bRows.Close()
			return result, err
		}
		result.BandTypes = append(result.BandTypes, b)
	}
	if err := bRows.Err(); err != nil {
		bRows.Close()
		return result, err
	}
	bRows.Close()

	// Machine types
	tRows, err := s.pool.Query(ctx,
		`SELECT `+machineTypeCols+` FROM machine_types WHERE catalog_status='pending' ORDER BY created_at`,
	)
	if err != nil {
		return result, err
	}
	for tRows.Next() {
		var m MachineType
		if err := scanMachineType(tRows, &m); err != nil {
			tRows.Close()
			return result, err
		}
		result.MachineTypes = append(result.MachineTypes, m)
	}
	if err := tRows.Err(); err != nil {
		tRows.Close()
		return result, err
	}
	tRows.Close()

	gRows, err := s.pool.Query(ctx, `SELECT id,name,address,city,region,country,latitude,longitude,website,catalog_status,catalog_note,created_by,
		COALESCE(created_by::text,''),NULL::text,created_at,updated_at FROM gyms WHERE catalog_status='pending' ORDER BY created_at`)
	if err != nil {
		return result, err
	}
	for gRows.Next() {
		var g Gym
		if err := scanGym(gRows, &g); err != nil {
			gRows.Close()
			return result, err
		}
		result.Gyms = append(result.Gyms, g)
	}
	if err := gRows.Err(); err != nil {
		gRows.Close()
		return result, err
	}
	gRows.Close()

	if err := s.pool.QueryRow(ctx, `SELECT count(*)::int FROM gym_inventory WHERE status='pending'`).Scan(&result.GymInventory); err != nil {
		return result, err
	}

	if result.Movements == nil {
		result.Movements = []Movement{}
	}
	if result.BandTypes == nil {
		result.BandTypes = []BandType{}
	}
	if result.MachineTypes == nil {
		result.MachineTypes = []MachineType{}
	}
	if result.Gyms == nil {
		result.Gyms = []Gym{}
	}

	return result, nil
}
