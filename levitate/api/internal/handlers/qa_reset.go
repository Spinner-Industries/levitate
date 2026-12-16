package handlers

import (
	"encoding/json"
	"net/http"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/jackc/pgx/v5/pgxpool"
)

// QAResetHandler lets automated QA on staging set the stage for a check that needs
// a state its users have long left behind: no open adaptive offer
// (POST /qa/reset-offers, either QA user), or a brand-new account
// (POST /qa/reset, the second QA user only — the primary, with its months of
// history, is never reset). Registered only where QA login is.
type QAResetHandler struct {
	pool          *pgxpool.Pool
	store         *db.QAHistoryStore
	deletion      *AccountDeletionHandler
	deloadSpacing int
}

// NewQAResetHandler takes the deletion path DELETE /users/me uses, and the
// days the engine keeps between deload offers (DeloadConfig.MinIntervalDays).
func NewQAResetHandler(pool *pgxpool.Pool, deletion *AccountDeletionHandler, deloadSpacingDays int) *QAResetHandler {
	return &QAResetHandler{pool: pool, store: db.NewQAHistoryStore(pool), deletion: deletion,
		deloadSpacing: deloadSpacingDays}
}

// ResetOffers clears the caller's deload and pain-substitution offers so the
// next qualifying session can raise a fresh one.
func (h *QAResetHandler) ResetOffers(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	if _, ok := qaUserOf(r.Context(), h.pool, userID); !ok {
		http.Error(w, "only a QA user may reset its offers", http.StatusForbidden)
		return
	}
	res, err := h.store.ResetOffers(r.Context(), userID, h.deloadSpacing)
	if err != nil {
		telemetry.Logf(r.Context(), "qa reset offers: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

// ResetSecond deletes the second QA user the way DELETE /users/me does, then
// signs it up again under the same id, so the caller's token still works and
// the account it reaches has no history at all.
//
// "The same id" is the caller's own id, which is qaSecond.id unless the address
// was found under another id (a database restored from elsewhere). Then the
// recreate lands on qaSecond.id and the caller's old token reaches no one; the
// agent's next second-user login gets a working one.
func (h *QAResetHandler) ResetSecond(w http.ResponseWriter, r *http.Request) {
	userID := authmiddleware.GetUserID(r)
	if who, ok := qaUserOf(r.Context(), h.pool, userID); !ok || who != qaSecond {
		http.Error(w, "only the second QA user may be reset", http.StatusForbidden)
		return
	}
	if err := h.deletion.deleteAccount(r.Context(), userID, accountDeletionOptions{}); err != nil {
		telemetry.Logf(r.Context(), "qa reset: delete: %v", err)
		writeAccountDeletionError(w, r, err)
		return
	}
	id, err := (&QALoginHandler{pool: h.pool}).ensureQAUser(r, qaSecond)
	if err != nil {
		telemetry.Logf(r.Context(), "qa reset: recreate: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"user_id": id})
}
