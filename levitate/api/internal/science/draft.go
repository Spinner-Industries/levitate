package science

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// Draft is the AI-written half of a study, for an admin to review. The
// catalog-cleaner's science worker writes it with Claude (ADR 046); the API
// no longer calls Claude for science.
type Draft struct {
	StudyType     string   `json:"study_type"`
	Population    string   `json:"population"`
	SampleSize    *int     `json:"sample_size"`
	DurationWeeks *float64 `json:"duration_weeks"`
	Takeaway      string   `json:"takeaway"`
	Details       string   `json:"details"`
	Limitations   string   `json:"limitations"`
	Tags          []string `json:"tags"`
}

// ErrDraftUnusable means Claude answered but the answer cannot become a
// draft: malformed, truncated, refused, or outside the taxonomy.
var ErrDraftUnusable = errors.New("the model returned an unusable draft")

// Validate checks a draft against the rules DraftSchema cannot express, and
// the taxonomy again.
func (d *Draft) Validate() error {
	switch {
	case !slices.Contains(db.StudyTypes, d.StudyType):
		return fmt.Errorf("%w: unknown study_type %q", ErrDraftUnusable, d.StudyType)
	case strings.TrimSpace(d.Population) == "":
		return fmt.Errorf("%w: population is empty", ErrDraftUnusable)
	case strings.TrimSpace(d.Takeaway) == "":
		return fmt.Errorf("%w: takeaway is empty", ErrDraftUnusable)
	case strings.TrimSpace(d.Details) == "":
		return fmt.Errorf("%w: details are empty", ErrDraftUnusable)
	case len(d.Tags) == 0:
		return fmt.Errorf("%w: no tags", ErrDraftUnusable)
	case d.SampleSize != nil && *d.SampleSize <= 0:
		return fmt.Errorf("%w: sample_size must be positive", ErrDraftUnusable)
	case d.DurationWeeks != nil && *d.DurationWeeks <= 0:
		return fmt.Errorf("%w: duration_weeks must be positive", ErrDraftUnusable)
	}
	for _, tag := range d.Tags {
		if !db.IsStudyTag(tag) {
			return fmt.Errorf("%w: unknown tag %q", ErrDraftUnusable, tag)
		}
	}
	return nil
}

// DraftSchema constrains Claude's answer. The draft-queue claim hands it to
// the drafting agent as its tool's input schema, so the taxonomy lives only
// here and in db. Schemas cannot carry every bound, so Validate checks them.
func DraftSchema() map[string]any {
	nullable := func(typ string) map[string]any {
		return map[string]any{"anyOf": []any{map[string]any{"type": typ}, map[string]any{"type": "null"}}}
	}
	str := map[string]any{"type": "string"}
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"study_type":     map[string]any{"type": "string", "enum": db.StudyTypes},
			"population":     str,
			"sample_size":    nullable("integer"),
			"duration_weeks": nullable("number"),
			"takeaway":       str,
			"details":        str,
			"limitations":    str,
			"tags": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string", "enum": db.StudyTags},
			},
		},
		"required": []string{"study_type", "population", "sample_size", "duration_weeks",
			"takeaway", "details", "limitations", "tags"},
		"additionalProperties": false,
	}
}
