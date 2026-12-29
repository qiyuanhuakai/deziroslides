package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func followFixture() O {
	return shapeDoc(
		O{"id": "label", "type": "text", "content": "x = 35", "x": 440., "y": 230., "w": 140., "h": 36.},
		O{"id": "ball", "type": "shape", "shape": "ellipse", "x": 300., "y": 200., "w": 88., "h": 88.},
		O{"id": "box", "type": "shape", "shape": "rect", "x": 700., "y": 460., "w": 80., "h": 80.})
}
func TestFollowPickerFreezeAndCycle(t *testing.T) {
	e, w := nativeEditorTest(t, followFixture(), "zh", 1340, 836)
	e.choose([]string{"label"})
	prev := store.Digest(e.h.doc.Read().Doc)
	orig := e.frame.ByID("label").Box
	e.beginFollow("label")
	e.hoverFollow("ball")
	w.Frame()
	if e.follow == nil || e.follow.params == nil || store.Digest(e.h.doc.Read().Doc) != prev {
		t.Fatal("no preview", e.follow)
	}
	saveNativeUI(t, w, "pick-follow")
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if e.follow != nil || store.Digest(e.h.doc.Read().Doc) != prev {
		t.Fatal("escape")
	}
	e.beginFollow("label")
	e.pickFollow("ball")
	w.Frame()
	if e.follow != nil || e.followRule("label") == nil || e.frame.ByID("label").Box != orig {
		t.Fatal(e.followRule("label"), e.follow, e.frame.ByID("label").Box, orig)
	}
	if !w.HasText(e.h.prefs.T("followClear")) {
		t.Fatal("missing follow inspector", w.Texts())
	}
	saveNativeUI(t, w, "rule-follow")
	e.choose([]string{"ball"})
	e.beginFollow("ball")
	e.pickFollow("label")
	if e.follow == nil || !e.follow.blocked["label"] || e.followRule("ball") != nil {
		t.Fatal("cycle accepted")
	}
	e.stopFollow()
	if err := e.h.act("prop.x", "350"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	at := e.frame.ByID("label").Box
	if math.Abs(float64(at[0]-orig[0])-50) > .1 {
		t.Fatal("label did not follow", at, orig, e.followRule("label"))
	}
	if err := e.detachFollow("label", true); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if e.followRule("label") != nil || e.frame.ByID("label").Box != at {
		t.Fatal("detach moved label", e.frame.ByID("label").Box, at)
	}
	e.do("undo", "")
	if e.followRule("label") == nil {
		t.Fatal("detach not undoable")
	}
}
func TestPinSpaceUsesEndpoints(t *testing.T) {
	e, w := nativeEditorTest(t, followFixture(), "en", 1200, 800)
	if err := e.pinArrangement("pinSpaceX", []string{"label", "box", "ball"}); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	mid := func(id string) float32 { x := e.frame.ByID(id).Box; return x[0] + x[2]/2 }
	if mid("label") != (mid("ball")+mid("box"))/2 {
		t.Fatal(mid("label"), mid("ball"), mid("box"))
	}
	e.choose([]string{"box"})
	e.do("prop.x", "830")
	w.Frame()
	if mid("label") != (mid("ball")+mid("box"))/2 {
		t.Fatal("not persistent")
	}
}
