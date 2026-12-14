package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
)

// ReferenceListHandler serves admin CRUD for the lookup tables in
// db.ReferenceLists under /admin/reference-lists/{list}.
type ReferenceListHandler struct {
	store *db.ReferenceListStore
}

func NewReferenceListHandler(store *db.ReferenceListStore) *ReferenceListHandler {
	return &ReferenceListHandler{store: store}
}

type referenceItemRequest struct {
	Name       string  `json:"name"`
	Label      *string `json:"label"`
	SortOrder  *int    `json:"sort_order"`
	IsActive   *bool   `json:"is_active"`
	BodyRegion *string `json:"body_region"`
}

func (h *ReferenceListHandler) config(w http.ResponseWriter, r *http.Request) (db.ReferenceListConfig, bool) {
	config, ok := db.ReferenceLists[chi.URLParam(r, "list")]
	if !ok {
		http.Error(w, "unknown reference list", http.StatusNotFound)
	}
	return config, ok
}

func decodeReferenceItem(w http.ResponseWriter, r *http.Request) (db.ReferenceItemInput, bool) {
	var req referenceItemRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return db.ReferenceItemInput{}, false
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return db.ReferenceItemInput{}, false
	}
	if req.Label != nil {
		trimmed := strings.TrimSpace(*req.Label)
		req.Label = &trimmed
	}
	return db.ReferenceItemInput{Name: req.Name, Label: req.Label, SortOrder: req.SortOrder, IsActive: req.IsActive, BodyRegion: req.BodyRegion}, true
}

func writeReferenceErr(w http.ResponseWriter, r *http.Request, err error) {
	var inUse *db.ReferenceInUseError
	switch {
	case errors.As(err, &inUse):
		http.Error(w, fmt.Sprintf("in use by %d row(s); deactivate it instead", inUse.Count), http.StatusConflict)
	case errors.Is(err, db.ErrReferenceDuplicate):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, db.ErrReferenceBodyRegion):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, db.ErrReferenceNotFound):
		http.Error(w, "not found", http.StatusNotFound)
	default:
		telemetry.Logf(r.Context(), "writeReferenceErr: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
	}
}

func (h *ReferenceListHandler) List(w http.ResponseWriter, r *http.Request) {
	config, ok := h.config(w, r)
	if !ok {
		return
	}
	items, err := h.store.List(r.Context(), config)
	if err != nil {
		writeReferenceErr(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func (h *ReferenceListHandler) Create(w http.ResponseWriter, r *http.Request) {
	config, ok := h.config(w, r)
	if !ok {
		return
	}
	input, ok := decodeReferenceItem(w, r)
	if !ok {
		return
	}
	item, err := h.store.Create(r.Context(), config, input)
	if err != nil {
		writeReferenceErr(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(item)
}

func (h *ReferenceListHandler) Update(w http.ResponseWriter, r *http.Request) {
	config, ok := h.config(w, r)
	if !ok {
		return
	}
	input, ok := decodeReferenceItem(w, r)
	if !ok {
		return
	}
	item, err := h.store.Update(r.Context(), config, chi.URLParam(r, "id"), input)
	if err != nil {
		writeReferenceErr(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

func (h *ReferenceListHandler) Delete(w http.ResponseWriter, r *http.Request) {
	config, ok := h.config(w, r)
	if !ok {
		return
	}
	if err := h.store.Delete(r.Context(), config, chi.URLParam(r, "id")); err != nil {
		writeReferenceErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
