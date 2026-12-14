package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

// boardCacheTTL is how long a user's weekly board is served from memory.
const boardCacheTTL = 5 * time.Minute

// boardCacheKey includes the viewer's opt-in, so joining or leaving the board
// shows at once; friends' new logs and opt-ins wait out the TTL.
type boardCacheKey struct {
	userID  string
	tz      string
	optedIn bool
}

type boardCacheEntry struct {
	board   db.WeeklyBoard
	expires time.Time
}

type BoardHandler struct {
	store *db.BoardStore

	mu    sync.Mutex
	cache map[boardCacheKey]boardCacheEntry
}

func NewBoardHandler(store *db.BoardStore) *BoardHandler {
	return &BoardHandler{store: store, cache: map[boardCacheKey]boardCacheEntry{}}
}

// Weekly handles GET /board/weekly?tz=: the friends-only weekly board (ADR
// 060) for the week starting Monday 00:00 in tz (an IANA name, UTC by
// default), cached per user for five minutes. An unknown tz is a 400.
func (h *BoardHandler) Weekly(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	tz := r.URL.Query().Get("tz")
	if tz == "" {
		tz = "UTC"
	}
	optedIn, err := h.store.OptedIn(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "BoardHandler.Weekly: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	key := boardCacheKey{userID: userID, tz: tz, optedIn: optedIn}

	now := time.Now()
	h.mu.Lock()
	entry, ok := h.cache[key]
	h.mu.Unlock()
	if !ok || !now.Before(entry.expires) {
		board, err := h.store.Weekly(r.Context(), userID, tz)
		if err != nil {
			if errors.Is(err, db.ErrInvalidBoardTZ) {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			telemetry.Logf(r.Context(), "BoardHandler.Weekly: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		entry = boardCacheEntry{board: board, expires: now.Add(boardCacheTTL)}
		h.mu.Lock()
		for k, e := range h.cache {
			if !now.Before(e.expires) {
				delete(h.cache, k)
			}
		}
		h.cache[key] = entry
		h.mu.Unlock()
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(entry.board)
}
