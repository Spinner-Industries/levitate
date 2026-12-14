// Package telemetry exports HTTP metrics from the API to the OpenTelemetry
// collector.
//
// Unlike the agents — which are CronJobs that push once and exit — the API is a
// long-running Deployment, so the periodic exporter does the work and there is
// no flush-before-exit problem. Shutdown still flushes so a rolling restart does
// not drop the last interval.
//
// If OTEL_EXPORTER_OTLP_ENDPOINT is unset, Init returns a no-op shutdown and
// Middleware still writes request logs without recording metrics. The API must
// start and serve normally whether or not the observability stack exists.
package telemetry

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

var (
	requests             *zeroStartCounter
	requestsByAppVersion *zeroStartCounter
	duration             metric.Float64Histogram
	enabled              bool
	gauges               []gauge
)

// gauge is a value read from outside the request path on every collection,
// like the age of the oldest open user report (#3403).
type gauge struct {
	name, description string
	read              func(context.Context) (float64, error)
}

// RegisterGauge exports what read returns as name on every collection, every
// 30s. Call it before Init. A failed read skips that collection, so the
// series goes missing rather than reading 0.
func RegisterGauge(name, description string, read func(context.Context) (float64, error)) {
	gauges = append(gauges, gauge{name: name, description: description, read: read})
}

// durationBuckets are http.server.duration's boundaries, in seconds. The SDK's
// default (0, 5, 10, 25, …) is sized for milliseconds, which put every request
// under 5s in one bucket and made every quantile read ~4.75s (#2964, #2965, #2968). These are
// Prometheus's defaults, which start at 5ms, plus 0.075, 0.75 and 7.5 for finer
// quantiles around typical handler times (#2981). A query whose window reaches
// back before an environment's deploy of this exact list still sums series with
// different `le` sets, and its quantiles are artefacts (~4.75s while the old
// millisecond series are in it); a [7d] quantile is meaningful only 7 days after
// the last change here reached that environment (#2978).
var durationBuckets = []float64{
	0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10,
}

var appVersionPattern = regexp.MustCompile(`^\d+\.\d+(\.\d+)?$`)
var appBuildPattern = regexp.MustCompile(`^\d+$`)

// Init configures the meter provider. The returned func flushes and shuts it
// down; call it on server exit. Safe to call when telemetry is not configured.
func Init(ctx context.Context, serviceName string) func(context.Context) error {
	noop := func(context.Context) error { return nil }

	endpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if endpoint == "" {
		log.Printf("telemetry: OTEL_EXPORTER_OTLP_ENDPOINT unset — metrics disabled")
		return noop
	}

	// The SDK wants host:port plus an insecure flag, not a URL. In-cluster
	// traffic to the collector is plaintext on the pod network.
	target := endpoint
	insecure := false
	switch {
	case len(target) > 7 && target[:7] == "http://":
		target, insecure = target[7:], true
	case len(target) > 8 && target[:8] == "https://":
		target = target[8:]
	}

	exp, err := otlpmetrichttp.New(ctx,
		otlpmetrichttp.WithEndpoint(target),
		func() otlpmetrichttp.Option {
			if insecure {
				return otlpmetrichttp.WithInsecure()
			}
			return otlpmetrichttp.WithTLSClientConfig(nil)
		}(),
	)
	if err != nil {
		// Telemetry must never stop the API from serving traffic.
		log.Printf("telemetry: exporter init failed (%v) — metrics disabled", err)
		return noop
	}

	res, err := resource.Merge(resource.Default(), resource.NewWithAttributes(
		semconv.SchemaURL,
		semconv.ServiceName(serviceName),
	))
	if err != nil {
		res = resource.Default()
	}

	provider := sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(res),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exp,
			sdkmetric.WithInterval(30*time.Second))),
	)

	if err := setMeter(provider.Meter("levitate-api")); err != nil {
		log.Printf("telemetry: instrument init failed (%v) — metrics disabled", err)
		return noop
	}

	enabled = true
	log.Printf("telemetry: enabled for %s -> %s", serviceName, endpoint)
	return provider.Shutdown
}

func setMeter(meter metric.Meter) error {
	var err error
	requests, err = newZeroStartCounter(meter, "http.server.requests",
		"HTTP requests handled, by route and status")
	if err != nil {
		return err
	}
	requestsByAppVersion, err = newZeroStartCounter(meter, "levitate.requests_by_app_version",
		"HTTP requests handled, by app version and build")
	if err != nil {
		return err
	}
	duration, err = meter.Float64Histogram("http.server.duration",
		metric.WithUnit("s"),
		metric.WithDescription("HTTP request handling duration"),
		metric.WithExplicitBucketBoundaries(durationBuckets...))
	if err != nil {
		return err
	}
	for _, g := range gauges {
		if _, err := meter.Float64ObservableGauge(g.name,
			metric.WithDescription(g.description),
			metric.WithFloat64Callback(g.observe)); err != nil {
			return err
		}
	}
	enabled = true
	return nil
}

func (g gauge) observe(ctx context.Context, o metric.Float64Observer) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	v, err := g.read(ctx)
	if err != nil {
		log.Printf("telemetry: gauge %s: %v", g.name, err)
		return nil
	}
	o.Observe(v)
	return nil
}

// zeroStartCounter is a request counter whose every series is exported at 0
// once before it carries its first count.
//
// A plain Int64Counter's series first appears already at 1, and Prometheus's
// increase() and rate() measure only the change *between* samples — so the
// first increment of every series is invisible to them. Most 5xx series are
// one-off errors on a route, and each new pod starts its series over, so an
// increase()-based query or alert missed nearly every server error (#2813).
//
// It is an observable counter over its own totals: a series first seen since
// the last collection reports 0, and its real total from the next one (30s
// later) on. The count is delayed one export interval, never lost, except for
// a series first seen in the last interval before the pod exits.
type zeroStartCounter struct {
	mu     sync.Mutex
	series map[attribute.Distinct]*zeroStartSeries
}

type zeroStartSeries struct {
	attrs    attribute.Set
	total    int64
	reported bool
}

func newZeroStartCounter(meter metric.Meter, name, description string) (*zeroStartCounter, error) {
	c := &zeroStartCounter{series: map[attribute.Distinct]*zeroStartSeries{}}
	_, err := meter.Int64ObservableCounter(name,
		metric.WithDescription(description),
		metric.WithInt64Callback(c.observe))
	return c, err
}

// Add counts one request against the series for attrs.
func (c *zeroStartCounter) Add(attrs attribute.Set) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.series[attrs.Equivalent()]
	if !ok {
		s = &zeroStartSeries{attrs: attrs}
		c.series[attrs.Equivalent()] = s
	}
	s.total++
}

func (c *zeroStartCounter) observe(_ context.Context, o metric.Int64Observer) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range c.series {
		if !s.reported {
			s.reported = true
			o.Observe(0, metric.WithAttributeSet(s.attrs))
			continue
		}
		o.Observe(s.total, metric.WithAttributeSet(s.attrs))
	}
	return nil
}

// statusRecorder captures the status code, which net/http does not expose after
// the fact. Defaults to 200 because a handler that writes a body without ever
// calling WriteHeader has still returned 200.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

// Flush forwards to the wrapped writer when it supports flushing, so streaming
// handlers keep working through the middleware.
func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func statusClass(code int) string {
	switch {
	case code >= 500:
		return "5xx"
	case code >= 400:
		return "4xx"
	case code >= 300:
		return "3xx"
	case code >= 200:
		return "2xx"
	default:
		return "1xx"
	}
}

// Middleware records a counter and a duration histogram per request.
//
// The route label is chi's *pattern* (/movements/{id}), never the raw path.
// That distinction is the difference between a bounded label set and an
// unbounded one: this API is on the public internet, and scanners probe
// thousands of distinct nonexistent URLs. Labelling by raw path would mint a
// new Prometheus series per probe and eventually take the TSDB down. Requests
// that match no route have no pattern at all, so they collapse to the single
// literal "unmatched".
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		elapsed := time.Since(started).Seconds()
		appVersion := normalizeAppVersion(r.Header.Get("X-App-Version"))
		appBuild := normalizeAppBuild(r.Header.Get("X-App-Build"))
		log.Printf("request method=%s path=%s status=%d duration=%s app_version=%s app_build=%s user=%s request_id=%s",
			r.Method, logPath(r.URL.Path), rec.status, time.Since(started).Round(time.Millisecond),
			appVersion, appBuild, requestUser(r), RequestIDFrom(r.Context()))

		if !enabled {
			return
		}

		route := "unmatched"
		if rctx := chi.RouteContext(r.Context()); rctx != nil {
			if p := rctx.RoutePattern(); p != "" {
				route = p
			}
		}

		requests.Add(attribute.NewSet(
			attribute.String("method", r.Method),
			attribute.String("route", route),
			attribute.String("status", strconv.Itoa(rec.status)),
			attribute.String("status_class", statusClass(rec.status)),
		))
		requestsByAppVersion.Add(attribute.NewSet(
			attribute.String("app_version", appVersion),
			attribute.String("app_build", appBuild),
		))
		// Duration carries no status labels — keeping it to method+route means
		// one histogram (and its buckets) per route rather than one per route
		// per status code.
		duration.Record(r.Context(), elapsed, metric.WithAttributes(
			attribute.String("method", r.Method),
			attribute.String("route", route),
		))
	})
}

// maxLoggedPathLen bounds the path in the access log. The path is the one log
// field anyone on the internet chooses, and the health monitor hands these
// lines to Claude (#3381).
const maxLoggedPathLen = 200

// logPath is the decoded path made safe for a single log line: control
// characters (a %0A in the URL decodes to a real newline) are dropped, so a
// request cannot forge a line of its own, and the rest is cut to
// maxLoggedPathLen bytes.
func logPath(path string) string {
	path = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, path)
	if len(path) <= maxLoggedPathLen {
		return path
	}
	cut := maxLoggedPathLen
	for cut > 0 && !utf8.RuneStart(path[cut]) {
		cut--
	}
	return path[:cut] + "..."
}

func normalizeAppVersion(value string) string {
	if value == "" {
		return "unknown"
	}
	if !appVersionPattern.MatchString(value) {
		return "other"
	}
	return value
}

func normalizeAppBuild(value string) string {
	if value == "" {
		return "unknown"
	}
	if !appBuildPattern.MatchString(value) {
		return "other"
	}
	return value
}

func requestUser(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		return "unknown"
	}
	token, _, err := jwt.NewParser().ParseUnverified(strings.TrimPrefix(auth, "Bearer "), jwt.MapClaims{})
	if err != nil {
		return "unknown"
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return "unknown"
	}
	subject, ok := claims["sub"].(string)
	if !ok || subject == "" {
		return "unknown"
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(subject)))[:16]
}
