package telemetry

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestMiddlewareRecordsAppVersion(t *testing.T) {
	tests := []struct {
		name        string
		version     string
		build       string
		wantVersion string
		wantBuild   string
	}{
		{name: "present", version: "1.2.3", build: "456", wantVersion: "1.2.3", wantBuild: "456"},
		{name: "absent", wantVersion: "unknown", wantBuild: "unknown"},
		{name: "malformed", version: "not-a-version", build: "bad-build", wantVersion: "other", wantBuild: "other"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := metric.NewManualReader()
			provider := metric.NewMeterProvider(metric.WithReader(reader))
			if err := setMeter(provider.Meter("test")); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				enabled = false
				_ = provider.Shutdown(context.Background())
			})

			var logs bytes.Buffer
			oldOutput := log.Writer()
			log.SetOutput(&logs)
			t.Cleanup(func() { log.SetOutput(oldOutput) })

			req := httptest.NewRequest(http.MethodGet, "/levitate/health", nil)
			if tt.version != "" {
				req.Header.Set("X-App-Version", tt.version)
			}
			if tt.build != "" {
				req.Header.Set("X-App-Build", tt.build)
			}
			response := httptest.NewRecorder()
			Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})).ServeHTTP(response, req)

			for _, want := range []string{"app_version=" + tt.wantVersion, "app_build=" + tt.wantBuild} {
				if !strings.Contains(logs.String(), want) {
					t.Fatalf("log %q does not contain %q", logs.String(), want)
				}
			}

			var data metricdata.ResourceMetrics
			if err := reader.Collect(context.Background(), &data); err != nil {
				t.Fatal(err)
			}
			attrs := appVersionMetricAttributes(t, data)
			if got, _ := attrs.Value(attribute.Key("app_version")); got.AsString() != tt.wantVersion {
				t.Errorf("app_version = %q, want %q", got.AsString(), tt.wantVersion)
			}
			if got, _ := attrs.Value(attribute.Key("app_build")); got.AsString() != tt.wantBuild {
				t.Errorf("app_build = %q, want %q", got.AsString(), tt.wantBuild)
			}
		})
	}
}

// The access log is read by the health monitor's Claude run (#3381), and the
// path is the one field anyone on the internet chooses. A decoded newline must
// not start a line of its own, and a long path must not fill the log.
func TestMiddlewareLogsPathOnOneLineTruncated(t *testing.T) {
	var logs bytes.Buffer
	oldOutput := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(oldOutput) })

	target := "/levitate/a%0Ainjected%0D%09line" + strings.Repeat("x", 5000)
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if !strings.Contains(req.URL.Path, "\n") {
		t.Fatalf("decoded path %q carries no newline; the test is not testing anything", req.URL.Path[:40])
	}
	Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})).ServeHTTP(httptest.NewRecorder(), req)

	line := strings.TrimSuffix(logs.String(), "\n")
	if strings.ContainsAny(line, "\n\r\t") {
		t.Fatalf("log line carries a control character: %q", line[:120])
	}
	path := strings.Fields(line[strings.Index(line, "path="):])[0]
	if want := "path=/levitate/ainjectedline"; !strings.HasPrefix(path, want) {
		t.Errorf("path = %q, want prefix %q", path[:60], want)
	}
	if got := len(strings.TrimPrefix(path, "path=")); got > maxLoggedPathLen+len("...") {
		t.Errorf("logged path is %d bytes, want at most %d", got, maxLoggedPathLen+len("..."))
	}
	if !strings.Contains(line, "status=404") {
		t.Errorf("log %q lost the fields after the path", line[len(line)-120:])
	}
}

func appVersionMetricAttributes(t *testing.T, data metricdata.ResourceMetrics) attribute.Set {
	t.Helper()
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != "levitate.requests_by_app_version" {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok || len(sum.DataPoints) != 1 {
				t.Fatalf("unexpected app version metric data: %#v", m.Data)
			}
			return sum.DataPoints[0].Attributes
		}
	}
	t.Fatal("app version metric not found")
	return attribute.NewSet()
}

// increase() and rate() only count the change between samples, so a series
// that first appears at 1 hides its first request. Every series must export a
// 0 before it carries a count (#2813).
func TestRequestCounterExportsZeroBeforeFirstCount(t *testing.T) {
	reader := metric.NewManualReader()
	provider := metric.NewMeterProvider(metric.WithReader(reader))
	if err := setMeter(provider.Meter("test")); err != nil {
		t.Fatal(err)
	}
	oldOutput := log.Writer()
	log.SetOutput(io.Discard)
	t.Cleanup(func() {
		enabled = false
		log.SetOutput(oldOutput)
		_ = provider.Shutdown(context.Background())
	})

	handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	serve := func(path string) {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}
	collect := func() map[string]int64 {
		t.Helper()
		var data metricdata.ResourceMetrics
		if err := reader.Collect(context.Background(), &data); err != nil {
			t.Fatal(err)
		}
		return requestCountsByStatus(t, data)
	}

	serve("/ok")
	serve("/fail")
	if got, want := collect(), map[string]int64{"200": 0, "500": 0}; !maps.Equal(got, want) {
		t.Fatalf("first collection = %v, want %v", got, want)
	}

	serve("/ok")
	if got, want := collect(), map[string]int64{"200": 2, "500": 1}; !maps.Equal(got, want) {
		t.Fatalf("second collection = %v, want %v", got, want)
	}

	serve("/fail")
	if got, want := collect(), map[string]int64{"200": 2, "500": 2}; !maps.Equal(got, want) {
		t.Fatalf("third collection = %v, want %v", got, want)
	}
}

func requestCountsByStatus(t *testing.T, data metricdata.ResourceMetrics) map[string]int64 {
	t.Helper()
	counts := map[string]int64{}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != "http.server.requests" {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok || !sum.IsMonotonic || sum.Temporality != metricdata.CumulativeTemporality {
				t.Fatalf("unexpected request metric data: %#v", m.Data)
			}
			for _, dp := range sum.DataPoints {
				status, _ := dp.Attributes.Value(attribute.Key("status"))
				counts[status.AsString()] += dp.Value
			}
		}
	}
	return counts
}

// The duration histogram is in seconds, but the SDK's default boundaries
// (0, 5, 10, 25, …) are sized for milliseconds, so every sub-5s request landed
// in the (0, 5] bucket and histogram_quantile(0.95, …) read 4.75s for a
// handler that takes 72µs (#2965).
func TestDurationHistogramUsesSecondBuckets(t *testing.T) {
	reader := metric.NewManualReader()
	provider := metric.NewMeterProvider(metric.WithReader(reader))
	if err := setMeter(provider.Meter("test")); err != nil {
		t.Fatal(err)
	}
	oldOutput := log.Writer()
	log.SetOutput(io.Discard)
	t.Cleanup(func() {
		enabled = false
		log.SetOutput(oldOutput)
		_ = provider.Shutdown(context.Background())
	})

	Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/levitate/health", nil))

	var data metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &data); err != nil {
		t.Fatal(err)
	}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != "http.server.duration" {
				continue
			}
			hist, ok := m.Data.(metricdata.Histogram[float64])
			if !ok || len(hist.DataPoints) != 1 {
				t.Fatalf("unexpected duration metric data: %#v", m.Data)
			}
			dp := hist.DataPoints[0]
			want := []float64{0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10}
			if !slices.Equal(dp.Bounds, want) {
				t.Fatalf("bounds = %v, want %v (#2981)", dp.Bounds, want)
			}
			if dp.Bounds[0] > 0.005 {
				t.Fatalf("first bound %v s cannot resolve a fast handler", dp.Bounds[0])
			}
			if dp.BucketCounts[0] != 1 {
				t.Fatalf("bucket counts = %v, want the request in the first bucket", dp.BucketCounts)
			}
			return
		}
	}
	t.Fatal("duration metric not found")
}

// A registered gauge reads its value on each collection, and a failed read
// leaves that collection without the series rather than reporting 0 (#3403).
func TestRegisteredGaugeReadsOnCollection(t *testing.T) {
	value, fail := 90000.0, false
	gauges = nil
	RegisterGauge("levitate.test_gauge", "test", func(context.Context) (float64, error) {
		if fail {
			return 0, errors.New("db down")
		}
		return value, nil
	})
	reader := metric.NewManualReader()
	provider := metric.NewMeterProvider(metric.WithReader(reader))
	if err := setMeter(provider.Meter("test")); err != nil {
		t.Fatal(err)
	}
	oldOutput := log.Writer()
	log.SetOutput(io.Discard)
	t.Cleanup(func() {
		gauges = nil
		enabled = false
		log.SetOutput(oldOutput)
		_ = provider.Shutdown(context.Background())
	})

	collect := func() []float64 {
		t.Helper()
		var data metricdata.ResourceMetrics
		if err := reader.Collect(context.Background(), &data); err != nil {
			t.Fatal(err)
		}
		var got []float64
		for _, scope := range data.ScopeMetrics {
			for _, m := range scope.Metrics {
				if m.Name != "levitate.test_gauge" {
					continue
				}
				for _, dp := range m.Data.(metricdata.Gauge[float64]).DataPoints {
					got = append(got, dp.Value)
				}
			}
		}
		return got
	}

	if got := collect(); !slices.Equal(got, []float64{90000}) {
		t.Fatalf("first collection = %v, want [90000]", got)
	}
	value = 0
	if got := collect(); !slices.Equal(got, []float64{0}) {
		t.Fatalf("after the value drops = %v, want [0]", got)
	}
	fail = true
	if got := collect(); len(got) != 0 {
		t.Fatalf("after a failed read = %v, want no data point", got)
	}
}
