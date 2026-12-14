package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/google/uuid"
)

type ContentAccessHandler struct{ store *db.ContentAccessStore }

func NewContentAccessHandler(store *db.ContentAccessStore) *ContentAccessHandler {
	return &ContentAccessHandler{store: store}
}

func (h *ContentAccessHandler) Restrict(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ContentType string `json:"content_type"`
		RootID      string `json:"root_id"`
		OwnerUserID string `json:"owner_user_id"`
		Provenance  string `json:"provenance"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || (req.ContentType != "workout" && req.ContentType != "progression") || req.RootID == "" || req.OwnerUserID == "" {
		http.Error(w, "content_type, root_id, and owner_user_id are required", http.StatusBadRequest)
		return
	}
	if _, err := uuid.Parse(req.RootID); err != nil {
		http.Error(w, "root_id must be a valid UUID", http.StatusBadRequest)
		return
	}
	if _, err := uuid.Parse(req.OwnerUserID); err != nil {
		http.Error(w, "owner_user_id must be a valid UUID", http.StatusBadRequest)
		return
	}
	if req.Provenance == "" {
		req.Provenance = "admin"
	}
	if err := h.store.Restrict(r.Context(), req.ContentType, req.RootID, req.OwnerUserID, req.Provenance); err != nil {
		telemetry.Logf(r.Context(), "ContentAccessHandler.Restrict: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
