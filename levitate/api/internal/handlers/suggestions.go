package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/adaptive"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// SuggestionHandler serves the suggestion surface and its decision telemetry
// (ADR 031 Task 21).
type SuggestionHandler struct {
	engine *adaptive.Engine
	store  *db.SuggestionStore
}

func NewSuggestionHandler(engine *adaptive.Engine, store *db.SuggestionStore) *SuggestionHandler {
	return &SuggestionHandler{engine: engine, store: store}
}

// ForWorkout lists the open engine suggestions on a workout version.
func (h *SuggestionHandler) ForWorkout(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	suggestions, err := h.engine.OpenSuggestions(r.Context(), userID, id)
	if err != nil {
		telemetry.Logf(r.Context(), "SuggestionHandler.ForWorkout: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(suggestions)
}

// Decide answers an engine suggestion: accept, reject, or override with
// chosen_value.
func (h *SuggestionHandler) Decide(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	var req struct {
		Decision    string   `json:"decision"`
		ChosenValue *float64 `json:"chosen_value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	sg, err := h.engine.DecideSuggestion(r.Context(), userID, id, req.Decision, req.ChosenValue)
	switch {
	case errors.Is(err, db.ErrInvalidDecision), errors.Is(err, adaptive.ErrInvalidOverride):
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
		return
	case errors.Is(err, db.ErrSuggestionDecided), errors.Is(err, adaptive.ErrSuggestionStale):
		http.Error(w, err.Error(), http.StatusConflict)
		return
	case err != nil && sg.ID == "":
		telemetry.Logf(r.Context(), "decide suggestion %s: userID=%s err=%v", id, userID, err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	case err != nil:
		// The answer stands; only recording it (telemetry, or an
		// escalation's spacing row) failed.
		telemetry.Logf(r.Context(), "decide suggestion %s: recording the answer: userID=%s err=%v", id, userID, err)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(sg)
}

// clientHeldRules are the rules whose suggestions live only on the client, so
// the client reports their answers here; the server records the others itself.
var clientHeldRules = map[string]bool{db.RuleScheduleReshaping: true}

// RecordDecision records the answer to a client-held suggestion.
func (h *SuggestionHandler) RecordDecision(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var req struct {
		Rule           string   `json:"rule"`
		Decision       string   `json:"decision"`
		Reason         string   `json:"reason"`
		SuggestedValue *float64 `json:"suggested_value"`
		ChosenValue    *float64 `json:"chosen_value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if !clientHeldRules[req.Rule] {
		http.Error(w, "rule must be schedule_reshaping", http.StatusBadRequest)
		return
	}
	err := h.store.RecordDecision(r.Context(), db.DecisionRecord{
		UserID: userID, Rule: req.Rule, Decision: req.Decision, Reason: req.Reason,
		SuggestedValue: req.SuggestedValue, ChosenValue: req.ChosenValue,
	})
	switch {
	case errors.Is(err, db.ErrInvalidDecision), errors.Is(err, db.ErrSuggestionReasonless):
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	case err != nil:
		telemetry.Logf(r.Context(), "SuggestionHandler.RecordDecision: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

// Stats returns every rule's accept, reject and override counts and rates over
// the last ?days= days (default 90), so a rule performing badly can be found
// and switched off with ADAPTIVE_DISABLED_RULES.
func (h *SuggestionHandler) Stats(w http.ResponseWriter, r *http.Request) {
	days := 90
	if v := r.URL.Query().Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			http.Error(w, "days must be a positive whole number", http.StatusBadRequest)
			return
		}
		days = n
	}
	stats, err := h.store.DecisionStats(r.Context(), time.Now().AddDate(0, 0, -days))
	if err != nil {
		telemetry.Logf(r.Context(), "SuggestionHandler.Stats: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}
