package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/ugc"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type ActivityPostHandler struct {
	store  *db.ActivityPostStore
	filter *ugc.Filter
}

func NewActivityPostHandler(store *db.ActivityPostStore, filter *ugc.Filter) *ActivityPostHandler {
	return &ActivityPostHandler{store: store, filter: filter}
}

// Create handles POST /workout-logs/{id}/post with an optional
// {"caption": "...", "private": true}: 201 with the new post, or 200 with the
// existing one when the log is already posted (made public, if it was
// private and this post is not). A private post is the share card's link
// (#2568), seen by no one else in the app. A log that is not the caller's is a 404; a
// caption over 500 characters is a 400, and an empty one is none.
func (h *ActivityPostHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	var req struct {
		Caption *string `json:"caption"`
		Private bool    `json:"private"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	var caption *string
	if req.Caption != nil {
		if trimmed := strings.TrimSpace(*req.Caption); trimmed != "" {
			if utf8.RuneCountInString(trimmed) > db.CaptionMaxLen {
				http.Error(w, "caption must be at most 500 characters", http.StatusBadRequest)
				return
			}
			caption = &trimmed
		}
	}

	post, created, err := h.store.Create(r.Context(), userID, id, caption, req.Private)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "ActivityPostHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if created {
		w.WriteHeader(http.StatusCreated)
	}
	json.NewEncoder(w).Encode(post)
}

// Delete handles DELETE /posts/{id}: the author removes their post. Anyone
// else's post, or none, is a 404.
func (h *ActivityPostHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err := h.store.Delete(r.Context(), userID, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "ActivityPostHandler.Delete: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Get handles GET /posts/{id}. A post the caller may not see is a 404.
func (h *ActivityPostHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	post, err := h.store.Get(r.Context(), userID, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "ActivityPostHandler.Get: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(post)
}

// Feed handles GET /feed?cursor=&limit=: the caller's posts and those of
// everyone they follow, newest first, as {"posts", "next_cursor"}.
func (h *ActivityPostHandler) Feed(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	limit, ok := postLimit(w, r)
	if !ok {
		return
	}
	page, err := h.store.Feed(r.Context(), userID, r.URL.Query().Get("cursor"), limit)
	writePostPage(w, r, page, err)
}

// ByUser handles GET /users/{id}/posts?cursor=&limit=: the posts of one user
// the caller may see. A user hidden from the caller is a 404; one whose
// activity the caller may not see is an empty page.
func (h *ActivityPostHandler) ByUser(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	limit, ok := postLimit(w, r)
	if !ok {
		return
	}
	page, err := h.store.ByUser(r.Context(), userID, id, r.URL.Query().Get("cursor"), limit)
	writePostPage(w, r, page, err)
}

// postLimit reads ?limit=, 20 by default and 1–50, answering a 400 for
// anything else.
func postLimit(w http.ResponseWriter, r *http.Request) (int, bool) {
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 50 {
			http.Error(w, "limit must be between 1 and 50", http.StatusBadRequest)
			return 0, false
		}
		limit = n
	}
	return limit, true
}

func writePostPage(w http.ResponseWriter, r *http.Request, page db.PostPage, err error) {
	if err != nil {
		switch {
		case errors.Is(err, db.ErrInvalidPostCursor):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, pgx.ErrNoRows):
			http.Error(w, "not found", http.StatusNotFound)
		default:
			telemetry.Logf(r.Context(), "writePostPage: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(page)
}

// React handles POST /posts/{id}/reaction with an optional {"kind":
// "fist_bump"}: 201 with the post once the caller's fist bump is on it, or
// 200 when it already was. One reaction per user per post. A post the caller
// may not see is a 404; any other kind is a 400.
func (h *ActivityPostHandler) React(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	var req struct {
		Kind string `json:"kind"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Kind == "" {
		req.Kind = db.ReactionFistBump
	}
	if req.Kind != db.ReactionFistBump {
		http.Error(w, "kind must be fist_bump", http.StatusBadRequest)
		return
	}

	post, created, err := h.store.React(r.Context(), userID, id, req.Kind)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "ActivityPostHandler.React: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if created {
		w.WriteHeader(http.StatusCreated)
	}
	json.NewEncoder(w).Encode(post)
}

// Unreact handles DELETE /posts/{id}/reaction: removes the caller's
// reaction; having none is still a 204. A post the caller may not see is a
// 404.
func (h *ActivityPostHandler) Unreact(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err := h.store.Unreact(r.Context(), userID, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "ActivityPostHandler.Unreact: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListComments handles GET /posts/{id}/comments: the comments the caller
// may see, oldest first; comments by anyone blocked by or blocking the
// caller are left out. A post the caller may not see is a 404.
func (h *ActivityPostHandler) ListComments(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	comments, err := h.store.Comments(r.Context(), userID, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "ActivityPostHandler.ListComments: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(comments)
}

// AddComment handles POST /posts/{id}/comments with {"body": "..."}: 201
// with the comment. A body that is empty, over 500 characters, or rejected
// by the UGC filter is a 400 saying which; a post the caller may not see is
// a 404.
func (h *ActivityPostHandler) AddComment(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	var req struct {
		Body string `json:"body"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	body := strings.TrimSpace(req.Body)
	switch {
	case body == "":
		http.Error(w, "body is required", http.StatusBadRequest)
		return
	case utf8.RuneCountInString(body) > db.CommentMaxLen:
		http.Error(w, "body must be at most 500 characters", http.StatusBadRequest)
		return
	case h.filter != nil && h.filter.Rejects(body):
		http.Error(w, "comment contains prohibited content", http.StatusBadRequest)
		return
	}

	comment, err := h.store.AddComment(r.Context(), userID, id, body)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "ActivityPostHandler.AddComment: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(comment)
}

// DeleteComment handles DELETE /comments/{id}: the comment's author, or the
// owner of the post it is on, deletes it. Anything else is a 404.
func (h *ActivityPostHandler) DeleteComment(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err := h.store.DeleteComment(r.Context(), userID, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "ActivityPostHandler.DeleteComment: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Public handles GET /posts/{id}/public, unauthenticated: the post's summary
// for the share-card page. A post that does not exist, or whose author has
// public cards off or is suspended, is a 404.
func (h *ActivityPostHandler) Public(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	post, err := h.store.Public(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "ActivityPostHandler.Public: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(post)
}
