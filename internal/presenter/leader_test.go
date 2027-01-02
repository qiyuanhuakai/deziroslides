package presenter

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"os"
	"testing"
)

func TestLeader(t *testing.T) {
	b, _ := os.ReadFile("../../examples/traversal.deziro.json")
	d, _ := store.Parse(b)
	s, e := store.New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	l := New(s.Read(), 0, true)
	send := func(id string, k string, n float64) { l.Dispatch(Input{ID: id, Type: k}, n) }
	send("a", "next", 0)
	send("a", "next", 120)
	send("b", "prev", 150)
	if l.Position != 150 || l.Direction != "reverse" {
		t.Fatal(l.State)
	}
	send("c", "next", 200)
	if l.Position != 100 || l.Direction != "forward" {
		t.Fatal(l.State)
	}
	send("d", "next", 300)
	send("e", "prev", 450)
	send("f", "prev", 480)
	if l.index != 1 || l.Direction != "reverse" {
		t.Fatal(l.State)
	}
	l.Dispatch(Input{ID: "g", Type: "tool", Tool: "pen"}, 500)
	send("h", "stroke", 500)
	send("i", "point", 510)
	l.Dispatch(Input{ID: "j", Type: "zoom", Value: 2, Point: Point{.5, .8}}, 580)
	state := l.Snapshot(1500)
	if state.Step != nil || len(state.Strokes[0].Points) != 2 || state.View.Zoom != 2 || state.Timer.Value != 1500 {
		t.Fatal(state)
	}
	send("second", "stroke", 1550)
	l.Dispatch(Input{ID: "eraseOff", Type: "erase", StrokeID: "h"}, 1560)
	if len(l.Strokes) != 2 {
		t.Fatal("erased without selecting eraser")
	}
	l.Dispatch(Input{ID: "rubber", Type: "tool", Tool: "eraser"}, 1570)
	l.Dispatch(Input{ID: "eraseOn", Type: "erase", StrokeID: "h"}, 1580)
	if len(l.Strokes) != 1 || l.Strokes[0].ID != "second" {
		t.Fatal(l.Strokes)
	}
	send("k", "timer", 1600)
	if l.Snapshot(3000).Timer.Value != 1600 {
		t.Fatal(l.Timer)
	}
	for range 100 {
		send(store.Unique("a"), "next", 3100)
		send(store.Unique("b"), "prev", 3900)
		l.Snapshot(5000)
	}
}

func TestClockOnlyPublication(t *testing.T) {
	l := &Leader{State: State{Status: "idle", Timer: Timer{"up", true, 0}, Strokes: make([]Stroke, 128)}, seen: map[string]bool{}}
	st := l.Snapshot(10)
	p := &st.Strokes[0]
	if !l.RefreshClock(&st, 510) || st.Timer.Value != 510 || st.Sent != 510 || st.Sequence != 1 || &st.Strokes[0] != p {
		t.Fatal("expected clock update without a new sample")
	}
	l.Dispatch(Input{Type: "tool", ID: "same-timestamp", Tool: "pen"}, 510)
	if l.RefreshClock(&st, 530) {
		t.Fatal("missed unpublished input with the same timestamp")
	}
	st = l.Snapshot(540)
	if st.Timer.Value != 540 || st.Tool != "pen" {
		t.Fatal(st.Timer, st.Tool)
	}
	for name, set := range map[string]func(*Leader){
		"automatic": func(l *Leader) { l.Automatic = true },
		"motion":    func(l *Leader) { l.Status = "playing" },
		"clip":      func(l *Leader) { l.ClipID = "video" },
		"rehearsal": func(l *Leader) { l.Rehearsing = true },
		"hold":      func(l *Leader) { l.ClockHold = true },
	} {
		copy := *l
		set(&copy)
		if copy.RefreshClock(&st, 550) || copy.Sent != 540 {
			t.Error(name)
		}
	}
}
