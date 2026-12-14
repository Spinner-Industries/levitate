package handlers

import (
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

func TestApplyMergeWinner(t *testing.T) {
	operation := "merge"
	winner := "00000000-0000-0000-0000-000000000010"
	loser := "00000000-0000-0000-0000-000000000020"
	suggestion := db.CatalogSuggestion{Operation: &operation, EntityID: &winner, RelatedEntityID: &loser}

	flipped, err := applyMergeWinner(suggestion, loser)
	if err != nil {
		t.Fatal(err)
	}
	if *flipped.EntityID != loser || *flipped.RelatedEntityID != winner {
		t.Fatalf("flipped IDs: winner=%v loser=%v", flipped.EntityID, flipped.RelatedEntityID)
	}

	unchanged, err := applyMergeWinner(suggestion, winner)
	if err != nil {
		t.Fatal(err)
	}
	if *unchanged.EntityID != winner || *unchanged.RelatedEntityID != loser {
		t.Fatalf("unchanged IDs: winner=%v loser=%v", unchanged.EntityID, unchanged.RelatedEntityID)
	}
}

func TestApplyMergeWinnerRejectsUnrelatedID(t *testing.T) {
	operation := "merge"
	winner := "00000000-0000-0000-0000-000000000010"
	loser := "00000000-0000-0000-0000-000000000020"
	_, err := applyMergeWinner(db.CatalogSuggestion{Operation: &operation, EntityID: &winner, RelatedEntityID: &loser}, "unrelated")
	if err == nil {
		t.Fatal("expected invalid winner error")
	}
}
