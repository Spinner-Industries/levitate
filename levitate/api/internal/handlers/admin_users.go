package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	authkitdb "github.com/Spinner-Industries/levitate/auth-kit/db"
	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

type AdminUserHandler struct {
	store    *db.AdminUserStore
	deletion *AccountDeletionHandler
}

// NewAdminUserHandler deletes through the same AccountDeletionHandler as
// DELETE /users/me, so an admin removal deletes exactly what self-deletion does.
func NewAdminUserHandler(store *db.AdminUserStore, deletion *AccountDeletionHandler) *AdminUserHandler {
	return &AdminUserHandler{store: store, deletion: deletion}
}

func writeAdminUserError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "user not found", http.StatusNotFound)
	case errors.Is(err, db.ErrAdminSelfTarget), errors.Is(err, db.ErrLastAdmin):
		http.Error(w, err.Error(), http.StatusConflict)
	default:
		writeAccountDeletionError(w, r, err)
	}
}

func (h *AdminUserHandler) List(w http.ResponseWriter, r *http.Request) {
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
	users, total, err := h.store.List(r.Context(), strings.TrimSpace(q.Get("q")), limit, offset)
	if err != nil {
		telemetry.Logf(r.Context(), "AdminUserHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"users": users, "total": total})
}

func (h *AdminUserHandler) Get(w http.ResponseWriter, r *http.Request) {
	h.writeDetail(w, r, chi.URLParam(r, "id"))
}

func (h *AdminUserHandler) writeDetail(w http.ResponseWriter, r *http.Request, id string) {
	detail, err := h.store.Get(r.Context(), id)
	if err != nil {
		writeAdminUserError(w, r, err)
		return
	}
	detail.IsSelf = id == authmiddleware.GetUserID(r)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(detail)
}

func (h *AdminUserHandler) Patch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name             *string `json:"name"`
		Role             *string `json:"role"`
		Suspended        *bool   `json:"suspended"`
		SuspensionReason *string `json:"suspension_reason"`
	}
	decoder := json.NewDecoder(r.Body)
	// Email is the login and is read-only here; an unknown field is rejected
	// rather than silently ignored.
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	update := db.AdminUserUpdate{Role: body.Role, Suspended: body.Suspended}
	if body.Name != nil {
		name := strings.TrimSpace(*body.Name)
		if name == "" {
			http.Error(w, "name cannot be empty", http.StatusBadRequest)
			return
		}
		update.Name = &name
	}
	if body.Role != nil && *body.Role != db.UserRoleUser && *body.Role != db.UserRoleAdmin {
		http.Error(w, "role must be user or admin", http.StatusBadRequest)
		return
	}
	if body.SuspensionReason != nil {
		reason := strings.TrimSpace(*body.SuspensionReason)
		update.SuspensionReason = &reason
	}
	if body.Suspended != nil && *body.Suspended && (update.SuspensionReason == nil || *update.SuspensionReason == "") {
		http.Error(w, "suspending a user requires a reason", http.StatusBadRequest)
		return
	}
	if body.SuspensionReason != nil && (body.Suspended == nil || !*body.Suspended) {
		http.Error(w, "suspension_reason requires suspended: true", http.StatusBadRequest)
		return
	}

	id := chi.URLParam(r, "id")
	if err := h.store.Update(r.Context(), authmiddleware.GetUserID(r), id, update); err != nil {
		writeAdminUserError(w, r, err)
		return
	}
	h.writeDetail(w, r, id)
}

type adminUserDeletePreview struct {
	Counts          map[string]int64 `json:"counts"`
	AppleRevocation string           `json:"apple_revocation"`
}

// DeletePreview counts what deleting the user would remove by running the
// deletion's own statements in a transaction that is always rolled back, so
// the preview cannot drift from what DELETE actually does.
func (h *AdminUserHandler) DeletePreview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	pool := h.deletion.pool
	var appleID *string
	if err := pool.QueryRow(ctx, `SELECT apple_id FROM users WHERE id = $1`, id).Scan(&appleID); err != nil {
		writeDeleteReadError(w, r, err)
		return
	}
	preview := adminUserDeletePreview{Counts: map[string]int64{}, AppleRevocation: appleRevocationNotApple}
	if appleID != nil && h.deletion.sendsOff {
		preview.AppleRevocation = "sends_off"
	} else if appleID != nil {
		credentials, err := authkitdb.AppleCredentialsForUser(ctx, pool, id)
		if err != nil {
			telemetry.Logf(r.Context(), "AdminUserHandler.DeletePreview: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		preview.AppleRevocation = "no_credential"
		if len(credentials) > 0 {
			preview.AppleRevocation = "will_revoke"
		}
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		telemetry.Logf(r.Context(), "AdminUserHandler.DeletePreview: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(ctx)
	for _, statement := range privateTrainingDataDeletes {
		result, err := tx.Exec(ctx, statement.query, id)
		if err != nil {
			telemetry.Logf(r.Context(), "AdminUserHandler.DeletePreview: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		preview.Counts[statement.kind] = result.RowsAffected()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(preview)
}

func (h *AdminUserHandler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actorID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if actorID == id {
		writeAdminUserError(w, r, db.ErrAdminSelfTarget)
		return
	}
	// Check the last-admin guard before Apple revocation, which cannot be
	// undone; the transaction below checks it again under lock.
	if err := h.guardLastAdmin(ctx, id); err != nil {
		writeAdminUserError(w, r, err)
		return
	}
	err := h.deletion.deleteAccount(ctx, id, accountDeletionOptions{
		skipMissingAppleCredential: true,
		inTx: func(ctx context.Context, tx pgx.Tx, appleRevocation string) error {
			if err := db.GuardLastAdmin(ctx, tx, id); err != nil {
				return err
			}
			target, err := db.NewAdminUserStore(tx).Get(ctx, id)
			if err != nil {
				return err
			}
			return db.InsertAdminUserAction(ctx, tx, actorID, id, target.Email, "delete", map[string]any{
				"apple_revocation": appleRevocation,
				"name":             target.Name,
				"role":             target.Role,
				"sign_in_method":   target.SignInMethod,
			})
		},
	})
	if err != nil {
		writeAdminUserError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AdminUserHandler) guardLastAdmin(ctx context.Context, id string) error {
	tx, err := h.deletion.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	return db.GuardLastAdmin(ctx, tx, id)
}

// PutEntitlements sets admin-sourced tiers on the listed axes. Axes not in
// the body are left as they are; DELETE revokes one.
func (h *AdminUserHandler) PutEntitlements(w http.ResponseWriter, r *http.Request) {
	var body []struct {
		Axis      string     `json:"axis"`
		Tier      string     `json:"tier"`
		ExpiresAt *time.Time `json:"expires_at"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	grants := make([]db.EntitlementGrant, 0, len(body))
	seen := map[string]bool{}
	for _, item := range body {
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
		grant := db.EntitlementGrant{Axis: item.Axis, Tier: item.Tier}
		if item.ExpiresAt != nil {
			if !item.ExpiresAt.After(time.Now()) {
				http.Error(w, "expires_at must be in the future", http.StatusBadRequest)
				return
			}
			// Postgres keeps microseconds; truncating here lets an unchanged
			// expiry compare equal to the stored one.
			expiresAt := item.ExpiresAt.Truncate(time.Microsecond)
			grant.ExpiresAt = &expiresAt
		}
		grants = append(grants, grant)
	}

	id := chi.URLParam(r, "id")
	if err := h.store.SetEntitlements(r.Context(), authmiddleware.GetUserID(r), id, grants); err != nil {
		writeAdminUserError(w, r, err)
		return
	}
	h.writeDetail(w, r, id)
}

// DeleteEntitlement revokes the admin-sourced tier on one axis; purchase and
// invite rows are untouched.
func (h *AdminUserHandler) DeleteEntitlement(w http.ResponseWriter, r *http.Request) {
	axis := chi.URLParam(r, "axis")
	if !db.ValidAdminEntitlementAxis(axis) {
		http.Error(w, "axis must be features, ai or coaching", http.StatusBadRequest)
		return
	}
	id := chi.URLParam(r, "id")
	if err := h.store.RevokeEntitlement(r.Context(), authmiddleware.GetUserID(r), id, axis); err != nil {
		writeAdminUserError(w, r, err)
		return
	}
	h.writeDetail(w, r, id)
}
