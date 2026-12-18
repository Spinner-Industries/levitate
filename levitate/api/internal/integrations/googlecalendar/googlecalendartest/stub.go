// Package googlecalendartest stands in for the Google endpoints the
// googlecalendar package calls.
package googlecalendartest

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/googlecalendar"
)

// Codes the stub's token endpoint accepts. Any other code is invalid_grant.
const (
	// GoodCode grants Scope.
	GoodCode = "good-code"
	// NarrowCode is a consent where the user unticked the calendar.
	NarrowCode = "narrow-code"
	// Email is the account a GoodCode consent signs in as.
	Email = "athlete@example.com"
)

// Stub is a fake Google: OAuth token and revoke endpoints and the calendars
// and events parts of the Calendar API. Its methods are safe to call while it
// serves.
type Stub struct {
	URL string

	mu sync.Mutex
	// calendars are the calendars that exist, by id, with their summary.
	calendars        map[string]string
	created, deleted []string
	revoked          []string
	refreshes        int
	refuseRefresh    bool
	failDelete       bool
	forms            []map[string]string
	issued           int
	valid            map[string]bool
	timeZone         string
	down             bool
	loseNextInsert   bool
	// events are each calendar's events by id; a deleted one is kept,
	// cancelled, as Google keeps it.
	events     map[string]map[string]*stubEvent
	etags      int
	eventCalls int
	// seq numbers every change to an event; a sync token is the seq read up
	// to.
	seq           int
	tokensExpired bool
	channels      map[string]*stubChannel
}

type stubEvent struct {
	event     googlecalendar.Event
	cancelled bool
	seq       int
}

type stubChannel struct {
	calendarID, address, token, resourceID string
	stopped                                bool
}

// changed stamps e as changed at: a new etag, seq and updated time.
func (s *Stub) changed(e *stubEvent, at time.Time) {
	s.etags++
	s.seq++
	e.event.ETag = fmt.Sprintf(`"%d"`, s.etags)
	e.seq = s.seq
	e.event.Updated = at.UTC().Format(time.RFC3339Nano)
}

// New starts a Stub, closed when t ends.
func New(t *testing.T) *Stub {
	s := &Stub{calendars: map[string]string{}, valid: map[string]bool{}, timeZone: "UTC", events: map[string]map[string]*stubEvent{}, channels: map[string]*stubChannel{}}
	server := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(server.Close)
	s.URL = server.URL
	return s
}

func locked[T any](s *Stub, read func() T) T {
	s.mu.Lock()
	defer s.mu.Unlock()
	return read()
}

// Created and Deleted are the ids of the calendars made and deleted, in
// order.
func (s *Stub) Created() []string {
	return locked(s, func() []string { return slices.Clone(s.created) })
}
func (s *Stub) Deleted() []string {
	return locked(s, func() []string { return slices.Clone(s.deleted) })
}

// Calendar is the summary of the calendar id, if it exists.
func (s *Stub) Calendar(id string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	summary, ok := s.calendars[id]
	return summary, ok
}

// Revoked are the tokens revoked, in order.
func (s *Stub) Revoked() []string {
	return locked(s, func() []string { return slices.Clone(s.revoked) })
}

// Refreshes counts refresh_token grants.
func (s *Stub) Refreshes() int { return locked(s, func() int { return s.refreshes }) }

// Forms are the token endpoint's requests, in order.
func (s *Stub) Forms() []map[string]string {
	return locked(s, func() []map[string]string { return slices.Clone(s.forms) })
}

// UserDeletes deletes calendar id, as the user would in Google Calendar.
func (s *Stub) UserDeletes(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.calendars, id)
}

// RefuseRefresh makes refresh_token grants invalid_grant.
func (s *Stub) RefuseRefresh(refuse bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refuseRefresh = refuse
}

// FailDelete makes deleting a calendar a 500.
func (s *Stub) FailDelete(fail bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failDelete = fail
}

// SetTimeZone sets the time zone Google reports for every calendar; it
// starts as UTC.
func (s *Stub) SetTimeZone(tz string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.timeZone = tz
}

// Down makes every Calendar API call a 503.
func (s *Stub) Down(down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.down = down
}

// LoseNextInsert makes the next event insert take effect but answer 500, as
// when Google's answer is lost.
func (s *Stub) LoseNextInsert() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loseNextInsert = true
}

// Events are calendarID's events that are not deleted, by start.
func (s *Stub) Events(calendarID string) []googlecalendar.Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []googlecalendar.Event
	for _, e := range s.events[calendarID] {
		if !e.cancelled {
			out = append(out, e.event)
		}
	}
	slices.SortFunc(out, func(a, b googlecalendar.Event) int {
		return strings.Compare(a.Start.Date+a.Start.DateTime+a.ID, b.Start.Date+b.Start.DateTime+b.ID)
	})
	return out
}

// EventCalls counts the event writes and deletes Google answered.
func (s *Stub) EventCalls() int { return locked(s, func() int { return s.eventCalls }) }

// UserDeletesEvent deletes an event, as the user would in Google Calendar,
// at at.
func (s *Stub) UserDeletesEvent(calendarID, eventID string, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.events[calendarID][eventID]; ok {
		e.cancelled = true
		s.changed(e, at)
	}
}

// UserEdits changes an event, as the user would in Google Calendar, at at.
func (s *Stub) UserEdits(calendarID, eventID string, at time.Time, edit func(*googlecalendar.Event)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.events[calendarID][eventID]; ok {
		edit(&e.event)
		s.changed(e, at)
	}
}

// UserCreates adds an event of the user's own to the calendar.
func (s *Stub) UserCreates(calendarID string, event googlecalendar.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.events[calendarID] == nil {
		s.events[calendarID] = map[string]*stubEvent{}
	}
	e := &stubEvent{event: event}
	s.events[calendarID][event.ID] = e
	s.changed(e, time.Now())
}

// Event is calendarID's event id, deleted or not.
func (s *Stub) Event(calendarID, eventID string) (googlecalendar.Event, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.events[calendarID][eventID]
	if !ok || e.cancelled {
		return googlecalendar.Event{}, false
	}
	return e.event, true
}

// ExpireSyncTokens makes Google refuse every sync token (410) until the next
// full read.
func (s *Stub) ExpireSyncTokens() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokensExpired = true
}

// Channels are the ids of the push channels open on calendarID.
func (s *Stub) Channels(calendarID string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []string
	for id, c := range s.channels {
		if c.calendarID == calendarID && !c.stopped {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// ChannelToken is the token channelID was opened with, which Google echoes
// on every notification.
func (s *Stub) ChannelToken(channelID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.channels[channelID]; ok {
		return c.token
	}
	return ""
}

// Notify sends channelID's notification of a change, as Google would, and
// returns the status it was answered with.
func (s *Stub) Notify(t *testing.T, channelID string) int {
	t.Helper()
	s.mu.Lock()
	c, ok := s.channels[channelID]
	s.mu.Unlock()
	if !ok {
		t.Fatalf("no channel %s", channelID)
	}
	req, err := http.NewRequest(http.MethodPost, c.address, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Goog-Channel-ID", channelID)
	req.Header.Set("X-Goog-Channel-Token", c.token)
	req.Header.Set("X-Goog-Resource-ID", c.resourceID)
	req.Header.Set("X-Goog-Resource-State", "exists")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func (s *Stub) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/token":
		s.token(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/revoke":
		r.ParseForm()
		s.revoked = append(s.revoked, r.PostForm.Get("token"))
	case r.Method == http.MethodPost && r.URL.Path == "/calendar/v3/channels/stop":
		var in struct {
			ID         string `json:"id"`
			ResourceID string `json:"resourceId"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		c, ok := s.channels[in.ID]
		if !ok || c.stopped || c.resourceID != in.ResourceID {
			http.Error(w, `{"error":{"code":404}}`, http.StatusNotFound)
			return
		}
		c.stopped = true
		w.WriteHeader(http.StatusNoContent)
	case strings.HasPrefix(r.URL.Path, "/calendar/v3/calendars"):
		if !s.valid[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")] {
			http.Error(w, `{"error":{"code":401}}`, http.StatusUnauthorized)
			return
		}
		if s.down {
			http.Error(w, `{"error":{"code":503}}`, http.StatusServiceUnavailable)
			return
		}
		rest := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/calendar/v3/calendars"), "/")
		if calendarID, event, ok := strings.Cut(rest, "/events"); ok {
			s.serveEvents(w, r, calendarID, strings.TrimPrefix(event, "/"))
			return
		}
		s.serveCalendars(w, r, rest)
	default:
		http.NotFound(w, r)
	}
}

func (s *Stub) token(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	form := map[string]string{}
	for k := range r.PostForm {
		form[k] = r.PostForm.Get(k)
	}
	s.forms = append(s.forms, form)
	invalid := func() {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
	}
	s.issued++
	access := fmt.Sprintf("access-%d", s.issued)
	out := map[string]any{"access_token": access, "expires_in": 3599, "token_type": "Bearer"}
	switch form["grant_type"] {
	case "authorization_code":
		switch form["code"] {
		case GoodCode:
			out["scope"] = "openid https://www.googleapis.com/auth/userinfo.email " + googlecalendar.Scope
			claims, _ := json.Marshal(map[string]string{"sub": "1", "email": Email})
			out["id_token"] = "eyJhbGciOiJub25lIn0." + base64.RawURLEncoding.EncodeToString(claims) + ".sig"
		case NarrowCode:
			out["scope"] = "openid"
		default:
			invalid()
			return
		}
		out["refresh_token"] = fmt.Sprintf("refresh-%d", s.issued)
	case "refresh_token":
		s.refreshes++
		if s.refuseRefresh {
			invalid()
			return
		}
	default:
		invalid()
		return
	}
	s.valid[access] = true
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

func (s *Stub) serveCalendars(w http.ResponseWriter, r *http.Request, id string) {
	switch {
	case r.Method == http.MethodPost && id == "":
		var in struct {
			Summary string `json:"summary"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		id = fmt.Sprintf("levitate-%d@group.calendar.google.com", len(s.created)+1)
		s.calendars[id] = in.Summary
		s.created = append(s.created, id)
		json.NewEncoder(w).Encode(map[string]string{"id": id, "summary": in.Summary})
	case r.Method == http.MethodGet && s.calendars[id] != "":
		json.NewEncoder(w).Encode(map[string]string{"id": id, "summary": s.calendars[id], "timeZone": s.timeZone})
	case r.Method == http.MethodDelete && s.failDelete:
		http.Error(w, `{"error":{"code":500}}`, http.StatusInternalServerError)
	case r.Method == http.MethodDelete && s.calendars[id] != "":
		delete(s.calendars, id)
		s.deleted = append(s.deleted, id)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, `{"error":{"code":404}}`, http.StatusNotFound)
	}
}

func (s *Stub) serveEvents(w http.ResponseWriter, r *http.Request, calendarID, eventID string) {
	if s.calendars[calendarID] == "" {
		http.Error(w, `{"error":{"code":404}}`, http.StatusNotFound)
		return
	}
	if s.events[calendarID] == nil {
		s.events[calendarID] = map[string]*stubEvent{}
	}
	events := s.events[calendarID]
	answer := func(e *stubEvent) {
		s.changed(e, time.Now())
		s.eventCalls++
		json.NewEncoder(w).Encode(e.event)
	}
	switch {
	case r.Method == http.MethodGet && eventID == "":
		s.list(w, r, events)
	case r.Method == http.MethodPost && eventID == "watch":
		var in struct {
			ID      string            `json:"id"`
			Address string            `json:"address"`
			Token   string            `json:"token"`
			Params  map[string]string `json:"params"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		ttl, _ := strconv.Atoi(in.Params["ttl"])
		c := &stubChannel{calendarID: calendarID, address: in.Address, token: in.Token, resourceID: "resource-" + in.ID}
		s.channels[in.ID] = c
		json.NewEncoder(w).Encode(map[string]string{
			"id": in.ID, "resourceId": c.resourceID,
			"expiration": strconv.FormatInt(time.Now().Add(time.Duration(ttl)*time.Second).UnixMilli(), 10),
		})
	case r.Method == http.MethodPost && eventID == "":
		var e googlecalendar.Event
		json.NewDecoder(r.Body).Decode(&e)
		if _, taken := events[e.ID]; taken || e.ID == "" {
			http.Error(w, `{"error":{"code":409}}`, http.StatusConflict)
			return
		}
		events[e.ID] = &stubEvent{event: e}
		if s.loseNextInsert {
			s.loseNextInsert = false
			http.Error(w, `{"error":{"code":500}}`, http.StatusInternalServerError)
			return
		}
		answer(events[e.ID])
	case r.Method == http.MethodPut && events[eventID] != nil:
		var e googlecalendar.Event
		json.NewDecoder(r.Body).Decode(&e)
		e.ID = eventID
		events[eventID].event, events[eventID].cancelled = e, false
		answer(events[eventID])
	case r.Method == http.MethodDelete && events[eventID] != nil && events[eventID].cancelled:
		http.Error(w, `{"error":{"code":410}}`, http.StatusGone)
	case r.Method == http.MethodDelete && events[eventID] != nil:
		events[eventID].cancelled = true
		s.changed(events[eventID], time.Now())
		s.eventCalls++
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, `{"error":{"code":404}}`, http.StatusNotFound)
	}
}

// list answers an events.list: everything changed after the sync token's
// seq, or everything with none, deleted events included.
func (s *Stub) list(w http.ResponseWriter, r *http.Request, events map[string]*stubEvent) {
	after := 0
	if token := r.URL.Query().Get("syncToken"); token != "" {
		if s.tokensExpired {
			http.Error(w, `{"error":{"code":410}}`, http.StatusGone)
			return
		}
		after, _ = strconv.Atoi(strings.TrimPrefix(token, "seq-"))
	} else {
		s.tokensExpired = false
	}
	page := googlecalendar.EventPage{Items: []googlecalendar.Event{}, NextSyncToken: fmt.Sprintf("seq-%d", s.seq)}
	for _, e := range events {
		if e.seq <= after {
			continue
		}
		event := e.event
		if e.cancelled {
			// As Google lists a deleted event: its id, etag and status, and
			// nothing else (no times, no extended properties).
			event = googlecalendar.Event{ID: e.event.ID, ETag: e.event.ETag, Status: "cancelled"}
		}
		page.Items = append(page.Items, event)
	}
	slices.SortFunc(page.Items, func(a, b googlecalendar.Event) int { return strings.Compare(a.ID, b.ID) })
	json.NewEncoder(w).Encode(page)
}
