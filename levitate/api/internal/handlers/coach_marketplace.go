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

type CoachMarketplaceHandler struct {
	store *db.CoachProfileStore
}

func NewCoachMarketplaceHandler(store *db.CoachProfileStore) *CoachMarketplaceHandler {
	return &CoachMarketplaceHandler{store: store}
}

func (h *CoachMarketplaceHandler) List(w http.ResponseWriter, r *http.Request) {
	profiles, err := h.store.ListApproved(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "CoachMarketplaceHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if profiles == nil {
		profiles = []db.CoachProfile{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(profiles)
}

func (h *CoachMarketplaceHandler) Get(w http.ResponseWriter, r *http.Request) {
	profile, err := h.store.GetApproved(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "coach not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "CoachMarketplaceHandler.Get: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(profile)
}

func (h *CoachMarketplaceHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	profiles, err := h.store.ListAll(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "CoachMarketplaceHandler.AdminList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(profiles)
}

type coachProfileRequest struct {
	CoachID     string   `json:"coach_id"`
	Bio         string   `json:"bio"`
	Specialties []string `json:"specialties"`
	PhotoURL    *string  `json:"photo_url"`
	IsListed    bool     `json:"is_listed"`
	Approved    bool     `json:"approved"`
}

func (r *coachProfileRequest) normalize() {
	if r.Specialties == nil {
		r.Specialties = []string{}
	}
}

func (h *CoachMarketplaceHandler) AdminCreate(w http.ResponseWriter, r *http.Request) {
	var req coachProfileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.CoachID == "" {
		http.Error(w, "coach_id is required", http.StatusBadRequest)
		return
	}
	req.normalize()
	profile, err := h.store.Create(r.Context(), req.CoachID, req.Bio, req.Specialties, req.PhotoURL, req.IsListed, req.Approved, authmiddleware.GetUserID(r))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "coach not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "CoachMarketplaceHandler.AdminCreate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(profile)
}

func (h *CoachMarketplaceHandler) AdminUpdate(w http.ResponseWriter, r *http.Request) {
	var req coachProfileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	req.normalize()
	profile, err := h.store.Update(r.Context(), chi.URLParam(r, "id"), req.Bio, req.Specialties, req.PhotoURL, req.IsListed, req.Approved, authmiddleware.GetUserID(r))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "coach not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "CoachMarketplaceHandler.AdminUpdate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(profile)
}
