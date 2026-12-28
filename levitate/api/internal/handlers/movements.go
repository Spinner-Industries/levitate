package handlers

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

type MovementHandler struct {
	store            *db.MovementStore
	sourceStore      *db.MovementSourceStore
	relationStore    *db.MovementRelationStore
	voteStore        *db.MovementVoteStore
	trainerBotUserID string
}

func NewMovementHandler(
	store *db.MovementStore,
	sourceStore *db.MovementSourceStore,
	relationStore *db.MovementRelationStore,
	voteStore *db.MovementVoteStore,
	trainerBotUserID string,
) *MovementHandler {
	return &MovementHandler{
		store:            store,
		sourceStore:      sourceStore,
		relationStore:    relationStore,
		voteStore:        voteStore,
		trainerBotUserID: trainerBotUserID,
	}
}

// movementPageResponse is the composite payload returned by GET /movements/{slug}.
type movementPageResponse struct {
	Movement  db.Movement                   `json:"movement"`
	Sources   []db.MovementSource           `json:"sources"`
	Relations []db.MovementRelationEnriched `json:"relations"`
	VoteScore int                           `json:"voteScore"`
}

// GetBySlug fetches a published movement by its URL slug or its ID, including
// sources, relations, and aggregate vote score. Public endpoint — no auth required.
func (h *MovementHandler) GetBySlug(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")

	var movement db.Movement
	var err error
	if uuid.Validate(slug) == nil {
		movement, err = h.store.GetApproved(r.Context(), slug)
	} else {
		movement, err = h.store.GetBySlug(r.Context(), slug)
	}
	if err != nil {
		writeStoreError(w, r, err, "MovementHandler.GetBySlug", "not found")
		return
	}

	sources, err := h.sourceStore.List(r.Context(), movement.ID)
	if err != nil {
		telemetry.Logf(r.Context(), "MovementHandler.GetBySlug: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	relations, err := h.relationStore.ListEnriched(r.Context(), movement.ID)
	if err != nil {
		telemetry.Logf(r.Context(), "MovementHandler.GetBySlug: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	score, err := h.voteStore.GetScore(r.Context(), movement.ID)
	if err != nil {
		telemetry.Logf(r.Context(), "MovementHandler.GetBySlug: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	resp := movementPageResponse{
		Movement:  movement,
		Sources:   sources,
		Relations: relations,
		VoteScore: score,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// writeUnknownMuscles answers 400 when err names muscles that don't exist, and
// reports whether it did.
func writeUnknownMuscles(w http.ResponseWriter, err error) bool {
	var unknown *db.UnknownMusclesError
	if !errors.As(err, &unknown) {
		return false
	}
	http.Error(w, unknown.Error(), http.StatusBadRequest)
	return true
}

// toMuscleLinks converts muscle_links from the request body to db.MuscleLink.
// Falls back to muscle_targeted (all primary) when muscle_links is absent.
func toMuscleLinks(links []struct {
	Name      string `json:"name"`
	IsPrimary bool   `json:"is_primary"`
}, fallback []string) []db.MuscleLink {
	if len(links) > 0 {
		out := make([]db.MuscleLink, len(links))
		for i, ml := range links {
			out[i] = db.MuscleLink{Name: ml.Name, IsPrimary: ml.IsPrimary}
		}
		return out
	}
	out := make([]db.MuscleLink, len(fallback))
	for i, name := range fallback {
		out[i] = db.MuscleLink{Name: name, IsPrimary: true}
	}
	return out
}

// listPublicCatalogResponse is returned by GET /movements/catalog.
type listPublicCatalogResponse struct {
	Movements  []db.Movement `json:"movements"`
	Total      int           `json:"total"`
	Page       int           `json:"page"`
	Limit      int           `json:"limit"`
	Categories []string      `json:"categories"`
}

// ListPublicCatalog returns approved movements with optional search/filter/pagination.
// Public endpoint — no auth required.
func (h *MovementHandler) ListPublicCatalog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	search := strings.TrimSpace(q.Get("q"))
	category := strings.TrimSpace(q.Get("category"))
	muscle := strings.TrimSpace(q.Get("muscle"))

	page := 1
	if p, err := strconv.Atoi(q.Get("page")); err == nil && p > 0 {
		page = p
	}
	limit := 24
	if l, err := strconv.Atoi(q.Get("limit")); err == nil && l > 0 && l <= 100 {
		limit = l
	}

	movements, total, err := h.store.ListPublicFiltered(r.Context(), search, category, muscle, page, limit)
	if err != nil {
		telemetry.Logf(r.Context(), "MovementHandler.ListPublicCatalog: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	categories, err := h.store.ListDistinctCategories(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "MovementHandler.ListPublicCatalog: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	resp := listPublicCatalogResponse{
		Movements:  movements,
		Total:      total,
		Page:       page,
		Limit:      limit,
		Categories: categories,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// ListMuscles returns all muscles grouped by muscle_group.
func (h *MovementHandler) ListMuscles(w http.ResponseWriter, r *http.Request) {
	muscles, err := h.store.ListMuscles(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "MovementHandler.ListMuscles: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(muscles)
}

// List returns all approved movements. Requires authentication.
func (h *MovementHandler) List(w http.ResponseWriter, r *http.Request) {
	movements, err := h.store.ListApproved(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "MovementHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if movements == nil {
		movements = []db.Movement{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(movements)
}

// AdminList returns all movements. Requires admin role.
// Accepts optional ?q=, ?catalog_status=, ?created_by=, ?source=, and ?created_after= query parameters.
func (h *MovementHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	catalogStatus := strings.TrimSpace(r.URL.Query().Get("catalog_status"))
	createdBy := strings.TrimSpace(r.URL.Query().Get("created_by"))
	source := r.URL.Query().Get("source")
	createdAfterStr := r.URL.Query().Get("created_after")

	if source == "trainer-importer" {
		if h.trainerBotUserID == "" {
			telemetry.Logf(r.Context(), "MovementHandler.AdminList: TRAINER_BOT_USER_ID not configured")
			http.Error(w, "TRAINER_BOT_USER_ID not configured", http.StatusInternalServerError)
			return
		}
		createdBy = h.trainerBotUserID
	}

	var createdAfter *time.Time
	if createdAfterStr != "" {
		t, err := time.Parse(time.RFC3339, createdAfterStr)
		if err != nil {
			http.Error(w, "created_after must be an ISO-8601 timestamp", http.StatusBadRequest)
			return
		}
		createdAfter = &t
	}

	deletedOnly := r.URL.Query().Get("deleted") == "only"
	movements, err := h.store.AdminList(r.Context(), q, catalogStatus, createdBy, createdAfter, deletedOnly)
	if err != nil {
		telemetry.Logf(r.Context(), "MovementHandler.AdminList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if movements == nil {
		movements = []db.Movement{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(movements)
}

// AdminSoftDelete marks an unreferenced movement deleted. Requires admin role.
func (h *MovementHandler) AdminSoftDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
		return
	}
	movement, err := h.store.SoftDelete(r.Context(), id)
	if err != nil {
		var conflict *db.MovementReferenceConflict
		if errors.As(err, &conflict) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(conflict)
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "MovementHandler.AdminSoftDelete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(movement)
}

func (h *MovementHandler) AdminRestore(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	movement, err := h.store.Restore(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "MovementHandler.AdminRestore: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(movement)
}

// AdminCreate creates a new movement. Requires admin role.
func (h *MovementHandler) AdminCreate(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	var req struct {
		Name           string   `json:"name"`
		Category       string   `json:"category"`
		MuscleTargeted []string `json:"muscle_targeted"`
		MuscleLinks    []struct {
			Name      string `json:"name"`
			IsPrimary bool   `json:"is_primary"`
		} `json:"muscle_links"`
		Icon          string   `json:"icon"`
		VideoURL      *string  `json:"video_url"`
		Notes         *string  `json:"notes"`
		Photo         *string  `json:"photo"` // base64-encoded image bytes
		Instructions  []string `json:"instructions"`
		CatalogStatus string   `json:"catalog_status"`
		CatalogNote   *string  `json:"catalog_note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}

	switch req.CatalogStatus {
	case "", "private", "pending", "approved", "rejected":
	default:
		http.Error(w, "catalog_status must be private, pending, approved, or rejected", http.StatusBadRequest)
		return
	}

	var photoBytes []byte
	if req.Photo != nil && *req.Photo != "" {
		decoded, err := base64.StdEncoding.DecodeString(*req.Photo)
		if err != nil {
			http.Error(w, "invalid photo encoding", http.StatusBadRequest)
			return
		}
		photoBytes = decoded
	}

	var instructions json.RawMessage
	if req.Instructions != nil {
		instructions, _ = json.Marshal(req.Instructions)
	}

	movement, err := h.store.Create(r.Context(), userID, req.Name, req.Category, toMuscleLinks(req.MuscleLinks, req.MuscleTargeted), req.Icon, req.VideoURL, req.Notes, photoBytes, instructions, req.CatalogStatus, req.CatalogNote)
	if err != nil {
		if writeUnknownMuscles(w, err) {
			return
		}
		telemetry.Logf(r.Context(), "MovementHandler.AdminCreate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(movement)
}

// AdminGet returns a single movement by ID. Requires admin role.
func (h *MovementHandler) AdminGet(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	movement, err := h.store.AdminGetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "MovementHandler.AdminGet: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(movement)
}

// GetPhoto serves the raw photo for a movement. Public endpoint.
func (h *MovementHandler) GetPhoto(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	id := chi.URLParam(r, "id")
	photo, err := h.store.GetPhoto(r.Context(), id)
	if err != nil || len(photo) == 0 {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(photo))
	w.Write(photo)
}

// AdminUpdate modifies an existing movement. Requires admin role.
func (h *MovementHandler) AdminUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
		return
	}

	var req struct {
		Name           string   `json:"name"`
		Category       string   `json:"category"`
		MuscleTargeted []string `json:"muscle_targeted"`
		MuscleLinks    []struct {
			Name      string `json:"name"`
			IsPrimary bool   `json:"is_primary"`
		} `json:"muscle_links"`
		Icon             string         `json:"icon"`
		VideoURL         *string        `json:"video_url"`
		Notes            *string        `json:"notes"`
		Photo            *string        `json:"photo"` // base64; null = don't change, "" = clear
		Instructions     []string       `json:"instructions"`
		SecondaryMuscles []string       `json:"secondary_muscles"`
		CommonMistakes   *string        `json:"common_mistakes"`
		Cues             *string        `json:"cues"`
		CatalogNote      *string        `json:"catalog_note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}

	var photoBytes []byte
	updatePhoto := req.Photo != nil
	if updatePhoto && *req.Photo != "" {
		decoded, err := base64.StdEncoding.DecodeString(*req.Photo)
		if err != nil {
			http.Error(w, "invalid photo encoding", http.StatusBadRequest)
			return
		}
		photoBytes = decoded
	}

	var instructions json.RawMessage
	if req.Instructions != nil {
		instructions, _ = json.Marshal(req.Instructions)
	}
	var secondaryMuscles json.RawMessage
	if req.SecondaryMuscles != nil {
		secondaryMuscles, _ = json.Marshal(req.SecondaryMuscles)
	}
	movement, err := h.store.Update(r.Context(), id, req.Name, req.Category, toMuscleLinks(req.MuscleLinks, req.MuscleTargeted), req.Icon, req.VideoURL, req.Notes, photoBytes, updatePhoto, instructions, secondaryMuscles, req.CommonMistakes, req.Cues, req.CatalogNote)
	if err != nil {
		if writeUnknownMuscles(w, err) {
			return
		}
		telemetry.Logf(r.Context(), "MovementHandler.AdminUpdate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(movement)
}

// --- User custom movement handlers ---

// MyList returns all custom movements created by the authenticated user.
func (h *MovementHandler) MyList(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	movements, err := h.store.ListMine(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "MovementHandler.MyList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if movements == nil {
		movements = []db.Movement{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(movements)
}

// MyCreate creates a new private custom movement for the authenticated user.
func (h *MovementHandler) MyCreate(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	var req struct {
		Name           string   `json:"name"`
		Category       string   `json:"category"`
		MuscleTargeted []string `json:"muscle_targeted"`
		MuscleLinks    []struct {
			Name      string `json:"name"`
			IsPrimary bool   `json:"is_primary"`
		} `json:"muscle_links"`
		Icon     string  `json:"icon"`
		VideoURL *string `json:"video_url"`
		Notes    *string `json:"notes"`
		Photo    *string `json:"photo"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}

	var photoBytes []byte
	if req.Photo != nil && *req.Photo != "" {
		decoded, err := base64.StdEncoding.DecodeString(*req.Photo)
		if err != nil {
			http.Error(w, "invalid photo encoding", http.StatusBadRequest)
			return
		}
		photoBytes = decoded
	}

	movement, err := h.store.CreateMine(r.Context(), userID, req.Name, req.Category, toMuscleLinks(req.MuscleLinks, req.MuscleTargeted), req.Icon, req.VideoURL, req.Notes, photoBytes)
	if err != nil {
		if writeUnknownMuscles(w, err) {
			return
		}
		telemetry.Logf(r.Context(), "MovementHandler.MyCreate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(movement)
}

// MyUpdate edits the authenticated user's own custom movement.
func (h *MovementHandler) MyUpdate(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")

	var req struct {
		Name           string   `json:"name"`
		Category       string   `json:"category"`
		MuscleTargeted []string `json:"muscle_targeted"`
		MuscleLinks    []struct {
			Name      string `json:"name"`
			IsPrimary bool   `json:"is_primary"`
		} `json:"muscle_links"`
		Icon     string  `json:"icon"`
		VideoURL *string `json:"video_url"`
		Notes    *string `json:"notes"`
		Photo    *string `json:"photo"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}

	var photoBytes []byte
	updatePhoto := req.Photo != nil
	if updatePhoto && *req.Photo != "" {
		decoded, err := base64.StdEncoding.DecodeString(*req.Photo)
		if err != nil {
			http.Error(w, "invalid photo encoding", http.StatusBadRequest)
			return
		}
		photoBytes = decoded
	}

	movement, err := h.store.UpdateMine(r.Context(), id, userID, req.Name, req.Category, toMuscleLinks(req.MuscleLinks, req.MuscleTargeted), req.Icon, req.VideoURL, req.Notes, photoBytes, updatePhoto)
	if err != nil {
		if writeUnknownMuscles(w, err) {
			return
		}
		writeStoreError(w, r, err, "MovementHandler.MyUpdate", "not found", id)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(movement)
}

// MySubmit submits the user's movement for catalog review.
func (h *MovementHandler) MySubmit(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")

	movement, err := h.store.SubmitMine(r.Context(), id, userID)
	if err != nil {
		writeStoreError(w, r, err, "MovementHandler.MySubmit", "not found or already submitted", id)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(movement)
}

// MyDelete deletes the authenticated user's own custom movement.
func (h *MovementHandler) MyDelete(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")

	if err := h.store.DeleteMine(r.Context(), id, userID); err != nil {
		writeStoreError(w, r, err, "MovementHandler.MyDelete", "not found", id)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// AdminPatch performs a partial update on a movement. Requires admin role.
// Editable fields: name, category, video_url, instructions, muscle_links.
// muscle_links, when present, replaces the movement's links; omitting it
// leaves them untouched.
func (h *MovementHandler) AdminPatch(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var req struct {
		Name         *string          `json:"name"`
		Category     *string          `json:"category"`
		VideoURL     *string          `json:"video_url"`
		Notes        *string          `json:"notes"`
		Instructions *[]string        `json:"instructions"`
		MuscleLinks  *[]db.MuscleLink `json:"muscle_links"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Name != nil && *req.Name == "" {
		http.Error(w, "name cannot be empty", http.StatusBadRequest)
		return
	}
	if req.MuscleLinks != nil {
		seen := make(map[string]bool, len(*req.MuscleLinks))
		for _, ml := range *req.MuscleLinks {
			if ml.Name == "" {
				http.Error(w, "muscle_links entries require a name", http.StatusBadRequest)
				return
			}
			if seen[ml.Name] {
				http.Error(w, "duplicate muscle in muscle_links: "+ml.Name, http.StatusBadRequest)
				return
			}
			seen[ml.Name] = true
		}
	}

	var instructions json.RawMessage
	if req.Instructions != nil {
		instructions, _ = json.Marshal(*req.Instructions)
	}

	movement, err := h.store.AdminPatch(r.Context(), id, req.Name, req.Category, req.VideoURL, req.Notes, instructions, req.MuscleLinks)
	if err != nil {
		if writeUnknownMuscles(w, err) {
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "MovementHandler.AdminPatch: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(movement)
}

// AdminDelete permanently deletes a soft-deleted movement. Requires admin role.
func (h *MovementHandler) AdminDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
		return
	}

	var req struct {
		ExpectedCounts *db.MovementDeletePreview    `json:"expected_counts"`
		Resolution     *db.MovementDeleteResolution `json:"resolution"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.ExpectedCounts == nil {
		http.Error(w, "expected_counts is required", http.StatusBadRequest)
		return
	}
	if req.Resolution != nil && req.Resolution.ReassignTo != nil && req.Resolution.Cascade {
		http.Error(w, "choose either reassign_to or cascade", http.StatusBadRequest)
		return
	}
	if err := h.store.Delete(r.Context(), id, authmiddleware.GetUserID(r), *req.ExpectedCounts, req.Resolution); err != nil {
		writeDeleteExecutionError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *MovementHandler) DeletePreview(w http.ResponseWriter, r *http.Request) {
	preview, err := h.store.DeletePreview(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeDeleteReadError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(preview)
}
