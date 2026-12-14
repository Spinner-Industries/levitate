package handlers

import (
	"context"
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

type UserFollowHandler struct {
	store *db.UserFollowStore
}

func NewUserFollowHandler(store *db.UserFollowStore) *UserFollowHandler {
	return &UserFollowHandler{store: store}
}

// Follow handles POST /users/{id}/follow: 201 with the new follow, pending or
// active per the target's follow_approval, or 200 with the existing one when
// the caller already follows or has asked to. A target that does not exist,
// is suspended, or is on either side of a block with the caller is a 404.
func (h *UserFollowHandler) Follow(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if id == userID {
		http.Error(w, "cannot follow yourself", http.StatusBadRequest)
		return
	}

	follow, created, err := h.store.Follow(r.Context(), userID, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "UserFollowHandler.Follow: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if created {
		w.WriteHeader(http.StatusCreated)
	}
	json.NewEncoder(w).Encode(follow)
}

// Unfollow handles DELETE /users/{id}/follow: removes the caller's follow or
// pending request; removing none is still a 204.
func (h *UserFollowHandler) Unfollow(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err := h.store.Unfollow(r.Context(), userID, id); err != nil {
		telemetry.Logf(r.Context(), "UserFollowHandler.Unfollow: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListRequests handles GET /follow-requests: the caller's incoming pending
// requests, newest first.
func (h *UserFollowHandler) ListRequests(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	requests, err := h.store.IncomingRequests(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "UserFollowHandler.ListRequests: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(requests)
}

// Accept handles POST /follow-requests/{id}/accept. Anything but a pending
// request addressed to the caller is a 404.
func (h *UserFollowHandler) Accept(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	follow, err := h.store.Accept(r.Context(), userID, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "UserFollowHandler.Accept: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(follow)
}

// Decline handles POST /follow-requests/{id}/decline: deletes the request.
// Anything but a pending request addressed to the caller is a 404.
func (h *UserFollowHandler) Decline(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err := h.store.Decline(r.Context(), userID, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "UserFollowHandler.Decline: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Followers handles GET /users/{id}/followers?limit=&offset=.
func (h *UserFollowHandler) Followers(w http.ResponseWriter, r *http.Request) {
	h.writeList(w, r, h.store.Followers)
}

// Following handles GET /users/{id}/following?limit=&offset=.
func (h *UserFollowHandler) Following(w http.ResponseWriter, r *http.Request) {
	h.writeList(w, r, h.store.Following)
}

// writeList answers a followers or following page as {"users", "total"}.
// limit defaults to 50 (1–200) and offset to 0. A profile hidden from the
// caller is a 404; one that requires follow approval is a 403 to anyone but
// its owner and active followers.
func (h *UserFollowHandler) writeList(w http.ResponseWriter, r *http.Request,
	list func(ctx context.Context, viewerID, userID string, limit, offset int) ([]db.PublicProfile, int, error)) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	q := r.URL.Query()
	limit := 50
	if raw := q.Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 200 {
			http.Error(w, "limit must be between 1 and 200", http.StatusBadRequest)
			return
		}
		limit = parsed
	}
	offset := 0
	if raw := q.Get("offset"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			http.Error(w, "offset must be zero or greater", http.StatusBadRequest)
			return
		}
		offset = parsed
	}

	users, total, err := list(r.Context(), userID, id, limit, offset)
	if err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			http.Error(w, "not found", http.StatusNotFound)
		case errors.Is(err, db.ErrFollowListsPrivate):
			http.Error(w, "follow lists are private", http.StatusForbidden)
		default:
			telemetry.Logf(r.Context(), "UserFollowHandler.writeList: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"users": users, "total": total})
}
