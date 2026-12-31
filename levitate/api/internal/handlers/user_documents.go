package handlers

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strings"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

// userDocumentTypes lists the content types a document may be uploaded as, and
// whether it is shown inline. The iOS app uploads PDFs and, for anything else,
// application/octet-stream. Nothing that a browser would run (HTML, SVG,
// script) is accepted, and anything not inline is served as an attachment.
var userDocumentTypes = map[string]bool{
	"application/pdf":          true,
	"image/jpeg":               true,
	"image/png":                true,
	"image/heic":               true,
	"image/heif":               true,
	"text/plain":               false,
	"text/csv":                 false,
	"application/octet-stream": false,
}

// userDocumentType reduces a content type to its lowercased media type and
// reports whether it is on the allowlist.
func userDocumentType(contentType string) (string, bool) {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return "", false
	}
	mediaType = strings.ToLower(mediaType)
	_, ok := userDocumentTypes[mediaType]
	return mediaType, ok
}

type UserDocumentHandler struct {
	store *db.UserDocumentStore
}

func NewUserDocumentHandler(store *db.UserDocumentStore) *UserDocumentHandler {
	return &UserDocumentHandler{store: store}
}

func (h *UserDocumentHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	docs, err := h.store.List(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "UserDocumentHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if docs == nil {
		docs = []db.UserDocument{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(docs)
}

func (h *UserDocumentHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	var req struct {
		Name        string `json:"name"`
		FileName    string `json:"file_name"`
		ContentType string `json:"content_type"`
		Data        string `json:"data"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	if req.FileName == "" {
		http.Error(w, "file_name is required", http.StatusBadRequest)
		return
	}
	if req.ContentType == "" {
		http.Error(w, "content_type is required", http.StatusBadRequest)
		return
	}
	if req.Data == "" {
		http.Error(w, "data is required", http.StatusBadRequest)
		return
	}
	contentType, ok := userDocumentType(req.ContentType)
	if !ok {
		http.Error(w, "unsupported content_type", http.StatusUnsupportedMediaType)
		return
	}

	data, err := base64.StdEncoding.DecodeString(req.Data)
	if err != nil {
		http.Error(w, "invalid base64 data", http.StatusBadRequest)
		return
	}

	if len(data) > db.MaxUserDocumentBytes {
		http.Error(w, "document too large", http.StatusRequestEntityTooLarge)
		return
	}

	doc, err := h.store.Create(r.Context(), userID, req.Name, req.FileName, contentType, data)
	if errors.Is(err, db.ErrUserDocumentQuota) {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "UserDocumentHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(doc)
}

func (h *UserDocumentHandler) GetContent(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	data, contentType, err := h.store.GetData(r.Context(), id, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "UserDocumentHandler.GetContent: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	// Rows stored before the allowlist may carry any type; serve those as
	// opaque bytes so an uploaded page never renders on the app's origin.
	contentType, ok := userDocumentType(contentType)
	if !ok {
		contentType = "application/octet-stream"
	}
	disposition := "attachment"
	if userDocumentTypes[contentType] {
		disposition = "inline"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(data)
}

func (h *UserDocumentHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	if err := h.store.Delete(r.Context(), id, userID); err != nil {
		writeStoreError(w, r, err, "UserDocumentHandler.Delete", "not found", id)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
