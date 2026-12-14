package science

import (
	"errors"
	"strings"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

func goodDraft() Draft {
	n, weeks := 24, 8.0
	return Draft{
		StudyType: "rct", Population: "24 resistance-trained men, 18–30", SampleSize: &n, DurationWeeks: &weeks,
		Takeaway: "Lifting closer to failure built a bit more muscle.", Details: "Two groups trained…",
		Limitations: "Small sample of trained men; 8 weeks.", Tags: []string{"hypertrophy", "proximity_to_failure"},
	}
}

func TestDraftValidate(t *testing.T) {
	good := goodDraft()
	if err := good.Validate(); err != nil {
		t.Fatalf("good draft: %v", err)
	}
	zero := 0
	cases := map[string]func(d *Draft){
		"unknown type":   func(d *Draft) { d.StudyType = "anecdote" },
		"unknown tag":    func(d *Draft) { d.Tags = []string{"hypertrophy", "bro_science"} },
		"no tags":        func(d *Draft) { d.Tags = nil },
		"empty takeaway": func(d *Draft) { d.Takeaway = " " },
		"empty details":  func(d *Draft) { d.Details = "" },
		"zero sample":    func(d *Draft) { d.SampleSize = &zero },
	}
	for name, mutate := range cases {
		d := goodDraft()
		mutate(&d)
		if err := d.Validate(); !errors.Is(err, ErrDraftUnusable) {
			t.Errorf("%s: got %v, want ErrDraftUnusable", name, err)
		}
	}
}

// The draft schema is the drafting agent's tool schema, so its enums must be
// the taxonomy the database accepts.
func TestDraftSchemaUsesTheTaxonomy(t *testing.T) {
	props := DraftSchema()["properties"].(map[string]any)
	tagEnum := props["tags"].(map[string]any)["items"].(map[string]any)["enum"].([]string)
	if strings.Join(tagEnum, ",") != strings.Join(db.StudyTags, ",") {
		t.Errorf("tag enum = %v, want db.StudyTags", tagEnum)
	}
	if typeEnum := props["study_type"].(map[string]any)["enum"].([]string); len(typeEnum) != len(db.StudyTypes) {
		t.Errorf("study_type enum = %v, want db.StudyTypes", typeEnum)
	}
}
