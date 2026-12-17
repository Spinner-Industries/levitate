// Package googlecalendartest stands in for the Google endpoints the
// googlecalendar package calls.
package googlecalendartest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/googlecalendar"
)

// Codes the stub's token endpoint accepts. Any other code is invalid_grant.
const (
	// GoodCode grants Scope.
	GoodCode = "good-code"
	// NarrowCode is a consent where the user unticked the calendar.
	NarrowCode = "narrow-code"
)

// Stub is a fake Google: OAuth token and revoke endpoints and the calendars
// part of the Calendar API. Its methods are safe to call while it serves.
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
}

// New starts a Stub, closed when t ends.
func New(t *testing.T) *Stub {
	s := &Stub{calendars: map[string]string{}, valid: map[string]bool{}}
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

func (s *Stub) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/token":
		s.token(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/revoke":
		r.ParseForm()
		s.revoked = append(s.revoked, r.PostForm.Get("token"))
	case strings.HasPrefix(r.URL.Path, "/calendar/v3/calendars"):
		if !s.valid[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")] {
			http.Error(w, `{"error":{"code":401}}`, http.StatusUnauthorized)
			return
		}
		s.serveCalendars(w, r, strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/calendar/v3/calendars"), "/"))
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
			out["scope"] = googlecalendar.Scope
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
		json.NewEncoder(w).Encode(map[string]string{"id": id, "summary": s.calendars[id]})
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
