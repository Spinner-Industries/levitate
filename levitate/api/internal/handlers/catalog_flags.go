package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
)

type CatalogFlagHandler struct {
	store      *db.CatalogFlagStore
	reputation *db.ContributorReputationStore
}

func NewCatalogFlagHandler(store *db.CatalogFlagStore, reputation *db.ContributorReputationStore) *CatalogFlagHandler {
	return &CatalogFlagHandler{store: store, reputation: reputation}
}

// Flag returns an http.HandlerFunc that creates a catalog flag for the given item type.
//
// Exercise flags take {"category", "reason"}: category is one of
// db.ExerciseFlagCategories and reason is required only for "other". Only
// catalog exercises can be flagged. Other item types take {"reason"} alone.
func (h *CatalogFlagHandler) Flag(itemType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := authmiddleware.GetUserID(r)
		itemID := chi.URLParam(r, "id")

		var req struct {
			Category string `json:"category"`
			Reason   string `json:"reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}

		var category *string
		if itemType == "exercise" {
			if !slices.Contains(db.ExerciseFlagCategories, req.Category) {
				http.Error(w, "category must be one of wrong_video, wrong_muscles, wrong_name, wrong_equipment, duplicate, other", http.StatusBadRequest)
				return
			}
			if req.Category == "other" && req.Reason == "" {
				http.Error(w, "reason is required for category other", http.StatusBadRequest)
				return
			}
			ok, err := h.store.IsCatalogExercise(r.Context(), itemID)
			if err != nil {
				telemetry.Logf(r.Context(), "CatalogFlagHandler.Flag: %v", err)
				http.Error(w, "database error", http.StatusInternalServerError)
				return
			}
			if !ok {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			category = &req.Category
		} else if req.Reason == "" {
			http.Error(w, "reason is required", http.StatusBadRequest)
			return
		}

		flag, isNew, err := h.store.Flag(r.Context(), itemType, itemID, userID, category, req.Reason)
		if errors.Is(err, db.ErrNoProfile) {
			// Flagging is free-tier, but it still requires a profile to attribute
			// the flag to. Answer 403 rather than the 500 the raw FK violation
			// would otherwise produce.
			http.Error(w, "profile required", http.StatusForbidden)
			return
		}
		if err != nil {
			telemetry.Logf(r.Context(), "CatalogFlagHandler.Flag: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}

		if isNew {
			if creator, err := h.store.GetItemCreator(r.Context(), itemType, itemID); err == nil && creator != "" && creator != userID {
				// Soft-failure: flag creation succeeds even if the reputation write fails.
				_ = h.reputation.RecordFlagReceived(r.Context(), creator)
			}
		}

		if !isNew {
			w.WriteHeader(http.StatusConflict)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(flag)
	}
}

// AdminList returns all open catalog flags with item display names. Admin only.
func (h *CatalogFlagHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	flags, err := h.store.ListOpen(r.Context(), "")
	if err != nil {
		telemetry.Logf(r.Context(), "CatalogFlagHandler.AdminList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if flags == nil {
		flags = []db.CatalogFlagDetail{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(flags)
}

// AdminResolve resolves a catalog flag. Body: {"action": "none"|"edit"|"remove"}.
// "remove" additionally sets is_custom=true on the flagged item. Admin only.
func (h *CatalogFlagHandler) AdminResolve(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var req struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	switch req.Action {
	case "none", "edit", "remove":
	default:
		http.Error(w, `action must be "none", "edit", or "remove"`, http.StatusBadRequest)
		return
	}

	flag, err := h.store.Resolve(r.Context(), id, req.Action)
	if err != nil {
		telemetry.Logf(r.Context(), "CatalogFlagHandler.AdminResolve: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(flag)
}
