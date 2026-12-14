package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type UserBlockHandler struct {
	store *db.UserBlockStore
}

func NewUserBlockHandler(store *db.UserBlockStore) *UserBlockHandler {
	return &UserBlockHandler{store: store}
}

func (h *UserBlockHandler) Create(w http.ResponseWriter, r *http.Request) {
	blockerUserID := authmiddleware.GetUserID(r)
	var req struct {
		BlockedUserID string `json:"blocked_user_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.BlockedUserID == "" {
		http.Error(w, "blocked_user_id is required", http.StatusBadRequest)
		return
	}
	if req.BlockedUserID == blockerUserID {
		http.Error(w, "cannot block yourself", http.StatusBadRequest)
		return
	}

	if err := h.store.Block(r.Context(), blockerUserID, req.BlockedUserID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			http.Error(w, "user not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "UserBlockHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *UserBlockHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	accounts, err := h.store.ListBlockedForReview(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "UserBlockHandler.AdminList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(accounts)
}

// List handles GET /user-blocks: the people the caller has blocked, newest
// first.
func (h *UserBlockHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	blocks, err := h.store.List(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "UserBlockHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(blocks)
}

// Delete handles DELETE /user-blocks/{id}, where id is the blocked user's.
// A block the caller does not hold is a 404.
func (h *UserBlockHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err := h.store.Unblock(r.Context(), userID, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "UserBlockHandler.Delete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
