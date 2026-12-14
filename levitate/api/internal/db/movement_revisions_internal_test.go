package db

import (
	"encoding/json"
	"reflect"
	"testing"
)

func strp(s string) *string { return &s }

func TestMergeRevisionKeepsFieldsTheSubmitterDidNotChange(t *testing.T) {
	base := revisionContent{Cues: strp("C0"), CommonMistakes: strp("M0")}
	// A changed cues and was approved; B changed common mistakes, repeating C0.
	current := revisionContent{Cues: strp("A-cue"), CommonMistakes: strp("M0")}
	proposed := revisionContent{Cues: strp("C0"), CommonMistakes: strp("B-mistake")}

	merged, changed, conflicts := mergeRevision(&base, proposed, current)

	if len(conflicts) != 0 {
		t.Fatalf("conflicts = %v, want none", conflicts)
	}
	if !reflect.DeepEqual(changed, []string{"common_mistakes"}) {
		t.Errorf("changed = %v, want [common_mistakes]", changed)
	}
	if *merged.Cues != "A-cue" || *merged.CommonMistakes != "B-mistake" {
		t.Errorf("merged cues=%q mistakes=%q, want A-cue and B-mistake", *merged.Cues, *merged.CommonMistakes)
	}
}

func TestMergeRevisionConflictsWhenBothSidesChangedAField(t *testing.T) {
	base := revisionContent{Cues: strp("C0")}
	current := revisionContent{Cues: strp("A-cue")}
	proposed := revisionContent{Cues: strp("B-cue")}

	_, changed, conflicts := mergeRevision(&base, proposed, current)

	if !reflect.DeepEqual(conflicts, []string{"cues"}) {
		t.Errorf("conflicts = %v, want [cues]", conflicts)
	}
	if len(changed) != 0 {
		t.Errorf("changed = %v, want none", changed)
	}
}

func TestMergeRevisionSameChangeOnBothSidesIsNotAConflict(t *testing.T) {
	base := revisionContent{Cues: strp("C0")}
	current := revisionContent{Cues: strp("same")}
	proposed := revisionContent{Cues: strp("same ")}

	_, changed, conflicts := mergeRevision(&base, proposed, current)

	if len(changed) != 0 || len(conflicts) != 0 {
		t.Errorf("changed=%v conflicts=%v, want none", changed, conflicts)
	}
}

func TestMergeRevisionInstructionsCompareByValue(t *testing.T) {
	base := revisionContent{Instructions: json.RawMessage(`["a", "b"]`)}
	current := revisionContent{Instructions: json.RawMessage(`["a","b"]`)}
	proposed := revisionContent{Instructions: json.RawMessage(`["a","b","c"]`)}

	merged, changed, conflicts := mergeRevision(&base, proposed, current)

	if len(conflicts) != 0 || !reflect.DeepEqual(changed, []string{"instructions"}) {
		t.Fatalf("changed=%v conflicts=%v, want [instructions] and none", changed, conflicts)
	}
	if string(merged.Instructions) != `["a","b","c"]` {
		t.Errorf("merged instructions = %s", merged.Instructions)
	}

	// Null, missing and empty lists are the same "no instructions".
	_, changed, _ = mergeRevision(nil,
		revisionContent{Instructions: json.RawMessage(`[]`)},
		revisionContent{Instructions: json.RawMessage(`null`)})
	if len(changed) != 0 {
		t.Errorf("empty vs null instructions: changed = %v, want none", changed)
	}
}

func TestMergeRevisionWithoutBaseOverwritesEveryDifferingField(t *testing.T) {
	current := revisionContent{Notes: strp("n"), Cues: strp("A-cue"), CommonMistakes: strp("M0")}
	proposed := revisionContent{Notes: strp("n"), Cues: strp("C0"), CommonMistakes: strp("B-mistake")}

	merged, changed, conflicts := mergeRevision(nil, proposed, current)

	if len(conflicts) != 0 {
		t.Fatalf("conflicts = %v, want none", conflicts)
	}
	if !reflect.DeepEqual(changed, []string{"common_mistakes", "cues"}) {
		t.Errorf("changed = %v, want [common_mistakes cues]", changed)
	}
	if *merged.Cues != "C0" {
		t.Errorf("merged cues = %q, want C0", *merged.Cues)
	}
}
