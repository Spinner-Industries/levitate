package handlers

import (
	"fmt"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

func hubDoc(version int) db.TogetherSession {
	workout := "mine"
	return db.TogetherSession{ID: "s1", Status: "lobby", Version: version, MyWorkoutID: &workout}
}

func drain(ch <-chan db.TogetherSession) []int {
	var versions []int
	for {
		select {
		case doc, ok := <-ch:
			if !ok {
				return versions
			}
			if doc.MyWorkoutID != nil {
				versions = append(versions, -1)
			}
			versions = append(versions, doc.Version)
		default:
			return versions
		}
	}
}

func TestTogetherHub_SubscribersGetTheSameVersionsInOrder(t *testing.T) {
	hub := NewTogetherHub(nil)
	a, unsubA := hub.Subscribe("s1")
	defer unsubA()
	b, unsubB := hub.Subscribe("s1")
	defer unsubB()
	other, unsubOther := hub.Subscribe("s2")
	defer unsubOther()

	for _, v := range []int{2, 3, 3, 1, 5} {
		hub.Publish(hubDoc(v))
	}
	gotA, gotB := drain(a), drain(b)
	if fmt.Sprint(gotA) != "[2 3 5]" || fmt.Sprint(gotB) != fmt.Sprint(gotA) {
		t.Errorf("a got %v, b got %v; want [2 3 5] each, without a viewer's workout", gotA, gotB)
	}
	if got := drain(other); len(got) != 0 {
		t.Errorf("another session's subscriber got %v", got)
	}
}

func TestTogetherHub_SlowSubscriberIsDropped(t *testing.T) {
	hub := NewTogetherHub(nil)
	slow, unsubscribe := hub.Subscribe("s1")
	for v := 1; v <= togetherSubBuffer+1; v++ {
		hub.Publish(hubDoc(v))
	}
	got := drain(slow)
	if len(got) != togetherSubBuffer {
		t.Fatalf("slow subscriber got %d documents, want %d then a closed channel", len(got), togetherSubBuffer)
	}
	if _, ok := <-slow; ok {
		t.Error("the slow subscriber's channel is still open")
	}
	unsubscribe() // safe after the hub closed it
}

func TestTogetherHub_LateSubscriberGetsOnlyNewVersions(t *testing.T) {
	hub := NewTogetherHub(nil)
	first, unsubFirst := hub.Subscribe("s1")
	defer unsubFirst()
	hub.Publish(hubDoc(4))
	late, unsubLate := hub.Subscribe("s1")
	defer unsubLate()
	hub.Publish(hubDoc(4))
	hub.Publish(hubDoc(6))
	if got := drain(first); fmt.Sprint(got) != "[4 6]" {
		t.Errorf("first got %v, want [4 6]", got)
	}
	if got := drain(late); fmt.Sprint(got) != "[6]" {
		t.Errorf("late got %v, want [6]", got)
	}
}
