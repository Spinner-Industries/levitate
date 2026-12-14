package db

import "errors"

var ErrReadinessOutOfRange = errors.New("readiness values must be between 1 and 5")

// Readiness is the optional pre-session check-in (ADR 031 Task 9), each a 1–5
// ordinal: sleep quality (5 great), soreness of the muscles being trained
// (5 very sore) and energy (5 great). Any field may be nil — skipped, turned
// off, or an older client — and nothing derived from a log depends on them.
type Readiness struct {
	Sleep    *int `json:"readiness_sleep"`
	Soreness *int `json:"readiness_soreness"`
	Energy   *int `json:"readiness_energy"`
}

const MaxReadiness = 5

func (r Readiness) Validate() error {
	for _, v := range []*int{r.Sleep, r.Soreness, r.Energy} {
		if v != nil && (*v < 1 || *v > MaxReadiness) {
			return ErrReadinessOutOfRange
		}
	}
	return nil
}
