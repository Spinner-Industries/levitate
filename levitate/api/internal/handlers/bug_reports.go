package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

// bugReportMaxBody caps PUT /bug-reports/{id}. It must exceed the largest
// report the store accepts, because the app drops a report on 413: a 400 KiB
// screenshot is 546,136 bytes base64-encoded (more if the encoder escapes
// "/"), the log up to 64 KiB, the description 4,000 code points (16 KB of
// UTF-8, more if JSON escapes it), what they expected 1,000 code points (4 KB),
// and about 1 KB of other fields — some 634 KB at the limits. 768 KiB leaves room for escaping.
const bugReportMaxBody = 768 * 1024

// BugReportHandler takes in-app bug reports and serves them to the
// admin queue and to triage automation.
type BugReportHandler struct {
	store *db.BugReportStore
}

func NewBugReportHandler(store *db.BugReportStore) *BugReportHandler {
	return &BugReportHandler{store: store}
}

func writeBugReportJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// writeBugReportStoreError maps BugReportStore errors to statuses.
func writeBugReportStoreError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
	case errors.Is(err, db.ErrInvalidBugReport):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, db.ErrBugReportLimit):
		http.Error(w, err.Error(), http.StatusTooManyRequests)
	case errors.Is(err, db.ErrBugReportIDTaken):
		http.Error(w, err.Error(), http.StatusConflict)
	default:
		telemetry.Logf(r.Context(), "writeBugReportStoreError: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
	}
}

func bugReportID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return "", false
	}
	return id, true
}

type bugReportRequest struct {
	// Kind is optional: app versions from before ideas send none, which is a bug.
	Kind        string          `json:"kind"`
	Description string          `json:"description"`
	Expected    string          `json:"expected"`
	AppVersion  string          `json:"app_version"`
	Build       string          `json:"build"`
	OSVersion   string          `json:"os_version"`
	DeviceModel string          `json:"device_model"`
	Environment string          `json:"environment"`
	Screen      string          `json:"screen"`
	Log         json.RawMessage `json:"log"`
	// Screenshot is a base64-encoded JPEG; encoding/json decodes it.
	Screenshot []byte `json:"screenshot"`
}

// Submit stores the caller's report under the client-generated id in the path:
// 201 when stored, 200 when that id was already stored, 429 past the daily
// limit.
func (h *BugReportHandler) Submit(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "id must be a UUID", http.StatusBadRequest)
		return
	}
	var req bugReportRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, bugReportMaxBody)).Decode(&req); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "bug report is too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	report, created, err := h.store.Submit(r.Context(), id.String(), authmiddleware.GetUserID(r), db.BugReportInput{
		Kind: req.Kind, Description: req.Description, Expected: req.Expected, AppVersion: req.AppVersion, Build: req.Build, OSVersion: req.OSVersion,
		DeviceModel: req.DeviceModel, Environment: req.Environment, Screen: req.Screen, Log: req.Log,
		Screenshot: req.Screenshot,
	})
	if err != nil {
		writeBugReportStoreError(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	// The author gets an acknowledgement, not the triage fields.
	writeBugReportJSON(w, status, map[string]any{"id": report.ID, "created_at": report.CreatedAt})
}

// AdminList returns reports newest first (?status=, ?kind=, ?q=, ?limit=, ?offset=).
// ?exclude_qa=true leaves out the QA users' reports: automated QA on
// staging seeds reports to check the admin queue, and triage must not
// file them as bugs or triage them out from under the check.
func (h *BugReportHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	status := query.Get("status")
	if status != "" && !slices.Contains(db.BugReportStatuses, status) {
		http.Error(w, "status must be one of "+strings.Join(db.BugReportStatuses, ", "), http.StatusBadRequest)
		return
	}
	kind := query.Get("kind")
	if kind != "" && !slices.Contains(db.BugReportKinds, kind) {
		http.Error(w, "kind must be one of "+strings.Join(db.BugReportKinds, ", "), http.StatusBadRequest)
		return
	}
	limit := 50
	if raw := query.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			http.Error(w, "limit must be between 1 and 100", http.StatusBadRequest)
			return
		}
		limit = n
	}
	offset := 0
	if raw := query.Get("offset"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			http.Error(w, "offset must be zero or greater", http.StatusBadRequest)
			return
		}
		offset = n
	}
	var exclude []string
	switch query.Get("exclude_qa") {
	case "", "false":
	case "true":
		exclude = []string{qaPrimary.email, qaSecond.email}
	default:
		http.Error(w, "exclude_qa must be true or false", http.StatusBadRequest)
		return
	}
	reports, total, err := h.store.List(r.Context(), db.BugReportQuery{
		Status: status, Kind: kind, Q: strings.TrimSpace(query.Get("q")), ExcludeEmails: exclude, Limit: limit, Offset: offset,
	})
	if err != nil {
		writeBugReportStoreError(w, r, err)
		return
	}
	writeBugReportJSON(w, http.StatusOK, map[string]any{"bug_reports": reports, "total": total})
}

// AdminGet returns one report with its diagnostics log.
func (h *BugReportHandler) AdminGet(w http.ResponseWriter, r *http.Request) {
	id, ok := bugReportID(w, r)
	if !ok {
		return
	}
	report, err := h.store.Get(r.Context(), id)
	if err != nil {
		writeBugReportStoreError(w, r, err)
		return
	}
	writeBugReportJSON(w, http.StatusOK, report)
}

// AdminScreenshot returns a report's JPEG, or 404 if it has none.
func (h *BugReportHandler) AdminScreenshot(w http.ResponseWriter, r *http.Request) {
	id, ok := bugReportID(w, r)
	if !ok {
		return
	}
	jpeg, err := h.store.Screenshot(r.Context(), id)
	if err != nil {
		writeBugReportStoreError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Write(jpeg)
}

type bugReportTriageRequest struct {
	Status      string `json:"status"`
	TriageNote  string `json:"triage_note"`
	GitHubIssue *int   `json:"github_issue"`
}

// AdminUpdate sets a report's status, triage note and GitHub issue.
func (h *BugReportHandler) AdminUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := bugReportID(w, r)
	if !ok {
		return
	}
	var req bugReportTriageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	report, err := h.store.Triage(r.Context(), id, db.BugReportTriage{
		Status: req.Status, TriageNote: req.TriageNote, GitHubIssue: req.GitHubIssue,
	})
	if err != nil {
		writeBugReportStoreError(w, r, err)
		return
	}
	writeBugReportJSON(w, http.StatusOK, report)
}
