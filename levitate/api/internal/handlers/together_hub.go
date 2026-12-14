package handlers

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// togetherSubBuffer is how many state documents a stream may fall behind
// before it is dropped; the client reconnects or polls.
const togetherSubBuffer = 32

// TogetherHub fans a together session's state document out to its open
// streams and runs the timer that ends each phase (ADR 063). It holds
// nothing the database does not: the store applies every transition due on
// any read, so a restarted API, with a new hub, loses nothing.
type TogetherHub struct {
	store  *db.TogetherStore
	mu     sync.Mutex
	subs   map[string]map[chan db.TogetherSession]struct{}
	latest map[string]int
	timers map[string]*time.Timer
}

func NewTogetherHub(store *db.TogetherStore) *TogetherHub {
	return &TogetherHub{
		store:  store,
		subs:   map[string]map[chan db.TogetherSession]struct{}{},
		latest: map[string]int{},
		timers: map[string]*time.Timer{},
	}
}

// Subscribe returns a channel of session id's documents, in version order,
// and the function that ends the subscription. The channel is closed if the
// subscriber falls too far behind.
func (h *TogetherHub) Subscribe(sessionID string) (<-chan db.TogetherSession, func()) {
	ch := make(chan db.TogetherSession, togetherSubBuffer)
	h.mu.Lock()
	if h.subs[sessionID] == nil {
		h.subs[sessionID] = map[chan db.TogetherSession]struct{}{}
	}
	h.subs[sessionID][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if _, ok := h.subs[sessionID][ch]; ok {
			delete(h.subs[sessionID], ch)
			close(ch)
		}
		if len(h.subs[sessionID]) == 0 {
			delete(h.subs, sessionID)
			if h.timers[sessionID] == nil {
				delete(h.latest, sessionID)
			}
		}
	}
}

// Publish sends doc, without its viewer's workout, to every stream on the
// session unless a newer version has already gone out, and sets the timer
// for the end of its phase.
func (h *TogetherHub) Publish(doc db.TogetherSession) {
	doc.MyWorkoutID = nil
	h.mu.Lock()
	defer h.mu.Unlock()
	if last, ok := h.latest[doc.ID]; ok && doc.Version <= last {
		return
	}
	h.latest[doc.ID] = doc.Version
	for ch := range h.subs[doc.ID] {
		select {
		case ch <- doc:
		default:
			delete(h.subs[doc.ID], ch)
			close(ch)
		}
	}
	h.schedule(doc)
}

// schedule replaces the session's phase timer with one for doc's phase end,
// if the clock is running toward one. Called with h.mu held.
func (h *TogetherHub) schedule(doc db.TogetherSession) {
	if t := h.timers[doc.ID]; t != nil {
		t.Stop()
		delete(h.timers, doc.ID)
	}
	if doc.Status != "active" || doc.PausedAt != nil || doc.PhaseEndsAt == nil {
		if len(h.subs[doc.ID]) == 0 {
			delete(h.latest, doc.ID)
		}
		return
	}
	id := doc.ID
	wait := max(0, doc.PhaseEndsAt.Sub(doc.ServerNow)) + 50*time.Millisecond
	h.timers[id] = time.AfterFunc(wait, func() {
		h.mu.Lock()
		delete(h.timers, id)
		h.mu.Unlock()
		h.Refresh(context.Background(), id)
	})
}

// Refresh reads session id, applying whatever is due, and publishes it.
func (h *TogetherHub) Refresh(ctx context.Context, sessionID string) {
	doc, err := h.store.State(ctx, sessionID)
	if err != nil {
		log.Printf("together hub: refresh %s: %v", sessionID, err)
		return
	}
	h.Publish(doc)
}
