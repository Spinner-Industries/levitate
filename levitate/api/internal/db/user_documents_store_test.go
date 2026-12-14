package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestUserDocumentStore_CreateAndList(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, "pro")
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewUserDocumentStore(pool)

	doc, err := store.Create(ctx, userID, "DEXA Scan", "dexa.pdf", "application/pdf", []byte("%PDF fake"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if doc.ID == "" {
		t.Error("expected non-empty ID")
	}
	if doc.Name != "DEXA Scan" {
		t.Errorf("Name: got %q, want DEXA Scan", doc.Name)
	}
	if doc.Size != int64(len([]byte("%PDF fake"))) {
		t.Errorf("Size: got %d, want %d", doc.Size, len([]byte("%PDF fake")))
	}

	docs, err := store.List(ctx, userID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(docs) != 1 {
		t.Fatalf("List len: got %d, want 1", len(docs))
	}
	if docs[0].ID != doc.ID {
		t.Errorf("List ID: got %q, want %q", docs[0].ID, doc.ID)
	}
}

func TestUserDocumentStore_ListWithData(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, "pro")
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewUserDocumentStore(pool)
	content := []byte("%PDF-1.4 real content here")
	_, err := store.Create(ctx, userID, "Report", "report.pdf", "application/pdf", content)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	docs, err := store.ListWithData(ctx, userID)
	if err != nil {
		t.Fatalf("ListWithData: %v", err)
	}
	if len(docs) == 0 {
		t.Fatal("expected at least 1 document")
	}
	if string(docs[0].Data) != string(content) {
		t.Errorf("Data mismatch: got %q, want %q", docs[0].Data, content)
	}
}

func TestUserDocumentStore_GetData(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, "pro")
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewUserDocumentStore(pool)
	content := []byte("hello pdf")
	doc, err := store.Create(ctx, userID, "Test", "test.pdf", "application/pdf", content)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	data, ct, err := store.GetData(ctx, doc.ID, userID)
	if err != nil {
		t.Fatalf("GetData: %v", err)
	}
	if string(data) != string(content) {
		t.Errorf("data mismatch: got %q", data)
	}
	if ct != "application/pdf" {
		t.Errorf("content_type: got %q, want application/pdf", ct)
	}
}

func TestUserDocumentStore_GetData_WrongUser(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, "pro")
	otherID := testutil.UserWithProfile(t, pool, "pro")
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	store := db.NewUserDocumentStore(pool)
	doc, err := store.Create(ctx, userID, "Private", "private.pdf", "application/pdf", []byte("secret"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	_, _, err = store.GetData(ctx, doc.ID, otherID)
	if err != pgx.ErrNoRows {
		t.Errorf("GetData wrong user: got %v, want ErrNoRows", err)
	}
}

func TestUserDocumentStore_Delete(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, "pro")
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewUserDocumentStore(pool)
	doc, err := store.Create(ctx, userID, "To Delete", "del.pdf", "application/pdf", []byte("bye"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := store.Delete(ctx, doc.ID, userID); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	docs, err := store.List(ctx, userID)
	if err != nil {
		t.Fatalf("List after delete: %v", err)
	}
	if len(docs) != 0 {
		t.Errorf("expected 0 docs after delete, got %d", len(docs))
	}
}

func TestUserDocumentStore_Delete_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, "pro")
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewUserDocumentStore(pool)
	err := store.Delete(ctx, "00000000-0000-0000-0000-000000000000", userID)
	if err != pgx.ErrNoRows {
		t.Errorf("Delete not found: got %v, want ErrNoRows", err)
	}
}

func TestUserDocumentStore_SetExtractedText(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, "pro")
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewUserDocumentStore(pool)
	doc, err := store.Create(ctx, userID, "Report", "report.pdf", "application/pdf", []byte("%PDF fake"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// extracted_text is nil before extraction.
	docs, err := store.ListWithData(ctx, userID)
	if err != nil {
		t.Fatalf("ListWithData: %v", err)
	}
	if len(docs) == 0 {
		t.Fatal("expected 1 document")
	}
	if docs[0].ExtractedText != nil {
		t.Errorf("ExtractedText before set: got %v, want nil", docs[0].ExtractedText)
	}

	// Store extracted text.
	if err := store.SetExtractedText(ctx, doc.ID, "body composition results"); err != nil {
		t.Fatalf("SetExtractedText: %v", err)
	}

	// Verify it's returned by ListWithData.
	docs, err = store.ListWithData(ctx, userID)
	if err != nil {
		t.Fatalf("ListWithData after set: %v", err)
	}
	if docs[0].ExtractedText == nil {
		t.Fatal("ExtractedText after set: got nil, want non-nil")
	}
	if *docs[0].ExtractedText != "body composition results" {
		t.Errorf("ExtractedText: got %q, want %q", *docs[0].ExtractedText, "body composition results")
	}
}

func TestUserDocumentStore_SetExtractedText_Empty(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, "pro")
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewUserDocumentStore(pool)
	doc, err := store.Create(ctx, userID, "Scan", "scan.pdf", "application/pdf", []byte("%PDF scanned"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Store empty string (signals scanned/image — no extractable text).
	if err := store.SetExtractedText(ctx, doc.ID, ""); err != nil {
		t.Fatalf("SetExtractedText empty: %v", err)
	}

	docs, err := store.ListWithData(ctx, userID)
	if err != nil {
		t.Fatalf("ListWithData: %v", err)
	}
	if docs[0].ExtractedText == nil {
		t.Fatal("ExtractedText after empty set: got nil, want non-nil pointer")
	}
	if *docs[0].ExtractedText != "" {
		t.Errorf("ExtractedText: got %q, want empty string", *docs[0].ExtractedText)
	}
}

func TestUserDocumentStore_SetExtractedText_NotFound(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, "pro")
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID) })

	store := db.NewUserDocumentStore(pool)
	err := store.SetExtractedText(ctx, "00000000-0000-0000-0000-000000000000", "text")
	if err != pgx.ErrNoRows {
		t.Errorf("SetExtractedText not found: got %v, want ErrNoRows", err)
	}
}

func TestUserDocumentStore_Create_Quota(t *testing.T) {
	pool := testutil.Connect(t)
	ctx := context.Background()
	userID := testutil.UserWithProfile(t, pool, "pro")
	otherID := testutil.UserWithProfile(t, pool, "pro")
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, otherID)
	})

	store := db.NewUserDocumentStore(pool)
	for i := 0; i < db.MaxUserDocuments; i++ {
		if _, err := store.Create(ctx, userID, "Doc", "doc.pdf", "application/pdf", []byte("x")); err != nil {
			t.Fatalf("Create #%d: %v", i+1, err)
		}
	}
	if _, err := store.Create(ctx, userID, "Doc", "doc.pdf", "application/pdf", []byte("x")); !errors.Is(err, db.ErrUserDocumentQuota) {
		t.Errorf("Create past the count quota: got %v, want ErrUserDocumentQuota", err)
	}
	if _, err := store.Create(ctx, otherID, "Doc", "doc.pdf", "application/pdf", []byte("x")); err != nil {
		t.Errorf("another user's Create: %v", err)
	}
}
