package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	togetherMaxSteps        = 500
	togetherMaxLabelLen     = 200
	togetherMaxPhaseSeconds = 3600
)

// TogetherHandler serves together sessions (ADR 063): creating one, joining
// by code or invite, leaving, finishing, and reading its state.
type TogetherHandler struct {
	store     *db.TogetherStore
	workouts  *db.WorkoutStore
	hub       *TogetherHub
	heartbeat time.Duration
}

func NewTogetherHandler(store *db.TogetherStore, workouts *db.WorkoutStore, hub *TogetherHub) *TogetherHandler {
	return &TogetherHandler{store: store, workouts: workouts, hub: hub, heartbeat: 15 * time.Second}
}

type togetherJoinResponse struct {
	WorkoutID string             `json:"workout_id"`
	Session   db.TogetherSession `json:"session"`
}

// Create handles POST /together with {"workout_id", "steps": [{"label",
// "rest_seconds", "work_seconds"}], "invite_user_ids"}: 201 with the session
// in the lobby and its code. A workout the caller may not see is a 404; an
// invitee who is not a mutual follow, or is on either side of a block, is a
// 403. Missing or malformed steps, or more than five invitees, is a 400.
func (h *TogetherHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var req struct {
		WorkoutID     string            `json:"workout_id"`
		Steps         []db.TogetherStep `json:"steps"`
		InviteUserIDs []string          `json:"invite_user_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if uuid.Validate(req.WorkoutID) != nil {
		http.Error(w, "workout_id is required", http.StatusBadRequest)
		return
	}
	if len(req.Steps) == 0 || len(req.Steps) > togetherMaxSteps {
		http.Error(w, "steps must list between 1 and 500 steps", http.StatusBadRequest)
		return
	}
	for i := range req.Steps {
		step := &req.Steps[i]
		step.Label = strings.TrimSpace(step.Label)
		if step.Label == "" || utf8.RuneCountInString(step.Label) > togetherMaxLabelLen {
			http.Error(w, "every step needs a label of at most 200 characters", http.StatusBadRequest)
			return
		}
		if step.RestSeconds < 0 || step.RestSeconds > togetherMaxPhaseSeconds {
			http.Error(w, "rest_seconds must be between 0 and 3600", http.StatusBadRequest)
			return
		}
		if step.WorkSeconds != nil && (*step.WorkSeconds <= 0 || *step.WorkSeconds > togetherMaxPhaseSeconds) {
			http.Error(w, "work_seconds must be between 1 and 3600", http.StatusBadRequest)
			return
		}
	}
	if len(req.InviteUserIDs) > db.TogetherMaxParticipants-1 {
		http.Error(w, "invite at most five people", http.StatusBadRequest)
		return
	}
	seen := map[string]bool{}
	for _, id := range req.InviteUserIDs {
		if uuid.Validate(id) != nil || id == userID || seen[id] {
			http.Error(w, "invite_user_ids must be other people, each once", http.StatusBadRequest)
			return
		}
		seen[id] = true
	}

	if _, err := h.workouts.GetWithExercises(r.Context(), req.WorkoutID, userID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "TogetherHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	session, err := h.store.Create(r.Context(), userID, req.WorkoutID, req.Steps, req.InviteUserIDs)
	if err != nil {
		if errors.Is(err, db.ErrTogetherNotFriends) {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		telemetry.Logf(r.Context(), "TogetherHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(session)
}

// JoinByCode handles POST /together/join with {"code"}: 200 with the
// session and the workout the caller runs in it. No live session with that
// code, or one where a block stands between the caller and someone in it, is
// a 404; a full session is a 409.
func (h *TogetherHandler) JoinByCode(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if len(db.NormalizeTogetherCode(req.Code)) != db.TogetherCodeLen {
		http.Error(w, "code must be six characters", http.StatusBadRequest)
		return
	}
	session, workoutID, err := h.store.JoinByCode(r.Context(), userID, req.Code)
	h.writeJoin(w, r, session, workoutID, err)
}

// Join handles POST /together/{id}/join for someone invited to the session
// (or in it before): as JoinByCode, and an ended session is a 409.
func (h *TogetherHandler) Join(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	session, workoutID, err := h.store.Join(r.Context(), userID, id)
	h.writeJoin(w, r, session, workoutID, err)
}

func (h *TogetherHandler) writeJoin(w http.ResponseWriter, r *http.Request, session db.TogetherSession, workoutID string, err error) {
	if err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			http.Error(w, "not found", http.StatusNotFound)
		case errors.Is(err, db.ErrTogetherFull), errors.Is(err, db.ErrTogetherEnded):
			http.Error(w, err.Error(), http.StatusConflict)
		case errors.Is(err, db.ErrDuplicateName):
			http.Error(w, "You already have workouts with this workout's name in your routines.", http.StatusConflict)
		default:
			telemetry.Logf(r.Context(), "TogetherHandler.writeJoin: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
		}
		return
	}
	// Joining can also settle the clock (the rest may now wait on nobody).
	h.hub.Refresh(r.Context(), session.ID)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(togetherJoinResponse{WorkoutID: workoutID, Session: session})
}

// Leave handles POST /together/{id}/leave: 204 once the caller has left (or
// declined) a live session; anything else is a 404.
func (h *TogetherHandler) Leave(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err := h.store.Leave(r.Context(), userID, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "TogetherHandler.Leave: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	h.hub.Refresh(r.Context(), id)
	w.WriteHeader(http.StatusNoContent)
}

// Finish handles POST /together/{id}/finish with an optional
// {"workout_log_id"}: 204 once the caller, joined to a live session, is
// done. A session they are not in, or a log that is not theirs, is a 404.
func (h *TogetherHandler) Finish(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	var req struct {
		WorkoutLogID *string `json:"workout_log_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.WorkoutLogID != nil && uuid.Validate(*req.WorkoutLogID) != nil {
		http.Error(w, "workout_log_id must be a log id", http.StatusBadRequest)
		return
	}
	if err := h.store.Finish(r.Context(), userID, id, req.WorkoutLogID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "TogetherHandler.Finish: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	h.hub.Refresh(r.Context(), id)
	w.WriteHeader(http.StatusNoContent)
}

// Get handles GET /together/{id}: the session's state, every transition due
// by now applied, for someone in it or invited to it; anyone else gets a
// 404. Polling it counts as being seen.
func (h *TogetherHandler) Get(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, http.StatusOK, h.store.Get)
}

// sessionID is the {id} URL parameter, or "" after writing a 404 when it is
// not a UUID.
func sessionID(w http.ResponseWriter, r *http.Request) string {
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return ""
	}
	return id
}

// change runs op for the caller on session {id}, publishes the result to
// the session's streams, and writes it with status.
func (h *TogetherHandler) change(w http.ResponseWriter, r *http.Request, status int,
	op func(ctx context.Context, userID, sessionID string) (db.TogetherSession, error)) {
	id := sessionID(w, r)
	if id == "" {
		return
	}
	session, err := op(r.Context(), authmiddleware.GetUserID(r), id)
	if err != nil {
		writeTogetherError(w, r, err)
		return
	}
	h.hub.Publish(session)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(session)
}

func writeTogetherError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not found", http.StatusNotFound)
	case errors.Is(err, db.ErrTogetherNotHost), errors.Is(err, db.ErrTogetherNotFriends):
		http.Error(w, err.Error(), http.StatusForbidden)
	case errors.Is(err, db.ErrTogetherState), errors.Is(err, db.ErrTogetherEnded):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, db.ErrTogetherStep), errors.Is(err, db.ErrTogetherOwnSet):
		http.Error(w, err.Error(), http.StatusBadRequest)
	default:
		telemetry.Logf(r.Context(), "writeTogetherError: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
	}
}

// Start handles POST /together/{id}/start: the host moves the lobby to step
// 0's work phase. 200 with the state; anyone else is a 403, a session
// already started a 409.
func (h *TogetherHandler) Start(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, http.StatusOK, h.store.Start)
}

// Advance handles POST /together/{id}/advance: the host starts the rest
// without waiting for everyone, or ends the rest. 403 for anyone else, 409
// outside an active session.
func (h *TogetherHandler) Advance(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, http.StatusOK, h.store.Advance)
}

// SkipStep handles POST /together/{id}/skip-step: the host moves to the next
// step with no rest.
func (h *TogetherHandler) SkipStep(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, http.StatusOK, h.store.SkipStep)
}

// Pause handles POST /together/{id}/pause: the host stops the clock.
func (h *TogetherHandler) Pause(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, http.StatusOK, h.store.Pause)
}

// Resume handles POST /together/{id}/resume: the host restarts the clock
// with the time that was left.
func (h *TogetherHandler) Resume(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, http.StatusOK, h.store.Resume)
}

// AdjustRest handles POST /together/{id}/rest-adjust with
// {"delta_seconds": 15 or -15}: any participant moves the current rest's
// end. Any other delta is a 400; outside a rest it is a 409.
func (h *TogetherHandler) AdjustRest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeltaSeconds int `json:"delta_seconds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.DeltaSeconds != db.TogetherRestAdjustSeconds && req.DeltaSeconds != -db.TogetherRestAdjustSeconds {
		http.Error(w, "delta_seconds must be 15 or -15", http.StatusBadRequest)
		return
	}
	h.change(w, r, http.StatusOK, func(ctx context.Context, userID, id string) (db.TogetherSession, error) {
		return h.store.AdjustRest(ctx, userID, id, req.DeltaSeconds)
	})
}

// RecordSet handles POST /together/{id}/sets with {"step_index",
// "exercise_name", "weight", "weight_unit", "reps", "is_pr"} or
// {"step_index", "skipped": true}: 201 with the state, which starts the rest
// once everyone seen in the last 30 seconds has logged the step. A step the
// session has not reached, or a malformed set, is a 400; a session not
// running is a 409.
func (h *TogetherHandler) RecordSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		StepIndex    *int     `json:"step_index"`
		ExerciseName *string  `json:"exercise_name"`
		Weight       *float64 `json:"weight"`
		WeightUnit   *string  `json:"weight_unit"`
		Reps         *int     `json:"reps"`
		IsPR         bool     `json:"is_pr"`
		Skipped      bool     `json:"skipped"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.StepIndex == nil || *req.StepIndex < 0 {
		http.Error(w, "step_index is required", http.StatusBadRequest)
		return
	}
	in := db.TogetherSetInput{StepIndex: *req.StepIndex, Skipped: req.Skipped}
	if !req.Skipped {
		if req.ExerciseName != nil {
			name := strings.TrimSpace(*req.ExerciseName)
			req.ExerciseName = &name
		}
		switch {
		case req.ExerciseName == nil || *req.ExerciseName == "" || utf8.RuneCountInString(*req.ExerciseName) > togetherMaxLabelLen:
			http.Error(w, "exercise_name is required, at most 200 characters", http.StatusBadRequest)
			return
		case req.Weight != nil && *req.Weight < 0:
			http.Error(w, "weight must be zero or greater", http.StatusBadRequest)
			return
		case req.WeightUnit != nil && *req.WeightUnit != "lb" && *req.WeightUnit != "kg":
			http.Error(w, "weight_unit must be lb or kg", http.StatusBadRequest)
			return
		case req.Reps != nil && *req.Reps < 0:
			http.Error(w, "reps must be zero or greater", http.StatusBadRequest)
			return
		}
		in.ExerciseName, in.Weight, in.WeightUnit, in.Reps, in.IsPR = req.ExerciseName, req.Weight, req.WeightUnit, req.Reps, req.IsPR
	}
	h.change(w, r, http.StatusCreated, func(ctx context.Context, userID, id string) (db.TogetherSession, error) {
		return h.store.RecordSet(ctx, userID, id, in)
	})
}

// Bump handles POST /together/{id}/sets/{set_id}/bump: the caller fist-bumps
// someone's set, once (a second bump changes nothing). 200 with the state; a
// set not in the session is a 404, one's own set a 400.
func (h *TogetherHandler) Bump(w http.ResponseWriter, r *http.Request) {
	setID := chi.URLParam(r, "set_id")
	if uuid.Validate(setID) != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	h.change(w, r, http.StatusOK, func(ctx context.Context, userID, id string) (db.TogetherSession, error) {
		return h.store.Bump(ctx, userID, id, setID)
	})
}

// Events handles GET /together/{id}/events, a Server-Sent Events stream of
// the session's state document: the current one on connect, then one per
// version in order, with a heartbeat comment every 15 seconds. The stream
// counts as the caller being seen. Someone not in the session gets a 404.
func (h *TogetherHandler) Events(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	id := sessionID(w, r)
	if id == "" {
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		telemetry.Logf(r.Context(), "TogetherHandler.Events: %T does not support flushing", w)
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	docs, unsubscribe := h.hub.Subscribe(id)
	defer unsubscribe()
	session, err := h.store.Get(r.Context(), userID, id)
	if err != nil {
		writeTogetherError(w, r, err)
		return
	}
	h.hub.Publish(session)
	myWorkoutID := session.MyWorkoutID

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	send := func(doc db.TogetherSession) bool {
		doc.MyWorkoutID = myWorkoutID
		data, err := json.Marshal(doc)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "id: %d\nevent: state\ndata: %s\n\n", doc.Version, data); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !send(session) {
		return
	}
	last := session.Version

	heartbeat := time.NewTicker(h.heartbeat)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case doc, ok := <-docs:
			if !ok {
				return
			}
			if doc.Version <= last {
				continue
			}
			if !send(doc) {
				return
			}
			last = doc.Version
		case <-heartbeat.C:
			session, err := h.store.Get(r.Context(), userID, id)
			if err != nil {
				return
			}
			h.hub.Publish(session)
			if _, err := fmt.Fprint(w, ": heartbeat\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// Invite handles POST /together/{id}/invites with {"invite_user_ids"}: the
// host invites more friends from the lobby (#2675). 200 with the state; an
// invitee who is not a mutual follow is a 403, as is anyone but the host; an
// ended session is a 409; none, more than five, or the host is a 400.
func (h *TogetherHandler) Invite(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	var req struct {
		InviteUserIDs []string `json:"invite_user_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if len(req.InviteUserIDs) == 0 || len(req.InviteUserIDs) > db.TogetherMaxParticipants-1 {
		http.Error(w, "invite between one and five people", http.StatusBadRequest)
		return
	}
	seen := map[string]bool{}
	for _, id := range req.InviteUserIDs {
		if uuid.Validate(id) != nil || id == userID || seen[id] {
			http.Error(w, "invite_user_ids must be other people, each once", http.StatusBadRequest)
			return
		}
		seen[id] = true
	}
	h.change(w, r, http.StatusOK, func(ctx context.Context, userID, id string) (db.TogetherSession, error) {
		return h.store.Invite(ctx, userID, id, req.InviteUserIDs)
	})
}

// Summary handles GET /together/{id}/summary, the finish screen: each
// participant's duration, volume, sets and PR count from the log they saved
// from the session. Someone not in the session gets a 404.
func (h *TogetherHandler) Summary(w http.ResponseWriter, r *http.Request) {
	id := sessionID(w, r)
	if id == "" {
		return
	}
	summary, err := h.store.Summary(r.Context(), authmiddleware.GetUserID(r), id)
	if err != nil {
		writeTogetherError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(summary)
}

// Invites handles GET /together/invites: the live sessions the caller is
// invited to, newest first.
func (h *TogetherHandler) Invites(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	invites, err := h.store.Invites(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "TogetherHandler.Invites: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(invites)
}
