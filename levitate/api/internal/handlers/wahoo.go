package handlers

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	authmiddleware "github.com/Spinner-Industries/levitate/auth-kit/middleware"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/wahoo"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
	"github.com/jackc/pgx/v5"
)

// WahooHandler is Wahoo's connect flow and webhook. Disconnecting is
// IntegrationHandler.Disconnect, through the registry's revoke hook.
type WahooHandler struct {
	store    *db.IntegrationConnectionStore
	registry *integrations.Registry
	states   *integrations.States
	client   *wahoo.Client
	importer *wahoo.Importer
	siteURL  string
	// webhookToken is WAHOO_WEBHOOK_TOKEN; empty refuses every webhook
	// post.
	webhookToken string
}

// NewWahooHandler serves the flow for the web site at siteURL
// (PUBLIC_SITE_URL; a local web app when empty): Wahoo sends the browser
// back through the site's /api proxy, and a flow started on the web ends on
// its Integrations page. importer imports what the webhook and a new
// connection bring.
func NewWahooHandler(store *db.IntegrationConnectionStore, registry *integrations.Registry, states *integrations.States,
	client *wahoo.Client, importer *wahoo.Importer, siteURL, webhookToken string) *WahooHandler {
	if siteURL == "" {
		siteURL = "http://localhost:3000"
	}
	return &WahooHandler{store: store, registry: registry, states: states, client: client, importer: importer,
		siteURL: strings.TrimRight(siteURL, "/"), webhookToken: webhookToken}
}

// callbackURL is where Wahoo sends the browser back; fromApp marks a flow
// the app started, so the callback ends in the app. The token exchange sends
// the same URL.
func (h *WahooHandler) callbackURL(fromApp bool) string {
	u := h.siteURL + "/api/integrations/wahoo/callback"
	if fromApp {
		u += "?client=app"
	}
	return u
}

// resultURL is where the flow ends, with result as its marker: connected,
// denied, missing_scope, invalid_state, expired, unavailable or failed.
func (h *WahooHandler) resultURL(fromApp bool, result string) string {
	q := url.Values{"provider": {wahoo.Provider}, "result": {result}}.Encode()
	if fromApp {
		return integrationAppScheme + "://integrations?" + q
	}
	return h.siteURL + "/settings/integrations?" + q
}

func (h *WahooHandler) available() bool {
	p, ok := h.registry.Get(wahoo.Provider)
	return ok && p.Available
}

// Connect redirects the caller to Wahoo's authorization page with a state
// bound to them. ?client=app answers the page's URL as JSON and ends the
// flow in the app.
func (h *WahooHandler) Connect(w http.ResponseWriter, r *http.Request) {
	if !h.available() {
		http.Error(w, "Wahoo is not available on this server", http.StatusServiceUnavailable)
		return
	}
	state, err := h.states.Issue(authmiddleware.GetUserID(r), wahoo.Provider)
	if err != nil {
		telemetry.Logf(r.Context(), "WahooHandler.Connect: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	fromApp := r.URL.Query().Get("client") == "app"
	authorize := h.client.AuthorizeURL(h.callbackURL(fromApp), state)
	if fromApp {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"url": authorize})
		return
	}
	http.Redirect(w, r, authorize, http.StatusFound)
}

// Callback is where Wahoo sends the browser back. It checks the state,
// exchanges the code, reads the Wahoo user and saves the connection, then
// redirects to the web Integrations page or the app with the result. A
// denied consent, or one without workouts_read and offline_data, stores
// nothing. Wahoo caps a user's unrevoked tokens per application, so a token
// that is not kept (and the one a reconnect replaces) is revoked. A user is
// waiting, so a call that would have to wait out Wahoo's rate limits fails
// at once (wahoo.ErrRateLimited) and the flow ends failed.
func (h *WahooHandler) Callback(w http.ResponseWriter, r *http.Request) {
	ctx := wahoo.Interactive(r.Context())
	q := r.URL.Query()
	fromApp := q.Get("client") == "app"
	finish := func(result string) { http.Redirect(w, r, h.resultURL(fromApp, result), http.StatusFound) }
	if !h.available() {
		finish("unavailable")
		return
	}
	userID, err := h.states.Redeem(ctx, q.Get("state"), wahoo.Provider)
	switch {
	case errors.Is(err, integrations.ErrStateExpired):
		finish("expired")
		return
	case errors.Is(err, integrations.ErrStateInvalid), errors.Is(err, integrations.ErrStateUsed):
		finish("invalid_state")
		return
	case err != nil:
		telemetry.Logf(ctx, "WahooHandler.Callback: state: %v", err)
		finish("failed")
		return
	}
	if q.Get("error") != "" {
		finish("denied")
		return
	}
	// The token answer says what was granted; scopes named on the redirect
	// are checked first, before a token is minted.
	if s := q.Get("scope"); s != "" && !wahoo.HasRequiredScopes(strings.Fields(s)) {
		finish("missing_scope")
		return
	}
	tokens, scopes, err := h.client.Exchange(ctx, q.Get("code"), h.callbackURL(fromApp))
	if err != nil {
		telemetry.Logf(ctx, "WahooHandler.Callback: exchange: %v", err)
		finish("failed")
		return
	}
	if !wahoo.HasRequiredScopes(scopes) {
		h.retire(ctx, tokens)
		finish("missing_scope")
		return
	}
	user, err := h.client.User(ctx, tokens.AccessToken)
	if err != nil {
		telemetry.Logf(ctx, "WahooHandler.Callback: user: %v", err)
		h.retire(ctx, tokens)
		finish("failed")
		return
	}
	replaced, err := h.store.Tokens(ctx, userID, wahoo.Provider)
	hasReplaced := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		telemetry.Logf(ctx, "WahooHandler.Callback: read replaced tokens: %v", err)
		h.retire(ctx, tokens)
		finish("failed")
		return
	}
	var name *string
	if n := user.Name(); n != "" {
		name = &n
	}
	if _, err := h.store.Save(ctx, userID, db.IntegrationConnectionInput{
		Provider: wahoo.Provider, ExternalAccountID: strconv.FormatInt(user.ID, 10), ExternalAccountName: name,
		Scopes: scopes, Tokens: tokens,
	}); err != nil {
		telemetry.Logf(ctx, "WahooHandler.Callback: save: %v", err)
		h.retire(ctx, tokens)
		finish("failed")
		return
	}
	if hasReplaced {
		h.retire(ctx, replaced)
	}
	h.importer.StartBackfill(userID)
	finish("connected")
}

// Webhook accepts a Wahoo workout summary and answers at once; the importer
// does the work afterwards. The body's webhook_token must be
// WAHOO_WEBHOOK_TOKEN (401 otherwise, and always when it is unset). 503
// when the importer is too busy, so Wahoo sends the summary again.
func (h *WahooHandler) Webhook(w http.ResponseWriter, r *http.Request) {
	var ev wahoo.Event
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&ev); err != nil {
		http.Error(w, "invalid event", http.StatusBadRequest)
		return
	}
	if h.webhookToken == "" || subtle.ConstantTimeCompare([]byte(ev.WebhookToken), []byte(h.webhookToken)) != 1 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if h.available() && !h.importer.Enqueue(ev) {
		http.Error(w, "busy", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// retire revokes tokens the connection does not keep; a failure is logged
// (without the token).
func (h *WahooHandler) retire(ctx context.Context, tokens db.IntegrationTokens) {
	if err := h.client.Retire(ctx, tokens); err != nil {
		telemetry.Logf(ctx, "WahooHandler: revoke an unused token: %v", err)
	}
}
