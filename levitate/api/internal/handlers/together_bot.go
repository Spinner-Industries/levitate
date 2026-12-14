package handlers

import (
	"context"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

const (
	// togetherBotTick is how often the partner bot looks at its sessions.
	togetherBotTick = 500 * time.Millisecond
	// togetherBotLogDelay is how long after it sees a rep step open that the
	// bot logs its set.
	togetherBotLogDelay = 3 * time.Second
)

// TogetherBot is the staging training partner (ADR 063, #2673): the user
// TOGETHER_QA_BOT_USER names joins every together session it is invited to
// and logs a plausible set on each rep step, so the QA agent's one simulator
// can test a two-person session. It never hosts and never uses a control.
// It runs in the background and is created only when the variable is set,
// so no request ever reaches it.
type TogetherBot struct {
	store  *db.TogetherStore
	logs   *db.WorkoutLogStore
	hub    *TogetherHub
	userID string
	now    func() time.Time
	// opened is when the bot first saw each session's current rep step,
	// keyed "session/step".
	opened map[string]time.Time
	// refused is the sessions it could not join (full, a block), which it
	// does not retry.
	refused map[string]bool
}

func NewTogetherBot(store *db.TogetherStore, logs *db.WorkoutLogStore, hub *TogetherHub, userID string) *TogetherBot {
	return &TogetherBot{store: store, logs: logs, hub: hub, userID: userID, now: time.Now,
		opened: map[string]time.Time{}, refused: map[string]bool{}}
}

// SetClock replaces the bot's clock, for tests.
func (b *TogetherBot) SetClock(now func() time.Time) {
	b.now = now
}

// StartTogetherBot logs, once, that the bot is on and starts it for userID,
// or does nothing and returns nil when userID is "" (the variable unset).
func StartTogetherBot(ctx context.Context, store *db.TogetherStore, logs *db.WorkoutLogStore, hub *TogetherHub, userID string) *TogetherBot {
	if userID == "" {
		return nil
	}
	log.Printf("together: QA partner bot enabled for user %s", userID)
	bot := NewTogetherBot(store, logs, hub, userID)
	go bot.Run(ctx)
	return bot
}

// Run steps the bot every half second until ctx ends.
func (b *TogetherBot) Run(ctx context.Context) {
	ticker := time.NewTicker(togetherBotTick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := b.Step(ctx); err != nil {
				log.Printf("together bot: %v", err)
			}
		}
	}
}

// Step does what is due in each of the bot's sessions: joins one it is
// invited to, logs a rep step it has been in for three seconds, and
// finishes one the clock has finished, which takes its session copy out of
// its library. It finishes by saving a log of its sets, as a person does, so
// it is named on the others' posts (#2701); with no sets it saves none.
func (b *TogetherBot) Step(ctx context.Context) error {
	memberships, err := b.store.Memberships(ctx, b.userID)
	if err != nil {
		return err
	}
	live := map[string]bool{}
	for _, m := range memberships {
		live[m.SessionID] = true
		switch {
		case m.Member == "invited":
			if b.refused[m.SessionID] {
				continue
			}
			session, _, err := b.store.Join(ctx, b.userID, m.SessionID)
			if err != nil {
				log.Printf("together bot: join %s: %v", m.SessionID, err)
				b.refused[m.SessionID] = true
				continue
			}
			b.hub.Publish(session)
		case m.Status == "finished":
			if err := b.finish(ctx, m.SessionID); err != nil {
				log.Printf("together bot: finish %s: %v", m.SessionID, err)
				continue
			}
			b.hub.Refresh(ctx, m.SessionID)
		default:
			session, err := b.store.Get(ctx, b.userID, m.SessionID)
			if err != nil {
				log.Printf("together bot: read %s: %v", m.SessionID, err)
				continue
			}
			b.hub.Publish(session)
			b.logIfDue(ctx, session)
		}
	}
	for key := range b.opened {
		if !live[strings.SplitN(key, "/", 2)[0]] {
			delete(b.opened, key)
		}
	}
	return nil
}

// finish saves the bot's log of session sessionID, which finishes it there,
// or finishes it without one when it logged no sets.
func (b *TogetherBot) finish(ctx context.Context, sessionID string) error {
	own, err := b.store.OwnLog(ctx, b.userID, sessionID)
	if err != nil {
		return err
	}
	if len(own.Sets) == 0 {
		return b.store.Finish(ctx, b.userID, sessionID, nil)
	}
	_, err = b.logs.CreateInSession(ctx, &sessionID, own.WorkoutID, b.userID, "appLeads", own.DurationSeconds,
		nil, nil, db.Readiness{}, nil, nil, own.Sets, nil)
	return err
}

// logIfDue logs the bot's set for session's current step once it is a rep
// step the bot has seen open for three seconds and not yet logged.
func (b *TogetherBot) logIfDue(ctx context.Context, session db.TogetherSession) {
	if session.Status != "active" || session.Phase != "work" || session.PausedAt != nil ||
		session.StepIndex >= len(session.Steps) || session.Steps[session.StepIndex].WorkSeconds != nil {
		return
	}
	for _, p := range session.Participants {
		if p.User.ID == b.userID && p.LoggedStep {
			return
		}
	}
	key := session.ID + "/" + strconv.Itoa(session.StepIndex)
	opened, seen := b.opened[key]
	now := b.now()
	if !seen {
		b.opened[key] = now
		return
	}
	if now.Sub(opened) < togetherBotLogDelay {
		return
	}
	set := plausibleSet(session.StepIndex, session.Steps[session.StepIndex].Label)
	doc, err := b.store.RecordSet(ctx, b.userID, session.ID, set)
	if err != nil {
		log.Printf("together bot: log %s step %d: %v", session.ID, session.StepIndex, err)
		return
	}
	delete(b.opened, key)
	b.hub.Publish(doc)
}

// plausibleSet is the bot's set for step: the exercise the label names
// (before " · Set n"), and a working weight and reps that vary a little from
// step to step.
func plausibleSet(step int, label string) db.TogetherSetInput {
	name, _, _ := strings.Cut(label, " · ")
	if strings.TrimSpace(name) == "" {
		name = label
	}
	weight := float64(95 + 10*(step%3))
	reps := 8 + step%3
	unit := "lb"
	return db.TogetherSetInput{StepIndex: step, ExerciseName: &name, Weight: &weight, WeightUnit: &unit, Reps: &reps}
}
