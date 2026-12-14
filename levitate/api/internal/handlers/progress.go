package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/progress"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

type ProgressHandler struct {
	store *db.E1RMStore
	cfg   progress.Config
}

func NewProgressHandler(store *db.E1RMStore, cfg progress.Config) *ProgressHandler {
	return &ProgressHandler{store: store, cfg: cfg}
}

// MovementTrend is one movement's e1RM trend on one side (unilateral sides are
// fitted separately). The change figure lives only inside Trend.
// QualifyingSets counts the qualifying sets behind the window's observations.
type MovementTrend struct {
	HistoryKey     string         `json:"history_key"`
	MovementName   string         `json:"movement_name"`
	Unit           string         `json:"unit"`
	Side           string         `json:"side"`
	QualifyingSets int            `json:"qualifying_sets"`
	Trend          progress.Trend `json:"trend"`
}

// List fits every movement's per-session best e1RM over the trailing window.
// ?unit= picks lb (the default) or kg.
func (h *ProgressHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	unit := r.URL.Query().Get("unit")
	if unit == "" {
		unit = "lb"
	}
	if unit != "lb" && unit != "kg" {
		http.Error(w, "unit must be lb or kg", http.StatusBadRequest)
		return
	}
	movements, err := h.store.ByMovement(r.Context(), userID, unit)
	if err != nil {
		telemetry.Logf(r.Context(), "ProgressHandler.List: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	now := time.Now()
	trends := []MovementTrend{}
	for _, m := range movements {
		bySide := map[string][]progress.Observation{}
		setsBySide := map[string]int{}
		for _, s := range m.Sessions {
			bySide[s.Side] = append(bySide[s.Side], progress.Observation{Date: s.Date, E1RM: s.E1RM})
			if progress.InWindow(s.Date, now, h.cfg) {
				setsBySide[s.Side] += s.QualifyingSets
			}
		}
		for _, side := range []string{db.SideBoth, db.SideLeft, db.SideRight} {
			if obs, ok := bySide[side]; ok {
				trends = append(trends, MovementTrend{
					HistoryKey: m.HistoryKey, MovementName: m.MovementName, Unit: unit, Side: side,
					QualifyingSets: setsBySide[side],
					Trend:          progress.Analyze(obs, now, h.cfg),
				})
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(trends)
}
