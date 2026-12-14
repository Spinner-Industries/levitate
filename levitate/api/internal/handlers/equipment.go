package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
)

// BandTypeHandler ---------------------------------------------------------------

type BandTypeHandler struct {
	store *db.BandTypeStore
}

func NewBandTypeHandler(store *db.BandTypeStore) *BandTypeHandler {
	return &BandTypeHandler{store: store}
}

func (h *BandTypeHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListApproved(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "BandTypeHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if items == nil {
		items = []db.BandType{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func (h *BandTypeHandler) MyList(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	items, err := h.store.ListMine(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "BandTypeHandler.MyList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if items == nil {
		items = []db.BandType{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

type bandTypeRequest struct {
	Company         string  `json:"company"`
	Color           string  `json:"color"`
	ResistanceLevel string  `json:"resistance_level"`
	SwatchHex       *string `json:"swatch_hex"`
}

func validateBandTypeRequest(req *bandTypeRequest) (int, string) {
	if req.Company == "" {
		return http.StatusBadRequest, "company is required"
	}
	if req.Color == "" {
		return http.StatusBadRequest, "color is required"
	}
	if req.ResistanceLevel == "" {
		return http.StatusBadRequest, "resistance_level is required"
	}
	return 0, ""
}

func (h *BandTypeHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListCatalog(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "BandTypeHandler.AdminList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if items == nil {
		items = []db.BandType{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func (h *BandTypeHandler) AdminSoftDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
		return
	}
	band, err := h.store.SoftDelete(r.Context(), id)
	if err != nil {
		telemetry.Logf(r.Context(), "BandTypeHandler.AdminSoftDelete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(band)
}

func (h *BandTypeHandler) AdminCreate(w http.ResponseWriter, r *http.Request) {
	var req bandTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if code, msg := validateBandTypeRequest(&req); code != 0 {
		http.Error(w, msg, code)
		return
	}
	item, err := h.store.AdminCreate(r.Context(), req.Company, req.Color, req.ResistanceLevel, req.SwatchHex)
	if err != nil {
		telemetry.Logf(r.Context(), "BandTypeHandler.AdminCreate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(item)
}

func (h *BandTypeHandler) AdminUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req bandTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if code, msg := validateBandTypeRequest(&req); code != 0 {
		http.Error(w, msg, code)
		return
	}
	item, err := h.store.AdminUpdate(r.Context(), id, req.Company, req.Color, req.ResistanceLevel, req.SwatchHex)
	if err != nil {
		telemetry.Logf(r.Context(), "BandTypeHandler.AdminUpdate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

func (h *BandTypeHandler) AdminDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.store.AdminDelete(r.Context(), id); err != nil {
		telemetry.Logf(r.Context(), "BandTypeHandler.AdminDelete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *BandTypeHandler) MyCreate(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var req bandTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if code, msg := validateBandTypeRequest(&req); code != 0 {
		http.Error(w, msg, code)
		return
	}
	item, err := h.store.MyCreate(r.Context(), userID, req.Company, req.Color, req.ResistanceLevel, req.SwatchHex)
	if err != nil {
		telemetry.Logf(r.Context(), "BandTypeHandler.MyCreate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(item)
}

func (h *BandTypeHandler) MyUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	var req bandTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if code, msg := validateBandTypeRequest(&req); code != 0 {
		http.Error(w, msg, code)
		return
	}
	item, err := h.store.MyUpdate(r.Context(), id, userID, req.Company, req.Color, req.ResistanceLevel, req.SwatchHex)
	if err != nil {
		telemetry.Logf(r.Context(), "BandTypeHandler.MyUpdate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

func (h *BandTypeHandler) MyDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if err := h.store.MyDelete(r.Context(), id, userID); err != nil {
		telemetry.Logf(r.Context(), "BandTypeHandler.MyDelete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *BandTypeHandler) MySubmit(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	item, err := h.store.MySubmit(r.Context(), id, userID)
	if err != nil {
		http.Error(w, "not found or already submitted", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

// MachineTypeHandler ------------------------------------------------------------

type MachineTypeHandler struct {
	store *db.MachineTypeStore
}

func NewMachineTypeHandler(store *db.MachineTypeStore) *MachineTypeHandler {
	return &MachineTypeHandler{store: store}
}

func (h *MachineTypeHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListApproved(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "MachineTypeHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if items == nil {
		items = []db.MachineType{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func (h *MachineTypeHandler) MyList(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	items, err := h.store.ListMine(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "MachineTypeHandler.MyList: userID=%s: %v", userID, err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if items == nil {
		items = []db.MachineType{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

type machineTypeRequest struct {
	Name              string   `json:"name"`
	Brand             *string  `json:"brand"`
	BaseWeightKg      *int     `json:"base_weight_kg"`
	ImageURL          *string  `json:"image_url"`
	Notes             *string  `json:"notes"`
	MachineCategory   *string  `json:"machine_category"`
	WeightStackKg     *int     `json:"weight_stack_kg"`
	MinWeightKg       *int     `json:"min_weight_kg"`
	MaxWeightKg       *int     `json:"max_weight_kg"`
	WeightIncrementKg *float64 `json:"weight_increment_kg"`
	// ProductURL is honoured on the admin create/update routes only; the
	// user routes ignore it so a public link can't come from a submission.
	ProductURL *string `json:"product_url"`
}

// normalizeProductURL trims the link and requires an absolute https URL. nil
// (field absent) and "" (clear it) pass through unchanged.
func normalizeProductURL(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return &trimmed, nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || len(trimmed) > 2048 {
		return nil, errors.New("product_url must be an https:// link")
	}
	return &trimmed, nil
}

func (h *MachineTypeHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListCatalog(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "MachineTypeHandler.AdminList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if items == nil {
		items = []db.MachineType{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func (h *MachineTypeHandler) AdminSoftDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
		return
	}
	machine, err := h.store.SoftDelete(r.Context(), id)
	if err != nil {
		telemetry.Logf(r.Context(), "MachineTypeHandler.AdminSoftDelete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(machine)
}

func (h *MachineTypeHandler) AdminCreate(w http.ResponseWriter, r *http.Request) {
	var req machineTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	productURL, err := normalizeProductURL(req.ProductURL)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	item, err := h.store.AdminCreate(r.Context(), req.Name, req.Brand, req.BaseWeightKg, req.ImageURL, req.Notes, req.MachineCategory, req.WeightStackKg, req.MinWeightKg, req.MaxWeightKg, req.WeightIncrementKg, productURL)
	if err != nil {
		telemetry.Logf(r.Context(), "MachineTypeHandler.AdminCreate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(item)
}

func (h *MachineTypeHandler) AdminUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req machineTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	productURL, err := normalizeProductURL(req.ProductURL)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	item, err := h.store.AdminUpdate(r.Context(), id, req.Name, req.Brand, req.BaseWeightKg, req.ImageURL, req.Notes, req.MachineCategory, req.WeightStackKg, req.MinWeightKg, req.MaxWeightKg, req.WeightIncrementKg, productURL)
	if err != nil {
		telemetry.Logf(r.Context(), "MachineTypeHandler.AdminUpdate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

func (h *MachineTypeHandler) AdminDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.store.AdminDelete(r.Context(), id); err != nil {
		telemetry.Logf(r.Context(), "MachineTypeHandler.AdminDelete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *MachineTypeHandler) MyCreate(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var req machineTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	item, err := h.store.MyCreate(r.Context(), userID, req.Name, req.Brand, req.BaseWeightKg, req.ImageURL, req.Notes, req.MachineCategory, req.WeightStackKg, req.MinWeightKg, req.MaxWeightKg, req.WeightIncrementKg)
	if err != nil {
		telemetry.Logf(r.Context(), "MachineTypeHandler.MyCreate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(item)
}

func (h *MachineTypeHandler) MyUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	var req machineTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	item, err := h.store.MyUpdate(r.Context(), id, userID, req.Name, req.Brand, req.BaseWeightKg, req.ImageURL, req.Notes, req.MachineCategory, req.WeightStackKg, req.MinWeightKg, req.MaxWeightKg, req.WeightIncrementKg)
	if err != nil {
		telemetry.Logf(r.Context(), "MachineTypeHandler.MyUpdate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

func (h *MachineTypeHandler) MyDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if err := h.store.MyDelete(r.Context(), id, userID); err != nil {
		telemetry.Logf(r.Context(), "MachineTypeHandler.MyDelete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *MachineTypeHandler) MySubmit(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	item, err := h.store.MySubmit(r.Context(), id, userID)
	if err != nil {
		http.Error(w, "not found or already submitted", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}
