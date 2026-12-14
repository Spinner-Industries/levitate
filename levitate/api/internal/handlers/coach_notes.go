package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CoachNoteHandler serves /coach/notes (ADR 071): the coach's memory, open
// threads and conversation summaries, the caller's own rows only.
type CoachNoteHandler struct {
	store *db.CoachNoteStore
}

func NewCoachNoteHandler(store *db.CoachNoteStore) *CoachNoteHandler {
	return &CoachNoteHandler{store: store}
}

type createCoachNoteRequest struct {
	Kind   string `json:"kind"`
	Body   string `json:"body"`
	Source string `json:"source"`
}

type updateCoachNoteRequest struct {
	Body    *string `json:"body"`
	Status  *string `json:"status"`
	Outcome *string `json:"outcome"`
}

func writeCoachNoteError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, db.ErrCoachNoteKind), errors.Is(err, db.ErrCoachNoteStatus),
		errors.Is(err, db.ErrCoachNoteSource), errors.Is(err, db.ErrCoachNoteBody),
		errors.Is(err, db.ErrCoachNoteOutcome), errors.Is(err, db.ErrCoachNoteNotThread):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, db.ErrCoachMemoryCap), errors.Is(err, db.ErrCoachThreadCap):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
	default:
		telemetry.Logf(r.Context(), "writeCoachNoteError: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
	}
}

func (h *CoachNoteHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	q := r.URL.Query()
	f := db.CoachNoteFilter{Kind: q.Get("kind"), Status: q.Get("status")}
	if s := q.Get("limit"); s != "" {
		limit, err := strconv.Atoi(s)
		if err != nil || limit < 1 {
			http.Error(w, "limit must be a positive integer", http.StatusBadRequest)
			return
		}
		f.Limit = limit
	}
	notes, err := h.store.List(r.Context(), userID, f)
	if err != nil {
		writeCoachNoteError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(notes)
}

func (h *CoachNoteHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var req createCoachNoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	n, err := h.store.Create(r.Context(), userID, req.Kind, req.Body, req.Source)
	if err != nil {
		writeCoachNoteError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(n)
}

func (h *CoachNoteHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	var req updateCoachNoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Body == nil && req.Status == nil && req.Outcome == nil {
		http.Error(w, "nothing to update: send body, status or outcome", http.StatusBadRequest)
		return
	}
	n, err := h.store.Update(r.Context(), id, userID, db.CoachNoteUpdate{
		Body: req.Body, Status: req.Status, Outcome: req.Outcome,
	})
	if err != nil {
		writeCoachNoteError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(n)
}

func (h *CoachNoteHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err := h.store.Delete(r.Context(), id, userID); err != nil {
		writeCoachNoteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
