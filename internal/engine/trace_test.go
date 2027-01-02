package engine

import "testing"

func TestTraceBrush(t *testing.T) {
	m := Object{"reverse": true, "amount": 9.}
	s := Object{"border": "#FFAA33", "color": "#123456"}
	if got := ResolveTrace(m, s, .25); got != (TraceStroke{.75, 9, "#FFAA33", "round", "round"}) {
		t.Fatal(got)
	}
	m["color"] = "#abcdef"
	if got := ResolveTrace(m, s, 1.3); got.Progress != 0 || got.Color != "#abcdef" {
		t.Fatal(got)
	}
	if got := ResolveTrace(nil, nil, -.1); got.Progress != 0 || got.Width != 3 || got.Color != "#529cef" {
		t.Fatal(got)
	}
}
