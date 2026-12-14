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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// CoachClientRelationshipHandler handles CRUD for coach-client relationships.
type CoachClientRelationshipHandler struct {
	store             *db.CoachClientRelationshipStore
	coachProfileStore *db.CoachProfileStore
	ugcValidator      *db.UGCContentValidator
}

func NewCoachClientRelationshipHandler(store *db.CoachClientRelationshipStore, coachProfileStore *db.CoachProfileStore, validators ...*db.UGCContentValidator) *CoachClientRelationshipHandler {
	h := &CoachClientRelationshipHandler{store: store, coachProfileStore: coachProfileStore}
	if len(validators) > 0 {
		h.ugcValidator = validators[0]
	}
	return h
}

func (h *CoachClientRelationshipHandler) ClientRequest(w http.ResponseWriter, r *http.Request) {
	coachUserID := chi.URLParam(r, "id")
	clientUserID := authmiddleware.GetUserID(r)
	if coachUserID == clientUserID {
		http.Error(w, "cannot connect with yourself", http.StatusBadRequest)
		return
	}
	if _, err := h.coachProfileStore.GetApproved(r.Context(), coachUserID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "coach not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "CoachClientRelationshipHandler.ClientRequest: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	rel, err := h.store.CreateClientRequestWithCapacityCheck(r.Context(), coachUserID, clientUserID, coachCapacity)
	if err != nil {
		if errors.Is(err, db.ErrUserSuspended) {
			http.Error(w, "user is suspended", http.StatusForbidden)
			return
		}
		if errors.Is(err, db.ErrUserBlocked) || errors.Is(err, db.ErrCapacityReached) {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		var pgErr *pgconn.PgError
		if errors.Is(err, db.ErrRelationshipExists) || (errors.As(err, &pgErr) && pgErr.Code == "23505") {
			http.Error(w, "relationship already exists", http.StatusConflict)
			return
		}
		telemetry.Logf(r.Context(), "CoachClientRelationshipHandler.ClientRequest: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(rel)
}

// coachCapacity is the most active clients a coach may have. Every coach gets
// the top coaching tier's 25, whatever their entitlements (ADR 069).
const coachCapacity = 25

// List returns all relationships where the current user is coach or client.
func (h *CoachClientRelationshipHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	items, err := h.store.List(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "CoachClientRelationshipHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

type ccrUpdateRequest struct {
	Status string `json:"status"`
}

// Update changes the relationship status.  Valid values: active, declined, removed.
// Either party may decline or remove; only the client may accept.
func (h *CoachClientRelationshipHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	var req ccrUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	switch req.Status {
	case "active", "declined", "removed":
		// valid
	default:
		http.Error(w, "status must be one of: active, declined, removed", http.StatusBadRequest)
		return
	}

	if req.Status == "active" {
		ccr, err := h.store.GetByID(r.Context(), id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			telemetry.Logf(r.Context(), "CoachClientRelationshipHandler.Update: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		// Only the client accepts: a coach accepting a client's request is
		// the paid app's (ADR 069). Neither the coach nor a non-party learns
		// anything from the checks below.
		if userID != ccr.ClientUserID {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if ccr.ExpiresAt != nil && ccr.ExpiresAt.Before(time.Now()) {
			http.Error(w, "invite expired", http.StatusConflict)
			return
		}
		if h.ugcValidator != nil {
			if err := h.ugcValidator.ValidateRelationship(r.Context(), ccr.CoachUserID, ccr.ClientUserID); err != nil {
				if errors.Is(err, db.ErrObjectionableUGC) {
					http.Error(w, err.Error(), http.StatusUnprocessableEntity)
				} else {
					telemetry.Logf(r.Context(), "CoachClientRelationshipHandler.Update: %v", err)
					http.Error(w, "database error", http.StatusInternalServerError)
				}
				return
			}
		}
		rel, err := h.store.UpdateWithCapacityCheck(r.Context(), id, ccr.CoachUserID, userID, req.Status, coachCapacity)
		if err != nil {
			if errors.Is(err, db.ErrUserSuspended) {
				http.Error(w, "user is suspended", http.StatusForbidden)
				return
			}
			if errors.Is(err, db.ErrUserBlocked) {
				http.Error(w, "user block exists", http.StatusConflict)
				return
			}
			if errors.Is(err, db.ErrCapacityReached) {
				http.Error(w, "coaching capacity reached", http.StatusConflict)
				return
			}
			if errors.Is(err, pgx.ErrNoRows) {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			telemetry.Logf(r.Context(), "CoachClientRelationshipHandler.Update: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(rel)
		return
	}

	rel, err := h.store.Update(r.Context(), id, userID, req.Status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "CoachClientRelationshipHandler.Update: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(rel)
}
