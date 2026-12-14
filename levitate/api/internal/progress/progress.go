// Package progress decides whether a strength trend is real (ADR 031 Task 11).
// It fits ordinary least squares to each session's best e1RM against elapsed
// days and only claims a change that clears the user's own typical error.
package progress

import (
	"fmt"
	"math"
	"strconv"
	"time"
)

// Classifications. Every analysed trend carries exactly one.
const (
	NotEnoughData      = "not_enough_data"
	NoDetectableChange = "no_detectable_change"
	ProbablyImproving  = "probably_improving"
	ProbablyDeclining  = "probably_declining"
	ConfirmedImproving = "confirmed_improving"
	ConfirmedDeclining = "confirmed_declining"
)

// Config is the server's policy for change claims; DefaultConfig holds the
// ADR's values, and ConfigFromEnv overrides them.
type Config struct {
	// WindowDays is the trailing window of sessions fitted.
	WindowDays int
	// MinObservations and MinSpanDays gate any claim at all.
	MinObservations int
	MinSpanDays     int
	// |change| / typical error at or above ProbableMultiplier is "probably",
	// and above ConfirmedMultiplier "confirmed".
	ProbableMultiplier  float64
	ConfirmedMultiplier float64
}

func DefaultConfig() Config {
	return Config{WindowDays: 56, MinObservations: 8, MinSpanDays: 28, ProbableMultiplier: 1, ConfirmedMultiplier: 2}
}

// ConfigFromEnv reads PROGRESS_WINDOW_DAYS, PROGRESS_MIN_OBSERVATIONS,
// PROGRESS_MIN_SPAN_DAYS, PROGRESS_PROBABLE_MULTIPLIER and
// PROGRESS_CONFIRMED_MULTIPLIER; unset ones keep their defaults.
func ConfigFromEnv(getenv func(string) string) (Config, error) {
	cfg := DefaultConfig()
	for key, dst := range map[string]*int{
		"PROGRESS_WINDOW_DAYS":      &cfg.WindowDays,
		"PROGRESS_MIN_OBSERVATIONS": &cfg.MinObservations,
		"PROGRESS_MIN_SPAN_DAYS":    &cfg.MinSpanDays,
	} {
		if v := getenv(key); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return DefaultConfig(), fmt.Errorf("%s: %w", key, err)
			}
			*dst = n
		}
	}
	for key, dst := range map[string]*float64{
		"PROGRESS_PROBABLE_MULTIPLIER":  &cfg.ProbableMultiplier,
		"PROGRESS_CONFIRMED_MULTIPLIER": &cfg.ConfirmedMultiplier,
	} {
		if v := getenv(key); v != "" {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return DefaultConfig(), fmt.Errorf("%s: %w", key, err)
			}
			*dst = f
		}
	}
	switch {
	case cfg.WindowDays < 1 || cfg.MinSpanDays < 0:
		return DefaultConfig(), fmt.Errorf("progress window and span must be positive")
	case cfg.MinObservations < 3:
		// A line through two points has no residuals to estimate error from.
		return DefaultConfig(), fmt.Errorf("PROGRESS_MIN_OBSERVATIONS must be at least 3")
	case cfg.ProbableMultiplier <= 0 || cfg.ConfirmedMultiplier < cfg.ProbableMultiplier:
		return DefaultConfig(), fmt.Errorf("progress multipliers must satisfy 0 < probable <= confirmed")
	}
	return cfg, nil
}

// Observation is one session's best qualifying e1RM.
type Observation struct {
	Date time.Time
	E1RM float64
}

// BandPoint is the fitted mean at an observation date with its two-sided 95%
// confidence interval.
type BandPoint struct {
	Date        time.Time `json:"date"`
	ElapsedDays float64   `json:"elapsed_days"`
	Fitted      float64   `json:"fitted"`
	Lower       float64   `json:"lower"`
	Upper       float64   `json:"upper"`
}

// Trend is the only shape a change figure leaves the server in: Change is
// never set without its classification, typical error, observation count,
// span and confidence band. For not_enough_data every figure is nil.
type Trend struct {
	Classification string      `json:"classification"`
	Observations   int         `json:"observations"`
	SpanDays       float64     `json:"span_days"`
	Change         *float64    `json:"change"`
	TypicalError   *float64    `json:"typical_error"`
	Slope          *float64    `json:"slope_per_day"`
	Band           []BandPoint `json:"band"`
}

const day = 24 * time.Hour

// Analyze fits the observations inside the trailing window ending at asOf.
// Observations must be in date order. Missing weeks stay gaps: x is the actual
// elapsed time since the first observation, never the session's ordinal.
func Analyze(observations []Observation, asOf time.Time, cfg Config) Trend {
	var obs []Observation
	for _, o := range observations {
		if InWindow(o.Date, asOf, cfg) {
			obs = append(obs, o)
		}
	}
	trend := Trend{Classification: NotEnoughData, Observations: len(obs)}
	if len(obs) == 0 {
		return trend
	}
	first := obs[0].Date
	xs := make([]float64, len(obs))
	for i, o := range obs {
		xs[i] = o.Date.Sub(first).Hours() / 24
	}
	trend.SpanDays = xs[len(xs)-1]
	if len(obs) < cfg.MinObservations || trend.SpanDays < float64(cfg.MinSpanDays) {
		return trend
	}

	n := float64(len(obs))
	var meanX, meanY float64
	for i, o := range obs {
		meanX += xs[i]
		meanY += o.E1RM
	}
	meanX /= n
	meanY /= n
	var sxx, sxy float64
	for i, o := range obs {
		sxx += (xs[i] - meanX) * (xs[i] - meanX)
		sxy += (xs[i] - meanX) * (o.E1RM - meanY)
	}
	slope := sxy / sxx
	fitted := func(x float64) float64 { return meanY + slope*(x-meanX) }
	var sse float64
	for i, o := range obs {
		r := o.E1RM - fitted(xs[i])
		sse += r * r
	}
	// Typical error: the sample standard deviation of the residuals.
	typicalError := math.Sqrt(sse / (n - 1))
	change := fitted(trend.SpanDays) - fitted(0)

	// The band is the ordinary confidence interval for the mean response, from
	// the regression's residual standard error on n − 2 degrees of freedom.
	s := math.Sqrt(sse / (n - 2))
	tq := StudentT975(n - 2)
	for i, o := range obs {
		y := fitted(xs[i])
		half := tq * s * math.Sqrt(1/n+(xs[i]-meanX)*(xs[i]-meanX)/sxx)
		trend.Band = append(trend.Band, BandPoint{Date: o.Date, ElapsedDays: xs[i], Fitted: y, Lower: y - half, Upper: y + half})
	}
	trend.Change, trend.TypicalError, trend.Slope = &change, &typicalError, &slope
	trend.Classification = Classify(change, typicalError, slope, cfg)
	return trend
}

// InWindow reports whether date falls in the trailing window ending at asOf.
func InWindow(date, asOf time.Time, cfg Config) bool {
	return date.After(asOf.Add(-time.Duration(cfg.WindowDays)*day)) && !date.After(asOf)
}

// negligible is the floating-point zero for an e1RM-scale quantity: a perfect
// fit leaves residuals of ~1e-14, not 0.
const negligible = 1e-9

// Classify grades a change by |change| / typical error, taking direction from
// the slope. With no typical error, any non-zero change is confirmed.
func Classify(change, typicalError, slope float64, cfg Config) string {
	if math.Abs(change) < negligible {
		return NoDetectableChange
	}
	improving := slope > 0
	if typicalError < negligible {
		return pick(improving, ConfirmedImproving, ConfirmedDeclining)
	}
	ratio := math.Abs(change) / typicalError
	switch {
	case ratio < cfg.ProbableMultiplier:
		return NoDetectableChange
	case ratio <= cfg.ConfirmedMultiplier:
		return pick(improving, ProbablyImproving, ProbablyDeclining)
	default:
		return pick(improving, ConfirmedImproving, ConfirmedDeclining)
	}
}

func pick(improving bool, up, down string) string {
	if improving {
		return up
	}
	return down
}

// StudentT975 is the 0.975 quantile of Student's t with df degrees of freedom,
// found by bisection on the CDF: P(T > t) = I_{df/(df+t²)}(df/2, 1/2) / 2.
func StudentT975(df float64) float64 {
	lo, hi := 0.0, 1e4
	for range 200 {
		mid := (lo + hi) / 2
		if regIncBeta(df/(df+mid*mid), df/2, 0.5)/2 > 0.025 {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}

// regIncBeta is the regularized incomplete beta function I_x(a, b), by the
// continued fraction (Numerical Recipes betai/betacf).
func regIncBeta(x, a, b float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	la, _ := math.Lgamma(a + b)
	lb, _ := math.Lgamma(a)
	lc, _ := math.Lgamma(b)
	front := math.Exp(la - lb - lc + a*math.Log(x) + b*math.Log(1-x))
	if x < (a+1)/(a+b+2) {
		return front * betaCF(x, a, b) / a
	}
	return 1 - front*betaCF(1-x, b, a)/b
}

func betaCF(x, a, b float64) float64 {
	const tiny = 1e-300
	c, d := 1.0, 1-(a+b)*x/(a+1)
	if math.Abs(d) < tiny {
		d = tiny
	}
	d = 1 / d
	h := d
	for m := 1; m <= 300; m++ {
		fm := float64(m)
		for _, aa := range []float64{
			fm * (b - fm) * x / ((a + 2*fm - 1) * (a + 2*fm)),
			-(a + fm) * (a + b + fm) * x / ((a + 2*fm) * (a + 2*fm + 1)),
		} {
			d = 1 + aa*d
			if math.Abs(d) < tiny {
				d = tiny
			}
			c = 1 + aa/c
			if math.Abs(c) < tiny {
				c = tiny
			}
			d = 1 / d
			h *= d * c
		}
		if math.Abs(d*c-1) < 1e-15 {
			break
		}
	}
	return h
}
