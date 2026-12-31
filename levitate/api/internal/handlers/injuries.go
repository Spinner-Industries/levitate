package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

type InjuryHandler struct {
	store     *db.InjuryStore
	claudeBin string
}

func NewInjuryHandler(store *db.InjuryStore, claudeBin string) *InjuryHandler {
	return &InjuryHandler{store: store, claudeBin: claudeBin}
}

type injuryRequest struct {
	Name       string  `json:"name"`
	BodyPart   string  `json:"body_part"`
	InjuryType string  `json:"injury_type"`
	Notes      *string `json:"notes"`
}

func (h *InjuryHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	injuries, err := h.store.List(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "InjuryHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(injuries)
}

func (h *InjuryHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	var req injuryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	if req.BodyPart == "" {
		http.Error(w, "body_part is required", http.StatusBadRequest)
		return
	}
	if req.InjuryType == "" {
		http.Error(w, "injury_type is required", http.StatusBadRequest)
		return
	}

	notes := ""
	if req.Notes != nil {
		notes = *req.Notes
	}

	inj, err := h.store.Create(r.Context(), userID, req.Name, req.BodyPart, req.InjuryType, notes)
	if err != nil {
		if errors.Is(err, db.ErrInvalidBodyPart) {
			http.Error(w, "invalid body_part", http.StatusBadRequest)
			return
		}
		if errors.Is(err, db.ErrInvalidInjuryType) {
			http.Error(w, "invalid injury_type", http.StatusBadRequest)
			return
		}
		telemetry.Logf(r.Context(), "InjuryHandler.Create: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(inj)
}

func (h *InjuryHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	var req injuryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	if req.BodyPart == "" {
		http.Error(w, "body_part is required", http.StatusBadRequest)
		return
	}
	if req.InjuryType == "" {
		http.Error(w, "injury_type is required", http.StatusBadRequest)
		return
	}

	notes := ""
	if req.Notes != nil {
		notes = *req.Notes
	}

	inj, err := h.store.Update(r.Context(), id, userID, req.Name, req.BodyPart, req.InjuryType, notes)
	if err != nil {
		if errors.Is(err, db.ErrInvalidBodyPart) {
			http.Error(w, "invalid body_part", http.StatusBadRequest)
			return
		}
		if errors.Is(err, db.ErrInvalidInjuryType) {
			http.Error(w, "invalid injury_type", http.StatusBadRequest)
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "InjuryHandler.Update: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(inj)
}

func (h *InjuryHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	if err := h.store.Delete(r.Context(), id, userID); err != nil {
		writeStoreError(w, r, err, "InjuryHandler.Delete", "not found", id)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type logPainRequest struct {
	InjuryID     string  `json:"injury_id"`
	ExerciseID   string  `json:"exercise_id"`
	WorkoutLogID *string `json:"workout_log_id"`
	PainLevel    int     `json:"pain_level"`
	Notes        *string `json:"notes"`
}

func (h *InjuryHandler) LogPain(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)

	var req logPainRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.InjuryID == "" {
		http.Error(w, "injury_id is required", http.StatusBadRequest)
		return
	}
	// exercise_id is optional: pain can be logged against an exercise added
	// mid-session, which has no workout_exercises row to reference. The store
	// maps "" to NULL, matching how set logging handles the same ids.
	if req.PainLevel < 1 || req.PainLevel > 10 {
		http.Error(w, "pain_level must be between 1 and 10", http.StatusBadRequest)
		return
	}

	notes := ""
	if req.Notes != nil {
		notes = *req.Notes
	}

	p, err := h.store.LogPain(r.Context(), userID, req.InjuryID, &req.ExerciseID, req.WorkoutLogID, req.PainLevel, notes)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "injury not found", http.StatusNotFound)
			return
		}
		telemetry.Logf(r.Context(), "InjuryHandler.LogPain: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(p)
}

func (h *InjuryHandler) PainHistory(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	limit := 20
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if n, err := strconv.Atoi(lStr); err == nil && n > 0 {
			limit = n
		}
	}

	history, err := h.store.PainHistory(r.Context(), id, userID, limit)
	if err != nil {
		telemetry.Logf(r.Context(), "InjuryHandler.PainHistory: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if history == nil {
		history = []db.ExercisePainLogWithExercise{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(history)
}

func (h *InjuryHandler) PainHistoryForExercise(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	history, err := h.store.PainHistoryForExercise(r.Context(), id, userID)
	if err != nil {
		telemetry.Logf(r.Context(), "InjuryHandler.PainHistoryForExercise: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if history == nil {
		history = []db.ExercisePainLogWithInjury{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(history)
}

func (h *InjuryHandler) ListBodyParts(w http.ResponseWriter, r *http.Request) {
	parts := []string{
		db.BodyPartNeck, db.BodyPartShoulder, db.BodyPartElbow, db.BodyPartForearm,
		db.BodyPartWrist, db.BodyPartChest, db.BodyPartUpperBack, db.BodyPartLowerBack,
		db.BodyPartHip, db.BodyPartGlute, db.BodyPartQuad, db.BodyPartHamstring,
		db.BodyPartCalf, db.BodyPartKnee, db.BodyPartAnkle, db.BodyPartFoot, db.BodyPartOther,
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(parts)
}

func (h *InjuryHandler) ListInjuryTypes(w http.ResponseWriter, r *http.Request) {
	types := []string{
		db.InjuryTypeStrain, db.InjuryTypeSprain, db.InjuryTypeTendinitis,
		db.InjuryTypeTendinopathy, db.InjuryTypeBursitis, db.InjuryTypeFracture,
		db.InjuryTypeContusion, db.InjuryTypeOther,
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(types)
}

func (h *InjuryHandler) Suggestions(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	userID := authmiddleware.GetUserID(r)

	if h.claudeBin == "" {
		http.Error(w, "CLAUDE_BIN not configured", http.StatusServiceUnavailable)
		return
	}

	injuries, err := h.store.List(r.Context(), userID)
	if err != nil {
		telemetry.Logf(r.Context(), "InjuryHandler.Suggestions: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	var inj *db.Injury
	for i := range injuries {
		if injuries[i].ID == id {
			inj = &injuries[i]
			break
		}
	}
	if inj == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	history, err := h.store.PainHistory(r.Context(), id, userID, 20)
	if err != nil {
		telemetry.Logf(r.Context(), "InjuryHandler.Suggestions: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	prompt := buildInjurySuggestionsPrompt(inj, history)

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, h.claudeBin, "--print", prompt)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		telemetry.Logf(r.Context(), "InjuryHandler.Suggestions: claudeBin=%s err=%v stderr=%s", h.claudeBin, err, stderr.String())
		http.Error(w, "suggestions generation failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"suggestions": strings.TrimSpace(stdout.String())})
}

func buildInjurySuggestionsPrompt(inj *db.Injury, history []db.ExercisePainLogWithExercise) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "You are a sports rehabilitation expert. The user has a %s (%s) affecting the %s.\n",
		inj.InjuryType, inj.Name, inj.BodyPart)
	if inj.Notes != "" {
		fmt.Fprintf(&sb, "Additional notes: %s\n", inj.Notes)
	}
	if len(history) > 0 {
		sb.WriteString("\nRecent pain log (most recent first):\n")
		for _, p := range history {
			fmt.Fprintf(&sb, "- Exercise: %s, Pain level: %d/10, Notes: %s\n",
				p.ExerciseName, p.PainLevel, p.Notes)
		}
	} else {
		sb.WriteString("\nNo pain logs recorded yet.\n")
	}
	sb.WriteString("\nBased on this injury type and pain pattern, provide specific:\n")
	sb.WriteString("1. Exercise modifications to reduce pain while staying active\n")
	sb.WriteString("2. Movements to avoid that could worsen the injury\n")
	sb.WriteString("3. Recovery steps and rehabilitation guidance\n")
	sb.WriteString("\nBe specific and practical.")
	return sb.String()
}
