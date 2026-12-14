package handlers

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PutAvatar handles PUT /me/avatar: the raw image as the body, with
// Content-Type image/jpeg or image/png, at most db.AvatarMaxBytes. The bytes
// must sniff as the declared type, so nothing but an image is ever served back.
func (h *UserProfileHandler) PutAvatar(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if !slices.Contains(db.AvatarContentTypes, contentType) {
		http.Error(w, "avatar must be image/jpeg or image/png", http.StatusUnsupportedMediaType)
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, db.AvatarMaxBytes+1))
	if err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if len(data) > db.AvatarMaxBytes {
		http.Error(w, "avatar must be at most 200 KB", http.StatusRequestEntityTooLarge)
		return
	}
	if len(data) == 0 || http.DetectContentType(data) != contentType {
		http.Error(w, "body is not a "+contentType+" image", http.StatusBadRequest)
		return
	}

	if err := h.store.SetAvatar(r.Context(), userID, contentType, data); err != nil {
		telemetry.Logf(r.Context(), "UserProfileHandler.PutAvatar: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DeleteAvatar handles DELETE /me/avatar; deleting no avatar is still a 204.
func (h *UserProfileHandler) DeleteAvatar(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	if err := h.store.DeleteAvatar(r.Context(), userID); err != nil {
		telemetry.Logf(r.Context(), "UserProfileHandler.DeleteAvatar: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetAvatar handles GET /users/{id}/avatar with an ETag (304 on a matching
// If-None-Match). Clients cache for five minutes and then revalidate; the
// profile's avatar_updated_at lets them bust the cache sooner. No avatar, or a
// profile GetPublic would hide, is a 404.
func (h *UserProfileHandler) GetAvatar(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	avatar, err := h.store.GetAvatar(r.Context(), userID, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "UserProfileHandler.GetAvatar: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("ETag", avatar.ETag)
	w.Header().Set("Cache-Control", "private, max-age=300")
	if r.Header.Get("If-None-Match") == avatar.ETag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", avatar.ContentType)
	w.Header().Set("Last-Modified", avatar.UpdatedAt.UTC().Format(http.TimeFormat))
	w.Write(avatar.Data)
}
