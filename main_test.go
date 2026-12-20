package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	agent "github.com/qiyuanhuakai/deziroslides/internal/mcp"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func testEditor(t *testing.T, d O, index int) (*host, *ui.Tester) {
	t.Helper()
	doc, e := store.New(d, filepath.Join(t.TempDir(), "test.deziro.json"))
	if e != nil {
		t.Fatal(e)
	}
	h := &host{doc: doc, index: index, scope: "from-step", prefs: desktop.Prefs{Language: "en", Material: "flat"}}
	h.shell = desktop.New(h.model(), func(k, v string) {
		if err := h.act(k, v); err != nil {
			t.Error(err)
		}
	})
	a := ui.NewTester(h.shell.View, 1280, 800)
	t.Cleanup(a.Close)
	a.Frame()
	return h, a
}

func TestNoteSavedWhileFocused(t *testing.T) {
	d := store.Blank()
	d["steps"] = []any{O{"id": "step_one", "ops": []any{}}}
	h, a := testEditor(t, d, 1)
	// The title and the field share an accessible label. Click inside the
	// note body, without clicking another control before Ctrl+S.
	a.ClickAt(ui.Point{X: 820, Y: 735})
	a.Frame()
	a.Type("**saved** without blurring")
	if id, _ := h.shell.PendingNote(); id != "step_one" {
		t.Fatal("note input did not receive text")
	}
	a.KeyPress(ui.Cmd, ui.KeyS)
	a.Frame()
	b, e := os.ReadFile(h.doc.Read().Path)
	if e != nil || !strings.Contains(string(b), "**saved** without blurring") || h.doc.Read().Dirty {
		t.Fatalf("focused note save: %s %v", b, e)
	}
}
func TestBatchUndoShortcut(t *testing.T) {
	h, a := testEditor(t, store.Blank(), 0)
	svc := agent.Service{Store: h.doc, Edited: h.refresh}
	var previous any
	cmds := []any{}
	for i := range 20 {
		id := fmt.Sprintf("s%d", i)
		cmds = append(cmds, O{"type": "insert_step", "after_step_id": previous, "step": O{"id": id, "ops": []any{}}})
		previous = id
	}
	_, err := svc.Call(t.Context(), "mutate_scene", O{"expected_revision": float64(h.doc.Read().Revision), "commands": cmds})
	if err != nil {
		t.Fatal(err)
	}
	a.Frame()
	if len(h.doc.Read().Steps) != 20 {
		t.Fatal("not committed")
	}
	a.KeyPress(ui.Cmd, ui.KeyZ)
	a.Frame()
	if r := h.doc.Read(); len(r.Steps) > 0 || r.Dirty || !r.Redo || r.Undo {
		t.Fatal("single Ctrl+Z did not completely undo the batch")
	}
}
