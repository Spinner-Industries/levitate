package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/science"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

// ScienceSource is the recent-papers feed and paper lookup; science.Service
// in production, a fake in tests.
type ScienceSource interface {
	Feed(ctx context.Context, query, cursor string) (*science.FeedPage, error)
	Lookup(ctx context.Context, id string) (*science.Paper, error)
	PaperForDrafting(ctx context.Context, id string) (*science.Paper, error)
}

// scienceRequestTimeout bounds a whole feed or lookup so a slow upstream
// becomes a 502 rather than a hung admin page.
const scienceRequestTimeout = 25 * time.Second

// AdminScienceHandler serves the admin paper feed and lookup (epic #1630).
type AdminScienceHandler struct {
	source  ScienceSource
	studies *db.StudyStore
}

func NewAdminScienceHandler(source ScienceSource, studies *db.StudyStore) *AdminScienceHandler {
	return &AdminScienceHandler{source: source, studies: studies}
}

type sciencePaper struct {
	science.Paper
	AlreadyImported bool `json:"already_imported"`
}

// markImported pairs each paper with whether a study already has its DOI or
// PMID.
func (h *AdminScienceHandler) markImported(ctx context.Context, papers []science.Paper) ([]sciencePaper, error) {
	var dois, pmids []string
	for _, p := range papers {
		if p.DOI != "" {
			dois = append(dois, p.DOI)
		}
		if p.PMID != "" {
			pmids = append(pmids, p.PMID)
		}
	}
	importedDOIs, importedPMIDs, err := h.studies.ImportedIdentifiers(ctx, dois, pmids)
	if err != nil {
		return nil, err
	}
	out := make([]sciencePaper, len(papers))
	for i, p := range papers {
		out[i] = sciencePaper{Paper: p, AlreadyImported: importedDOIs[p.DOI] || importedPMIDs[p.PMID]}
	}
	return out, nil
}

// writeScienceError maps a science error to a status; anything upstream is a
// 502 naming the service that failed.
func writeScienceError(w http.ResponseWriter, r *http.Request, err error) {
	var upstream *science.UpstreamError
	switch {
	case errors.Is(err, science.ErrInvalidID), errors.Is(err, science.ErrInvalidCursor):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, science.ErrNotFound):
		http.Error(w, err.Error(), http.StatusNotFound)
	case errors.As(err, &upstream):
		http.Error(w, err.Error(), http.StatusBadGateway)
	case errors.Is(err, context.DeadlineExceeded):
		http.Error(w, "paper search timed out", http.StatusBadGateway)
	default:
		telemetry.Logf(r.Context(), "writeScienceError: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

// Feed returns recent candidate papers, newest first (?query=, ?cursor=).
func (h *AdminScienceHandler) Feed(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), scienceRequestTimeout)
	defer cancel()
	page, err := h.source.Feed(ctx, r.URL.Query().Get("query"), r.URL.Query().Get("cursor"))
	if err != nil {
		writeScienceError(w, r, err)
		return
	}
	papers, err := h.markImported(r.Context(), page.Papers)
	if err != nil {
		telemetry.Logf(r.Context(), "AdminScienceHandler.Feed: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"papers": papers, "next_cursor": page.NextCursor})
}

// Lookup returns one paper's metadata by DOI or PMID (?id=).
func (h *AdminScienceHandler) Lookup(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), scienceRequestTimeout)
	defer cancel()
	paper, err := h.source.Lookup(ctx, id)
	if err != nil {
		writeScienceError(w, r, err)
		return
	}
	papers, err := h.markImported(r.Context(), []science.Paper{*paper})
	if err != nil {
		telemetry.Logf(r.Context(), "AdminScienceHandler.Lookup: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(papers[0])
}
