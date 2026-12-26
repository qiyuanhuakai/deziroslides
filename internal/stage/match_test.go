package stage

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestTextClusterMatching(t *testing.T) {
	a := splitText("e\u0301🍏文👨‍👩‍👧‍👦", "glyph")
	if len(a) != 4 || a[0].end != 2 || a[3].start != 4 || a[3].end != 11 {
		t.Fatal("cluster offsets", a)
	}
	b := splitText("go go UP", "word")
	c := splitText("UP go go", "word")
	into, _ := matchParts(b, c, nil)
	if !slices.Equal(into, []int{2, 1, 4, 3, 0}) {
		t.Fatal("repeat", b, c, into)
	}
	if flags := crossingParts(b, into); !slices.Equal(flags, []bool{true, false, true, false, true}) {
		t.Fatal("crossings", flags)
	}
	into, _ = matchParts(b, c, store.O{"pairs": []any{store.O{"from": "0", "to": "4"}}})
	if !slices.Equal(into, []int{4, 1, 2, 3, 0}) {
		t.Fatal("explicit", into)
	}
	if p := splitText("A\nB\nC", "paragraph"); len(p) != 3 || p[2].start != 4 {
		t.Fatal(p)
	}
}

func matchDeck(t *testing.T, elements []any, motion store.O, assets ...any) (*Evaluator, *Renderer) {
	t.Helper()
	d := store.NewPresentation()
	if len(assets) > 0 {
		d["assets"] = assets
	}
	sc := store.Find(d, "scenes", "s1")
	store.Obj(sc["base"])["elements"] = elements
	sc["steps"] = []any{store.O{"id": "turn", "ops": []any{}, "motion": []any{store.With(motion, store.O{"id": "pair", "version": 1, "targets": []any{"from"}, "durationMs": 600})}}}
	p, err := store.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	p, err = p.Playback(false)
	if err != nil {
		t.Fatal(err)
	}
	e, err := NewEvaluator(p)
	if err != nil {
		t.Fatal(err)
	}
	_, r := Select(p, "stageNative")
	return e, r
}

func TestNativeTextMotion(t *testing.T) {
	source := store.O{"id": "from", "type": "text", "x": 100, "y": 280, "w": 1080, "h": 160, "style": store.O{"fontSize": 72, "fontWeight": 700, "textAlign": "center", "color": "#132a5b"}, "content": `<p><span style="color:#008b7c">Alpha</span> 匹配 Beta</p>`}
	target := store.With(source, store.O{"id": "to", "content": `<p>Beta 交换 <span style="color:#008b7c">Alpha</span></p>`})
	e, r := matchDeck(t, []any{source, target}, store.O{"kind": "match", "to": "to", "match": "word"})
	render := func(ms float64, id string) []byte {
		f, err := e.Sample(1, ms, nil)
		if err != nil {
			t.Fatal(err)
		}
		if ms > 0 && ms < 600 {
			n := f.ByID("from")
			if n == nil || len(n.Motion) == 0 || store.Obj(n.Motion[0]["destination"])["id"] != "to" {
				t.Fatal("missing transition", n)
			}
		}
		if id != "" {
			outputFrame(t, r, f, "words-"+id)
		}
		return r.Render(&Delta{Frame: *f}, 640, 360).Pix
	}
	first := render(0, "start")
	mid := render(196, "reorder")
	last := render(math.Inf(1), "last")
	if bytes.Equal(first, mid) || bytes.Equal(mid, last) || bytes.Equal(first, last) {
		t.Fatal("text jumped at boundary")
	}
	if !bytes.Equal(mid, render(196, "")) || !bytes.Equal(first, render(0, "")) {
		t.Fatal("reverse seek did not restore text")
	}
}
