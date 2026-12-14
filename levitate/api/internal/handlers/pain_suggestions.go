package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PainSuggestionHandler serves pain-triggered substitution suggestions (ADR 031
// Task 19). They are only ever suggestions; dismissing one is the only write.
type PainSuggestionHandler struct {
	store       *db.PainSuggestionStore
	suggestions *db.SuggestionStore
}

func NewPainSuggestionHandler(store *db.PainSuggestionStore, suggestions *db.SuggestionStore) *PainSuggestionHandler {
	return &PainSuggestionHandler{store: store, suggestions: suggestions}
}

// List returns the user's open suggestions, newest first.
func (h *PainSuggestionHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	suggestions, err := h.store.Open(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "PainSuggestionHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(suggestions)
}

// Dismiss rejects a suggestion, suppressing another for that movement.
func (h *PainSuggestionHandler) Dismiss(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, db.DecisionReject)
}

// Accept records that the user took the suggestion up; nothing is suppressed.
func (h *PainSuggestionHandler) Accept(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, db.DecisionAccept)
}

func (h *PainSuggestionHandler) decide(w http.ResponseWriter, r *http.Request, decision string) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	answer := h.store.Dismiss
	if decision == db.DecisionAccept {
		answer = h.store.Accept
	}
	s, err := answer(r.Context(), id, userID, time.Now())
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "PainSuggestionHandler.decide: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if err := h.suggestions.RecordDecision(r.Context(), db.DecisionRecord{
		UserID: userID, Rule: db.RulePainSubstitution, Ref: &s.ID, Decision: decision, Reason: s.Message,
	}); err != nil {
		telemetry.Logf(r.Context(), "pain suggestion %s: recording telemetry: userID=%s err=%v", id, userID, err)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s)
}
