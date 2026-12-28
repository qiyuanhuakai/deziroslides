package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func timedPicture(t *testing.T) O {
	d := photoFixture(t)
	s := store.Find(d, "scenes", "s1")
	op := func(id string, at int, patch O) O {
		return O{"op_id": id, "at": at, "action": "update", "targetId": "img", "set": patch, "anim": O{"type": "morph", "duration": 0}}
	}
	s["steps"] = []any{O{"id": "walk", "minDurationMs": 5000, "ops": []any{
		op("start", 300, O{"alt": "Overview"}),
		op("detail", 1400, O{"alt": "Detail"}),
		op("finish", 4300, O{"alt": "Close"}),
		op("title", 1800, O{"caption": "initial"}),
	}}}
	return d
}
func TestTimeFormContent(t *testing.T) {
	for _, mode := range []string{"timeSource", "timeFrom"} {
		t.Run(mode, func(t *testing.T) {
			e, w := nativeEditorTest(t, timedPicture(t), "en", 1470, 936)
			if !e.seekMoment(2400) {
				t.Fatal("no seek")
			}
			e.choose([]string{"img"})
			e.setWriteMode(mode)
			w.Frame()
			stamp := store.Digest(e.h.doc.Read().Doc)
			dialog := e.newDialog("image", 470)
			cmd, err := dialog.editElement(O{"id": "img", "type": "image", "alt": "Updated", "caption": "Reflection"}, true)
			if err != nil {
				t.Fatal(err)
			}
			commands := []any{cmd}
			plan, err := store.PreviewCommands(e.h.doc.Read().Plan, "s1", commands)
			if err != nil {
				t.Fatal(err)
			}
			src := plan.ObjectSources(1, "img")
			if v, _ := src.SourceValue(src.At(2400, "alt"), "alt"); v != "Updated" || store.Digest(e.h.doc.Read().Doc) != stamp {
				t.Fatalf("wrong preview %v", v)
			}
			if err = dialog.commands(commands, O{"select": []string{"img"}}); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			if e.clock.ms != 2400 {
				t.Fatal("moved head")
			}
			for _, ms := range []int{2400, 2399, 1500, 800, 4500} {
				e.seekMoment(ms)
				want := "Updated"
				if ms == 800 {
					want = "Overview"
				}
				if ms == 4500 {
					want = "Close"
				}
				if mode == "timeFrom" && (ms == 2399 || ms == 1500) {
					want = "Detail"
				}
				el := e.stateAt().Elements["img"]
				if el["x-alt"] != want {
					t.Fatal(ms, el["x-alt"], want)
				}
				if ms == 2400 && el["x-caption"] != "Reflection" {
					t.Fatal("caption", el["x-caption"])
				}
			}
			e.do("undo", "")
			if store.Digest(e.h.doc.Read().Doc) != stamp {
				t.Fatal("history split")
			}
		})
	}
}

func TestTimeFormImageDialog(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			e, w := nativeEditorTest(t, timedPicture(t), lang, 1510, 972)
			e.seekMoment(2400)
			e.choose([]string{"img"})
			e.setWriteMode("timeFrom")
			w.Frame()
			hash := store.Digest(e.h.doc.Read().Doc)
			d := openTestForm(t, w, e, "editContent", nil)
			before, opts, err := d.draft()
			if err != nil || len(before) != 0 || opts["previewAtSource"] != true {
				t.Fatal("preview at rest", before, opts, err)
			}
			box, ok := w.Find(d.T("altText"))
			if !ok {
				t.Fatal("missing alt text control")
			}
			w.ClickAt(ui.Point{X: box.X + 37, Y: box.Y + box.H + 21})
			w.Key(ui.Ctrl, ui.KeyA)
			w.Type("Changed at 2400")
			w.Frame()
			commands, _, err := d.draft()
			if err != nil || len(commands) != 1 {
				t.Fatal("draft size", len(commands), err)
			}
			cmd := store.Obj(commands[0])
			patch := store.Obj(cmd["patch"])
			if store.Num(cmd["at_ms"], -1) != 2400 || len(patch) != 1 || patch["alt"] != "Changed at 2400" {
				t.Fatalf("wrong patch %v", patch)
			}
			if err = w.Click(d.T("draftPreview")); err != nil {
				t.Fatal(err)
			}
			waitForm(t, w, d)
			if d.previewImage.Peek() == nil || store.Digest(e.h.doc.Read().Doc) != hash {
				t.Fatal("preview wrote to document")
			}
			saveNativeUI(t, w, "time-dialog-"+lang)
			submitTestForm(t, w, d)
			if e.clock.ms != 2400 || e.stateAt().Elements["img"]["x-alt"] != "Changed at 2400" {
				t.Fatal("wrong application")
			}
			e.seekMoment(2399)
			if e.stateAt().Elements["img"]["x-alt"] != "Detail" {
				t.Fatal("earlier change")
			}
			e.do("undo", "")
			if store.Digest(e.h.doc.Read().Doc) != hash {
				t.Fatal("not an atomic edit")
			}
		})
	}
}
func TestTimeFormStale(t *testing.T) {
	e, _ := nativeEditorTest(t, timedPicture(t), "zh", 1400, 860)
	e.seekMoment(2100)
	e.choose([]string{"img"})
	d := e.newDialog("image", 480)
	e.seekMoment(2600)
	if _, err := d.editElement(O{"id": "img", "alt": "Late"}, true); err == nil {
		t.Fatal("retargeted stale form")
	}
}
