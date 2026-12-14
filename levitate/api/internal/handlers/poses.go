package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PoseHandler serves the admin pose editor and review queue (ADR 055).
type PoseHandler struct {
	store *db.PoseStore
}

func NewPoseHandler(store *db.PoseStore) *PoseHandler {
	return &PoseHandler{store: store}
}

// AdminList is the review queue: catalog movements and families with their
// pose, status and whether a family inherits. Filters: ?status=
// generated|reviewed|none, ?pattern=<movement id>; paged by ?limit= and ?offset=.
func (h *PoseHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var status, pattern *string
	if v := q.Get("status"); v != "" {
		if v != db.PoseStatusGenerated && v != db.PoseStatusReviewed && v != db.PoseStatusNone {
			http.Error(w, "status must be generated, reviewed or none", http.StatusBadRequest)
			return
		}
		status = &v
	}
	if v := q.Get("pattern"); v != "" {
		if uuid.Validate(v) != nil {
			http.Error(w, "pattern must be a movement id", http.StatusBadRequest)
			return
		}
		pattern = &v
	}
	limit := 50
	if raw := q.Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 200 {
			http.Error(w, "limit must be between 1 and 200", http.StatusBadRequest)
			return
		}
		limit = parsed
	}
	offset := 0
	if raw := q.Get("offset"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			http.Error(w, "offset must be zero or greater", http.StatusBadRequest)
			return
		}
		offset = parsed
	}
	poses, total, err := h.store.List(r.Context(), status, pattern, limit, offset)
	if err != nil {
		telemetry.Logf(r.Context(), "PoseHandler.AdminList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"poses": poses, "total": total})
}

// AdminGet is one entry for the editor: /admin/poses/{kind}/{id}, kind
// movement or family.
func (h *PoseHandler) AdminGet(w http.ResponseWriter, r *http.Request) {
	kind := chi.URLParam(r, "kind")
	if kind != "movement" && kind != "family" {
		http.Error(w, "kind must be movement or family", http.StatusBadRequest)
		return
	}
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "id must be a UUID", http.StatusBadRequest)
		return
	}
	entry, err := h.store.Get(r.Context(), kind, id)
	writePoseEntry(w, r, entry, err)
}

type poseRequest struct {
	Pose   json.RawMessage `json:"pose"`
	Status *string         `json:"status"`
}

// PutMovement stores a movement's pose. Saving from the editor marks it
// reviewed unless the body says otherwise; status none, with no pose, clears
// the pose and keeps the generated one for "revert to generated".
func (h *PoseHandler) PutMovement(w http.ResponseWriter, r *http.Request) {
	h.put(w, r, h.store.SetMovementPose)
}

// PutFamily stores a family's own pose, overriding its movement's.
func (h *PoseHandler) PutFamily(w http.ResponseWriter, r *http.Request) {
	h.put(w, r, h.store.SetFamilyPose)
}

// DeleteFamily is "use the movement's figure": it clears any pose of the
// family's own and marks it reviewed, so it inherits its movement's (#3259).
func (h *PoseHandler) DeleteFamily(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "id must be a UUID", http.StatusBadRequest)
		return
	}
	entry, err := h.store.ClearFamilyPose(r.Context(), id)
	writePoseEntry(w, r, entry, err)
}

func (h *PoseHandler) put(w http.ResponseWriter, r *http.Request,
	set func(context.Context, string, *db.Pose, string) (db.PoseEntry, error)) {
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "id must be a UUID", http.StatusBadRequest)
		return
	}
	var req poseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	noPose := len(req.Pose) == 0 || string(req.Pose) == "null"
	if req.Status != nil && *req.Status == db.PoseStatusNone {
		if !noPose {
			http.Error(w, "status none takes no pose", http.StatusBadRequest)
			return
		}
		entry, err := set(r.Context(), id, nil, db.PoseStatusNone)
		writePoseEntry(w, r, entry, err)
		return
	}
	if noPose {
		http.Error(w, "pose is required", http.StatusBadRequest)
		return
	}
	pose, err := db.ParsePose(req.Pose)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	status := db.PoseStatusReviewed
	if req.Status != nil {
		if *req.Status != db.PoseStatusGenerated && *req.Status != db.PoseStatusReviewed {
			http.Error(w, "status must be generated, reviewed or none", http.StatusBadRequest)
			return
		}
		status = *req.Status
	}
	entry, err := set(r.Context(), id, pose, status)
	writePoseEntry(w, r, entry, err)
}

func writePoseEntry(w http.ResponseWriter, r *http.Request, entry db.PoseEntry, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
		return
	case err != nil:
		telemetry.Logf(r.Context(), "writePoseEntry: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(entry)
}
