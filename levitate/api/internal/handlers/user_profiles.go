package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserProfileHandler struct {
	store        *db.UserProfileStore
	pool         *pgxpool.Pool
	integrations *integrations.Registry
}

func NewUserProfileHandler(store *db.UserProfileStore, pool *pgxpool.Pool) *UserProfileHandler {
	return &UserProfileHandler{store: store, pool: pool}
}

// WithIntegrations sets the provider registry the getting started checklist
// reads its connect_integration step from.
func (h *UserProfileHandler) WithIntegrations(registry *integrations.Registry) *UserProfileHandler {
	h.integrations = registry
	return h
}

func (h *UserProfileHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	profile, err := h.store.Get(r.Context(), userID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			telemetry.Logf(r.Context(), "UserProfileHandler.Get: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		// No profile yet — look up email from users table and create a default profile.
		var email string
		if err := h.pool.QueryRow(r.Context(),
			`SELECT email FROM users WHERE id = $1`, userID,
		).Scan(&email); err != nil {
			telemetry.Logf(r.Context(), "UserProfileHandler.Get: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}

		profile, err = h.store.Upsert(r.Context(), userID, "", email)
		if err != nil {
			telemetry.Logf(r.Context(), "UserProfileHandler.Get: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(profile)
}

func (h *UserProfileHandler) Upsert(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	var req struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	profile, err := h.store.Upsert(r.Context(), userID, req.Name, req.Email)
	if err != nil {
		telemetry.Logf(r.Context(), "UserProfileHandler.Upsert: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(profile)
}

func (h *UserProfileHandler) AcceptTerms(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	profile, err := h.store.AcceptTerms(r.Context(), userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "profile not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "UserProfileHandler.AcceptTerms: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(profile)
}

// SetTrainingStart records (or, with null, clears) when the user started
// resistance training. Training age drives the load progression band.
func (h *UserProfileHandler) SetTrainingStart(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	var req struct {
		StartedOn *string `json:"resistance_training_started_on"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	var startedOn *time.Time
	if req.StartedOn != nil {
		t, err := time.Parse("2006-01-02", *req.StartedOn)
		if err != nil {
			http.Error(w, "resistance_training_started_on must be YYYY-MM-DD", http.StatusBadRequest)
			return
		}
		startedOn = &t
	}

	profile, err := h.store.SetTrainingStart(r.Context(), userID, startedOn)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "profile not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "UserProfileHandler.SetTrainingStart: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(profile)
}

// SetOnboarding handles PUT /user-profile/onboarding with
// {"training_focus": "strength"|"hypertrophy"|"general"|"sport"|null, "completed": bool}.
// training_focus is replaced, not merged: null or leaving it out clears it, so
// a client keeping the current focus must send it. completed true stamps
// onboarding_completed_at once (a later true keeps the first time); false or
// leaving it out leaves the stamp as it is. Any other focus is a 400.
func (h *UserProfileHandler) SetOnboarding(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	var req struct {
		TrainingFocus *string `json:"training_focus"`
		Completed     bool    `json:"completed"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.TrainingFocus != nil && !slices.Contains(db.TrainingFocuses, *req.TrainingFocus) {
		http.Error(w, "training_focus must be one of strength, hypertrophy, general, sport", http.StatusBadRequest)
		return
	}

	profile, err := h.store.SetOnboarding(r.Context(), userID, req.TrainingFocus, req.Completed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "profile not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "UserProfileHandler.SetOnboarding: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(profile)
}

// Patch handles PATCH /me: a partial update of the public identity fields
// (handle, display_name, bio, follow_approval, activity_visibility,
// share_workouts_by_default, public_cards, board_opt_in,
// include_in_gym_stats). A field left out or null is unchanged; an empty
// display_name or bio clears it. The handle is lower-cased, and one another
// user holds is a 409.
func (h *UserProfileHandler) Patch(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	var req struct {
		Handle                 *string `json:"handle"`
		DisplayName            *string `json:"display_name"`
		Bio                    *string `json:"bio"`
		FollowApproval         *bool   `json:"follow_approval"`
		ActivityVisibility     *string `json:"activity_visibility"`
		ShareWorkoutsByDefault *bool   `json:"share_workouts_by_default"`
		PublicCards            *bool   `json:"public_cards"`
		BoardOptIn             *bool   `json:"board_opt_in"`
		IncludeInGymStats      *bool   `json:"include_in_gym_stats"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	update := db.IdentityUpdate{FollowApproval: req.FollowApproval, ShareWorkoutsByDefault: req.ShareWorkoutsByDefault, PublicCards: req.PublicCards,
		BoardOptIn: req.BoardOptIn, IncludeInGymStats: req.IncludeInGymStats}
	if req.Handle != nil {
		handle, ok := db.NormalizeHandle(*req.Handle)
		if !ok {
			http.Error(w, "handle must be 3–30 letters, digits or underscores", http.StatusBadRequest)
			return
		}
		update.Handle = &handle
	}
	if req.DisplayName != nil {
		name := strings.TrimSpace(*req.DisplayName)
		if utf8.RuneCountInString(name) > db.DisplayNameMaxLen {
			http.Error(w, "display_name must be at most 50 characters", http.StatusBadRequest)
			return
		}
		update.DisplayName = &name
	}
	if req.Bio != nil {
		bio := strings.TrimSpace(*req.Bio)
		if utf8.RuneCountInString(bio) > db.BioMaxLen {
			http.Error(w, "bio must be at most 160 characters", http.StatusBadRequest)
			return
		}
		update.Bio = &bio
	}
	if req.ActivityVisibility != nil {
		if !slices.Contains(db.ActivityVisibilities, *req.ActivityVisibility) {
			http.Error(w, "activity_visibility must be one of followers, private", http.StatusBadRequest)
			return
		}
		update.ActivityVisibility = req.ActivityVisibility
	}

	profile, err := h.store.UpdateIdentity(r.Context(), userID, update)
	if err != nil {
		if errors.Is(err, db.ErrHandleTaken) {
			http.Error(w, "handle is taken", http.StatusConflict)
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "profile not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "UserProfileHandler.Patch: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(profile)
}

// GetPublic handles GET /users/{id}: another user's public profile. A user
// who is suspended, or blocked by or blocking the caller, is a 404.
func (h *UserProfileHandler) GetPublic(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	profile, err := h.store.GetPublic(r.Context(), userID, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "UserProfileHandler.GetPublic: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(profile)
}

// userSearchLimit caps GET /users/search results.
const userSearchLimit = 20

// Search handles GET /users/search?q=: profiles with a handle, matched by
// handle prefix or display-name substring, hiding the same users GetPublic does.
func (h *UserProfileHandler) Search(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	q := strings.TrimPrefix(strings.TrimSpace(r.URL.Query().Get("q")), "@")
	if q == "" {
		http.Error(w, "q is required", http.StatusBadRequest)
		return
	}

	results, err := h.store.SearchPublic(r.Context(), userID, q, userSearchLimit)
	if err != nil {
		telemetry.Logf(r.Context(), "UserProfileHandler.Search: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}
