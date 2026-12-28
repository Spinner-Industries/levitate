package handlers

import (
	"encoding/json"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
)

type ProgressionHandler struct {
	store *db.ProgressionStore
}

func NewProgressionHandler(store *db.ProgressionStore) *ProgressionHandler {
	return &ProgressionHandler{store: store}
}

func (h *ProgressionHandler) MarketplaceList(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	search := r.URL.Query().Get("search")
	category := r.URL.Query().Get("category")

	progressions, err := h.store.ListMarketplace(r.Context(), userID, search, category)
	if err != nil {
		telemetry.Logf(r.Context(), "ProgressionHandler.MarketplaceList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if progressions == nil {
		progressions = []db.Progression{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(progressions)
}

func (h *ProgressionHandler) MyList(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	progressions, err := h.store.ListMine(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "ProgressionHandler.MyList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if progressions == nil {
		progressions = []db.Progression{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(progressions)
}

func (h *ProgressionHandler) MyGet(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	p, err := h.store.Get(r.Context(), id, userID)
	if err != nil {
		writeStoreError(w, r, err, "ProgressionHandler.MyGet", "not found", id)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(p)
}

func (h *ProgressionHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	p, err := h.store.GetByID(r.Context(), id, userID)
	if err != nil {
		writeStoreError(w, r, err, "ProgressionHandler.GetByID", "not found", id)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(p)
}

type progressionRequest struct {
	Name            string  `json:"name"`
	Description     *string `json:"description"`
	Goal            *string `json:"goal"`
	Category        string  `json:"category"`
	Difficulty      string  `json:"difficulty"`
	TotalWeeks      int     `json:"total_weeks"`
	WorkoutsPerWeek int     `json:"workouts_per_week"`
	Structure       string  `json:"structure"`
	Icon            *string `json:"icon"`
	Source          string  `json:"source"`
}

func normalizeProgressionRequest(req *progressionRequest) {
	if req.Category == "" {
		req.Category = "other"
	}
	if req.Difficulty == "" {
		req.Difficulty = "Beginner"
	}
	if req.TotalWeeks <= 0 {
		req.TotalWeeks = 4
	}
	if req.WorkoutsPerWeek <= 0 {
		req.WorkoutsPerWeek = 3
	}
	if req.Structure == "" {
		req.Structure = "{}"
	}
	switch req.Source {
	case "professional":
		// keep
	default:
		req.Source = "custom"
	}
}

func (h *ProgressionHandler) MyCreate(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var req progressionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	normalizeProgressionRequest(&req)

	p, err := h.store.Create(r.Context(), userID, req.Name, req.Description, req.Goal,
		req.Category, req.Difficulty, req.TotalWeeks, req.WorkoutsPerWeek, req.Structure, req.Icon, req.Source)
	if err != nil {
		telemetry.Logf(r.Context(), "ProgressionHandler.MyCreate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(p)
}

func (h *ProgressionHandler) MyUpdate(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	var req progressionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	normalizeProgressionRequest(&req)

	p, err := h.store.Update(r.Context(), id, userID, req.Name, req.Description, req.Goal,
		req.Category, req.Difficulty, req.TotalWeeks, req.WorkoutsPerWeek, req.Structure, req.Icon)
	if err != nil {
		writeStoreError(w, r, err, "ProgressionHandler.MyUpdate", "not found", id)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(p)
}

func (h *ProgressionHandler) MyDelete(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if err := h.store.Delete(r.Context(), id, userID); err != nil {
		writeStoreError(w, r, err, "ProgressionHandler.MyDelete", "not found", id)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
