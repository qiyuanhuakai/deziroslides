package store

import (
	"slices"
	"testing"
)

func TestEntryPublicProjection(t *testing.T) {
	spec := O{"id": "intro", "kind": "reveal", "targets": []any{"left", "right"}, EntryVisible: []any{"unused", O{"private": true}, "right", "right"}, "x-private": "notes"}
	p := &Plan{Doc: O{}, Steps: []Step{{Motion: []MotionTrack{{Spec: spec}}}}}
	for i := 0; i < 2; i++ {
		out, err := p.Playback(false)
		if err != nil {
			t.Fatal(err)
		}
		cue := out.Steps[0].Motion[0].Spec
		if !slices.Equal(List(cue[EntryVisible]), []any{"right"}) || Has(cue, "x-private") || !ShownAtEntry(cue, "right") || ShownAtEntry(cue, "left") {
			t.Fatal(cue)
		}
		p = out
	}
	if len(List(spec[EntryVisible])) != 4 || spec["x-private"] != "notes" {
		t.Fatal("modified input")
	}
}
