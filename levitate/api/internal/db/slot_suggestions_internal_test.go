package db

import (
	"fmt"
	"slices"
	"testing"
)

// ADR 041 Task 5: the pure suggestion rules.

func option(id, family string) SlotOption {
	o := SlotOption{ExerciseID: id}
	if family != "" {
		o.FamilyID = &family
	}
	return o
}

func machineOption(id, family, machine string) SlotOption {
	o := option(id, family)
	o.machineTypeID = &machine
	return o
}

func pick(t *testing.T, got *string) string {
	t.Helper()
	if got == nil {
		t.Fatal("no suggestion")
	}
	return *got
}

var suggestOptions = []SlotOption{
	option("rdl-bb", "rdl"), option("rdl-db", "rdl"),
	option("gm-bb", "gm"),
	option("hip-thrust", "thrust"),
	option("curl", ""),
}

func TestSuggestSlotExercise_StableForADayAndVariesAcrossDays(t *testing.T) {
	first := pick(t, suggestSlotExercise(suggestOptions, nil, nil, slotInventory{}, "", nil, suggestionSeed("u", "slot", "2026-10-16")))
	again := pick(t, suggestSlotExercise(suggestOptions, nil, nil, slotInventory{}, "", nil, suggestionSeed("u", "slot", "2026-10-16")))
	if first != again {
		t.Errorf("same day: %s then %s", first, again)
	}
	seen := map[string]bool{}
	for day := 1; day <= 30; day++ {
		seed := suggestionSeed("u", "slot", fmt.Sprintf("2026-11-%02d", day))
		seen[pick(t, suggestSlotExercise(suggestOptions, nil, nil, slotInventory{}, "", nil, seed))] = true
	}
	if len(seen) < 2 {
		t.Errorf("30 days all suggested %v", seen)
	}
}

func TestSuggestSlotExercise_DropsLastFamilyUnlessItEmptiesTheList(t *testing.T) {
	for day := 1; day <= 30; day++ {
		seed := suggestionSeed("u", "slot", fmt.Sprintf("2026-11-%02d", day))
		if got := pick(t, suggestSlotExercise(suggestOptions, nil, nil, slotInventory{}, "rdl", nil, seed)); got == "rdl-bb" || got == "rdl-db" {
			t.Fatalf("day %d suggested %s from last time's family", day, got)
		}
	}
	only := []SlotOption{option("rdl-bb", "rdl")}
	if got := pick(t, suggestSlotExercise(only, nil, nil, slotInventory{}, "rdl", nil, 7)); got != "rdl-bb" {
		t.Errorf("only family: got %s", got)
	}
}

func TestSuggestSlotExercise_PrefersTheMostRecentVersionOfTheFamily(t *testing.T) {
	rdl := []SlotOption{option("rdl-bb", "rdl"), option("rdl-db", "rdl")}
	if got := pick(t, suggestSlotExercise(rdl, nil, nil, slotInventory{}, "", nil, 3)); got != "rdl-bb" {
		t.Errorf("never logged: got %s, want the first version", got)
	}
	if got := pick(t, suggestSlotExercise(rdl, nil, nil, slotInventory{}, "", map[string]string{"rdl": "rdl-db"}, 3)); got != "rdl-db" {
		t.Errorf("logged dumbbell: got %s", got)
	}
}

func TestSuggestSlotExercise_Inventory(t *testing.T) {
	opts := []SlotOption{machineOption("leg-curl", "curl", "m1"), machineOption("ham-machine", "ham", "m2"), option("nordic", "nordic")}
	inv := slotInventory{machines: map[string]bool{"m1": true}}
	for day := 1; day <= 30; day++ {
		seed := suggestionSeed("u", "slot", fmt.Sprintf("2026-11-%02d", day))
		if got := pick(t, suggestSlotExercise(opts, nil, nil, inv, "", nil, seed)); got == "ham-machine" {
			t.Fatalf("day %d suggested a machine none of the gyms has", day)
		}
	}
	// With no machine rows at all, machine options stay.
	seen := map[string]bool{}
	for day := 1; day <= 30; day++ {
		seen[pick(t, suggestSlotExercise(opts, nil, nil, slotInventory{}, "", nil, suggestionSeed("u", "s", fmt.Sprintf("2026-12-%02d", day))))] = true
	}
	if !seen["ham-machine"] {
		t.Errorf("no inventory filtered a machine: %v", seen)
	}
	// An inventory that rules out every option leaves them all.
	if got := suggestSlotExercise(opts[:2], nil, nil, slotInventory{machines: map[string]bool{"m9": true}}, "", nil, 1); got == nil {
		t.Error("inventory emptied the list")
	}
}

func TestSuggestSlotExercise_DefaultWins(t *testing.T) {
	def := "gm-bb"
	inv := slotInventory{machines: map[string]bool{"m1": true}}
	if got := pick(t, suggestSlotExercise(suggestOptions, &def, nil, inv, "gm", nil, 11)); got != def {
		t.Errorf("default: got %s", got)
	}
	missing := "gone"
	if got := suggestSlotExercise(suggestOptions, &missing, nil, slotInventory{}, "", nil, 11); got == nil || *got == missing {
		t.Errorf("a default that is no longer an option was suggested: %v", got)
	}
}

func TestSuggestSlotExercise_ShuffleSkipsSentIdsThenStartsOver(t *testing.T) {
	def := "rdl-bb"
	var shown []string
	for range suggestOptions {
		got := pick(t, suggestSlotExercise(suggestOptions, &def, shown, slotInventory{}, "", nil, 42))
		if slices.Contains(shown, got) {
			t.Fatalf("shuffle repeated %s after %v", got, shown)
		}
		again := pick(t, suggestSlotExercise(suggestOptions, &def, shown, slotInventory{}, "", nil, 42))
		if again != got {
			t.Errorf("same exclude list gave %s then %s", got, again)
		}
		shown = append(shown, got)
	}
	if got := suggestSlotExercise(suggestOptions, &def, shown, slotInventory{}, "", nil, 42); got == nil || !slices.Contains(shown, *got) {
		t.Errorf("after every option was shown: got %v, want one of them again", got)
	}
}
