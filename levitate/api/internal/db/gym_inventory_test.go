package db_test

import (
	"context"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func TestGymInventoryStore_SuggestListAndReplace(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	userID := testutil.User(t, tx)
	var gymID, itemID string
	if err := tx.QueryRow(ctx, `INSERT INTO gyms(name,catalog_status) VALUES('Store Gym','approved') RETURNING id`).Scan(&gymID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_gyms(user_id,gym_id) VALUES($1,$2)`, userID, gymID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO equipment(name,sort_order) VALUES('Store Item',998) RETURNING id`).Scan(&itemID); err != nil {
		t.Fatal(err)
	}
	store := db.NewGymInventoryStore(tx)
	created, wasCreated, err := store.Suggest(ctx, gymID, userID, "equipment", itemID)
	if err != nil || !wasCreated || created.Status != "pending" {
		t.Fatalf("suggest=%#v created=%v err=%v", created, wasCreated, err)
	}
	items, err := store.ListForGym(ctx, gymID, userID)
	if err != nil || len(items.Equipment) != 1 {
		t.Fatalf("list=%#v err=%v", items, err)
	}
	if err := store.ReplaceApproved(ctx, gymID, userID, map[string][]string{"equipment": {itemID}}); err != nil {
		t.Fatal(err)
	}
	pending, err := store.ListAdmin(ctx, "pending")
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending=%#v err=%v", pending, err)
	}
}

func TestGymInventory_CatalogItemDeletesRemoveRows(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "gym_inventory", "user_gyms", "gyms", "equipment", "band_types", "machine_types", "users")
	ctx := context.Background()
	var gymID, machineID, bandID, equipmentID string
	if err := pool.QueryRow(ctx, `INSERT INTO gyms(name,catalog_status) VALUES('Delete Gym','approved') RETURNING id`).Scan(&gymID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO machine_types(name) VALUES('Delete Machine') RETURNING id`).Scan(&machineID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO band_types(company,color,resistance_level) VALUES('Delete','blue','light') RETURNING id`).Scan(&bandID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO equipment(name,sort_order) VALUES('Delete Equipment',997) RETURNING id`).Scan(&equipmentID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO gym_inventory(gym_id,kind,item_id,status) VALUES
		($1,'machine_type',$2,'approved'),($1,'band_type',$3,'approved'),($1,'equipment',$4,'approved')`, gymID, machineID, bandID, equipmentID); err != nil {
		t.Fatal(err)
	}
	if err := db.NewMachineTypeStore(pool).AdminDelete(ctx, machineID); err != nil {
		t.Fatal(err)
	}
	if err := db.NewBandTypeStore(pool).AdminDelete(ctx, bandID); err != nil {
		t.Fatal(err)
	}
	if err := db.NewReferenceListStore(pool).Delete(ctx, db.ReferenceLists["equipment"], equipmentID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM gym_inventory WHERE gym_id=$1`, gymID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("inventory rows after deletes=%d", count)
	}
}
