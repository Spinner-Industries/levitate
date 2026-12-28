package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

type GymHandler struct {
	store *db.GymStore
}

func NewGymHandler(store *db.GymStore) *GymHandler {
	return &GymHandler{store: store}
}

func (h *GymHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	items, err := h.store.List(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "GymHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if items == nil {
		items = []db.Gym{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

type gymRequest struct {
	GymID   *string `json:"gym_id"`
	Name    string  `json:"name"`
	Address *string `json:"address"`
	Notes   *string `json:"notes"`
}

func (h *GymHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var req gymRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.GymID != nil {
		if !uuidRE.MatchString(*req.GymID) {
			http.Error(w, "gym_id must be a valid UUID", http.StatusBadRequest)
			return
		}
		item, err := h.store.Join(r.Context(), *req.GymID, userID, req.Notes)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) { http.Error(w, "not found", http.StatusNotFound) } else { telemetry.Logf(r.Context(), "GymHandler.Create: %v", err); http.Error(w, "database error", http.StatusInternalServerError) }
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(item)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	item, err := h.store.Create(r.Context(), userID, req.Name, req.Address, req.Notes)
	if err != nil {
		telemetry.Logf(r.Context(), "GymHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(item)
}

func (h *GymHandler) Catalog(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		var err error
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 100 { http.Error(w, "limit must be between 1 and 100", http.StatusBadRequest); return }
	}
	var lat, lng *float64
	if raw := r.URL.Query().Get("near"); raw != "" {
		parts := strings.Split(raw, ",")
		if len(parts) != 2 { http.Error(w, "near must be lat,lng", http.StatusBadRequest); return }
		parsedLat, errLat := strconv.ParseFloat(parts[0], 64)
		parsedLng, errLng := strconv.ParseFloat(parts[1], 64)
		if errLat != nil || errLng != nil || parsedLat < -90 || parsedLat > 90 || parsedLng < -180 || parsedLng > 180 { http.Error(w, "near must be valid lat,lng", http.StatusBadRequest); return }
		lat, lng = &parsedLat, &parsedLng
	}
	items, err := h.store.Catalog(r.Context(), userID, r.URL.Query().Get("q"), lat, lng, limit)
	if err != nil { telemetry.Logf(r.Context(), "GymHandler.Catalog: %v", err); http.Error(w, "database error", http.StatusInternalServerError); return }
	if items == nil { items = []db.Gym{} }
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

// Stats handles GET /gyms/{id}/stats: the gym's totals, for its members. A gym
// the caller has not joined is a 404, whether or not it exists.
func (h *GymHandler) Stats(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !uuidRE.MatchString(id) {
		http.Error(w, "invalid gym id", http.StatusBadRequest)
		return
	}
	stats, err := h.store.Stats(r.Context(), id, authmiddleware.GetUserID(r), time.Now())
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "GymHandler.Stats: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

func (h *GymHandler) Submit(w http.ResponseWriter, r *http.Request) {
	item, err := h.store.Submit(r.Context(), chi.URLParam(r, "id"), authmiddleware.GetUserID(r))
	if err != nil { http.Error(w, "not found or already submitted", http.StatusNotFound); return }
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

func (h *GymHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	var req gymRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	item, err := h.store.Update(r.Context(), id, userID, req.Name, req.Address, req.Notes)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(item)
}

func (h *GymHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)
	if err := h.store.Delete(r.Context(), id, userID); err != nil {
		telemetry.Logf(r.Context(), "GymHandler.Delete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type adminGymRequest struct {
	Name string `json:"name"`
	Address *string `json:"address"`
	City *string `json:"city"`
	Region *string `json:"region"`
	Country *string `json:"country"`
	Latitude *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	Website *string `json:"website"`
}

func (h *GymHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.AdminList(r.Context(), r.URL.Query().Get("status"))
	if err != nil { telemetry.Logf(r.Context(), "GymHandler.AdminList: %v", err); http.Error(w,"database error",http.StatusInternalServerError); return }
	if items == nil { items = []db.AdminGym{} }
	w.Header().Set("Content-Type","application/json")
	json.NewEncoder(w).Encode(items)
}

func (h *GymHandler) AdminCreate(w http.ResponseWriter, r *http.Request) {
	var req adminGymRequest
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.Name == "" { http.Error(w,"name is required",http.StatusBadRequest); return }
	item,err := h.store.AdminCreate(r.Context(),req.Name,req.Address,req.City,req.Region,req.Country,req.Latitude,req.Longitude,req.Website)
	if err != nil { telemetry.Logf(r.Context(), "GymHandler.AdminCreate: %v", err); http.Error(w,"database error",http.StatusInternalServerError); return }
	w.Header().Set("Content-Type","application/json"); w.WriteHeader(http.StatusCreated); json.NewEncoder(w).Encode(item)
}

func (h *GymHandler) AdminUpdate(w http.ResponseWriter, r *http.Request) {
	var req adminGymRequest
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.Name == "" { http.Error(w,"name is required",http.StatusBadRequest); return }
	item,err := h.store.AdminUpdate(r.Context(),chi.URLParam(r,"id"),req.Name,req.Address,req.City,req.Region,req.Country,req.Latitude,req.Longitude,req.Website)
	if err != nil { http.Error(w,"not found",http.StatusNotFound); return }
	w.Header().Set("Content-Type","application/json"); json.NewEncoder(w).Encode(item)
}

func (h *GymHandler) AdminApprove(w http.ResponseWriter, r *http.Request) { h.adminReview(w,r,"approved",nil) }

func (h *GymHandler) AdminReject(w http.ResponseWriter, r *http.Request) {
	var req struct { Note string `json:"note"` }
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.Note == "" { http.Error(w,"note is required",http.StatusBadRequest); return }
	h.adminReview(w,r,"rejected",&req.Note)
}

func (h *GymHandler) adminReview(w http.ResponseWriter, r *http.Request, status string, note *string) {
	item,err := h.store.AdminReview(r.Context(),chi.URLParam(r,"id"),status,note)
	if err != nil { if errors.Is(err,db.ErrGymConflict) { http.Error(w,"gym is not pending",http.StatusConflict) } else { telemetry.Logf(r.Context(), "GymHandler.adminReview: %v", err); http.Error(w,"database error",http.StatusInternalServerError) }; return }
	w.Header().Set("Content-Type","application/json"); json.NewEncoder(w).Encode(item)
}

func (h *GymHandler) AdminMerge(w http.ResponseWriter, r *http.Request) {
	var req struct { Into string `json:"into"` }
	if json.NewDecoder(r.Body).Decode(&req) != nil || !uuidRE.MatchString(req.Into) { http.Error(w,"valid into is required",http.StatusBadRequest); return }
	item,err := h.store.AdminMerge(r.Context(),chi.URLParam(r,"id"),req.Into)
	if err != nil { if errors.Is(err,db.ErrGymConflict) { http.Error(w,"gyms cannot be merged",http.StatusConflict) } else { telemetry.Logf(r.Context(), "GymHandler.AdminMerge: %v", err); http.Error(w,"database error",http.StatusInternalServerError) }; return }
	w.Header().Set("Content-Type","application/json"); json.NewEncoder(w).Encode(item)
}

func (h *GymHandler) AdminDelete(w http.ResponseWriter, r *http.Request) {
	err := h.store.AdminDelete(r.Context(),chi.URLParam(r,"id"))
	if errors.Is(err,db.ErrGymConflict) { http.Error(w,"gym is in use; merge instead",http.StatusConflict); return }
	if errors.Is(err,pgx.ErrNoRows) { http.Error(w,"not found",http.StatusNotFound); return }
	if err != nil { telemetry.Logf(r.Context(), "GymHandler.AdminDelete: %v", err); http.Error(w,"database error",http.StatusInternalServerError); return }
	w.WriteHeader(http.StatusNoContent)
}
