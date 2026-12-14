package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/science"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

// AdminStudyHandler is the admin side of the Science library: queueing AI
// drafts, editing, publishing and archiving. Nothing here publishes except
// Publish, and nothing here calls Claude: the catalog-cleaner's science worker
// drafts queued studies (ADR 046).
type AdminStudyHandler struct {
	store  *db.StudyStore
	source ScienceSource
}

func NewAdminStudyHandler(store *db.StudyStore, source ScienceSource) *AdminStudyHandler {
	return &AdminStudyHandler{store: store, source: source}
}

func writeStudyJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeStudyExists(w http.ResponseWriter, id string) {
	writeStudyJSON(w, http.StatusConflict, map[string]string{"error": "study_exists", "study_id": id})
}

// writeStudyStoreError maps StudyStore errors to statuses.
func writeStudyStoreError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
	case errors.Is(err, db.ErrInvalidStudy):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, db.ErrDuplicateStudy):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, db.ErrDraftPending), errors.Is(err, db.ErrStudyNotDraft), errors.Is(err, db.ErrDraftNotClaimed):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, db.ErrStudyNotPublishable):
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
	case errors.Is(err, db.ErrInvalidStudyCursor):
		http.Error(w, err.Error(), http.StatusBadRequest)
	default:
		telemetry.Logf(r.Context(), "writeStudyStoreError: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
	}
}

func studyID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return "", false
	}
	return id, true
}

// lookupPaper fetches the metadata of the paper behind id. The abstract is
// left to the drafting agent, which fetches it when it claims the study.
func (h *AdminStudyHandler) lookupPaper(r *http.Request, id string) (*science.Paper, error) {
	ctx, cancel := context.WithTimeout(r.Context(), scienceRequestTimeout)
	defer cancel()
	return h.source.Lookup(ctx, id)
}

func nonEmptyPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// CreateDraft turns a paper ({"doi"} or {"pmid"}) into a draft study holding
// its metadata, queued for the drafting agent, and answers 202. A paper that
// is already a study is a 409 carrying its ID.
func (h *AdminStudyHandler) CreateDraft(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DOI  string `json:"doi"`
		PMID string `json:"pmid"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	raw := strings.TrimSpace(req.DOI + req.PMID)
	if (req.DOI == "") == (req.PMID == "") {
		http.Error(w, "send exactly one of doi or pmid", http.StatusBadRequest)
		return
	}
	pmid, doi, err := science.ParseID(raw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// Check before fetching the paper, and again once its other identifier is
	// known.
	if existing, err := h.store.FindByIdentifier(r.Context(), doi, pmid); err == nil {
		writeStudyExists(w, existing)
		return
	} else if !errors.Is(err, pgx.ErrNoRows) {
		telemetry.Logf(r.Context(), "AdminStudyHandler.CreateDraft: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	paper, err := h.lookupPaper(r, raw)
	if err != nil {
		writeScienceError(w, r, err)
		return
	}
	if existing, err := h.store.FindByIdentifier(r.Context(), paper.DOI, paper.PMID); err == nil {
		writeStudyExists(w, existing)
		return
	} else if !errors.Is(err, pgx.ErrNoRows) {
		telemetry.Logf(r.Context(), "AdminStudyHandler.CreateDraft: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if paper.PublishedOn == "" {
		http.Error(w, "the paper has no publication date", http.StatusUnprocessableEntity)
		return
	}

	in := db.StudyInput{
		DOI:           nonEmptyPtr(paper.DOI),
		PMID:          nonEmptyPtr(paper.PMID),
		Title:         paper.Title,
		Authors:       paper.Authors,
		Journal:       paper.Journal,
		PublishedOn:   paper.PublishedOn,
		ArticleURL:    paper.ArticleURL,
		OpenAccessURL: nonEmptyPtr(paper.OpenAccessURL),
	}
	study, err := h.store.CreateQueued(r.Context(), in, authmiddleware.GetUserID(r))
	if errors.Is(err, db.ErrDuplicateStudy) {
		if existing, findErr := h.store.FindByIdentifier(r.Context(), paper.DOI, paper.PMID); findErr == nil {
			writeStudyExists(w, existing)
			return
		}
	}
	if err != nil {
		writeStudyStoreError(w, r, err)
		return
	}
	writeStudyJSON(w, http.StatusAccepted, study)
}

// Redraft queues a draft study for the drafting agent again, which replaces
// its drafted fields and keeps its paper metadata. It is also the retry for a
// failed draft. A study already queued or drafting is a 409.
func (h *AdminStudyHandler) Redraft(w http.ResponseWriter, r *http.Request) {
	id, ok := studyID(w, r)
	if !ok {
		return
	}
	study, err := h.store.Requeue(r.Context(), id, authmiddleware.GetUserID(r))
	if err != nil {
		writeStudyStoreError(w, r, err)
		return
	}
	writeStudyJSON(w, http.StatusAccepted, study)
}

// List returns studies in any status (?status=, ?q=, ?tag=, ?cursor=, ?limit=).
func (h *AdminStudyHandler) List(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	status := query.Get("status")
	switch status {
	case "", db.StudyStatusDraft, db.StudyStatusPublished, db.StudyStatusArchived:
	default:
		http.Error(w, "status must be draft, published or archived", http.StatusBadRequest)
		return
	}
	tag := query.Get("tag")
	if tag != "" && !db.IsStudyTag(tag) {
		http.Error(w, "unknown tag", http.StatusBadRequest)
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
	page, err := h.store.List(r.Context(), db.StudyQuery{
		Status: status, Tag: tag, Q: strings.TrimSpace(query.Get("q")), Cursor: query.Get("cursor"), Limit: limit,
	})
	if err != nil {
		writeStudyStoreError(w, r, err)
		return
	}
	writeStudyJSON(w, http.StatusOK, page)
}

// Get returns a study in any status.
func (h *AdminStudyHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := studyID(w, r)
	if !ok {
		return
	}
	study, err := h.store.Get(r.Context(), id)
	if err != nil {
		writeStudyStoreError(w, r, err)
		return
	}
	writeStudyJSON(w, http.StatusOK, study)
}

type adminStudyRequest struct {
	DOI           *string  `json:"doi"`
	PMID          *string  `json:"pmid"`
	Title         string   `json:"title"`
	Authors       []string `json:"authors"`
	Journal       string   `json:"journal"`
	PublishedOn   string   `json:"published_on"`
	ArticleURL    string   `json:"article_url"`
	OpenAccessURL *string  `json:"open_access_url"`
	StudyType     *string  `json:"study_type"`
	Population    string   `json:"population"`
	SampleSize    *int     `json:"sample_size"`
	DurationWeeks *float64 `json:"duration_weeks"`
	Takeaway      string   `json:"takeaway"`
	Details       string   `json:"details"`
	Limitations   string   `json:"limitations"`
	Tags          []string `json:"tags"`
}

// Update replaces a study's editable fields. ai_drafted records how the study
// began and is not editable.
func (h *AdminStudyHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := studyID(w, r)
	if !ok {
		return
	}
	var req adminStudyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	existing, err := h.store.Get(r.Context(), id)
	if err != nil {
		writeStudyStoreError(w, r, err)
		return
	}
	study, err := h.store.Update(r.Context(), id, db.StudyInput{
		DOI: req.DOI, PMID: req.PMID, Title: req.Title, Authors: req.Authors, Journal: req.Journal,
		PublishedOn: req.PublishedOn, ArticleURL: req.ArticleURL, OpenAccessURL: req.OpenAccessURL,
		StudyType: req.StudyType, Population: req.Population, SampleSize: req.SampleSize,
		DurationWeeks: req.DurationWeeks, Takeaway: req.Takeaway, Details: req.Details,
		Limitations: req.Limitations, AIDrafted: existing.AIDrafted, Tags: req.Tags,
	})
	if err != nil {
		writeStudyStoreError(w, r, err)
		return
	}
	writeStudyJSON(w, http.StatusOK, study)
}

// Publish makes a study public, recording the calling admin as its reviewer.
func (h *AdminStudyHandler) Publish(w http.ResponseWriter, r *http.Request) {
	id, ok := studyID(w, r)
	if !ok {
		return
	}
	study, err := h.store.Publish(r.Context(), id, authmiddleware.GetUserID(r))
	if err != nil {
		writeStudyStoreError(w, r, err)
		return
	}
	writeStudyJSON(w, http.StatusOK, study)
}

// Archive withdraws a study from public view.
func (h *AdminStudyHandler) Archive(w http.ResponseWriter, r *http.Request) {
	id, ok := studyID(w, r)
	if !ok {
		return
	}
	study, err := h.store.Archive(r.Context(), id)
	if err != nil {
		writeStudyStoreError(w, r, err)
		return
	}
	writeStudyJSON(w, http.StatusOK, study)
}
