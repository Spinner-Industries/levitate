package db_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestMovementStore_CreateMine_SlugFromName(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	userID := testutil.User(t, tx)

	n := time.Now().UnixNano()
	name := fmt.Sprintf("Push Up Test %d", n)
	wantSlug := fmt.Sprintf("push-up-test-%d", n)

	store := db.NewMovementStore(tx)
	m, err := store.CreateMine(ctx, userID, name, "strength", nil, "", nil, nil, nil)
	if err != nil {
		t.Fatalf("CreateMine: %v", err)
	}
	if m.Slug == nil {
		t.Fatal("CreateMine: expected non-nil slug")
	}
	if *m.Slug != wantSlug {
		t.Errorf("slug got %q, want %q", *m.Slug, wantSlug)
	}
	if !m.IsCustom {
		t.Error("expected IsCustom=true")
	}
	if m.CatalogStatus != "private" {
		t.Errorf("CatalogStatus got %q, want 'private'", m.CatalogStatus)
	}
}

func TestMovementStore_CreateMine_DuplicateNameGetsSuffix(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	userID := testutil.User(t, tx)

	n := time.Now().UnixNano()
	name := fmt.Sprintf("Bench Press %d", n)
	baseSlug := fmt.Sprintf("bench-press-%d", n)

	store := db.NewMovementStore(tx)
	m1, err := store.CreateMine(ctx, userID, name, "strength", nil, "", nil, nil, nil)
	if err != nil {
		t.Fatalf("CreateMine first: %v", err)
	}
	m2, err := store.CreateMine(ctx, userID, name, "strength", nil, "", nil, nil, nil)
	if err != nil {
		t.Fatalf("CreateMine second: %v", err)
	}

	if m1.Slug == nil || *m1.Slug != baseSlug {
		t.Errorf("first slug got %v, want %q", m1.Slug, baseSlug)
	}
	if m2.Slug == nil || *m2.Slug != baseSlug+"-2" {
		t.Errorf("second slug got %v, want %q", m2.Slug, baseSlug+"-2")
	}
}

func TestMovementStore_ListCatalog_OnlyPublic(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	adminID := testutil.User(t, tx)
	userID := testutil.User(t, tx)

	store := db.NewMovementStore(tx)

	pub, err := store.Create(ctx, adminID, fmt.Sprintf("Catalog Move %d", time.Now().UnixNano()), "strength", nil, "", nil, nil, nil, nil, "", nil)
	if err != nil {
		t.Fatalf("Create catalog movement: %v", err)
	}

	priv, err := store.CreateMine(ctx, userID, fmt.Sprintf("Custom Move %d", time.Now().UnixNano()), "strength", nil, "", nil, nil, nil)
	if err != nil {
		t.Fatalf("CreateMine custom movement: %v", err)
	}

	catalog, err := store.ListCatalog(ctx)
	if err != nil {
		t.Fatalf("ListCatalog: %v", err)
	}

	var foundPub, foundPriv bool
	for _, m := range catalog {
		if m.ID == pub.ID {
			foundPub = true
		}
		if m.ID == priv.ID {
			foundPriv = true
		}
	}
	if !foundPub {
		t.Error("ListCatalog: expected public (is_custom=false) movement to appear")
	}
	if foundPriv {
		t.Error("ListCatalog: expected custom (is_custom=true) movement to NOT appear")
	}
}

func TestMovementStore_ListMine_OnlyOwnedByUser(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	user1ID := testutil.User(t, tx)
	user2ID := testutil.User(t, tx)

	store := db.NewMovementStore(tx)
	m1, err := store.CreateMine(ctx, user1ID, fmt.Sprintf("User1 Move %d", time.Now().UnixNano()), "strength", nil, "", nil, nil, nil)
	if err != nil {
		t.Fatalf("CreateMine user1: %v", err)
	}
	_, err = store.CreateMine(ctx, user2ID, fmt.Sprintf("User2 Move %d", time.Now().UnixNano()), "strength", nil, "", nil, nil, nil)
	if err != nil {
		t.Fatalf("CreateMine user2: %v", err)
	}

	mine, err := store.ListMine(ctx, user1ID)
	if err != nil {
		t.Fatalf("ListMine: %v", err)
	}

	var foundM1 bool
	for _, m := range mine {
		if m.CreatedBy == nil || *m.CreatedBy != user1ID {
			t.Errorf("ListMine: got movement not owned by user1: id=%q owner=%v", m.ID, m.CreatedBy)
		}
		if m.ID == m1.ID {
			foundM1 = true
		}
	}
	if !foundM1 {
		t.Error("ListMine: expected user1 movement to appear")
	}
}

func TestMovementStore_GetBySlug_Found(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	adminID := testutil.User(t, tx)

	n := time.Now().UnixNano()
	name := fmt.Sprintf("Slug Move %d", n)
	wantSlug := fmt.Sprintf("slug-move-%d", n)

	store := db.NewMovementStore(tx)
	created, err := store.Create(ctx, adminID, name, "strength", nil, "", nil, nil, nil, nil, "approved", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Slug == nil || *created.Slug != wantSlug {
		t.Fatalf("Create: slug got %v, want %q", created.Slug, wantSlug)
	}

	got, err := store.GetBySlug(ctx, wantSlug)
	if err != nil {
		t.Fatalf("GetBySlug: %v", err)
	}
	if got.ID != created.ID {
		t.Errorf("GetBySlug: ID got %q, want %q", got.ID, created.ID)
	}
	if got.Name != name {
		t.Errorf("GetBySlug: Name got %q, want %q", got.Name, name)
	}
}

func TestMovementStore_GetBySlug_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	store := db.NewMovementStore(tx)
	_, err := store.GetBySlug(ctx, "no-such-slug-definitely-does-not-exist")
	if err != pgx.ErrNoRows {
		t.Errorf("GetBySlug unknown slug: got %v, want ErrNoRows", err)
	}
}

func TestMovementStore_AdminList(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	adminID := testutil.User(t, tx)

	n := time.Now().UnixNano()
	store := db.NewMovementStore(tx)

	approved, err := store.Create(ctx, adminID, fmt.Sprintf("FilterTest Approved %d", n), "strength", nil, "", nil, nil, nil, nil, "approved", nil)
	if err != nil {
		t.Fatalf("Create approved: %v", err)
	}
	pending, err := store.Create(ctx, adminID, fmt.Sprintf("FilterTest Pending %d", n), "strength", nil, "", nil, nil, nil, nil, "pending", nil)
	if err != nil {
		t.Fatalf("Create pending: %v", err)
	}

	// No filters: both movements appear.
	all, err := store.AdminList(ctx, "", "", "", nil, false)
	if err != nil {
		t.Fatalf("AdminList no filter: %v", err)
	}
	var foundApproved, foundPending bool
	for _, m := range all {
		if m.ID == approved.ID {
			foundApproved = true
		}
		if m.ID == pending.ID {
			foundPending = true
		}
	}
	if !foundApproved {
		t.Error("AdminList no filter: approved movement not found")
	}
	if !foundPending {
		t.Error("AdminList no filter: pending movement not found")
	}

	// Filter by catalog_status=approved: only approved appears.
	byStatus, err := store.AdminList(ctx, "", "approved", "", nil, false)
	if err != nil {
		t.Fatalf("AdminList status=approved: %v", err)
	}
	foundApproved, foundPending = false, false
	for _, m := range byStatus {
		if m.ID == approved.ID {
			foundApproved = true
		}
		if m.ID == pending.ID {
			foundPending = true
		}
	}
	if !foundApproved {
		t.Error("AdminList status=approved: approved movement not found")
	}
	if foundPending {
		t.Error("AdminList status=approved: pending movement should not appear")
	}

	// Filter by q (name substring): only the matching movement appears.
	byName, err := store.AdminList(ctx, fmt.Sprintf("FilterTest Approved %d", n), "", "", nil, false)
	if err != nil {
		t.Fatalf("AdminList by name: %v", err)
	}
	foundApproved, foundPending = false, false
	for _, m := range byName {
		if m.ID == approved.ID {
			foundApproved = true
		}
		if m.ID == pending.ID {
			foundPending = true
		}
	}
	if !foundApproved {
		t.Error("AdminList by name: approved movement not found")
	}
	if foundPending {
		t.Error("AdminList by name: pending movement should not match name filter")
	}

	// Filter by q + catalog_status=approved: only approved with matching name.
	both, err := store.AdminList(ctx, fmt.Sprintf("FilterTest %d", n), "approved", "", nil, false)
	if err != nil {
		t.Fatalf("AdminList q+status: %v", err)
	}
	foundApproved, foundPending = false, false
	for _, m := range both {
		if m.ID == approved.ID {
			foundApproved = true
		}
		if m.ID == pending.ID {
			foundPending = true
		}
	}
	if !foundApproved {
		t.Error("AdminList q+status: approved movement not found")
	}
	if foundPending {
		t.Error("AdminList q+status: pending movement should not appear")
	}
}

func TestMovementStore_SoftDelete_PreservesIsCustomAndRemovesFromCatalog(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	adminID := testutil.User(t, tx)

	store := db.NewMovementStore(tx)
	m, err := store.Create(ctx, adminID, fmt.Sprintf("Soft Delete Move %d", time.Now().UnixNano()), "strength", nil, "", nil, nil, nil, nil, "", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if m.IsCustom {
		t.Fatal("Create: expected IsCustom=false initially")
	}

	deleted, err := store.SoftDelete(ctx, m.ID)
	if err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}
	if deleted.IsCustom {
		t.Error("SoftDelete: expected IsCustom=false after soft delete")
	}
	if deleted.ID != m.ID {
		t.Errorf("SoftDelete: ID changed, got %q, want %q", deleted.ID, m.ID)
	}

	catalog, err := store.ListCatalog(ctx)
	if err != nil {
		t.Fatalf("ListCatalog: %v", err)
	}
	for _, cat := range catalog {
		if cat.ID == m.ID {
			t.Error("SoftDelete: movement still appears in public catalog after soft delete")
		}
	}
}

func TestMovementStore_AdminPatch(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	adminID := testutil.User(t, tx)

	store := db.NewMovementStore(tx)
	created, err := store.Create(ctx, adminID, fmt.Sprintf("AdminPatch Move %d", time.Now().UnixNano()), "strength", nil, "", nil, nil, nil, nil, "pending", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	newName := fmt.Sprintf("AdminPatch Move Updated %d", time.Now().UnixNano())
	patched, err := store.AdminPatch(ctx, created.ID, &newName, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("AdminPatch: %v", err)
	}
	if patched.Name != newName {
		t.Errorf("AdminPatch: Name got %q, want %q", patched.Name, newName)
	}
	if patched.ID != created.ID {
		t.Errorf("AdminPatch: ID changed: got %q, want %q", patched.ID, created.ID)
	}

	// Unknown ID must return pgx.ErrNoRows.
	_, err = store.AdminPatch(ctx, "00000000-0000-0000-0000-000000000000", &newName, nil, nil, nil, nil, nil)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("AdminPatch unknown id: got %v, want pgx.ErrNoRows", err)
	}
}

func TestMovementStore_CreateRejectsUnknownMuscle(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	adminID := testutil.User(t, tx)

	store := db.NewMovementStore(tx)
	_, err := store.Create(ctx, adminID, fmt.Sprintf("Unknown Muscle %d", time.Now().UnixNano()), "strength",
		[]db.MuscleLink{{Name: "Gluteus Maximus", IsPrimary: true}, {Name: "No Such Muscle 1470", IsPrimary: false}}, "", nil, nil, nil, nil, "pending", nil)
	var unknown *db.UnknownMusclesError
	if !errors.As(err, &unknown) || len(unknown.Names) != 1 || unknown.Names[0] != "No Such Muscle 1470" {
		t.Fatalf("Create with unknown muscle: got %v, want UnknownMusclesError naming it", err)
	}
}

func TestMovementStore_AdminPatchMuscleLinks(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	adminID := testutil.User(t, tx)

	if _, err := tx.Exec(ctx, `INSERT INTO muscles (name, body_region) VALUES ('Store Calves 1641', 'calves'), ('Store Quads 1641', 'quadriceps') ON CONFLICT (name) DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	store := db.NewMovementStore(tx)
	created, err := store.Create(ctx, adminID, fmt.Sprintf("AdminPatch Muscles %d", time.Now().UnixNano()), "strength",
		[]db.MuscleLink{{Name: "Store Calves 1641", IsPrimary: true}}, "", nil, nil, nil, nil, "pending", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	links := []db.MuscleLink{{Name: "Store Quads 1641", IsPrimary: true}}
	patched, err := store.AdminPatch(ctx, created.ID, nil, nil, nil, nil, nil, &links)
	if err != nil {
		t.Fatalf("AdminPatch muscle links: %v", err)
	}
	want := db.MuscleLink{Name: "Store Quads 1641", IsPrimary: true, BodyRegion: "quadriceps"}
	if len(patched.MuscleLinks) != 1 || patched.MuscleLinks[0] != want {
		t.Errorf("AdminPatch muscle links: got %v, want [%v]", patched.MuscleLinks, want)
	}

	// An unknown muscle fails the whole patch: neither the name nor the links change.
	newName := "AdminPatch Muscles Renamed"
	unknown := []db.MuscleLink{{Name: "No Such Muscle 1641", IsPrimary: true}}
	_, err = store.AdminPatch(ctx, created.ID, &newName, nil, nil, nil, nil, &unknown)
	var unknownErr *db.UnknownMusclesError
	if !errors.As(err, &unknownErr) || len(unknownErr.Names) != 1 || unknownErr.Names[0] != "No Such Muscle 1641" {
		t.Fatalf("AdminPatch unknown muscle: got %v, want UnknownMusclesError", err)
	}
	after, err := store.AdminGetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("AdminGetByID: %v", err)
	}
	if after.Name == newName || len(after.MuscleLinks) != 1 || after.MuscleLinks[0] != want {
		t.Errorf("after rejected patch: name %q, links %v; want unchanged", after.Name, after.MuscleLinks)
	}

	// Links only, on an unknown movement: pgx.ErrNoRows.
	_, err = store.AdminPatch(ctx, "00000000-0000-0000-0000-000000000000", nil, nil, nil, nil, nil, &links)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("AdminPatch links unknown id: got %v, want pgx.ErrNoRows", err)
	}
}

func TestMovementStore_Search_WildcardsMatchLiterally(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()
	adminID := testutil.User(t, tx)

	n := time.Now().UnixNano()
	store := db.NewMovementStore(tx)

	plain, err := store.Create(ctx, adminID, fmt.Sprintf("Wildcard Plain %d", n), "strength", nil, "", nil, nil, nil, nil, "approved", nil)
	if err != nil {
		t.Fatalf("Create plain: %v", err)
	}
	pct, err := store.Create(ctx, adminID, fmt.Sprintf("Wildcard 100%% %d", n), "strength", nil, "", nil, nil, nil, nil, "approved", nil)
	if err != nil {
		t.Fatalf("Create pct: %v", err)
	}
	under, err := store.Create(ctx, adminID, fmt.Sprintf("Wildcard under_ %d", n), "strength", nil, "", nil, nil, nil, nil, "approved", nil)
	if err != nil {
		t.Fatalf("Create underscore: %v", err)
	}

	ids := func(ms []db.Movement) map[string]bool {
		out := map[string]bool{}
		for _, m := range ms {
			out[m.ID] = true
		}
		return out
	}
	check := func(name string, got map[string]bool, want, notWant db.Movement) {
		t.Helper()
		if !got[want.ID] {
			t.Errorf("%s: %q not found", name, want.Name)
		}
		if got[notWant.ID] || got[plain.ID] {
			t.Errorf("%s: wildcard matched unrelated movements", name)
		}
	}

	for _, tc := range []struct {
		q          string
		want, skip db.Movement
	}{
		{"%", pct, under},
		{"_", under, pct},
	} {
		pub, total, err := store.ListPublicFiltered(ctx, tc.q, "", "", 1, 1000)
		if err != nil {
			t.Fatalf("ListPublicFiltered %q: %v", tc.q, err)
		}
		if total != len(pub) {
			t.Errorf("ListPublicFiltered %q: total %d, rows %d", tc.q, total, len(pub))
		}
		check("ListPublicFiltered "+tc.q, ids(pub), tc.want, tc.skip)

		admin, err := store.AdminList(ctx, tc.q, "", "", nil, false)
		if err != nil {
			t.Fatalf("AdminList %q: %v", tc.q, err)
		}
		check("AdminList "+tc.q, ids(admin), tc.want, tc.skip)

		byName, err := store.ListCatalogByName(ctx, fmt.Sprintf("%s %d", tc.q, n))
		if err != nil {
			t.Fatalf("ListCatalogByName %q: %v", tc.q, err)
		}
		check("ListCatalogByName "+tc.q, ids(byName), tc.want, tc.skip)
	}
}

// A movement inserted without a slug (a catalog migration, the test
// set) gets one from its name, so its public card links to a detail page.
func TestMovements_InsertWithoutSlugGetsOneFromName(t *testing.T) {
	pool := testutil.Connect(t)
	tx := testutil.WithTx(t, pool)
	ctx := context.Background()

	n := time.Now().UnixNano()
	name := fmt.Sprintf("Calf Raise %d", n)
	baseSlug := fmt.Sprintf("calf-raise-%d", n)

	insert := func() (string, string) {
		var id, slug string
		if err := tx.QueryRow(ctx,
			`INSERT INTO movements (name, category, is_custom, catalog_status)
			 VALUES ($1, 'Legs', false, 'approved') RETURNING id, slug`, name,
		).Scan(&id, &slug); err != nil {
			t.Fatalf("insert movement without slug: %v", err)
		}
		return id, slug
	}

	id, slug := insert()
	if slug != baseSlug {
		t.Errorf("slug got %q, want %q", slug, baseSlug)
	}
	got, err := db.NewMovementStore(tx).GetBySlug(ctx, baseSlug)
	if err != nil {
		t.Fatalf("GetBySlug: %v", err)
	}
	if got.ID != id || got.Name != name {
		t.Errorf("GetBySlug got (%q, %q), want (%q, %q)", got.ID, got.Name, id, name)
	}

	if _, slug := insert(); slug != baseSlug+"-2" {
		t.Errorf("second slug got %q, want %q", slug, baseSlug+"-2")
	}
}

func TestMovementStore_SubmitMine(t *testing.T) {
	tx := testutil.WithTx(t, testutil.Connect(t))
	ctx := context.Background()
	ownerID, otherID := testutil.User(t, tx), testutil.User(t, tx)
	store := db.NewMovementStore(tx)

	for _, tc := range []struct {
		name, status, as string
		submitted        bool
	}{
		{"private", "private", ownerID, true},
		{"rejected", "rejected", ownerID, true},
		{"already pending", "pending", ownerID, false},
		{"already approved", "approved", ownerID, false},
		{"another user's", "private", otherID, false},
	} {
		var id string
		if err := tx.QueryRow(ctx,
			`INSERT INTO movements (name, is_custom, catalog_status, created_by) VALUES ($1, true, $2, $3) RETURNING id`,
			"Submit "+tc.name, tc.status, ownerID,
		).Scan(&id); err != nil {
			t.Fatal(err)
		}
		want := tc.status
		m, err := store.SubmitMine(ctx, id, tc.as)
		if tc.submitted {
			want = "pending"
			if err != nil || m.ID != id || m.CatalogStatus != "pending" {
				t.Errorf("%s: got %q %q, err %v, want it pending", tc.name, m.ID, m.CatalogStatus, err)
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("%s: err = %v, want pgx.ErrNoRows", tc.name, err)
		}
		var stored string
		if err := tx.QueryRow(ctx, `SELECT catalog_status FROM movements WHERE id = $1`, id).Scan(&stored); err != nil || stored != want {
			t.Errorf("%s: stored status %q, err %v, want %q", tc.name, stored, err, want)
		}
	}
}
