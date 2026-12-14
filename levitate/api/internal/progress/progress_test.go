package progress_test

import (
	"math"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/progress"
)

var day0 = time.Date(2026, 8, 1, 9, 0, 0, 0, time.UTC)

func series(days []float64, e1rms []float64) []progress.Observation {
	obs := make([]progress.Observation, len(days))
	for i := range days {
		obs[i] = progress.Observation{Date: day0.Add(time.Duration(days[i] * 24 * float64(time.Hour))), E1RM: e1rms[i]}
	}
	return obs
}

func analyze(t *testing.T, obs []progress.Observation) progress.Trend {
	t.Helper()
	return progress.Analyze(obs, obs[len(obs)-1].Date, progress.DefaultConfig())
}

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

var weekly = []float64{0, 7, 14, 21, 28, 35, 42, 49}

func TestAnalyze_NoisyFlatSeriesIsNoDetectableChange(t *testing.T) {
	got := analyze(t, series(weekly, []float64{100, 102, 98, 101, 99, 102, 98, 100}))
	if got.Classification != progress.NoDetectableChange {
		t.Fatalf("classification = %q, want %q (%+v)", got.Classification, progress.NoDetectableChange, got)
	}
	// slope = Sxy / Sxx = -35 / 2058 per day; change spans 49 days.
	if got.Change == nil || !near(*got.Change, -35.0/2058*49, 1e-9) {
		t.Errorf("change = %v, want %v", got.Change, -35.0/2058*49)
	}
	if got.TypicalError == nil || *got.TypicalError <= 0 {
		t.Errorf("typical error = %v, want > 0", got.TypicalError)
	}
}

func TestAnalyze_SteadyRiseIsConfirmedImproving(t *testing.T) {
	got := analyze(t, series(weekly, []float64{100, 101, 102, 103, 104, 105, 106, 107}))
	if got.Classification != progress.ConfirmedImproving {
		t.Fatalf("classification = %q, want %q (%+v)", got.Classification, progress.ConfirmedImproving, got)
	}
	if got.Change == nil || !near(*got.Change, 7, 1e-9) {
		t.Errorf("change = %v, want 7", got.Change)
	}
}

func TestAnalyze_SevenObservationsIsNotEnoughData(t *testing.T) {
	got := analyze(t, series(weekly[:7], []float64{100, 101, 102, 103, 104, 105, 106}))
	if got.Classification != progress.NotEnoughData {
		t.Fatalf("classification = %q, want %q", got.Classification, progress.NotEnoughData)
	}
	if got.Observations != 7 || got.SpanDays != 42 {
		t.Errorf("observations = %d, span = %v; want 7, 42", got.Observations, got.SpanDays)
	}
	if got.Change != nil || got.TypicalError != nil || got.Slope != nil || got.Band != nil {
		t.Errorf("not_enough_data must carry no change figures: %+v", got)
	}
}

func TestAnalyze_ShortSpanIsNotEnoughData(t *testing.T) {
	got := analyze(t, series([]float64{0, 3, 6, 9, 12, 15, 18, 21}, []float64{100, 101, 102, 103, 104, 105, 106, 107}))
	if got.Classification != progress.NotEnoughData || got.Observations != 8 || got.SpanDays != 21 {
		t.Errorf("8 observations over 21 days: %+v, want not_enough_data", got)
	}
}

func TestAnalyze_ActualElapsedDaysDriveTheFit(t *testing.T) {
	// Days 21 and 42 moved two days later; e1RM is exactly linear in the
	// actual days (100 + 0.2/day), so only a fit on elapsed time is perfect.
	days := []float64{0, 7, 14, 23, 28, 35, 44, 49}
	e1rms := make([]float64, len(days))
	for i, d := range days {
		e1rms[i] = 100 + 0.2*d
	}
	got := analyze(t, series(days, e1rms))
	if got.Slope == nil || !near(*got.Slope, 0.2, 1e-9) {
		t.Errorf("slope = %v, want 0.2 per day", got.Slope)
	}
	if got.TypicalError == nil || !near(*got.TypicalError, 0, 1e-9) {
		t.Errorf("typical error = %v, want 0 (a fit on ordinal sessions would leave residuals)", got.TypicalError)
	}
	if got.Change == nil || !near(*got.Change, 9.8, 1e-9) {
		t.Errorf("change = %v, want 9.8", got.Change)
	}
	if got.SpanDays != 49 || got.Classification != progress.ConfirmedImproving {
		t.Errorf("span = %v, classification = %q", got.SpanDays, got.Classification)
	}
}

func TestAnalyze_ClassificationThresholdsAndDirection(t *testing.T) {
	for _, tc := range []struct {
		ratio float64
		slope float64
		want  string
	}{
		{0.99, 1, progress.NoDetectableChange},
		{1, 1, progress.ProbablyImproving},
		{2, 1, progress.ProbablyImproving},
		{2.01, 1, progress.ConfirmedImproving},
		{1.5, -1, progress.ProbablyDeclining},
		{3, -1, progress.ConfirmedDeclining},
	} {
		change := tc.ratio * 2 * math.Copysign(1, tc.slope)
		if got := progress.Classify(change, 2, tc.slope, progress.DefaultConfig()); got != tc.want {
			t.Errorf("Classify(ratio %v, slope %v) = %q, want %q", tc.ratio, tc.slope, got, tc.want)
		}
	}
}

func TestClassify_ZeroTypicalError(t *testing.T) {
	cfg := progress.DefaultConfig()
	if got := progress.Classify(0, 0, 0, cfg); got != progress.NoDetectableChange {
		t.Errorf("zero change, zero error = %q", got)
	}
	if got := progress.Classify(-0.5, 0, -0.01, cfg); got != progress.ConfirmedDeclining {
		t.Errorf("non-zero change, zero error = %q, want confirmed", got)
	}
}

func TestAnalyze_PerfectlyFlatSeriesIsNoDetectableChange(t *testing.T) {
	got := analyze(t, series(weekly, []float64{100, 100, 100, 100, 100, 100, 100, 100}))
	if got.Classification != progress.NoDetectableChange {
		t.Errorf("classification = %q, want no_detectable_change", got.Classification)
	}
}

func TestAnalyze_WindowDropsOlderObservations(t *testing.T) {
	// Ten weekly sessions; only the last eight fall inside 56 days.
	days := []float64{0, 7, 14, 21, 28, 35, 42, 49, 56, 63}
	e1rms := []float64{50, 50, 100, 101, 102, 103, 104, 105, 106, 107}
	got := analyze(t, series(days, e1rms))
	if got.Observations != 8 || got.SpanDays != 49 {
		t.Fatalf("observations = %d, span = %v; want 8 within the window, spanning 49", got.Observations, got.SpanDays)
	}
	if got.Change == nil || !near(*got.Change, 7, 1e-9) {
		t.Errorf("change = %v, want 7 (older sessions excluded)", got.Change)
	}
}

func TestAnalyze_ConfidenceBandForFittedMean(t *testing.T) {
	obs := series(weekly, []float64{100, 102, 98, 101, 99, 102, 98, 100})
	got := analyze(t, obs)
	if len(got.Band) != len(obs) {
		t.Fatalf("band has %d points, want one per observation", len(got.Band))
	}
	// Residual standard error with n − 2 degrees of freedom; t(0.975, 6).
	slope := -35.0 / 2058
	var sse float64
	for i, d := range weekly {
		r := []float64{100, 102, 98, 101, 99, 102, 98, 100}[i] - (100 + slope*(d-24.5))
		sse += r * r
	}
	s := math.Sqrt(sse / 6)
	half := 2.446911851 * s * math.Sqrt(1.0/8+math.Pow(0-24.5, 2)/2058)
	first := got.Band[0]
	if !first.Date.Equal(obs[0].Date) || first.ElapsedDays != 0 {
		t.Errorf("first band point at %v (%v days)", first.Date, first.ElapsedDays)
	}
	if !near(first.Fitted, 100-slope*24.5, 1e-9) || !near(first.Upper-first.Fitted, half, 1e-6) || !near(first.Fitted-first.Lower, half, 1e-6) {
		t.Errorf("first band point = %+v, want fitted %v ± %v", first, 100-slope*24.5, half)
	}
	// The band is narrowest at the mean elapsed day.
	if mid, edge := got.Band[3].Upper-got.Band[3].Lower, first.Upper-first.Lower; mid >= edge {
		t.Errorf("band width mid %v >= edge %v", mid, edge)
	}
}

func TestStudentTQuantile(t *testing.T) {
	for _, tc := range []struct {
		df   float64
		want float64
	}{
		{1, 12.70620474},
		{6, 2.446911851},
		{10, 2.228138852},
		{30, 2.042272456},
		{1000, 1.962339081},
	} {
		if got := progress.StudentT975(tc.df); !near(got, tc.want, 1e-6) {
			t.Errorf("t(0.975, %v) = %v, want %v", tc.df, got, tc.want)
		}
	}
}

func TestConfigFromEnv(t *testing.T) {
	cfg, err := progress.ConfigFromEnv(func(string) string { return "" })
	if err != nil || cfg != progress.DefaultConfig() {
		t.Errorf("empty env = %+v, %v; want defaults", cfg, err)
	}
	def := progress.DefaultConfig()
	if def.WindowDays != 56 || def.MinObservations != 8 || def.MinSpanDays != 28 ||
		def.ProbableMultiplier != 1 || def.ConfirmedMultiplier != 2 {
		t.Errorf("defaults = %+v", def)
	}

	env := map[string]string{
		"PROGRESS_WINDOW_DAYS":          "84",
		"PROGRESS_MIN_OBSERVATIONS":     "10",
		"PROGRESS_MIN_SPAN_DAYS":        "35",
		"PROGRESS_PROBABLE_MULTIPLIER":  "1.5",
		"PROGRESS_CONFIRMED_MULTIPLIER": "3",
	}
	cfg, err = progress.ConfigFromEnv(func(k string) string { return env[k] })
	want := progress.Config{WindowDays: 84, MinObservations: 10, MinSpanDays: 35, ProbableMultiplier: 1.5, ConfirmedMultiplier: 3}
	if err != nil || cfg != want {
		t.Errorf("ConfigFromEnv = %+v, %v; want %+v", cfg, err, want)
	}

	for key, value := range map[string]string{
		"PROGRESS_WINDOW_DAYS":          "eight weeks",
		"PROGRESS_MIN_OBSERVATIONS":     "2",
		"PROGRESS_CONFIRMED_MULTIPLIER": "0.5",
	} {
		_, err := progress.ConfigFromEnv(func(k string) string {
			if k == key {
				return value
			}
			return ""
		})
		if err == nil {
			t.Errorf("%s=%q: want an error", key, value)
		}
	}
}
