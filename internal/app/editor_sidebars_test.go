package app

import (
	"fmt"
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func sidebarExample(english bool) O {
	d := store.NewPresentation()
	sc := store.Find(d, "scenes", "s1")
	names := []string{"相同数据下的处理时间与资源开销", "三种方法的实际耗时", "采样点", "方法与来源", "一组带长标题的文本框", "参数说明", "上方图表", "图例", "时间轴", "实验记录"}
	if english {
		names = []string{"Processing time and resource use", "Time across three methods", "Sample point", "Source", "A very long label for this object", "Parameters", "Chart", "Legend", "Timeline", "Notes"}
	}
	nodes, ops := []any{}, []any{}
	for i := len(names) - 1; i >= 0; i-- {
		label := names[i]
		n := O{"type": "text", "id": fmt.Sprintf("el%d", i), "x": 105., "y": 60. + float64(i)*58., "w": 1000., "h": 52., "content": label, "style": O{"fontSize": 26., "color": "#274365"}}
		if i == 2 || i == 7 {
			n["type"] = "shape"
			n["shape"] = "rect"
			n["name"] = label
			n["style"] = O{"bg": "#2ca69c"}
			n["w"] = 180.
			n["h"] = 26.
			delete(n, "content")
		}
		if i == 4 {
			n["visible"] = false
		}
		if i == 5 {
			n["x-locked"] = true
		}
		nodes = append(nodes, n)
	}
	for i := 0; i < 6; i++ {
		ops = append(ops, O{"op_id": fmt.Sprintf("a%d", i), "action": "update", "targetId": fmt.Sprintf("el%d", i), "at": float64(50 + i*125), "anim": O{"type": "morph", "duration": 310.}, "set": O{"x": 170.}})
	}
	store.Obj(sc["base"])["elements"] = nodes
	sc["steps"] = []any{O{"id": "intro", "title": "A", "ops": ops}}
	return d
}
func TestEditorSidebars(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			e, w := nativeEditorTest(t, sidebarExample(lang == "en"), lang, 1450, 910)
			e.h.shell.Navigation.Set("treeNav")
			e.h.shell.ShowAnimations()
			e.h.shell.LeftWidth.Set(178)
			e.do("seek", "1")
			e.choose([]string{"el0"})
			w.Frame()
			w.Frame()
			if !w.HasText(e.h.prefs.T("navCurrent")) || !w.HasText(e.h.prefs.T("animationAll")) {
				t.Fatal(w.Texts())
			}
			saveNativeUI(t, w, "panels-"+lang)
			e.seq.browser.all.Set(true)
			e.choose(nil)
			w.Frame()
			w.Frame()
			saveNativeUI(t, w, "panels-all-"+lang)
		})
	}
}

func TestEditorSidebarsRevealAndFilter(t *testing.T) {
	doc := sidebarExample(true)
	sc := store.Find(doc, "scenes", "s1")
	base := store.Obj(sc["base"])
	first := recAt(store.List(sc["steps"]), 0)
	for i := 10; i < 110; i++ {
		id := fmt.Sprintf("dot%d", i)
		base["elements"] = append(store.List(base["elements"]), O{"id": id, "name": fmt.Sprintf("Dot %d", i), "type": "shape", "shape": "rect", "x": float64(i) * 7, "y": 600., "w": 5., "h": 5.})
		first["ops"] = append(store.List(first["ops"]), O{"op_id": fmt.Sprintf("move%d", i), "action": "update", "targetId": id, "set": O{"y": 610.}, "at": float64(10 * i), "anim": O{"type": "morph", "duration": 110.}})
	}
	e, w := nativeEditorTest(t, doc, "en", 1260, 760)
	e.h.shell.Navigation.Set("treeNav")
	e.h.shell.ShowAnimations()
	e.do("seek", "1")
	e.seq.browser.all.Set(true)
	w.Frame()
	w.Frame()
	if _, found := w.Find("Legend · el7"); found {
		t.Fatal("offscreen objects mounted")
	}
	e.choose([]string{"el7"})
	w.Frame()
	w.Frame()
	if err := w.Click("Legend · el7"); err != nil || !slices.Equal(e.selection, []string{"el7"}) {
		t.Fatal("selected item not revealed", err, e.selection)
	}
	e.navFilter.Set("dot107")
	w.Frame()
	w.Frame()
	if err := w.Click("Dot 107 · dot107"); err != nil || !slices.Equal(e.selection, []string{"dot107"}) {
		t.Fatal("filtered click", err, e.selection)
	}
	row := e.seq.visibleAnimations("move109", true)[0].rows[0]
	e.seq.focusAnimation(1, row.lane.uid, false)
	w.Frame()
	w.Frame()
	if _, found := w.Find(e.h.prefs.T("animationPlayItem")); !found {
		t.Fatal("selected animation not in view")
	}
	e.seq.browser.search.Set("move11")
	w.Frame()
	w.Frame()
	row = e.seq.visibleAnimations("move11", true)[0].rows[0]
	if err := w.Click(fmt.Sprintf("%02d  %s · %s", row.ordinal, row.name, row.label)); err != nil || !slices.Equal(e.selection, []string{"dot11"}) {
		t.Fatal("filtered animation click", err, e.selection)
	}
}

func TestEditorGeneratedActions(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		doc, err := store.NewExample("gridRule", lang, "")
		if err != nil {
			t.Fatal(err)
		}
		e, w := nativeEditorTest(t, doc, lang, 1520, 932)
		e.do("seek", "1")
		e.h.shell.Navigation.Set("treeNav")
		e.h.shell.LeftWidth.Set(205)
		e.h.shell.ShowAnimations()
		e.seq.browser.all.Set(true)
		w.Frame()
		w.Frame()
		if !w.HasText(e.h.prefs.T("animationAll")) || !w.HasText(e.h.prefs.T("navCurrent")) {
			t.Fatal("missing sidebar")
		}
		if rows := e.seq.visibleAnimations(e.h.prefs.T("actionMove"), true); len(rows) != 1 || len(rows[0].rows) != 10 {
			t.Fatal("the ten moves should be searchable under their localized action name")
		}
		saveNativeUI(t, w, "grid-panels-"+lang)
	}
}

func TestAnimationTransformLabels(t *testing.T) {
	for _, tc := range []struct {
		patch O
		want  string
	}{
		{O{"x": 1., "y": 2.}, "actionMove"},
		{O{"w": 8., "h": 2.}, "poseScale"},
		{O{"rotateZ": 32.}, "rotate"},
		{O{"x": 0., "w": 1., "rotateZ": 32.}, "actionTransform"},
		{O{"x": 0., "w": 1., "content": "hi"}, "update"},
		{nil, "update"},
	} {
		if got := updateLabel(tc.patch); got != tc.want {
			t.Errorf("%v: got %s, want %s", tc.patch, got, tc.want)
		}
	}
}
