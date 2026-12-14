package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

type GymInventoryHandler struct{ store *db.GymInventoryStore }

func NewGymInventoryHandler(store *db.GymInventoryStore) *GymInventoryHandler {
	return &GymInventoryHandler{store: store}
}

func (h *GymInventoryHandler) List(w http.ResponseWriter, r *http.Request) {
	gymID := chi.URLParam(r, "id")
	if !uuidRE.MatchString(gymID) {
		http.Error(w, "invalid gym id", http.StatusBadRequest)
		return
	}
	items, err := h.store.ListForGym(r.Context(), gymID, authmiddleware.GetUserID(r))
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "GymInventoryHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func (h *GymInventoryHandler) Suggest(w http.ResponseWriter, r *http.Request) {
	gymID := chi.URLParam(r, "id")
	var req struct {
		Kind   string `json:"kind"`
		ItemID string `json:"item_id"`
	}
	if !uuidRE.MatchString(gymID) || json.NewDecoder(r.Body).Decode(&req) != nil || !uuidRE.MatchString(req.ItemID) {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	item, created, err := h.store.Suggest(r.Context(), gymID, authmiddleware.GetUserID(r), req.Kind, req.ItemID)
	if errors.Is(err, db.ErrInventoryInvalidKind) || errors.Is(err, db.ErrInventoryInvalidItem) {
		http.Error(w, "unknown kind or item", http.StatusBadRequest)
		return
	}
	if errors.Is(err, db.ErrInventoryNotMember) {
		http.Error(w, "gym membership required", http.StatusForbidden)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "GymInventoryHandler.Suggest: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if created {
		w.WriteHeader(http.StatusCreated)
	}
	json.NewEncoder(w).Encode(item)
}

func (h *GymInventoryHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status != "" && status != "pending" && status != "approved" && status != "rejected" {
		http.Error(w, "invalid status", http.StatusBadRequest)
		return
	}
	items, err := h.store.ListAdmin(r.Context(), status)
	if err != nil {
		telemetry.Logf(r.Context(), "GymInventoryHandler.AdminList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func (h *GymInventoryHandler) Approve(w http.ResponseWriter, r *http.Request) {
	h.review(w, r, "approved")
}
func (h *GymInventoryHandler) Reject(w http.ResponseWriter, r *http.Request) {
	h.review(w, r, "rejected")
}

func (h *GymInventoryHandler) review(w http.ResponseWriter, r *http.Request, status string) {
	id := chi.URLParam(r, "id")
	if !uuidRE.MatchString(id) {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	item, err := h.store.Review(r.Context(), id, authmiddleware.GetUserID(r), status)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "GymInventoryHandler.review: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

func (h *GymInventoryHandler) Replace(w http.ResponseWriter, r *http.Request) {
	gymID := chi.URLParam(r, "id")
	if !uuidRE.MatchString(gymID) {
		http.Error(w, "invalid gym id", http.StatusBadRequest)
		return
	}
	var req struct {
		MachineTypes []string `json:"machine_types"`
		BandTypes    []string `json:"band_types"`
		Equipment    []string `json:"equipment"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	items := map[string][]string{"machine_type": req.MachineTypes, "band_type": req.BandTypes, "equipment": req.Equipment}
	for _, ids := range items {
		for _, id := range ids {
			if !uuidRE.MatchString(id) {
				http.Error(w, "invalid item id", http.StatusBadRequest)
				return
			}
		}
	}
	err := h.store.ReplaceApproved(r.Context(), gymID, authmiddleware.GetUserID(r), items)
	if errors.Is(err, db.ErrInventoryInvalidItem) || errors.Is(err, db.ErrInventoryInvalidKind) {
		http.Error(w, "unknown kind or item", http.StatusBadRequest)
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "GymInventoryHandler.Replace: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	result, err := h.store.ListForGym(r.Context(), gymID, authmiddleware.GetUserID(r))
	if err != nil {
		telemetry.Logf(r.Context(), "GymInventoryHandler.Replace: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
