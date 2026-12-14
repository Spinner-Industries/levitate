package db_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
	"github.com/jackc/pgx/v5"
)

func TestCatalogSuggestionApproveDispatchesOnceConcurrently(t *testing.T) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "catalog_suggestions")
	store := db.NewCatalogSuggestionStore(pool)

	var id string
	err := pool.QueryRow(context.Background(), `
		INSERT INTO catalog_suggestions (rationale)
		VALUES ('concurrent approval')
		RETURNING id`).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	var dispatches atomic.Int32
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := store.Approve(context.Background(), id, "00000000-0000-0000-0000-000000000001", nil, func(db.CatalogSuggestion) error {
				dispatches.Add(1)
				return nil
			})
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)

	var succeeded, notPending int
	for err := range errs {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, pgx.ErrNoRows):
			notPending++
		default:
			t.Fatalf("Approve returned unexpected error: %v", err)
		}
	}
	if succeeded != 1 || notPending != 1 {
		t.Fatalf("concurrent approvals: succeeded=%d not pending=%d, want 1 each", succeeded, notPending)
	}
	if got := dispatches.Load(); got != 1 {
		t.Fatalf("dispatch count = %d, want 1", got)
	}
}
