package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BandType ----------------------------------------------------------------------

type BandType struct {
	ID              string    `json:"id"`
	Company         string    `json:"company"`
	Color           string    `json:"color"`
	ResistanceLevel string    `json:"resistance_level"`
	SwatchHex       *string   `json:"swatch_hex"`
	IsCustom        bool      `json:"is_custom"`
	CatalogStatus   string    `json:"catalog_status"`
	CatalogNote     *string   `json:"catalog_note"`
	CreatedBy       *string   `json:"created_by"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type BandTypeStore struct {
	pool *pgxpool.Pool
}

func NewBandTypeStore(pool *pgxpool.Pool) *BandTypeStore {
	return &BandTypeStore{pool: pool}
}

const bandTypeCols = `id, company, color, resistance_level, swatch_hex,
	is_custom, catalog_status, catalog_note, created_by, created_at, updated_at`

func scanBandType(row interface{ Scan(...any) error }, b *BandType) error {
	return row.Scan(
		&b.ID, &b.Company, &b.Color, &b.ResistanceLevel, &b.SwatchHex,
		&b.IsCustom, &b.CatalogStatus, &b.CatalogNote, &b.CreatedBy,
		&b.CreatedAt, &b.UpdatedAt,
	)
}

// ListApproved returns admin-created band types visible to all users.
func (s *BandTypeStore) ListApproved(ctx context.Context) ([]BandType, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+bandTypeCols+` FROM band_types WHERE catalog_status='approved' AND NOT is_custom ORDER BY company, resistance_level`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectBandTypes(rows)
}

// ListMine returns custom band types created by the given user.
func (s *BandTypeStore) ListMine(ctx context.Context, userID string) ([]BandType, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+bandTypeCols+` FROM band_types WHERE created_by=$1 AND is_custom ORDER BY company, resistance_level`,
		userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectBandTypes(rows)
}

func collectBandTypes(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close()
}) ([]BandType, error) {
	defer rows.Close()
	var out []BandType
	for rows.Next() {
		var b BandType
		if err := scanBandType(rows, &b); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// ListPending returns band types awaiting catalog review.
func (s *BandTypeStore) ListPending(ctx context.Context) ([]BandType, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+bandTypeCols+` FROM band_types WHERE catalog_status='pending' ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out, err := collectBandTypes(rows)
	if out == nil {
		out = []BandType{}
	}
	return out, err
}

func (s *BandTypeStore) AdminCreate(ctx context.Context, company, color, resistanceLevel string, swatchHex *string) (*BandType, error) {
	var b BandType
	row := s.pool.QueryRow(ctx,
		`INSERT INTO band_types (company, color, resistance_level, swatch_hex, catalog_status)
		 VALUES ($1, $2, $3, $4, 'approved')
		 RETURNING `+bandTypeCols,
		company, color, resistanceLevel, swatchHex)
	if err := scanBandType(row, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

func (s *BandTypeStore) AdminUpdate(ctx context.Context, id, company, color, resistanceLevel string, swatchHex *string) (*BandType, error) {
	var b BandType
	row := s.pool.QueryRow(ctx,
		`UPDATE band_types
		 SET company=$2, color=$3, resistance_level=$4, swatch_hex=$5, updated_at=NOW()
		 WHERE id=$1
		 RETURNING `+bandTypeCols,
		id, company, color, resistanceLevel, swatchHex)
	if err := scanBandType(row, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

func (s *BandTypeStore) AdminDelete(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `WITH inventory AS (DELETE FROM gym_inventory WHERE kind='band_type' AND item_id=$1)
		DELETE FROM band_types WHERE id=$1`, id)
	return err
}

func (s *BandTypeStore) MyCreate(ctx context.Context, userID, company, color, resistanceLevel string, swatchHex *string) (*BandType, error) {
	var b BandType
	row := s.pool.QueryRow(ctx,
		`INSERT INTO band_types (company, color, resistance_level, swatch_hex, is_custom, catalog_status, created_by)
		 VALUES ($1, $2, $3, $4, TRUE, 'private', $5)
		 RETURNING `+bandTypeCols,
		company, color, resistanceLevel, swatchHex, userID)
	if err := scanBandType(row, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

func (s *BandTypeStore) MyUpdate(ctx context.Context, id, userID, company, color, resistanceLevel string, swatchHex *string) (*BandType, error) {
	var b BandType
	row := s.pool.QueryRow(ctx,
		`UPDATE band_types
		 SET company=$3, color=$4, resistance_level=$5, swatch_hex=$6, updated_at=NOW()
		 WHERE id=$1 AND created_by=$2
		 RETURNING `+bandTypeCols,
		id, userID, company, color, resistanceLevel, swatchHex)
	if err := scanBandType(row, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

// AdminApprove promotes a pending band type to the approved catalog.
func (s *BandTypeStore) AdminApprove(ctx context.Context, id string) (*BandType, error) {
	_, err := s.pool.Exec(ctx,
		`UPDATE band_types
		 SET catalog_status='approved', is_custom=false, catalog_note=NULL, updated_at=now()
		 WHERE id=$1`,
		id,
	)
	if err != nil {
		return nil, err
	}
	var b BandType
	row := s.pool.QueryRow(ctx, `SELECT `+bandTypeCols+` FROM band_types WHERE id=$1`, id)
	if err := scanBandType(row, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

// AdminReject rejects a pending band type with a note.
func (s *BandTypeStore) AdminReject(ctx context.Context, id, note string) (*BandType, error) {
	_, err := s.pool.Exec(ctx,
		`UPDATE band_types
		 SET catalog_status='rejected', catalog_note=$2, updated_at=now()
		 WHERE id=$1`,
		id, note,
	)
	if err != nil {
		return nil, err
	}
	var b BandType
	row := s.pool.QueryRow(ctx, `SELECT `+bandTypeCols+` FROM band_types WHERE id=$1`, id)
	if err := scanBandType(row, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

func (s *BandTypeStore) MyDelete(ctx context.Context, id, userID string) error {
	tag, err := s.pool.Exec(ctx, `WITH inventory AS (
		DELETE FROM gym_inventory WHERE kind='band_type' AND item_id IN (SELECT id FROM band_types WHERE id=$1 AND created_by=$2)
	) DELETE FROM band_types WHERE id=$1 AND created_by=$2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// Approve sets a band type's catalog_status to 'approved' and clears is_custom.
func (s *BandTypeStore) Approve(ctx context.Context, id string) (*BandType, error) {
	var b BandType
	row := s.pool.QueryRow(ctx,
		`UPDATE band_types SET is_custom=false, catalog_status='approved', catalog_note=NULL, updated_at=NOW()
		 WHERE id=$1 RETURNING `+bandTypeCols,
		id)
	if err := scanBandType(row, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

// Reject sets a band type's catalog_status to 'rejected' and stores the admin note.
func (s *BandTypeStore) Reject(ctx context.Context, id, note string) (*BandType, error) {
	var b BandType
	row := s.pool.QueryRow(ctx,
		`UPDATE band_types SET catalog_status='rejected', catalog_note=$2, updated_at=NOW()
		 WHERE id=$1 RETURNING `+bandTypeCols,
		id, note)
	if err := scanBandType(row, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

// MySubmit sets catalog_status to 'pending' for a band type owned by userID.
func (s *BandTypeStore) MySubmit(ctx context.Context, id, userID string) (*BandType, error) {
	_, err := s.pool.Exec(ctx,
		`UPDATE band_types SET catalog_status='pending', updated_at=now()
		 WHERE id=$1 AND created_by=$2 AND is_custom=true AND catalog_status IN ('private','rejected')`,
		id, userID,
	)
	if err != nil {
		return nil, err
	}
	var b BandType
	// Read back the caller's own row only: the update above is scoped to it,
	// and another user's private item must read as not found.
	row := s.pool.QueryRow(ctx, `SELECT `+bandTypeCols+` FROM band_types WHERE id=$1 AND created_by=$2`, id, userID)
	if err := scanBandType(row, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

// ListCatalog returns all non-custom band types for admin review.
func (s *BandTypeStore) ListCatalog(ctx context.Context) ([]BandType, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+bandTypeCols+` FROM band_types WHERE is_custom = false ORDER BY company, resistance_level`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectBandTypes(rows)
}

// SoftDelete sets is_custom=true on a band type, removing it from the public catalog.
func (s *BandTypeStore) SoftDelete(ctx context.Context, id string) (*BandType, error) {
	_, err := s.pool.Exec(ctx, `UPDATE band_types SET is_custom=true WHERE id=$1`, id)
	if err != nil {
		return nil, err
	}
	var b BandType
	row := s.pool.QueryRow(ctx, `SELECT `+bandTypeCols+` FROM band_types WHERE id=$1`, id)
	if err := scanBandType(row, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

// MachineType -------------------------------------------------------------------

type MachineType struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Brand             *string   `json:"brand"`
	BaseWeightKg      *int      `json:"base_weight_kg"`
	ImageURL          *string   `json:"image_url"`
	Notes             *string   `json:"notes"`
	ProductURL        *string   `json:"product_url"` // manufacturer page: a link out, not media, so no media review; admin-set only
	MachineCategory   *string   `json:"machine_category"`
	WeightStackKg     *int      `json:"weight_stack_kg"`
	MinWeightKg       *int      `json:"min_weight_kg"`
	MaxWeightKg       *int      `json:"max_weight_kg"`
	WeightIncrementKg *float64  `json:"weight_increment_kg"`
	IsCustom          bool      `json:"is_custom"`
	CatalogStatus     string    `json:"catalog_status"`
	CatalogNote       *string   `json:"catalog_note"`
	CreatedBy         *string   `json:"created_by"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type MachineTypeStore struct {
	pool *pgxpool.Pool
}

func NewMachineTypeStore(pool *pgxpool.Pool) *MachineTypeStore {
	return &MachineTypeStore{pool: pool}
}

const machineTypeCols = `id, name, brand, base_weight_kg, CASE WHEN media_verified('machine_type', id, 'image', convert_to(image_url, 'UTF8')) THEN image_url END, notes, product_url,
	machine_category, weight_stack_kg, min_weight_kg, max_weight_kg, weight_increment_kg,
	is_custom, catalog_status, catalog_note, created_by, created_at, updated_at`

const adminMachineTypeCols = `id, name, brand, base_weight_kg, image_url, notes, product_url,
	machine_category, weight_stack_kg, min_weight_kg, max_weight_kg, weight_increment_kg,
	is_custom, catalog_status, catalog_note, created_by, created_at, updated_at`

func scanMachineType(row interface{ Scan(...any) error }, m *MachineType) error {
	return row.Scan(
		&m.ID, &m.Name, &m.Brand, &m.BaseWeightKg, &m.ImageURL, &m.Notes, &m.ProductURL,
		&m.MachineCategory, &m.WeightStackKg, &m.MinWeightKg, &m.MaxWeightKg, &m.WeightIncrementKg,
		&m.IsCustom, &m.CatalogStatus, &m.CatalogNote, &m.CreatedBy,
		&m.CreatedAt, &m.UpdatedAt,
	)
}

func (s *MachineTypeStore) ListApproved(ctx context.Context) ([]MachineType, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+machineTypeCols+` FROM machine_types WHERE catalog_status='approved' AND NOT is_custom ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectMachineTypes(rows)
}

func (s *MachineTypeStore) ListMine(ctx context.Context, userID string) ([]MachineType, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+machineTypeCols+` FROM machine_types WHERE created_by=$1 AND is_custom ORDER BY name`,
		userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectMachineTypes(rows)
}

func collectMachineTypes(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close()
}) ([]MachineType, error) {
	defer rows.Close()
	var out []MachineType
	for rows.Next() {
		var m MachineType
		if err := scanMachineType(rows, &m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListPending returns machine types awaiting catalog review.
func (s *MachineTypeStore) ListPending(ctx context.Context) ([]MachineType, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+adminMachineTypeCols+` FROM machine_types WHERE catalog_status='pending' ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out, err := collectMachineTypes(rows)
	if out == nil {
		out = []MachineType{}
	}
	return out, err
}

func (s *MachineTypeStore) AdminCreate(ctx context.Context, name string, brand *string, baseWeightKg *int, imageURL, notes, machineCategory *string, weightStackKg, minWeightKg, maxWeightKg *int, weightIncrementKg *float64, productURL *string) (*MachineType, error) {
	var m MachineType
	row := s.pool.QueryRow(ctx,
		`INSERT INTO machine_types (name, brand, base_weight_kg, image_url, notes, machine_category, weight_stack_kg, min_weight_kg, max_weight_kg, weight_increment_kg, product_url, catalog_status)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11, ''), 'approved')
		 RETURNING `+adminMachineTypeCols,
		name, brand, baseWeightKg, imageURL, notes, machineCategory, weightStackKg, minWeightKg, maxWeightKg, weightIncrementKg, productURL)
	if err := scanMachineType(row, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// AdminUpdate replaces the machine's fields. productURL is the exception: nil
// keeps the stored link (so a client that predates the field can't wipe it)
// and "" clears it.
func (s *MachineTypeStore) AdminUpdate(ctx context.Context, id, name string, brand *string, baseWeightKg *int, imageURL, notes, machineCategory *string, weightStackKg, minWeightKg, maxWeightKg *int, weightIncrementKg *float64, productURL *string) (*MachineType, error) {
	var m MachineType
	row := s.pool.QueryRow(ctx,
		`UPDATE machine_types
		 SET name=$2, brand=$3, base_weight_kg=$4, image_url=$5, notes=$6,
		     machine_category=$7, weight_stack_kg=$8, min_weight_kg=$9, max_weight_kg=$10, weight_increment_kg=$11,
		     product_url=CASE WHEN $12::text IS NULL THEN product_url ELSE NULLIF($12::text, '') END,
		     updated_at=NOW()
		 WHERE id=$1
		 RETURNING `+adminMachineTypeCols,
		id, name, brand, baseWeightKg, imageURL, notes, machineCategory, weightStackKg, minWeightKg, maxWeightKg, weightIncrementKg, productURL)
	if err := scanMachineType(row, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *MachineTypeStore) AdminDelete(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `WITH inventory AS (DELETE FROM gym_inventory WHERE kind='machine_type' AND item_id=$1)
		DELETE FROM machine_types WHERE id=$1`, id)
	return err
}

func (s *MachineTypeStore) MyCreate(ctx context.Context, userID, name string, brand *string, baseWeightKg *int, imageURL, notes, machineCategory *string, weightStackKg, minWeightKg, maxWeightKg *int, weightIncrementKg *float64) (*MachineType, error) {
	var m MachineType
	row := s.pool.QueryRow(ctx,
		`INSERT INTO machine_types (name, brand, base_weight_kg, image_url, notes, machine_category, weight_stack_kg, min_weight_kg, max_weight_kg, weight_increment_kg, is_custom, catalog_status, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, TRUE, 'private', $11)
		 RETURNING `+machineTypeCols,
		name, brand, baseWeightKg, imageURL, notes, machineCategory, weightStackKg, minWeightKg, maxWeightKg, weightIncrementKg, userID)
	if err := scanMachineType(row, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *MachineTypeStore) MyUpdate(ctx context.Context, id, userID, name string, brand *string, baseWeightKg *int, imageURL, notes, machineCategory *string, weightStackKg, minWeightKg, maxWeightKg *int, weightIncrementKg *float64) (*MachineType, error) {
	var m MachineType
	row := s.pool.QueryRow(ctx,
		`UPDATE machine_types
		 SET name=$3, brand=$4, base_weight_kg=$5, image_url=$6, notes=$7,
		     machine_category=$8, weight_stack_kg=$9, min_weight_kg=$10, max_weight_kg=$11, weight_increment_kg=$12,
		     updated_at=NOW()
		 WHERE id=$1 AND created_by=$2
		 RETURNING `+machineTypeCols,
		id, userID, name, brand, baseWeightKg, imageURL, notes, machineCategory, weightStackKg, minWeightKg, maxWeightKg, weightIncrementKg)
	if err := scanMachineType(row, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// AdminApprove promotes a pending machine type to the approved catalog.
func (s *MachineTypeStore) AdminApprove(ctx context.Context, id string) (*MachineType, error) {
	_, err := s.pool.Exec(ctx,
		`UPDATE machine_types
		 SET catalog_status='approved', is_custom=false, catalog_note=NULL, updated_at=now()
		 WHERE id=$1`,
		id,
	)
	if err != nil {
		return nil, err
	}
	return s.AdminGetByID(ctx, id)
}

// AdminReject rejects a pending machine type with a note.
func (s *MachineTypeStore) AdminReject(ctx context.Context, id, note string) (*MachineType, error) {
	_, err := s.pool.Exec(ctx,
		`UPDATE machine_types
		 SET catalog_status='rejected', catalog_note=$2, updated_at=now()
		 WHERE id=$1`,
		id, note,
	)
	if err != nil {
		return nil, err
	}
	return s.AdminGetByID(ctx, id)
}

func (s *MachineTypeStore) MyDelete(ctx context.Context, id, userID string) error {
	_, err := s.pool.Exec(ctx, `WITH inventory AS (
		DELETE FROM gym_inventory WHERE kind='machine_type' AND item_id IN (SELECT id FROM machine_types WHERE id=$1 AND created_by=$2)
	) DELETE FROM machine_types WHERE id=$1 AND created_by=$2`, id, userID)
	return err
}

// ListCatalog returns all non-custom machine types for admin review.
func (s *MachineTypeStore) ListCatalog(ctx context.Context) ([]MachineType, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+adminMachineTypeCols+` FROM machine_types WHERE is_custom = false ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectMachineTypes(rows)
}

// SoftDelete sets is_custom=true on a machine type, removing it from the public catalog.
func (s *MachineTypeStore) SoftDelete(ctx context.Context, id string) (*MachineType, error) {
	_, err := s.pool.Exec(ctx, `UPDATE machine_types SET is_custom=true WHERE id=$1`, id)
	if err != nil {
		return nil, err
	}
	return s.AdminGetByID(ctx, id)
}

// AdminGetByID preserves raw media for admin workflows. Ordinary reads use
// machineTypeCols so unverified media remains hidden.
func (s *MachineTypeStore) AdminGetByID(ctx context.Context, id string) (*MachineType, error) {
	var m MachineType
	row := s.pool.QueryRow(ctx, `SELECT `+adminMachineTypeCols+` FROM machine_types WHERE id=$1`, id)
	if err := scanMachineType(row, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// MySubmit sets catalog_status to 'pending' for a machine type owned by userID.
func (s *MachineTypeStore) MySubmit(ctx context.Context, id, userID string) (*MachineType, error) {
	_, err := s.pool.Exec(ctx,
		`UPDATE machine_types SET catalog_status='pending', updated_at=now()
		 WHERE id=$1 AND created_by=$2 AND is_custom=true AND catalog_status IN ('private','rejected')`,
		id, userID,
	)
	if err != nil {
		return nil, err
	}
	var m MachineType
	// Read back the caller's own row only: the update above is scoped to it,
	// and another user's private item must read as not found.
	row := s.pool.QueryRow(ctx, `SELECT `+machineTypeCols+` FROM machine_types WHERE id=$1 AND created_by=$2`, id, userID)
	if err := scanMachineType(row, &m); err != nil {
		return nil, err
	}
	return &m, nil
}
