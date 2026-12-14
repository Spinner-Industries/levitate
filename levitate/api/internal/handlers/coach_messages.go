package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/ugc"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

type CoachMessageHandler struct {
	store  *db.CoachMessageStore
	filter *ugc.Filter
}

func NewCoachMessageHandler(store *db.CoachMessageStore, filter *ugc.Filter) *CoachMessageHandler {
	return &CoachMessageHandler{store: store, filter: filter}
}

func (h *CoachMessageHandler) List(w http.ResponseWriter, r *http.Request) {
	limit, offset, ok := messagePagination(w, r)
	if !ok {
		return
	}
	messages, unread, err := h.store.List(r.Context(), chi.URLParam(r, "id"), authmiddleware.GetUserID(r), limit, offset)
	if err != nil {
		writeCoachMessageError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"messages": messages, "unread_count": unread, "limit": limit, "offset": offset,
	})
}

func (h *CoachMessageHandler) Send(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Body string `json:"body"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	req.Body = strings.TrimSpace(req.Body)
	if req.Body == "" || len(req.Body) > 4000 {
		http.Error(w, "body must be between 1 and 4000 characters", http.StatusBadRequest)
		return
	}
	if h.filter != nil && h.filter.Rejects(req.Body) {
		http.Error(w, "message contains prohibited content", http.StatusBadRequest)
		return
	}
	message, err := h.store.Send(r.Context(), chi.URLParam(r, "id"), authmiddleware.GetUserID(r), req.Body)
	if err != nil {
		writeCoachMessageError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(message)
}

func (h *CoachMessageHandler) MarkRead(w http.ResponseWriter, r *http.Request) {
	count, err := h.store.MarkRead(r.Context(), chi.URLParam(r, "id"), authmiddleware.GetUserID(r))
	if err != nil {
		writeCoachMessageError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"marked_read": count, "unread_count": 0})
}

func messagePagination(w http.ResponseWriter, r *http.Request) (int, int, bool) {
	limit, offset := 50, 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 {
			http.Error(w, "limit must be between 1 and 100", http.StatusBadRequest)
			return 0, 0, false
		}
		limit = parsed
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			http.Error(w, "offset must be non-negative", http.StatusBadRequest)
			return 0, 0, false
		}
		offset = parsed
	}
	return limit, offset, true
}

func writeCoachMessageError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "active relationship not found", http.StatusNotFound)
		return
	}
	telemetry.Logf(r.Context(), "writeCoachMessageError: %v", err)
	http.Error(w, "database error", http.StatusInternalServerError)
}
