package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
)

// ResistanceTypeHandler ---------------------------------------------------------

type ResistanceTypeHandler struct {
	store *db.ResistanceTypeStore
}

func NewResistanceTypeHandler(store *db.ResistanceTypeStore) *ResistanceTypeHandler {
	return &ResistanceTypeHandler{store: store}
}

func (h *ResistanceTypeHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.List(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "ResistanceTypeHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if items == nil {
		items = []db.ResistanceType{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

type resistanceTypeRequest struct {
	Name      string `json:"name"`
	Label     string `json:"label"`
	SortOrder int    `json:"sort_order"`
	IsActive  *bool  `json:"is_active"`
}

func (h *ResistanceTypeHandler) AdminCreate(w http.ResponseWriter, r *http.Request) {
	var req resistanceTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Name == "" || req.Label == "" {
		http.Error(w, "name and label are required", http.StatusBadRequest)
		return
	}
	item, err := h.store.Create(r.Context(), req.Name, req.Label, req.SortOrder)
	if err != nil {
		telemetry.Logf(r.Context(), "ResistanceTypeHandler.AdminCreate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(item)
}

func (h *ResistanceTypeHandler) AdminUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req resistanceTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Name == "" || req.Label == "" {
		http.Error(w, "name and label are required", http.StatusBadRequest)
		return
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	item, err := h.store.Update(r.Context(), id, req.Name, req.Label, req.SortOrder, isActive)
	if err != nil {
		telemetry.Logf(r.Context(), "ResistanceTypeHandler.AdminUpdate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

func (h *ResistanceTypeHandler) AdminDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.store.Delete(r.Context(), id); err != nil {
		telemetry.Logf(r.Context(), "ResistanceTypeHandler.AdminDelete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// WeightTypeHandler -------------------------------------------------------------

type WeightTypeHandler struct {
	store *db.WeightTypeStore
}

func NewWeightTypeHandler(store *db.WeightTypeStore) *WeightTypeHandler {
	return &WeightTypeHandler{store: store}
}

func (h *WeightTypeHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.List(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "WeightTypeHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if items == nil {
		items = []db.WeightType{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func (h *WeightTypeHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.List(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "WeightTypeHandler.AdminList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if items == nil {
		items = []db.WeightType{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

type weightTypeRequest struct {
	Name      string `json:"name"`
	Label     string `json:"label"`
	SortOrder int    `json:"sort_order"`
	IsActive  *bool  `json:"is_active"`
}

func (h *WeightTypeHandler) AdminCreate(w http.ResponseWriter, r *http.Request) {
	var req weightTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Name == "" || req.Label == "" {
		http.Error(w, "name and label are required", http.StatusBadRequest)
		return
	}
	item, err := h.store.Create(r.Context(), req.Name, req.Label, req.SortOrder)
	if err != nil {
		telemetry.Logf(r.Context(), "WeightTypeHandler.AdminCreate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(item)
}

func (h *WeightTypeHandler) AdminUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req weightTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Name == "" || req.Label == "" {
		http.Error(w, "name and label are required", http.StatusBadRequest)
		return
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	item, err := h.store.Update(r.Context(), id, req.Name, req.Label, req.SortOrder, isActive)
	if err != nil {
		telemetry.Logf(r.Context(), "WeightTypeHandler.AdminUpdate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

func (h *WeightTypeHandler) AdminDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.store.Delete(r.Context(), id); err != nil {
		telemetry.Logf(r.Context(), "WeightTypeHandler.AdminDelete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SportHandler ------------------------------------------------------------------

type SportHandler struct {
	store *db.SportStore
}

func NewSportHandler(store *db.SportStore) *SportHandler {
	return &SportHandler{store: store}
}

func (h *SportHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.List(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "SportHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if items == nil {
		items = []db.Sport{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

// EquipmentHandler --------------------------------------------------------------

type EquipmentHandler struct {
	store *db.EquipmentStore
}

func NewEquipmentHandler(store *db.EquipmentStore) *EquipmentHandler {
	return &EquipmentHandler{store: store}
}

func (h *EquipmentHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.List(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "EquipmentHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if items == nil {
		items = []db.Equipment{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}
