//go:build e2e

package app

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func (r desktopRun) form(kind, name string, extra O, commit bool) {
	if sourceKind(kind) {
		snap := r.doc.Visible()
		var bar *sourceStrip
		mygo.RunOnMain(func() {
			checkDesktop(r.author(kind, extra))
			bar = r.editor.editingSource()
			requireDesktop(bar != nil && bar.kind == kind && bar.shown != nil && bar.problem == nil, "missing source editor "+kind)
		})
		r.capture(name, r.win)
		mygo.RunOnMain(func() {
			requireDesktop(bar.area != nil && bar.preview != nil && r.doc.Visible().Revision == snap.Revision, "source draft isolation "+kind)
			if commit {
				checkDesktop(bar.confirm(true))
			} else {
				bar.finish()
			}
		})
		if commit {
			requireDesktop(r.doc.Visible().Revision > snap.Revision, "source commit "+kind)
			r.capture(name+"-applied", r.win)
			r.actOn("undo", "")
			requireDesktop(store.Digest(r.doc.Visible().Doc) == store.Digest(snap.Doc), "undo of "+kind)
		}
		return
	}
	var d *editDialog
	snap := r.doc.Visible()
	mygo.RunOnMain(func() {
		checkDesktop(r.author(kind, extra))
		d = r.editor.dialog.Peek()
		requireDesktop(d != nil && d.kind == kind && d.active() && d.build != nil, "missing native tool "+kind)
	})
	r.capture(name, r.win)
	if commit {
		mygo.RunOnMain(d.showDraft)
		r.wait(kind+" preview", func() bool { return !d.busy.Peek() })
		mygo.RunOnMain(func() {
			requireDesktop(d.err.Peek() == "" && d.previewImage.Peek() != nil && r.doc.Visible().Revision == snap.Revision, "live preview "+kind+" "+d.err.Peek())
			d.submit()
		})
		r.wait(kind+" submitted", func() bool { return !d.busy.Peek() })
		mygo.RunOnMain(func() {
			requireDesktop(d.err.Peek() == "" && !d.active() && r.doc.Visible().Revision > snap.Revision, "inserting "+kind+": "+d.err.Peek())
		})
		r.capture(name+"-applied", r.win)
		r.actOn("undo", "")
		requireDesktop(store.Digest(r.doc.Visible().Doc) == store.Digest(snap.Doc), "undo of "+kind)
	} else {
		mygo.RunOnMain(d.dismiss)
	}
}
func (r desktopRun) authoring() {
	img, err := store.Resource("Blue.svg", "image/svg+xml", "example", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><rect width="80" height="40" fill="#1698fb"/></svg>`))
	checkDesktop(err)
	for _, kind := range strings.Fields("table equation code markdown chart image figure") {
		var extra O
		if kind == "image" || kind == "figure" {
			list := []O{img}
			if kind == "figure" {
				list = append(list, img)
			}
			extra = O{"assets": list}
		}
		r.form(kind, "author-"+kind, extra, true)
	}
	for _, kind := range strings.Fields("themeEditor pageSize masters fontsAndAssets briefEditor editRoutes eventsEditor compareEditor visualEditor deliver") {
		r.form(kind, "author-"+kind, nil, false)
	}
	r.example("flow")
	r.actOn("select", "part1")
	r.form("motionEditor", "motion-panel", nil, false)
	r.form("timeEditor", "timeline", nil, false)
	r.form("spaceMotion", "space", nil, false)
	r.form("semanticObject", "inspection", nil, false)
	r.form("motionAdvanced", "motion-detail", nil, false)
	r.actOn("material", "glass")
	r.capture("liquid-glass", r.win)
	log.Print("Authoring, asset previews, transaction and undo passed")
}

func (r desktopRun) document() {
	// Keep the process clipboard untouched, including if a test fails.
	var clip string
	mygo.RunOnMain(func() {
		readSlideClip = func() string { return clip }
		writeSlideClip = func(s string) error { clip = s; return nil }
	})
	r.open(store.NewPresentation())
	before := r.doc.Read().Plan
	r.actOn("page.add", "")
	r.actOn("page.copy", "")
	r.actOn("page.paste", "")
	r.actOn("page.section", "")
	check := func(n int) { requireDesktop(len(r.doc.Read().Book.Pages) == n, fmt.Sprintf("expected %d pages", n)) }
	check(4)
	r.capture("pages", r.win)
	mygo.RunOnMain(func() { r.editor.sort.Set(true) })
	r.capture("layouts", r.win)
	mygo.RunOnMain(func() { r.editor.sort.Set(false) })
	for range 3 {
		r.actOn("undo", "")
	}
	check(1)
	requireDesktop(r.doc.Read().Plan == before, "undo failed to restore the original book")
	doc, err := store.NewExample("geometry", "", "")
	checkDesktop(err)
	r.open(doc)
	r.actOn("page.select", "threshold")
	r.capture("report", r.win)
	r.example("flow")
	r.capture("editor", r.win)
	r.actOn("page.add", "")
	r.actOn("page.select", r.doc.Read().Book.Pages[0].ID())
	var text *inlineEdit
	var focused bool
	var other string
	snap := r.doc.Visible()
	mygo.RunOnMain(func() {
		other = snap.Book.Pages[1].SceneID()
		r.editor.editObject("part1")
		text = r.editor.text
		requireDesktop(text != nil, "missing inline editor")
		text.doc.SetText(stage.ParseText("Uncommitted native input", 24))
		text.doc.SetSelection(3, 9)
	})
	r.capture("preview", r.win)
	mygo.RunOnMain(func() { focused = text.element.Focused() })
	c := &captures{}
	defer c.close()
	meta, err := c.render(context.Background(), snap, 0, O{"scene_id": other, "width": 800})
	checkDesktop(err)
	requireDesktop(len(meta) > 0, "no preview returned")
	mygo.RunOnMain(func() {
		left, right := text.doc.Selection()
		requireDesktop(text == r.editor.text && text.element.Focused() == focused && left == 3 && right == 9 && r.doc.Visible().Revision == snap.Revision, "preview changed focus, text selection or revision")
		checkDesktop(r.editor.commitText())
		requireDesktop(r.editor.frame.ByID("part1").Text == "Uncommitted native input", "incomplete text commit")
	})
	path := filepath.Join(r.dir, fmt.Sprintf("smoke-edit-%d.dzs", time.Now().UnixNano()))
	checkDesktop(r.doc.SaveProject(context.Background(), path, store.SaveOptions{}))
	fresh, err := store.OpenProject(path, true)
	checkDesktop(err)
	requireDesktop(strings.Contains(jsonText(fresh.Doc), "Uncommitted native input") && fresh.Origin.ID() == r.doc.Read().DocumentID(), "native save lost text or document identity")
	r.capture("resize-dzs", r.win)
	log.Print("Page and section edits, undo, isolated preview, inline edit, save and reopen passed")
}
