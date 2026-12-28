package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ResistanceType ----------------------------------------------------------------

type ResistanceType struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Label     string `json:"label"`
	SortOrder int    `json:"sort_order"`
	IsActive  bool   `json:"is_active"`
}

type ResistanceTypeStore struct {
	pool *pgxpool.Pool
}

func NewResistanceTypeStore(pool *pgxpool.Pool) *ResistanceTypeStore {
	return &ResistanceTypeStore{pool: pool}
}

const resistanceTypeCols = `id, name, label, sort_order, is_active`

func scanResistanceType(row interface{ Scan(...any) error }, rt *ResistanceType) error {
	return row.Scan(&rt.ID, &rt.Name, &rt.Label, &rt.SortOrder, &rt.IsActive)
}

func (s *ResistanceTypeStore) List(ctx context.Context) ([]ResistanceType, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+resistanceTypeCols+` FROM resistance_types ORDER BY sort_order, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ResistanceType
	for rows.Next() {
		var rt ResistanceType
		if err := scanResistanceType(rows, &rt); err != nil {
			return nil, err
		}
		out = append(out, rt)
	}
	return out, rows.Err()
}

func (s *ResistanceTypeStore) Create(ctx context.Context, name, label string, sortOrder int) (*ResistanceType, error) {
	var rt ResistanceType
	row := s.pool.QueryRow(ctx,
		`INSERT INTO resistance_types (name, label, sort_order)
		 VALUES ($1, $2, $3)
		 RETURNING `+resistanceTypeCols,
		name, label, sortOrder)
	if err := scanResistanceType(row, &rt); err != nil {
		return nil, err
	}
	return &rt, nil
}

func (s *ResistanceTypeStore) Update(ctx context.Context, id, name, label string, sortOrder int, isActive bool) (*ResistanceType, error) {
	var rt ResistanceType
	row := s.pool.QueryRow(ctx,
		`UPDATE resistance_types
		 SET name=$2, label=$3, sort_order=$4, is_active=$5
		 WHERE id=$1
		 RETURNING `+resistanceTypeCols,
		id, name, label, sortOrder, isActive)
	if err := scanResistanceType(row, &rt); err != nil {
		return nil, err
	}
	return &rt, nil
}

func (s *ResistanceTypeStore) Delete(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM resistance_types WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// WeightType --------------------------------------------------------------------

type WeightType struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Label     string `json:"label"`
	SortOrder int    `json:"sort_order"`
	IsActive  bool   `json:"is_active"`
}

type WeightTypeStore struct {
	pool *pgxpool.Pool
}

func NewWeightTypeStore(pool *pgxpool.Pool) *WeightTypeStore {
	return &WeightTypeStore{pool: pool}
}

const weightTypeCols = `id, name, label, sort_order, is_active`

func scanWeightType(row interface{ Scan(...any) error }, wt *WeightType) error {
	return row.Scan(&wt.ID, &wt.Name, &wt.Label, &wt.SortOrder, &wt.IsActive)
}

func (s *WeightTypeStore) List(ctx context.Context) ([]WeightType, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+weightTypeCols+` FROM weight_types ORDER BY sort_order, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WeightType
	for rows.Next() {
		var wt WeightType
		if err := scanWeightType(rows, &wt); err != nil {
			return nil, err
		}
		out = append(out, wt)
	}
	return out, rows.Err()
}

func (s *WeightTypeStore) Create(ctx context.Context, name, label string, sortOrder int) (*WeightType, error) {
	var wt WeightType
	row := s.pool.QueryRow(ctx,
		`INSERT INTO weight_types (name, label, sort_order)
		 VALUES ($1, $2, $3)
		 RETURNING `+weightTypeCols,
		name, label, sortOrder)
	if err := scanWeightType(row, &wt); err != nil {
		return nil, err
	}
	return &wt, nil
}

func (s *WeightTypeStore) Update(ctx context.Context, id, name, label string, sortOrder int, isActive bool) (*WeightType, error) {
	var wt WeightType
	row := s.pool.QueryRow(ctx,
		`UPDATE weight_types
		 SET name=$2, label=$3, sort_order=$4, is_active=$5
		 WHERE id=$1
		 RETURNING `+weightTypeCols,
		id, name, label, sortOrder, isActive)
	if err := scanWeightType(row, &wt); err != nil {
		return nil, err
	}
	return &wt, nil
}

func (s *WeightTypeStore) Delete(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM weight_types WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// Sport -------------------------------------------------------------------------

type Sport struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Label     string `json:"label"`
	SortOrder int    `json:"sort_order"`
	IsActive  bool   `json:"is_active"`
}

type SportStore struct {
	pool *pgxpool.Pool
}

func NewSportStore(pool *pgxpool.Pool) *SportStore {
	return &SportStore{pool: pool}
}

const sportCols = `id, name, label, sort_order, is_active`

func scanSport(row interface{ Scan(...any) error }, s *Sport) error {
	return row.Scan(&s.ID, &s.Name, &s.Label, &s.SortOrder, &s.IsActive)
}

func (s *SportStore) List(ctx context.Context) ([]Sport, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+sportCols+` FROM sports WHERE is_active = TRUE ORDER BY sort_order, label`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Sport
	for rows.Next() {
		var sp Sport
		if err := scanSport(rows, &sp); err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}

func (s *SportStore) LabelFor(ctx context.Context, id string) (string, error) {
	var label string
	err := s.pool.QueryRow(ctx, `SELECT label FROM sports WHERE id = $1`, id).Scan(&label)
	return label, err
}

// Equipment ---------------------------------------------------------------------

type Equipment struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
	IsActive  bool   `json:"is_active"`
}

type EquipmentStore struct {
	pool *pgxpool.Pool
}

func NewEquipmentStore(pool *pgxpool.Pool) *EquipmentStore {
	return &EquipmentStore{pool: pool}
}

const equipmentCols = `id, name, sort_order, is_active`

func scanEquipment(row interface{ Scan(...any) error }, e *Equipment) error {
	return row.Scan(&e.ID, &e.Name, &e.SortOrder, &e.IsActive)
}

func (s *EquipmentStore) List(ctx context.Context) ([]Equipment, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+equipmentCols+` FROM equipment WHERE is_active = TRUE ORDER BY sort_order, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Equipment
	for rows.Next() {
		var e Equipment
		if err := scanEquipment(rows, &e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
