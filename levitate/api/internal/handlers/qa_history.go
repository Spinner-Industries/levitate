package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/jackc/pgx/v5/pgxpool"
)

// QAHistoryHandler lets automated QA on staging seed backdated history for its
// own user (POST /qa/history): sessions, queued weeks and bodyweight entries
// in the past, which a check about the progress chart or schedule adherence
// needs and no client can write. Registered only where QA login is (staging,
// QA_LOGIN_ENABLED), and it answers only the two QA users: the second is the
// "account with exactly N workouts" a check can ask for.
type QAHistoryHandler struct {
	pool  *pgxpool.Pool
	store *db.QAHistoryStore
}

func NewQAHistoryHandler(pool *pgxpool.Pool) *QAHistoryHandler {
	return &QAHistoryHandler{pool: pool, store: db.NewQAHistoryStore(pool)}
}

func (h *QAHistoryHandler) Seed(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	if _, ok := qaUserOf(r.Context(), h.pool, userID); !ok {
		http.Error(w, "only a QA user may seed history", http.StatusForbidden)
		return
	}
	var req db.QAHistory
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if err := req.Validate(); err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	res, err := h.store.Seed(r.Context(), userID, req)
	if errors.Is(err, db.ErrQAHistoryWorkout) {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	if err != nil {
		telemetry.Logf(r.Context(), "qa history: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	telemetry.Logf(r.Context(), "qa history: seeded %d sessions, %d queued weeks, %d bodyweights",
		len(res.WorkoutLogIDs), len(res.QueuedWorkoutIDs), len(res.BodyweightIDs))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(res)
}
