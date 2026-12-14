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
	"github.com/jackc/pgx/v5/pgconn"
)

type UserReportHandler struct {
	store             *db.UserReportStore
	relationshipStore *db.CoachClientRelationshipStore
}

func NewUserReportHandler(store *db.UserReportStore, relationshipStore *db.CoachClientRelationshipStore) *UserReportHandler {
	return &UserReportHandler{store: store, relationshipStore: relationshipStore}
}

func (h *UserReportHandler) Create(w http.ResponseWriter, r *http.Request) {
	reporterUserID := authmiddleware.GetUserID(r)
	var req struct {
		ReportedUserID            string `json:"reported_user_id"`
		CoachClientRelationshipID string `json:"coach_client_relationship_id"`
		ContentType               string `json:"content_type"`
		ContentID                 string `json:"content_id"`
		Surface                   string `json:"surface"`
		Reason                    string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.ReportedUserID == "" || req.Reason == "" {
		http.Error(w, "reported_user_id and reason are required", http.StatusBadRequest)
		return
	}
	if req.ReportedUserID == reporterUserID {
		http.Error(w, "cannot report yourself", http.StatusBadRequest)
		return
	}
	if (req.ContentType == "") != (req.ContentID == "") {
		http.Error(w, "content_type and content_id must be provided together", http.StatusBadRequest)
		return
	}
	if req.ContentID != "" && !uuidRE.MatchString(req.ContentID) {
		http.Error(w, "content_id must be a valid UUID", http.StatusBadRequest)
		return
	}
	// A feed post or comment is reported from the feed, not through a
	// coaching relationship (ADR 060).
	feedContent := req.ContentType == "comment" || req.ContentType == "post"
	if req.ContentType != "" && !feedContent && req.CoachClientRelationshipID == "" {
		http.Error(w, "coach_client_relationship_id is required for content reports", http.StatusBadRequest)
		return
	}

	// The surface follows from the content target; without one the client
	// says whether it reported the profile or its photo (#3404).
	var surface string
	switch {
	case feedContent:
		surface = req.ContentType
	case req.ContentType != "":
		surface = "coaching"
	case req.Surface == "profile" || req.Surface == "photo":
		surface = req.Surface
	case req.Surface != "":
		http.Error(w, `surface must be "profile" or "photo" for a report without content`, http.StatusBadRequest)
		return
	case req.CoachClientRelationshipID != "":
		surface = "coaching"
	default:
		surface = "profile"
	}

	var relationshipID *string
	if req.CoachClientRelationshipID != "" {
		relationship, err := h.relationshipStore.GetByID(r.Context(), req.CoachClientRelationshipID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				http.Error(w, "relationship not found", http.StatusNotFound)
				return
			}
			telemetry.Logf(r.Context(), "UserReportHandler.Create: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		matches := relationship.CoachUserID == reporterUserID && relationship.ClientUserID == req.ReportedUserID ||
			relationship.CoachUserID == req.ReportedUserID && relationship.ClientUserID == reporterUserID
		if !matches {
			http.Error(w, "relationship does not connect these users", http.StatusBadRequest)
			return
		}
		if req.ContentType != "" && relationship.Status != "active" {
			http.Error(w, "content was not shared through an active relationship", http.StatusBadRequest)
			return
		}
		relationshipID = &req.CoachClientRelationshipID
	}
	var target *db.UserReportContentTarget
	if req.ContentType != "" {
		belongs, err := h.store.ContentTargetBelongsToUser(r.Context(), req.ContentType, req.ContentID, req.ReportedUserID)
		if errors.Is(err, db.ErrUnsupportedReportContentType) {
			http.Error(w, "unsupported content_type", http.StatusBadRequest)
			return
		}
		if err != nil {
			telemetry.Logf(r.Context(), "UserReportHandler.Create: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		if !belongs {
			http.Error(w, "content target does not belong to reported user", http.StatusBadRequest)
			return
		}
		target = &db.UserReportContentTarget{Type: req.ContentType, ID: req.ContentID}
	}

	report, err := h.store.Create(r.Context(), reporterUserID, req.ReportedUserID, relationshipID, surface, req.Reason, target)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			http.Error(w, "open report already exists", http.StatusConflict)
			return
		}
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			http.Error(w, "user not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "UserReportHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(report)
}

func (h *UserReportHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	reports, err := h.store.ListOpen(r.Context())
	if err != nil {
		telemetry.Logf(r.Context(), "UserReportHandler.AdminList: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if reports == nil {
		reports = []db.UserReport{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(reports)
}

func (h *UserReportHandler) AdminResolve(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	switch req.Action {
	case "none", "block", "remove_content", "suspend_user", "remove_photo", "clear_bio":
	default:
		http.Error(w, `action must be "none", "block", "remove_content", "suspend_user", "remove_photo", or "clear_bio"`, http.StatusBadRequest)
		return
	}

	report, err := h.store.Resolve(r.Context(), id, req.Action)
	if err != nil {
		if errors.Is(err, db.ErrUnsupportedReportContentType) {
			http.Error(w, "report has no supported content target", http.StatusBadRequest)
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "UserReportHandler.AdminResolve: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(report)
}
