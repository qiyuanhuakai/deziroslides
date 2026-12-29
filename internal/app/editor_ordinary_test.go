package app

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestOpeningNavigatorReplacesProvisionalList(t *testing.T) {
	p, err := store.OpenInitial(filepath.Join("../../examples", "dzs", "geometry.dzs"))
	if err != nil {
		t.Fatal(err)
	}
	e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1400, 900)
	h := e.h
	h.doc.Adopt(p)
	h.workspace = workspace{token: "opening"}
	h.refresh()
	w.Frame()
	revision := e.cv.Revision
	if !e.cv.Navigator.Indexing || len(e.pages()) != 1 {
		t.Fatal("expected a provisional first page")
	}
	if err := h.doc.FinishOpening(); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	w.Frame()
	if e.cv.Navigator.Indexing || len(e.pages()) < 3 || e.cv.Revision != revision {
		t.Fatal("indexing should finish without an edit")
	}
	page := func(i int) ui.Rect {
		t.Helper()
		p := e.pages()[i]
		title := p.Title
		if title == "" {
			title = fmt.Sprintf(h.prefs.T("showSlide"), p.Number)
		}
		b, ok := w.Find(fmt.Sprintf("%d  %s", p.Number, title))
		if !ok {
			t.Fatalf("page %d missing after indexing", i+1)
		}
		return b
	}
	for i := range 3 {
		b := page(i)
		pt := ui.Point{X: b.X + 28, Y: b.Y + 12}
		w.MoveTo(pt)
		w.Scroll(pt, 0, 8)
		w.Frame()
	}
	w.MoveTo(ui.Point{X: 550, Y: 350})
	w.Frame()
	if h.slideID != e.pages()[0].ID || !slices.Equal(e.pick.ids, []string{h.slideID}) {
		t.Fatal("hover or scrolling the navigator changed the selection", e.pick)
	}
	// Sample the rendered left border. Testing the selection model alone
	// misses stale highlights on previously selected rows.
	border := func(i int) uint32 {
		b := page(i)
		p := w.Image().RGBAAt(int(b.X+.8), int(b.Y+18))
		return uint32(p.R)<<16 | uint32(p.G)<<8 | uint32(p.B)
	}
	accent := border(0)
	if border(1) == accent {
		t.Fatal("expected distinct initial selection")
	}
	for i := 1; i <= 2; i++ {
		e.neighbor(1)
		w.Frame()
		w.Advance(300 * time.Millisecond)
		w.Frame()
		if h.slideID != e.pages()[i].ID || !slices.Equal(e.pick.ids, []string{h.slideID}) || border(i) != accent || border(i-1) == accent {
			t.Fatalf("stale navigator selection at page %d, %v, %x %x %x", i+1, e.pick, border(0), border(1), border(2))
		}
	}
}

func TestOrdinarySlideAuthoringIndependentOfPlayback(t *testing.T) {
	d := store.NewPresentation()
	sc := store.Find(d, "scenes", "s1")
	base := store.Obj(sc["base"])
	for i, id := range []string{"appears", "leaves", "hidden"} {
		base["elements"] = append(store.List(base["elements"]), O{"type": "text", "id": id, "x": 80. + float64(i)*220, "y": 100., "w": 180., "h": 70., "content": id, "visible": i != 2})
	}
	cue := func(id, kind, target string, enter bool) O {
		return O{"id": id, "ops": []any{}, "autoMotion": true, "enter": enter, "motion": []any{O{"id": "fx" + id, "kind": kind, "targets": []any{target}, "durationMs": 300., "version": 1.}}}
	}
	sc["steps"] = []any{cue("first", "fade", "appears", true), cue("second", "fadeOut", "leaves", false)}
	e, w := nativeEditorTest(t, d, "en", 1280, 820)
	check := func(show, leave bool) {
		t.Helper()
		if e.frame == nil || e.problem != "" {
			t.Fatal(e.problem)
		}
		got := map[string]bool{}
		for _, n := range e.frame.Nodes {
			got[n.ID] = n.Alpha > .9
		}
		if got["appears"] != show || got["leaves"] != leave || got["hidden"] {
			t.Fatalf("step %d visibility: %v", e.cv.Index, got)
		}
	}
	check(true, true)
	e.sample(math.Inf(1), map[string]O{"appears": {"x": 54.}})
	check(true, true)
	for _, i := range []int{1, 2, 0} {
		e.h.index = i
		e.h.refresh()
		w.Frame()
		check(true, true)
		if i == 1 {
			e.sample(0, nil)
			check(false, true)
		}
		if i == 2 {
			e.sample(300, nil)
			check(true, false)
		}
		e.sample(math.Inf(1), nil)
		check(true, true)
	}
}
