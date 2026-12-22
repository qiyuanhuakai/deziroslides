package presenter

import (
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestFloatingNote(t *testing.T) {
	p := &store.Plan{Doc: store.O{"meta": store.O{"x-baseNote": "First"}, "steps": []any{store.O{"note": "Second"}, store.O{"note": "Detail"}, store.O{"note": " "}, store.O{"note": ""}}}, Stops: []store.Stop{{}, {}, {Index: 1}, {Index: 2}, {}}}
	l := Leader{Plan: p}
	for i, want := range []string{"First", "Second", "Detail", "Second", ""} {
		l.index = i
		if got := l.FloatingNote(); got != want {
			t.Fatalf("at %d got %q, want %q", i, got, want)
		}
	}
	l.index, l.Status, l.Direction = 3, "playing", "reverse"
	if l.FloatingNote() != "Detail" {
		t.Fatal("reverse playback")
	}
	child := &store.Plan{Doc: store.O{"meta": store.O{"x-baseNote": "Nested"}}}
	store.Obj(p.Doc["meta"])["x-subplans"] = store.O{"child": child}
	l.Explore = store.O{"local": store.O{"sceneId": "child", "step": float64(0)}, "stack": []any{store.O{}}}
	if l.FloatingNote() != "Nested" {
		t.Fatal("nested playback")
	}
}
