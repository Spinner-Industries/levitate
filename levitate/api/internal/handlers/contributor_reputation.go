package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
)

type ContributorReputationHandler struct {
	store         *db.ContributorReputationStore
	revisionStore *db.MovementRevisionStore
}

func NewContributorReputationHandler(store *db.ContributorReputationStore, revisionStore *db.MovementRevisionStore) *ContributorReputationHandler {
	return &ContributorReputationHandler{store: store, revisionStore: revisionStore}
}

// Get returns the reputation for a contributor. Public endpoint.
func (h *ContributorReputationHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")

	rep, err := h.store.Get(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "ContributorReputationHandler.Get: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(rep)
}

// GetRevisions returns the approved movement revisions submitted by a contributor. Public endpoint.
func (h *ContributorReputationHandler) GetRevisions(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")

	revisions, err := h.revisionStore.ListApprovedByUser(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "ContributorReputationHandler.GetRevisions: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(revisions)
}
