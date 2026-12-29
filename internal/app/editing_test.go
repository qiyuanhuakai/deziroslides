package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestTypographyAndLayerControls(t *testing.T) {
	h, a := testEditor(t, store.Blank(), 0)
	h.scope = "global"
	h.fonts = []string{"Arial", "Maple Mono NF CN", "Segoe UI", "Noto Sans CJK SC"}
	click := clickControl(t, a)
	click("Text")
	if len(h.selection) != 1 {
		t.Fatal("new text must be selected")
	}
	id := h.selection[0]
	obj := func() O { return h.doc.Read().At(0).S.Elements[id] }
	style := func() O { return store.Obj(obj()["style"]) }
	click("Font")
	a.Type("maple mono")
	a.Frame()
	if a.HasText("Arial") || !a.HasText("Maple Mono NF CN") {
		t.Fatalf("font filter: %v", a.Texts())
	}
	click("Maple Mono NF CN")
	if style()["fontFamily"] != "Maple Mono NF CN" {
		t.Fatal(style())
	}
	click("Bold")
	click("Align right")
	if style()["textAlign"] != "right" || store.Num(style()["fontWeight"], 0) != 700 {
		t.Fatal(style())
	}
	a.KeyPress(ui.Cmd, ui.KeyS)
	a.Frame()
	b, err := os.ReadFile(h.doc.Read().Path)
	if err != nil || !strings.Contains(string(b), "Maple Mono NF CN") {
		t.Fatalf("font not persisted: %v", err)
	}
	click("Layers")
	click("Hide")
	if obj()["visible"] != false || !slices.Equal(h.selection, []string{id}) {
		t.Fatalf("hide changed selection: %v", h.selection)
	}
	click("Undo")
	if obj()["visible"] == false {
		t.Fatal("visibility did not undo")
	}
	click("Hide")
	click("Show")
	if obj()["visible"] == false {
		t.Fatal("layer still hidden")
	}
}

func clickControl(t *testing.T, a *ui.Tester) func(string) {
	t.Helper()
	return func(label string) {
		t.Helper()
		if err := a.Click(label); err != nil {
			t.Fatalf("click %q: %v, controls %v", label, err, a.Texts())
		}
		a.Frame()
	}
}

func TestTimelineAndEffects(t *testing.T) {
	h, a := testEditor(t, store.Blank(), 0)
	h.scope = "global"
	h.refresh()
	a.Frame()
	click := clickControl(t, a)
	click("Shape")
	click("Add step")
	click("Collapse timeline")
	if a.HasText("Speaker notes") || !a.HasText("Step 1") {
		t.Fatal(a.Texts())
	}
	click("Previous")
	click("Next")
	if h.index != 1 || h.scope != "from-step" {
		t.Fatalf("seek %d / %q", h.index, h.scope)
	}
	click("Expand timeline")
	if !a.HasText("Speaker notes") {
		t.Fatal(a.Texts())
	}
	click(h.model().T("motion"))
	click("Add effect")
	click("Highlight")
	click("Easing")
	click("Linear")
	click("Start")
	click("At step start")
	effects := func() []O { return h.model().Cards[1].Ops }
	if len(effects()) != 1 || store.Obj(effects()[0]["anim"])["ease"] != "linear" || store.Num(effects()[0]["at"], -1) != 0 {
		t.Fatal(effects())
	}
	click("Collapse effect")
	if a.HasText("Easing") {
		t.Fatal("parameters not collapsed")
	}
	click("Edit effect")
	click("Selected objects only")
	click("Remove operation")
	if len(effects()) != 0 {
		t.Fatal(effects())
	}
	click("Undo")
	if len(effects()) != 1 {
		t.Fatal(effects())
	}
	click(h.model().T("properties"))
	click("Transform")
	if !a.HasText("Rotate X (°)") || !a.HasText("Depth Z") {
		t.Fatal(a.Texts())
	}
}

func TestBaseAndReadOnlyControls(t *testing.T) {
	h, a := testEditor(t, store.Blank(), 0)
	h.scope = "global"
	h.refresh()
	a.Frame()
	press := func(label string) {
		t.Helper()
		if _, ok := a.Find(label); !ok {
			t.Fatalf("missing %s", label)
		}
		_ = a.Click(label)
		a.Frame()
	}
	press("From here")
	press("This step")
	press("Connect")
	press("Group")
	if h.scope != "global" || h.doc.Read().Dirty {
		t.Fatal("invalid command was accepted")
	}
	h.readonly = true
	h.refresh()
	a.Frame()
	for _, label := range []string{"Text", "Shape", "Add step", "Save", "Undo", "Redo"} {
		press(label)
	}
	if h.doc.Read().Dirty || !h.canvas().ReadOnly {
		t.Fatal("read-only workspace changed")
	}
}
