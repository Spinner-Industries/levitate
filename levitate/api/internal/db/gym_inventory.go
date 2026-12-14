package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

var ErrInventoryInvalidKind = errors.New("invalid inventory kind")
var ErrInventoryInvalidItem = errors.New("invalid inventory item")
var ErrInventoryNotMember = errors.New("user is not a gym member")

type GymInventoryItem struct {
	ID              string  `json:"id"`
	GymID           string  `json:"gym_id,omitempty"`
	GymName         string  `json:"gym_name,omitempty"`
	Kind            string  `json:"kind"`
	ItemID          string  `json:"item_id"`
	Name            string  `json:"name"`
	Status          string  `json:"status"`
	SubmittedBy     *string `json:"submitted_by,omitempty"`
	SubmittedByName *string `json:"submitted_by_name,omitempty"`
	ReviewedBy      *string `json:"reviewed_by,omitempty"`
}

type GymInventory struct {
	MachineTypes []GymInventoryItem `json:"machine_types"`
	BandTypes    []GymInventoryItem `json:"band_types"`
	Equipment    []GymInventoryItem `json:"equipment"`
}

type GymInventoryStore struct{ pool querier }

func NewGymInventoryStore(pool querier) *GymInventoryStore {
	return &GymInventoryStore{pool: pool}
}

func inventoryTable(kind string) (string, error) {
	switch kind {
	case "machine_type":
		return "machine_types", nil
	case "band_type":
		return "band_types", nil
	case "equipment":
		return "equipment", nil
	default:
		return "", ErrInventoryInvalidKind
	}
}

func inventoryNameSQL(alias, kind string) string {
	switch kind {
	case "machine_type":
		return "concat_ws(' ', " + alias + ".brand, " + alias + ".name)"
	case "band_type":
		return "concat_ws(' ', " + alias + ".company, " + alias + ".color, " + alias + ".resistance_level)"
	default:
		return alias + ".name"
	}
}

func validateInventoryItem(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, kind, itemID string) error {
	table, err := inventoryTable(kind)
	if err != nil {
		return err
	}
	var exists bool
	if err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM `+table+` WHERE id=$1)`, itemID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrInventoryInvalidItem
	}
	return nil
}

func scanInventory(row pgx.Row, item *GymInventoryItem) error {
	return row.Scan(&item.ID, &item.GymID, &item.GymName, &item.Kind, &item.ItemID, &item.Name, &item.Status, &item.SubmittedBy, &item.ReviewedBy)
}

func (s *GymInventoryStore) Suggest(ctx context.Context, gymID, userID, kind, itemID string) (*GymInventoryItem, bool, error) {
	if err := validateInventoryItem(ctx, s.pool, kind, itemID); err != nil {
		return nil, false, err
	}
	var member bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_gyms WHERE gym_id=$1 AND user_id=$2)`, gymID, userID).Scan(&member); err != nil {
		return nil, false, err
	}
	if !member {
		return nil, false, ErrInventoryNotMember
	}
	table, _ := inventoryTable(kind)
	nameSQL := inventoryNameSQL("i", kind)
	var item GymInventoryItem
	var created bool
	row := s.pool.QueryRow(ctx, `WITH inserted AS (
		INSERT INTO gym_inventory(gym_id,kind,item_id,submitted_by) VALUES($1,$2,$3,$4)
		ON CONFLICT(gym_id,kind,item_id) DO NOTHING RETURNING *,true AS created
	), chosen AS (
		SELECT id,gym_id,kind,item_id,status,submitted_by,reviewed_by,created FROM inserted
		UNION ALL SELECT id,gym_id,kind,item_id,status,submitted_by,reviewed_by,false FROM gym_inventory
		WHERE gym_id=$1 AND kind=$2 AND item_id=$3 AND NOT EXISTS(SELECT 1 FROM inserted)
	) SELECT c.id,c.gym_id,g.name,c.kind,c.item_id,`+nameSQL+`,c.status,c.submitted_by,c.reviewed_by,c.created
	FROM chosen c JOIN gyms g ON g.id=c.gym_id JOIN `+table+` i ON i.id=c.item_id`, gymID, kind, itemID, userID)
	if err := row.Scan(&item.ID, &item.GymID, &item.GymName, &item.Kind, &item.ItemID, &item.Name, &item.Status, &item.SubmittedBy, &item.ReviewedBy, &created); err != nil {
		return nil, false, err
	}
	return &item, created, nil
}

func (s *GymInventoryStore) ListForGym(ctx context.Context, gymID, userID string) (GymInventory, error) {
	var visible bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM gyms WHERE id=$1 AND (catalog_status='approved' OR created_by=$2
		OR EXISTS(SELECT 1 FROM user_profiles WHERE id=$2 AND role='admin')))`, gymID, userID).Scan(&visible); err != nil {
		return GymInventory{}, err
	}
	if !visible {
		return GymInventory{}, pgx.ErrNoRows
	}
	result := GymInventory{MachineTypes: []GymInventoryItem{}, BandTypes: []GymInventoryItem{}, Equipment: []GymInventoryItem{}}
	for _, kind := range []string{"machine_type", "band_type", "equipment"} {
		table, _ := inventoryTable(kind)
		rows, err := s.pool.Query(ctx, `SELECT gi.id,gi.gym_id,g.name,gi.kind,gi.item_id,`+inventoryNameSQL("i", kind)+`,gi.status,gi.submitted_by,gi.reviewed_by
			FROM gym_inventory gi JOIN gyms g ON g.id=gi.gym_id JOIN `+table+` i ON i.id=gi.item_id
			WHERE gi.gym_id=$1 AND (gi.status='approved' OR (gi.status='pending' AND gi.submitted_by=$2)) ORDER BY 6`, gymID, userID)
		if err != nil {
			return result, err
		}
		// Non-nil so an empty kind encodes as [] rather than null; the app
		// decodes these as non-optional arrays.
		items := []GymInventoryItem{}
		for rows.Next() {
			var item GymInventoryItem
			if err := rows.Scan(&item.ID, &item.GymID, &item.GymName, &item.Kind, &item.ItemID, &item.Name, &item.Status, &item.SubmittedBy, &item.ReviewedBy); err != nil {
				rows.Close()
				return result, err
			}
			items = append(items, item)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return result, err
		}
		rows.Close()
		switch kind {
		case "machine_type":
			result.MachineTypes = items
		case "band_type":
			result.BandTypes = items
		case "equipment":
			result.Equipment = items
		}
	}
	return result, nil
}

func (s *GymInventoryStore) ListAdmin(ctx context.Context, status string) ([]GymInventoryItem, error) {
	var out []GymInventoryItem
	for _, kind := range []string{"machine_type", "band_type", "equipment"} {
		table, _ := inventoryTable(kind)
		rows, err := s.pool.Query(ctx, `SELECT gi.id,gi.gym_id,g.name,gi.kind,gi.item_id,`+inventoryNameSQL("i", kind)+`,gi.status,gi.submitted_by,up.name,gi.reviewed_by
			FROM gym_inventory gi JOIN gyms g ON g.id=gi.gym_id JOIN `+table+` i ON i.id=gi.item_id LEFT JOIN user_profiles up ON up.id=gi.submitted_by
			WHERE ($1='' OR gi.status=$1) ORDER BY gi.created_at`, status)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var item GymInventoryItem
			if err := rows.Scan(&item.ID, &item.GymID, &item.GymName, &item.Kind, &item.ItemID, &item.Name, &item.Status, &item.SubmittedBy, &item.SubmittedByName, &item.ReviewedBy); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, item)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	if out == nil {
		out = []GymInventoryItem{}
	}
	return out, nil
}

func (s *GymInventoryStore) Review(ctx context.Context, id, reviewerID, status string) (*GymInventoryItem, error) {
	var kind string
	if err := s.pool.QueryRow(ctx, `SELECT kind FROM gym_inventory WHERE id=$1`, id).Scan(&kind); err != nil {
		return nil, err
	}
	table, _ := inventoryTable(kind)
	var item GymInventoryItem
	err := scanInventory(s.pool.QueryRow(ctx, `UPDATE gym_inventory gi SET status=$2,reviewed_by=$3 FROM gyms g, `+table+` i
		WHERE gi.id=$1 AND g.id=gi.gym_id AND i.id=gi.item_id
		RETURNING gi.id,gi.gym_id,g.name,gi.kind,gi.item_id,`+inventoryNameSQL("i", kind)+`,gi.status,gi.submitted_by,gi.reviewed_by`, id, status, reviewerID), &item)
	return &item, err
}

func (s *GymInventoryStore) ReplaceApproved(ctx context.Context, gymID, reviewerID string, items map[string][]string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM gyms WHERE id=$1)`, gymID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return pgx.ErrNoRows
	}
	for kind, ids := range items {
		for _, id := range ids {
			if err := validateInventoryItem(ctx, tx, kind, id); err != nil {
				return err
			}
		}
	}
	if _, err = tx.Exec(ctx, `DELETE FROM gym_inventory WHERE gym_id=$1 AND status='approved'`, gymID); err != nil {
		return err
	}
	for kind, ids := range items {
		for _, id := range ids {
			if _, err = tx.Exec(ctx, `INSERT INTO gym_inventory(gym_id,kind,item_id,status,reviewed_by) VALUES($1,$2,$3,'approved',$4)
		ON CONFLICT(gym_id,kind,item_id) DO UPDATE SET status='approved',reviewed_by=EXCLUDED.reviewed_by`, gymID, kind, id, reviewerID); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}
