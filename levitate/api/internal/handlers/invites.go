package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

const (
	inviteDefaultTTL = 30 * 24 * time.Hour
	inviteMaxUses    = 100
)

type InviteHandler struct {
	store *db.InviteStore
}

func NewInviteHandler(store *db.InviteStore) *InviteHandler {
	return &InviteHandler{store: store}
}

// normalizeInviteCode accepts a code typed in any case with stray spaces.
func normalizeInviteCode(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

// Create handles POST /invites with an optional body {max_uses, expires_at,
// grants}. max_uses defaults to 1 (1–100) and expires_at to 30 days out.
// Grants are admin-only: a non-admin sending any is a 403.
func (h *InviteHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MaxUses   *int       `json:"max_uses"`
		ExpiresAt *time.Time `json:"expires_at"`
		Grants    []struct {
			Axis string `json:"axis"`
			Tier string `json:"tier"`
		} `json:"grants"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	maxUses := 1
	if body.MaxUses != nil {
		if *body.MaxUses < 1 || *body.MaxUses > inviteMaxUses {
			http.Error(w, "max_uses must be between 1 and 100", http.StatusBadRequest)
			return
		}
		maxUses = *body.MaxUses
	}
	expiresAt := time.Now().Add(inviteDefaultTTL)
	if body.ExpiresAt != nil {
		if !body.ExpiresAt.After(time.Now()) {
			http.Error(w, "expires_at must be in the future", http.StatusBadRequest)
			return
		}
		expiresAt = *body.ExpiresAt
	}
	grants := make([]db.InviteGrant, 0, len(body.Grants))
	seen := map[string]bool{}
	for _, item := range body.Grants {
		if !db.ValidAdminEntitlementAxis(item.Axis) {
			http.Error(w, "axis must be features, ai or coaching", http.StatusBadRequest)
			return
		}
		if !db.ValidAdminEntitlementTier(item.Axis, item.Tier) {
			http.Error(w, "unknown tier for axis "+item.Axis, http.StatusBadRequest)
			return
		}
		if seen[item.Axis] {
			http.Error(w, "axis "+item.Axis+" is listed more than once", http.StatusBadRequest)
			return
		}
		seen[item.Axis] = true
		grants = append(grants, db.InviteGrant{Axis: item.Axis, Tier: item.Tier})
	}

	invite, err := h.store.Create(r.Context(), authmiddleware.GetUserID(r), grants, maxUses, expiresAt)
	if err != nil {
		if errors.Is(err, db.ErrInviteGrantsAdminOnly) {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		telemetry.Logf(r.Context(), "InviteHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(invite)
}

// List handles GET /invites: the caller's invites, newest first, each with
// its redemptions.
func (h *InviteHandler) List(w http.ResponseWriter, r *http.Request) {
	invites, err := h.store.List(r.Context(), authmiddleware.GetUserID(r))
	if err != nil {
		telemetry.Logf(r.Context(), "InviteHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(invites)
}

// Delete handles DELETE /invites/{code}: the code stops working. Anything
// but one of the caller's invites is a 404.
func (h *InviteHandler) Delete(w http.ResponseWriter, r *http.Request) {
	code := normalizeInviteCode(chi.URLParam(r, "code"))
	if !db.ValidInviteCode(code) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err := h.store.Delete(r.Context(), authmiddleware.GetUserID(r), code); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "InviteHandler.Delete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Redeem handles POST /invites/redeem {code}: 200 with the inviter and the
// grants applied. An unknown code (or an inviter hidden from the caller) is
// a 404, the caller's own invite a 400, one they already redeemed a 409, and
// an expired or used-up invite a 410.
func (h *InviteHandler) Redeem(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	code := normalizeInviteCode(body.Code)
	if code == "" {
		http.Error(w, "code is required", http.StatusBadRequest)
		return
	}
	if !db.ValidInviteCode(code) {
		http.Error(w, "invite not found", http.StatusNotFound)
		return
	}

	redeemed, err := h.store.Redeem(r.Context(), authmiddleware.GetUserID(r), code)
	if err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			http.Error(w, "invite not found", http.StatusNotFound)
		case errors.Is(err, db.ErrInviteOwn):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, db.ErrInviteAlreadyRedeemed):
			http.Error(w, err.Error(), http.StatusConflict)
		case errors.Is(err, db.ErrInviteExpired), errors.Is(err, db.ErrInviteUsedUp):
			http.Error(w, err.Error(), http.StatusGone)
		default:
			telemetry.Logf(r.Context(), "InviteHandler.Redeem: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(redeemed)
}
