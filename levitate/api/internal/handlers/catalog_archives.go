package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

type CatalogArchiveHandler struct {
	store *db.CatalogArchiveStore
}

func NewCatalogArchiveHandler(store *db.CatalogArchiveStore) *CatalogArchiveHandler {
	return &CatalogArchiveHandler{store: store}
}

// archiveEntity maps the plural route segment to the singular form the store
// uses. Returns false for anything else, so no caller can reach a table name
// that was not one of the three.
func archiveEntity(plural string) (string, bool) {
	switch plural {
	case "exercises":
		return "exercise", true
	case "movements":
		return "movement", true
	case "workouts":
		return "workout", true
	default:
		return "", false
	}
}

// ListEntity binds the archive list to one literal entity. The route is
// registered per entity rather than as /admin/{entity}/archive because chi
// matches the static /admin/exercises segment first, where "archive" would
// otherwise be swallowed by the /admin/exercises/{id} param route.
func (h *CatalogArchiveHandler) ListEntity(plural string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { h.list(w, r, plural) }
}

func (h *CatalogArchiveHandler) list(w http.ResponseWriter, r *http.Request, plural string) {
	entity, ok := archiveEntity(plural)
	if !ok {
		http.Error(w, "invalid archive entity", http.StatusBadRequest)
		return
	}

	q := r.URL.Query()
	limit := 100
	if raw := q.Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 500 {
			http.Error(w, "limit must be between 1 and 500", http.StatusBadRequest)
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

	rows, err := h.store.List(r.Context(), entity, q.Get("q"), limit, offset)
	if err != nil {
		telemetry.Logf(r.Context(), "CatalogArchiveHandler.list: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(rows)
}

func (h *CatalogArchiveHandler) Purge(w http.ResponseWriter, r *http.Request) {
	entity, ok := archiveEntity(chi.URLParam(r, "entity"))
	if !ok {
		http.Error(w, "invalid archive entity", http.StatusBadRequest)
		return
	}

	if err := h.store.Purge(r.Context(), entity, chi.URLParam(r, "id")); err != nil {
		var invariant *db.ArchivePurgeInvariantError
		if errors.As(err, &invariant) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error":            "archive_purge_invariant",
				"offending_counts": invariant.OffendingCounts,
			})
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "CatalogArchiveHandler.Purge: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
