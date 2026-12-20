package wahoo

import (
	"context"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	// Summaries name their IANA time zone; the image may have no zoneinfo.
	_ "time/tzdata"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// Number is a Wahoo measurement, which its API writes as a decimal string
// ("1234.5") or, at times, a number.
type Number float64

func (n *Number) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*n = 0
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return err
	}
	*n = Number(f)
	return nil
}

// Workout is the part of a Wahoo workout Levitate keeps.
type Workout struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	WorkoutTypeID int       `json:"workout_type_id"`
	Starts        time.Time `json:"starts"`
	// Summary is the workout's summary when the answer carries it.
	Summary *Summary `json:"workout_summary"`
}

// Summary is the part of a workout summary Levitate keeps: no heart rate,
// power, calories or FIT file. Measurements are seconds and meters.
type Summary struct {
	DurationTotal  *Number `json:"duration_total_accum"`
	DurationActive *Number `json:"duration_active_accum"`
	Distance       *Number `json:"distance_accum"`
	Ascent         *Number `json:"ascent_accum"`
	// TimeZone is where the workout was done, an IANA name.
	TimeZone string `json:"time_zone"`
	// Workout is the workout summarised, which a webhook's summary carries.
	Workout *Workout `json:"workout"`
}

// sports maps Wahoo's workout_type_id to the nearest Levitate sport. Any
// other is "other": nothing is dropped.
var sports = map[int]string{
	// Biking: road, cyclocross, indoor, mountain, recumbent, track, a bike
	// trainer, indoor class and trainer, e-bike, virtual, handcycling.
	0: "cycling", 11: "cycling", 12: "cycling", 13: "cycling", 14: "cycling", 15: "cycling", 16: "cycling",
	21: "cycling", 49: "cycling", 61: "cycling", 64: "cycling", 68: "cycling", 70: "cycling",
	// Running: track, trail, treadmill, race, indoor virtual.
	1: "running", 3: "running", 4: "running", 5: "running", 67: "running", 71: "running",
	// Walking: speed, nordic, treadmill.
	6: "walking", 7: "walking", 8: "walking", 56: "walking",
	9: "hiking",
	// Swimming: lap, open water.
	25: "swimming", 26: "swimming",
	// Rowing: a rowing machine, on the water.
	22: "rowing", 39: "rowing",
}

// Sport is the Levitate sport for a Wahoo workout_type_id.
func Sport(workoutTypeID int) string {
	if s, ok := sports[workoutTypeID]; ok {
		return s
	}
	return "other"
}

func seconds(n *Number) *int {
	if n == nil {
		return nil
	}
	v := int(math.Round(float64(*n)))
	return &v
}

func positive(n *Number) *float64 {
	if n == nil || *n <= 0 {
		return nil
	}
	v := float64(*n)
	return &v
}

// Imported is the summary of workout w (s.Workout when w is nil) as a
// Levitate activity; false when there is no workout to place it.
func (s Summary) Imported(w *Workout) (db.ImportedActivityInput, bool) {
	if w == nil {
		w = s.Workout
	}
	if w == nil || w.ID == 0 || w.Starts.IsZero() {
		return db.ImportedActivityInput{}, false
	}
	name := strings.TrimSpace(w.Name)
	if name == "" {
		name = "Wahoo ride"
	}
	loc, err := time.LoadLocation(s.TimeZone)
	if err != nil {
		loc = time.UTC
	}
	return db.ImportedActivityInput{
		Source: Provider, ExternalID: strconv.FormatInt(w.ID, 10), Sport: Sport(w.WorkoutTypeID), Name: name,
		StartedAt: w.Starts, LocalDate: w.Starts.In(loc).Format(time.DateOnly),
		DurationSeconds: seconds(s.DurationTotal), MovingSeconds: seconds(s.DurationActive),
		DistanceMeters: positive(s.Distance), ElevationGainMeters: positive(s.Ascent),
	}, true
}

// ListWorkouts reads a page (from 1) of the user's workouts, newest first.
func (c *Client) ListWorkouts(ctx context.Context, accessToken string, page, perPage int) ([]Workout, error) {
	var out struct {
		Workouts []Workout `json:"workouts"`
	}
	q := url.Values{"page": {strconv.Itoa(page)}, "per_page": {strconv.Itoa(perPage)}}
	err := c.do(ctx, http.MethodGet, "/v1/workouts?"+q.Encode(), nil, accessToken, &out)
	return out.Workouts, err
}

// WorkoutSummary reads workout id's summary; ErrNotFound when it has none
// yet.
func (c *Client) WorkoutSummary(ctx context.Context, accessToken string, id int64) (Summary, error) {
	var s Summary
	err := c.do(ctx, http.MethodGet, "/v1/workouts/"+strconv.FormatInt(id, 10)+"/workout_summary", nil, accessToken, &s)
	return s, err
}
