package googlecalendar_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/googlecalendar"
	"github.com/jackc/pgx/v5"
)

// sync runs one sync of the fixture's user.
func (f *syncFixture) sync(t *testing.T) {
	t.Helper()
	if err := f.syncer.Sync(context.Background(), f.userID); err != nil {
		t.Fatalf("Sync: %v", err)
	}
}

// state is the scheduled workout id, ok false once it is unscheduled.
func (f *syncFixture) state(t *testing.T, id string) (db.ScheduledState, bool) {
	t.Helper()
	states, err := f.queue.ScheduledStates(context.Background(), f.userID, []string{id})
	if err != nil {
		t.Fatal(err)
	}
	st, ok := states[id]
	return st, ok
}

// scheduledOnCalendar is a fixture with a workout scheduled all day on
// 2026-12-18 and written to the calendar.
func scheduledOnCalendar(t *testing.T) (f *syncFixture, id, eventID string) {
	t.Helper()
	f = newSyncFixture(t, "UTC")
	id = f.schedule(t, f.workout(t, "Legs"), "2026-12-18", nil)
	f.sync(t)
	return f, id, googlecalendar.EventID(id)
}

func allDay(date, next string) func(*googlecalendar.Event) {
	return func(e *googlecalendar.Event) {
		e.Start, e.End = googlecalendar.EventTime{Date: date}, googlecalendar.EventTime{Date: next}
	}
}

func TestReadBack_Move(t *testing.T) {
	f, id, eventID := scheduledOnCalendar(t)
	f.stub.UserEdits(f.calendarID(), eventID, time.Now(), allDay("2026-12-20", "2026-12-21"))
	calls := f.stub.EventCalls()
	f.sync(t)

	if st, ok := f.state(t, id); !ok || st.Date != "2026-12-20" || st.StartTime != nil {
		t.Errorf("after the event moved: %+v (scheduled %v), want 2026-12-20 all day", st, ok)
	}
	if f.stub.EventCalls() != calls {
		t.Errorf("applying the move wrote %d times to the calendar, want none", f.stub.EventCalls()-calls)
	}
	if e, _ := f.stub.Event(f.calendarID(), eventID); e.Start.Date != "2026-12-20" {
		t.Errorf("event = %+v", e)
	}
}

// A round trip settles: after an inbound move, later syncs write nothing in
// either direction.
func TestReadBack_RoundTripDoesNotOscillate(t *testing.T) {
	f, id, eventID := scheduledOnCalendar(t)
	ctx := context.Background()
	// To the next week, so the event's link to its week is rewritten once.
	f.stub.UserEdits(f.calendarID(), eventID, time.Now(), allDay("2026-12-22", "2026-12-23"))
	f.run(t)
	settled, _ := f.state(t, id)
	if settled.Date != "2026-12-22" {
		t.Fatalf("move not applied: %+v", settled)
	}
	calls := f.stub.EventCalls()

	for i := 0; i < 3; i++ {
		if err := f.queue.Enqueue(ctx, f.userID); err != nil {
			t.Fatal(err)
		}
		f.run(t)
	}
	if f.stub.EventCalls() != calls {
		t.Errorf("%d more calendar writes after the move settled", f.stub.EventCalls()-calls)
	}
	if st, _ := f.state(t, id); st.Date != "2026-12-22" || !st.UpdatedAt.Equal(settled.UpdatedAt) {
		t.Errorf("scheduled workout changed again: %+v, was %+v", st, settled)
	}
}

func TestReadBack_RetimeAndAllDay(t *testing.T) {
	f, id, eventID := scheduledOnCalendar(t)
	cal := f.calendarID()

	// Given a time, and a length Levitate puts back.
	f.stub.UserEdits(cal, eventID, time.Now(), func(e *googlecalendar.Event) {
		e.Start = googlecalendar.EventTime{DateTime: "2026-12-18T07:30:00", TimeZone: "UTC"}
		e.End = googlecalendar.EventTime{DateTime: "2026-12-18T10:00:00", TimeZone: "UTC"}
	})
	f.sync(t)
	if st, _ := f.state(t, id); st.Date != "2026-12-18" || st.StartTime == nil || *st.StartTime != "07:30" {
		t.Errorf("after a time was given: %+v", st)
	}
	if e, _ := f.stub.Event(cal, eventID); e.Start.DateTime != "2026-12-18T07:30:00" || e.End.DateTime == "2026-12-18T10:00:00" {
		t.Errorf("event = %+v, want 07:30 with Levitate's length put back", e)
	}

	// Moved to another time, written with an offset as Google writes it.
	f.stub.UserEdits(cal, eventID, time.Now(), func(e *googlecalendar.Event) {
		e.Start = googlecalendar.EventTime{DateTime: "2026-12-19T19:00:00+01:00"}
		e.End = googlecalendar.EventTime{DateTime: "2026-12-19T20:00:00+01:00"}
	})
	f.sync(t)
	if st, _ := f.state(t, id); st.Date != "2026-12-19" || st.StartTime == nil || *st.StartTime != "18:00" {
		t.Errorf("after a retime: %+v, want 2026-12-19 18:00 UTC", st)
	}

	// Made all-day again: no time.
	f.stub.UserEdits(cal, eventID, time.Now(), allDay("2026-12-21", "2026-12-22"))
	f.sync(t)
	if st, _ := f.state(t, id); st.Date != "2026-12-21" || st.StartTime != nil {
		t.Errorf("after making it all-day: %+v", st)
	}
}

func TestReadBack_DeleteUnschedules(t *testing.T) {
	f, id, eventID := scheduledOnCalendar(t)
	ctx := context.Background()
	var workoutID string
	if err := f.pool.QueryRow(ctx, `SELECT workout_id FROM scheduled_workouts WHERE id=$1`, id).Scan(&workoutID); err != nil {
		t.Fatal(err)
	}
	f.stub.UserDeletesEvent(f.calendarID(), eventID, time.Now())
	f.run(t)

	if _, ok := f.state(t, id); ok {
		t.Errorf("still scheduled after its event was deleted")
	}
	if _, ok := f.stub.Event(f.calendarID(), eventID); ok {
		t.Errorf("the deleted event was written again")
	}
	var live bool
	if err := f.pool.QueryRow(ctx, `SELECT deleted_at IS NULL FROM workouts WHERE id=$1`, workoutID).Scan(&live); err != nil || !live {
		t.Errorf("the workout itself was deleted (err %v)", err)
	}
}

func TestReadBack_TitleEditPutBack(t *testing.T) {
	f, id, eventID := scheduledOnCalendar(t)
	before, _ := f.state(t, id)
	f.stub.UserEdits(f.calendarID(), eventID, time.Now(), func(e *googlecalendar.Event) {
		e.Summary = "Skip legs"
		e.Description = "nope"
	})
	f.sync(t)
	e, _ := f.stub.Event(f.calendarID(), eventID)
	if e.Summary != "Legs" || e.Description == "nope" {
		t.Errorf("event = %+v, want Levitate's title and description back", e)
	}
	if st, _ := f.state(t, id); !st.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("a title edit changed the scheduled workout")
	}
}

func TestReadBack_ForeignEventsIgnored(t *testing.T) {
	f, id, _ := scheduledOnCalendar(t)
	cal := f.calendarID()
	f.stub.UserCreates(cal, googlecalendar.Event{ID: "dentist", Summary: "Dentist", Start: googlecalendar.EventTime{Date: "2026-12-18"}, End: googlecalendar.EventTime{Date: "2026-12-19"}})
	// Claims the workout's id, but is not the event Levitate wrote for it.
	f.stub.UserCreates(cal, googlecalendar.Event{ID: "copied", Summary: "Legs", Start: googlecalendar.EventTime{Date: "2026-12-25"}, End: googlecalendar.EventTime{Date: "2026-12-26"},
		ExtendedProperties: googlecalendar.ExtendedProperties{Private: map[string]string{"levitate_scheduled_workout_id": id}}})
	f.sync(t)

	if st, _ := f.state(t, id); st.Date != "2026-12-18" {
		t.Errorf("a foreign event moved the workout: %+v", st)
	}
	for _, foreign := range []string{"dentist", "copied"} {
		if _, ok := f.stub.Event(cal, foreign); !ok {
			t.Errorf("foreign event %s was deleted", foreign)
		}
	}
}

func TestReadBack_BothSidesChanged(t *testing.T) {
	t.Run("the calendar's change is newer", func(t *testing.T) {
		f, id, eventID := scheduledOnCalendar(t)
		if _, err := f.scheduled.Update(context.Background(), id, f.userID, "2026-12-19", db.StartTimeChange{}, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		f.stub.UserEdits(f.calendarID(), eventID, time.Now().Add(time.Hour), allDay("2026-12-22", "2026-12-23"))
		f.sync(t)
		if st, _ := f.state(t, id); st.Date != "2026-12-22" {
			t.Errorf("scheduled on %s, want the calendar's 2026-12-22", st.Date)
		}
		if e, _ := f.stub.Event(f.calendarID(), eventID); e.Start.Date != "2026-12-22" {
			t.Errorf("event on %s, want 2026-12-22", e.Start.Date)
		}
	})
	t.Run("the app's change is newer", func(t *testing.T) {
		f, id, eventID := scheduledOnCalendar(t)
		f.stub.UserEdits(f.calendarID(), eventID, time.Now().Add(-time.Hour), allDay("2026-12-22", "2026-12-23"))
		if _, err := f.scheduled.Update(context.Background(), id, f.userID, "2026-12-19", db.StartTimeChange{}, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		f.sync(t)
		if st, _ := f.state(t, id); st.Date != "2026-12-19" {
			t.Errorf("scheduled on %s, want the app's 2026-12-19", st.Date)
		}
		if e, _ := f.stub.Event(f.calendarID(), eventID); e.Start.Date != "2026-12-19" {
			t.Errorf("event on %s, want the app's 2026-12-19 written back", e.Start.Date)
		}
	})
	t.Run("deleted on the calendar later than the app moved it", func(t *testing.T) {
		// A deleted event carries no updated time, so the app's move, the
		// only change with a time, wins, and the event is restored.
		f, id, eventID := scheduledOnCalendar(t)
		if _, err := f.scheduled.Update(context.Background(), id, f.userID, "2026-12-19", db.StartTimeChange{}, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		f.stub.UserDeletesEvent(f.calendarID(), eventID, time.Now().Add(time.Hour))
		f.sync(t)
		if st, ok := f.state(t, id); !ok || st.Date != "2026-12-19" {
			t.Errorf("after a delete with no time: %+v (scheduled %v), want the app's move kept", st, ok)
		}
		if e, ok := f.stub.Event(f.calendarID(), eventID); !ok || e.Start.Date != "2026-12-19" {
			t.Errorf("event %+v (exists %v), want it written back on 2026-12-19", e, ok)
		}
	})
	t.Run("deleted on the calendar after the app moved it", func(t *testing.T) {
		f, id, eventID := scheduledOnCalendar(t)
		if _, err := f.scheduled.Update(context.Background(), id, f.userID, "2026-12-19", db.StartTimeChange{}, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		f.stub.UserDeletesEvent(f.calendarID(), eventID, time.Now().Add(-time.Hour))
		f.sync(t)
		if st, ok := f.state(t, id); !ok || st.Date != "2026-12-19" {
			t.Errorf("after an older delete: %+v (scheduled %v), want the app's move kept", st, ok)
		}
		if e, ok := f.stub.Event(f.calendarID(), eventID); !ok || e.Start.Date != "2026-12-19" {
			t.Errorf("event %+v (exists %v), want it written back on 2026-12-19", e, ok)
		}
	})
}

func TestReadBack_ExpiredSyncToken(t *testing.T) {
	f, id, eventID := scheduledOnCalendar(t)
	f.stub.ExpireSyncTokens()
	f.stub.UserEdits(f.calendarID(), eventID, time.Now(), allDay("2026-12-20", "2026-12-21"))
	f.sync(t)
	if st, _ := f.state(t, id); st.Date != "2026-12-20" {
		t.Errorf("after a 410 and a full read: %+v", st)
	}
	f.stub.UserEdits(f.calendarID(), eventID, time.Now(), allDay("2026-12-21", "2026-12-22"))
	f.sync(t)
	if st, _ := f.state(t, id); st.Date != "2026-12-21" {
		t.Errorf("incremental reads after the full one: %+v", st)
	}
}

func TestChannels_OpenRenewAndCheck(t *testing.T) {
	f, _, _ := scheduledOnCalendar(t)
	ctx := context.Background()
	f.syncer.NotificationURL = "https://levitate.test/levitate/v1/integrations/google-calendar/notifications"
	f.sync(t)
	cal := f.calendarID()
	open := f.stub.Channels(cal)
	if len(open) != 1 {
		t.Fatalf("channels = %v, want one", open)
	}
	first := open[0]
	conn, _ := f.store.Get(ctx, f.userID, googlecalendar.Provider)
	watch, err := f.queue.Watch(ctx, conn.ID)
	if err != nil || watch.ChannelID == nil || *watch.ChannelID != first || watch.ChannelExpiresAt == nil ||
		time.Until(*watch.ChannelExpiresAt) < 6*24*time.Hour || watch.SyncToken == nil {
		t.Fatalf("watch = %+v (err %v)", watch, err)
	}
	if *watch.ChannelTokenHash == f.stub.ChannelToken(first) {
		t.Errorf("the channel token is stored in the clear")
	}

	f.sync(t)
	if got := f.stub.Channels(cal); len(got) != 1 || got[0] != first {
		t.Errorf("a fresh channel was replaced: %v", got)
	}

	// Close to expiring, it is replaced and the old one stopped.
	if _, err := f.pool.Exec(ctx, `UPDATE google_calendar_watches SET channel_expires_at = now() + interval '1 hour' WHERE connection_id=$1`, conn.ID); err != nil {
		t.Fatal(err)
	}
	f.sync(t)
	got := f.stub.Channels(cal)
	if len(got) != 1 || got[0] == first {
		t.Fatalf("channels after renewal = %v, want one new one", got)
	}
	renewed := got[0]

	if err := f.svc.Notified(ctx, renewed, f.stub.ChannelToken(renewed)); err != nil {
		t.Errorf("Notified with the channel's token: %v", err)
	}
	if !f.queued(t) {
		t.Errorf("a notification did not queue the user")
	}
	for name, tc := range map[string]struct {
		channel, token string
		want           error
	}{
		"replaced channel": {first, f.stub.ChannelToken(first), googlecalendar.ErrUnknownChannel},
		"unknown channel":  {"lev-nobody", "x", googlecalendar.ErrUnknownChannel},
		"no channel":       {"", "", googlecalendar.ErrUnknownChannel},
		"forged token":     {renewed, "guessed", googlecalendar.ErrForgedChannel},
		"no token":         {renewed, "", googlecalendar.ErrForgedChannel},
	} {
		if err := f.svc.Notified(ctx, tc.channel, tc.token); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
	}
	if _, err := f.queue.WatchByChannel(ctx, first); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("WatchByChannel of the replaced channel: %v", err)
	}
}
