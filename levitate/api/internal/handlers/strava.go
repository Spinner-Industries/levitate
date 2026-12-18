package handlers

import (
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
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/strava"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/telemetry"
)

// integrationAppScheme is the scheme the iOS app's web authentication
// session waits for at the end of a connect flow it started.
const integrationAppScheme = "levitate"

// StravaHandler is Strava's connect flow. Disconnecting is
// IntegrationHandler.Disconnect, through the registry's revoke hook.
type StravaHandler struct {
	store    *db.IntegrationConnectionStore
	registry *integrations.Registry
	states   *integrations.States
	client   *strava.Client
	importer *strava.Importer
	siteURL  string
	// verifyToken is STRAVA_WEBHOOK_VERIFY_TOKEN; empty validates no
	// subscription.
	verifyToken string
}

// NewStravaHandler serves the flow for the web site at siteURL
// (PUBLIC_SITE_URL; a local web app when empty): Strava sends the browser
// back through the site's /api proxy, and a flow started on the web ends on
// its Integrations page. importer imports what the webhook and a new
// connection bring.
func NewStravaHandler(store *db.IntegrationConnectionStore, registry *integrations.Registry, states *integrations.States,
	client *strava.Client, importer *strava.Importer, siteURL, verifyToken string) *StravaHandler {
	if siteURL == "" {
		siteURL = "http://localhost:3000"
	}
	return &StravaHandler{store: store, registry: registry, states: states, client: client, importer: importer,
		siteURL: strings.TrimRight(siteURL, "/"), verifyToken: verifyToken}
}

// callbackURL is where Strava sends the browser back; fromApp marks a flow
// the app started, so the callback ends in the app.
func (h *StravaHandler) callbackURL(fromApp bool) string {
	u := h.siteURL + "/api/integrations/strava/callback"
	if fromApp {
		u += "?client=app"
	}
	return u
}

// resultURL is where the flow ends, with result as its marker: connected,
// denied, missing_scope, invalid_state, expired, unavailable or failed.
func (h *StravaHandler) resultURL(fromApp bool, result string) string {
	q := url.Values{"provider": {strava.Provider}, "result": {result}}.Encode()
	if fromApp {
		return integrationAppScheme + "://integrations?" + q
	}
	return h.siteURL + "/settings/integrations?" + q
}

func (h *StravaHandler) available() bool {
	p, ok := h.registry.Get(strava.Provider)
	return ok && p.Available
}

// Connect redirects the caller to Strava's authorization page with a state
// bound to them. ?include_private=true also asks for private activities;
// ?client=app answers the page's URL as JSON and ends the flow in the app.
func (h *StravaHandler) Connect(w http.ResponseWriter, r *http.Request) {
	if !h.available() {
		http.Error(w, "Strava is not available on this server", http.StatusServiceUnavailable)
		return
	}
	state, err := h.states.Issue(authmiddleware.GetUserID(r), strava.Provider)
	if err != nil {
		telemetry.Logf(r.Context(), "StravaHandler.Connect: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	q := r.URL.Query()
	fromApp := q.Get("client") == "app"
	authorize := h.client.AuthorizeURL(h.callbackURL(fromApp), state, q.Get("include_private") == "true")
	if fromApp {
		// The app opens the page in its web authentication session, which
		// cannot carry the caller's token through a redirect: it is told the
		// URL instead.
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"url": authorize})
		return
	}
	http.Redirect(w, r, authorize, http.StatusFound)
}

// Callback is where Strava sends the browser back. It checks the state,
// exchanges the code and saves the connection, then redirects to the web
// Integrations page or the app with the result. A denied consent, or one
// without an activity scope, stores nothing.
func (h *StravaHandler) Callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	fromApp := q.Get("client") == "app"
	finish := func(result string) { http.Redirect(w, r, h.resultURL(fromApp, result), http.StatusFound) }
	if !h.available() {
		finish("unavailable")
		return
	}
	userID, err := h.states.Redeem(r.Context(), q.Get("state"), strava.Provider)
	switch {
	case errors.Is(err, integrations.ErrStateExpired):
		finish("expired")
		return
	case errors.Is(err, integrations.ErrStateInvalid), errors.Is(err, integrations.ErrStateUsed):
		finish("invalid_state")
		return
	case err != nil:
		telemetry.Logf(r.Context(), "StravaHandler.Callback: state: %v", err)
		finish("failed")
		return
	}
	if q.Get("error") != "" {
		finish("denied")
		return
	}
	scopes := strings.Split(q.Get("scope"), ",")
	if !strava.HasActivityScope(scopes) {
		finish("missing_scope")
		return
	}
	tokens, athlete, err := h.client.Exchange(r.Context(), q.Get("code"))
	if err != nil {
		telemetry.Logf(r.Context(), "StravaHandler.Callback: exchange: %v", err)
		finish("failed")
		return
	}
	var name *string
	if n := athlete.Name(); n != "" {
		name = &n
	}
	if _, err := h.store.Save(r.Context(), userID, db.IntegrationConnectionInput{
		Provider: strava.Provider, ExternalAccountID: strconv.FormatInt(athlete.ID, 10), ExternalAccountName: name,
		Scopes: scopes, Tokens: tokens,
	}); err != nil {
		telemetry.Logf(r.Context(), "StravaHandler.Callback: save: %v", err)
		finish("failed")
		return
	}
	h.importer.StartBackfill(userID)
	finish("connected")
}

// ValidateWebhook answers Strava's check of a new subscription: it echoes
// hub.challenge when hub.verify_token is the configured one.
func (h *StravaHandler) ValidateWebhook(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if h.verifyToken == "" || subtle.ConstantTimeCompare([]byte(q.Get("hub.verify_token")), []byte(h.verifyToken)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"hub.challenge": q.Get("hub.challenge")})
}

// Webhook accepts a Strava event and answers at once, within Strava's two
// seconds; the importer does the work afterwards. 503 when it is too busy,
// so Strava sends the event again.
func (h *StravaHandler) Webhook(w http.ResponseWriter, r *http.Request) {
	var ev strava.Event
	if err := json.NewDecoder(r.Body).Decode(&ev); err != nil {
		http.Error(w, "invalid event", http.StatusBadRequest)
		return
	}
	if h.available() && !h.importer.Enqueue(ev) {
		http.Error(w, "busy", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
}
