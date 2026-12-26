//go:build e2e

package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Drive the real editor with synthetic, in-memory examples. The CI process
// uses an isolated config directory for proposal files.
func testAuthoring(h *host, wait, eval func(string), run func(string, string), snapshot func(string)) {
	check := func(e error) {
		if e != nil {
			log.Fatal(e)
		}
	}
	language := "zh"
	if os.Getenv("SLIDES_SMOKE_LANGUAGE") == "en" {
		language = "en"
	}
	d, e := store.NewExample("flow", language, "")
	check(e)
	plan, e := store.Compile(d)
	check(e)
	sid := store.Str(store.Obj(store.List(d["scenes"])[0])["id"])
	mygo.RunOnMain(func() {
		h.prefs.Language = language
		h.prefs.Material = "flat"
		h.prefs.Dark = false
		if !h.openEditor(&store.Project{Plan: plan}, false) {
			log.Fatal("opening flow")
		}
	})
	wait(`!!document.querySelector(".paper [data-id=part1]")&&!!document.querySelector(".structure-tabs")`)
	start := h.doc.Read()
	click := func(css string) {
		wait(fmt.Sprintf(`!!document.querySelector(%q)`, css))
		eval(fmt.Sprintf(`document.querySelector(%q).click()`, css))
	}
	open := func(kind string) {
		log.Print("Opening ", kind)
		run("author", kind)
		wait(`!!document.querySelector(".editor-dialog[open] .dialog-body")`)
	}
	close := func() {
		click(".editor-dialog[open] header button")
		wait(`!document.querySelector(".editor-dialog[open]")`)
	}
	accept := func() {
		click(".editor-dialog[open] footer .primary:enabled")
		wait(`!document.querySelector(".editor-dialog[open]")`)
	}
	pick := func(key string) {
		expr := fmt.Sprintf(`document.querySelector('.editor-dialog option[value="%s"]')`, key)
		wait("!!" + expr)
		eval(fmt.Sprintf(`(()=>{let s=%s.closest('select');s.value=%q;s.dispatchEvent(new Event("change",{bubbles:true}))})()`, expr, key))
	}
	snap := func(key string) { time.Sleep(210 * time.Millisecond); snapshot("author-" + key + ".png") }
	undo := func() {
		run("undo", "")
		if h.doc.Read().Plan != start.Plan {
			log.Fatal("authoring undo did not restore the exact document")
		}
		wait(`!!document.querySelector(".paper [data-id=part1]")`)
	}
	click(".structure-tabs button:nth-child(2)")
	wait(`document.querySelectorAll(".structure-row").length>4`)
	click(".structure-row")
	wait(`!!document.querySelector('.structure-row[aria-pressed=true]')`)
	snap("semantic")
	click(".structure-tabs button:nth-child(3)")
	wait(`!!document.querySelector(".structure-focus")`)
	snap("graph")
	click(".structure-tabs button:first-child")
	run("select", "title")
	open("componentEditor")
	wait(`!!document.querySelector(".sem-param input[type=text]")`)
	eval(`(()=>{const input=document.querySelector(".sem-param input[type=text]");Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(input,'Updated by the author'); input.dispatchEvent(new Event('input',{bubbles:true}))})()`)
	wait(`document.querySelector(".preview-field")?.textContent.includes("Updated by the author")===true`)
	snap("parameters")
	accept()
	wait(`document.querySelector(".paper [data-id=title]")?.textContent==="Updated by the author"`)
	undo()
	log.Print("Native semantic navigation, parameter preview, apply and undo passed")
	run("select", "part1")
	open("componentEditor")
	pick("memberLayoutTool")
	click(".entry-select .tool:first-child")
	wait(`document.querySelector(".entry-select select")?.options.length===2`)
	click(".entry-select .tool:first-child")
	wait(`document.querySelector(".entry-select select")?.options.length===3`)
	snap("layout")
	accept()
	if len(store.List(h.doc.Read().Book.Get("scenes", sid)["relations"])) != len(store.List(start.Book.Get("scenes", sid)["relations"]))+2 {
		log.Fatal("missing member relations")
	}
	undo()
	for _, kind := range []string{"semanticObject", "relationEditor", "guardEditor", "controlEditor", "briefEditor", "beatEditor", "visualEditor"} {
		open(kind)
		if kind == "visualEditor" {
			click(".visual-work button.primary")
			wait(`!!document.querySelector(".visual-work .sem-switch")`)
		}
		snap(kind)
		close()
		if h.doc.Read().Plan != start.Plan {
			log.Fatalf("opening %s changed the document", kind)
		}
	}
	log.Print("Native members, semantic tools, interactive controls and diagnostics passed")
	mygo.RunOnMain(func() {
		h.prefs.Language = "en"
		h.prefs.Material = "glass"
		h.prefs.Dark = true
		h.win.SetVibrancy(h.prefs.Vibrancy())
		h.refresh()
	})
	wait(`document.querySelector(".structure-tabs")?.textContent.includes("Pages")===true`)
	click(".structure-tabs button:nth-child(2)")
	wait(`document.querySelectorAll(".structure-row").length>4`)
	snap("english")
	click(".structure-tabs button:first-child")
	open("componentEditor")
	pick("paramExample")
	for _, key := range []string{"comparison", "matrix", "camera", "curve", "summary", "flow"} {
		pick(key)
		wait(`!!document.querySelector(".editor-dialog footer .primary:enabled")&&!!document.querySelector(".editor-dialog .preview-field .atom")`)
		if key == "curve" || key == "matrix" {
			snap(key)
		}
	}
	accept()
	wait(`document.querySelectorAll(".slide-list .page").length===2`)
	undo()
	wait(`document.querySelectorAll(".slide-list .page").length===1`)
	log.Print("Native six examples, insertion and exact undo passed")
	groups := []store.ChangeGroup{}
	for i, id := range []string{"part1", "part2"} {
		groups = append(groups, store.ChangeGroup{ID: id, Title: []string{"Name the first step", "Name the second step"}[i], Operations: []any{O{"type": "update_base_element", "scene_id": sid, "element_id": id, "patch": O{"text": []string{"Place order", "Sort parcels"}[i]}}}})
	}
	p, _, err := store.PrepareProposal(h.doc.Read(), store.Task{Mode: "proposal", Reason: "Clarify the order"}, groups)
	check(err)
	cache := store.LocalReviews()
	check(cache.Save(context.Background(), p))
	open("proposalEditor")
	wait(`document.querySelectorAll(".review-pair .preview-card").length===2&&!!document.querySelector(".editor-dialog footer .primary:enabled")`)
	snap("review")
	click(".editor-dialog .sem-options label:nth-child(2) input")
	wait(`document.querySelectorAll(".editor-dialog .sem-options input:checked").length===1&&!!document.querySelector(".editor-dialog footer .primary:enabled")`)
	snap("partial")
	accept()
	wait(`document.querySelector(".paper [data-id=part1]")?.textContent==="Place order"&&document.querySelector(".paper [data-id=part2]")?.textContent!=="Sort parcels"`)
	pending, err := cache.Load(h.doc.Read().DocumentID(), p.ID)
	check(err)
	if len(pending.Groups) != 1 || pending.Groups[0].ID != "part2" {
		log.Fatal("incorrect remaining proposal")
	}
	check(cache.Remove(pending))
	undo()
	log.Print("Native side-by-side review, partial acceptance and undo passed")
}
