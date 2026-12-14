package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

const serviceAgentUserID = "00000000-0000-0000-0099-000000000001"

var errInvalidMergeWinner = errors.New("invalid merge winner")

type CatalogSuggestionHandler struct {
	store      *db.CatalogSuggestionStore
	dispatcher *CatalogSuggestionDispatcher
}

func NewCatalogSuggestionHandler(store *db.CatalogSuggestionStore, dispatcher *CatalogSuggestionDispatcher) *CatalogSuggestionHandler {
	return &CatalogSuggestionHandler{store: store, dispatcher: dispatcher}
}

func (h *CatalogSuggestionHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	// The catalog agent files suggestions; the staging QA user may too, to seed
	// one a verification check needs (ADR 043). Its token only exists on staging:
	// config.QALoginFromEnv refuses the QA login anywhere else. A production QA
	// login, if one is ever added, must sign in a different, non-admin user — the
	// QA agent refuses this one on production — so this grant stays staging's.
	if userID != serviceAgentUserID && userID != qaUserID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	var suggestion db.CatalogSuggestion
	if err := json.NewDecoder(r.Body).Decode(&suggestion); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if suggestion.Operation != nil && *suggestion.Operation == "advise" {
		if suggestion.Confidence == nil || *suggestion.Confidence != "judgment" {
			http.Error(w, "advise suggestions must have judgment confidence", http.StatusBadRequest)
			return
		}
		if !validAdvisePayload(suggestion.Payload) {
			http.Error(w, "advise payload must be {field, current, proposed} with field and proposed non-empty strings and current a string or null", http.StatusBadRequest)
			return
		}
	}
	suggestion.CreatedBy = &userID
	created, err := h.store.Create(r.Context(), suggestion)
	if err != nil {
		telemetry.Logf(r.Context(), "CatalogSuggestionHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(created)
}

// validAdvisePayload reports whether payload is exactly
// {"field": string, "current": string|null, "proposed": string}.
func validAdvisePayload(payload json.RawMessage) bool {
	var advice struct {
		Field    string  `json:"field"`
		Current  *string `json:"current"`
		Proposed string  `json:"proposed"`
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if len(payload) == 0 || decoder.Decode(&advice) != nil {
		return false
	}
	return advice.Field != "" && advice.Proposed != ""
}

func (h *CatalogSuggestionHandler) List(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	suggestions, err := h.store.List(r.Context(), db.CatalogSuggestionFilters{
		EntityType: query.Get("entity_type"),
		Operation:  query.Get("operation"),
		Status:     query.Get("status"),
		Confidence: query.Get("confidence"),
	})
	if err != nil {
		telemetry.Logf(r.Context(), "CatalogSuggestionHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(suggestions)
}

func (h *CatalogSuggestionHandler) Get(w http.ResponseWriter, r *http.Request) {
	suggestion, err := h.store.Get(r.Context(), chi.URLParam(r, "id"))
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "suggestion not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "CatalogSuggestionHandler.Get: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(suggestion)
}

func (h *CatalogSuggestionHandler) Approve(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WinnerID string  `json:"winner_id"`
		Note     *string `json:"note"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
	}
	approved, err := h.store.Approve(r.Context(), chi.URLParam(r, "id"), authmiddleware.GetUserID(r), req.Note, func(suggestion db.CatalogSuggestion) error {
		if req.WinnerID != "" {
			var err error
			suggestion, err = applyMergeWinner(suggestion, req.WinnerID)
			if err != nil {
				return err
			}
		}
		return h.dispatcher.Dispatch(r, suggestion)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "suggestion not found or not pending", http.StatusNotFound)
		return
	}
	if err != nil {
		if errors.Is(err, errInvalidMergeWinner) {
			http.Error(w, "winner_id must identify one side of a merge", http.StatusBadRequest)
			return
		}
		var stale *db.StaleCatalogSuggestionError
		if errors.As(err, &stale) {
			http.Error(w, stale.Message, http.StatusConflict)
			return
		}
		var dispatchError *CatalogSuggestionDispatchError
		if errors.As(err, &dispatchError) {
			http.Error(w, dispatchError.Message, dispatchError.StatusCode)
			return
		}
		telemetry.Logf(r.Context(), "CatalogSuggestionHandler.Approve: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(approved)
}

func applyMergeWinner(suggestion db.CatalogSuggestion, winnerID string) (db.CatalogSuggestion, error) {
	if suggestion.Operation == nil || *suggestion.Operation != "merge" || suggestion.EntityID == nil || suggestion.RelatedEntityID == nil || (winnerID != *suggestion.EntityID && winnerID != *suggestion.RelatedEntityID) {
		return suggestion, errInvalidMergeWinner
	}
	if winnerID == *suggestion.RelatedEntityID {
		suggestion.EntityID, suggestion.RelatedEntityID = suggestion.RelatedEntityID, suggestion.EntityID
	}
	return suggestion, nil
}

func (h *CatalogSuggestionHandler) Reject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Note string `json:"note"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
	}
	h.decide(w, r, "rejected", &req.Note)
}

func (h *CatalogSuggestionHandler) decide(w http.ResponseWriter, r *http.Request, status string, note *string) {
	suggestion, err := h.store.Decide(r.Context(), chi.URLParam(r, "id"), status, authmiddleware.GetUserID(r), note)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "suggestion not found or not pending", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "CatalogSuggestionHandler.decide: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(suggestion)
}
