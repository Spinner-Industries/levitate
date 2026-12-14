package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

// crashReportMaxBody caps PUT /crash-reports/{id}: the app trims a payload to
// 256 KB, and the rest is room for the envelope and JSON escaping.
const crashReportMaxBody = 300 * 1024

// CrashReportHandler takes MetricKit crash, hang and exit reports from the iOS
// app (ADR 048) and serves them to admins.
type CrashReportHandler struct {
	store *db.CrashReportStore
}

func NewCrashReportHandler(store *db.CrashReportStore) *CrashReportHandler {
	return &CrashReportHandler{store: store}
}

// writeCrashReportStoreError maps CrashReportStore errors to statuses.
func writeCrashReportStoreError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
	case errors.Is(err, db.ErrInvalidCrashReport):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, db.ErrCrashReportLimit):
		http.Error(w, err.Error(), http.StatusTooManyRequests)
	case errors.Is(err, db.ErrCrashReportIDTaken):
		http.Error(w, err.Error(), http.StatusConflict)
	default:
		telemetry.Logf(r.Context(), "writeCrashReportStoreError: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
	}
}

type crashReportRequest struct {
	Kind        string          `json:"kind"`
	AppVersion  string          `json:"app_version"`
	AppBuild    string          `json:"app_build"`
	OSVersion   string          `json:"os_version"`
	DeviceModel string          `json:"device_model"`
	Environment string          `json:"environment"`
	OccurredAt  *time.Time      `json:"occurred_at"`
	Payload     json.RawMessage `json:"payload"`
}

// Submit stores the caller's report under the client-generated id in the path:
// 201 when stored, 200 when that id was already stored, 429 past the daily
// limit. Each new report gets one summary line in the log for Grafana.
func (h *CrashReportHandler) Submit(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "id must be a UUID", http.StatusBadRequest)
		return
	}
	var req crashReportRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, crashReportMaxBody)).Decode(&req); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "crash report is too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	report, created, err := h.store.Submit(r.Context(), id.String(), authmiddleware.GetUserID(r), db.CrashReportInput{
		Kind: req.Kind, AppVersion: req.AppVersion, AppBuild: req.AppBuild, OSVersion: req.OSVersion,
		DeviceModel: req.DeviceModel, Environment: req.Environment, OccurredAt: req.OccurredAt, Payload: req.Payload,
	})
	if err != nil {
		writeCrashReportStoreError(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
		logCrashReport(r.Context(), report, req.Payload)
	}
	writeBugReportJSON(w, status, map[string]any{"id": report.ID, "received_at": report.ReceivedAt})
}

// logCrashReport writes the report's event=ios_crash_report summary line. It
// carries the extracted fields and, for exit_metrics, the per-reason counts —
// never the payload itself.
func logCrashReport(ctx context.Context, report *db.CrashReport, payload json.RawMessage) {
	var b strings.Builder
	field := func(key, value string) { fmt.Fprintf(&b, " %s=%s", key, logfmtValue(value)) }
	optionalInt := func(key string, value *int) {
		if value != nil {
			field(key, strconv.Itoa(*value))
		}
	}
	b.WriteString("event=ios_crash_report")
	field("kind", report.Kind)
	field("user_id", report.UserID)
	field("app_version", report.AppVersion)
	field("app_build", report.AppBuild)
	field("os_version", report.OSVersion)
	field("device_model", report.DeviceModel)
	occurredAt := ""
	if report.OccurredAt != nil {
		occurredAt = report.OccurredAt.UTC().Format(time.RFC3339)
	}
	field("occurred_at", occurredAt)
	switch report.Kind {
	case db.CrashReportKindCrash:
		optionalInt("exception_type", report.ExceptionType)
		optionalInt("signal", report.Signal)
		if report.TopFrame != nil {
			field("top_frame", *report.TopFrame)
		}
	case db.CrashReportKindHang:
		optionalInt("hang_duration_ms", report.HangDurationMS)
	case db.CrashReportKindExitMetrics:
		for _, c := range db.CrashExitCounts(payload) {
			fmt.Fprintf(&b, " fg_%s=%d bg_%s=%d", c.Reason, c.Foreground, c.Reason, c.Background)
		}
	}
	telemetry.Logf(ctx, "%s", b.String())
}

// logfmtValue quotes a value the app supplied when it is empty or would
// otherwise break the line's key=value parsing.
func logfmtValue(s string) string {
	if s == "" || strings.IndexFunc(s, func(r rune) bool { return r <= ' ' || r == '"' || r == '=' || r == '\\' || r == 0x7f }) >= 0 {
		return strconv.Quote(s)
	}
	return s
}

// AdminList returns reports newest first, without payloads (?kind=,
// ?app_build=, ?top_frame=, ?user_id=, ?since= RFC 3339, ?limit=, ?offset=).
func (h *CrashReportHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	q := db.CrashReportQuery{
		Kind: query.Get("kind"), AppBuild: query.Get("app_build"), TopFrame: query.Get("top_frame"),
		UserID: query.Get("user_id"), Limit: 50,
	}
	if q.Kind != "" && !slices.Contains(db.CrashReportKinds, q.Kind) {
		http.Error(w, "kind must be one of "+strings.Join(db.CrashReportKinds, ", "), http.StatusBadRequest)
		return
	}
	if q.UserID != "" && uuid.Validate(q.UserID) != nil {
		http.Error(w, "user_id must be a UUID", http.StatusBadRequest)
		return
	}
	if raw := query.Get("since"); raw != "" {
		since, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			http.Error(w, "since must be an RFC 3339 time", http.StatusBadRequest)
			return
		}
		q.Since = &since
	}
	if raw := query.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			http.Error(w, "limit must be between 1 and 100", http.StatusBadRequest)
			return
		}
		q.Limit = n
	}
	if raw := query.Get("offset"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			http.Error(w, "offset must be zero or greater", http.StatusBadRequest)
			return
		}
		q.Offset = n
	}
	reports, total, err := h.store.List(r.Context(), q)
	if err != nil {
		writeCrashReportStoreError(w, r, err)
		return
	}
	writeBugReportJSON(w, http.StatusOK, map[string]any{"crash_reports": reports, "total": total})
}

// AdminGet returns one report with its payload.
func (h *CrashReportHandler) AdminGet(w http.ResponseWriter, r *http.Request) {
	id, ok := bugReportID(w, r)
	if !ok {
		return
	}
	report, err := h.store.Get(r.Context(), id)
	if err != nil {
		writeCrashReportStoreError(w, r, err)
		return
	}
	writeBugReportJSON(w, http.StatusOK, report)
}
