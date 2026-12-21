//go:build e2e

package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"reflect"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Append synthetic pages in memory, exercise the same actions as the editor,
// then check that undo returns to the exact starting snapshot.
func testBook(h *host, until func(*mygo.Page, string)) {
	check := func(err error) {
		if err != nil {
			log.Fatal(err)
		}
	}
	raw, err := os.ReadFile("scripts/testdata/book.json")
	check(err)
	var f struct{ Initial, Edits, Order []any }
	check(json.Unmarshal(raw, &f))
	page := h.shell.Web.Peek().Page()
	run := func(k string, value any) {
		v, ok := value.(string)
		if !ok {
			j, e := json.Marshal(value)
			check(e)
			v = string(j)
		}
		mygo.RunOnMain(func() { check(h.act(k, v)) })
	}
	apply := func(id string, commands []any) {
		run("page.commands", O{"focus": id, "revision": h.doc.Read().Revision, "commands": commands})
	}
	base := h.doc.Read()
	var slide, route string
	mygo.RunOnMain(func() { slide, route = h.slideID, h.routeID })
	apply("qaLayout", f.Initial)
	triples := h.doc.Read()
	wait := func(js string) { until(page, js) }
	wait(`document.querySelector('.slide-list .page.active')?.ariaLabel?.endsWith("QA Layout") && !!document.querySelector(".paper .atom")`)
	// A wheel notch on a fitted slide selects the next page through the
	// actual bridge. Neither navigation nor its reverse should edit the book.
	scroll := func(delta int) {
		_, err := page.Eval(fmt.Sprintf(`document.querySelector(".workspace").dispatchEvent(new WheelEvent("wheel", {bubbles:true,cancelable:true,deltaY:%d}))`, delta))
		check(err)
	}
	scroll(120)
	wait(`document.querySelector('.slide-list .page.active')?.ariaLabel?.endsWith("QA North") && !!document.querySelector(".paper [data-id=plot]")`)
	scroll(-120)
	wait(`document.querySelector('.slide-list .page.active')?.ariaLabel?.endsWith("QA Layout") && !!document.querySelector(".paper .atom")`)
	if h.doc.Read().Revision != triples.Revision {
		log.Fatal("scrolling changed the document")
	}
	log.Print("Native wheel page selection and return passed")
	run("page.layout", "compare")
	var unplaced []string
	mygo.RunOnMain(func() {
		unplaced = h.shell.Model.Peek().Unplaced
	})
	if len(unplaced) != 2 {
		log.Fatal("missing layout recovery actions")
	}
	for _, id := range unplaced {
		if h.doc.Read().Book.Scenes["qaSceneLayout"].Base.Elements[id]["visible"] != false {
			log.Fatal("unplaced object was not preserved")
		}
	}
	run("undo", "")
	if h.doc.Read().Plan != triples.Plan {
		log.Fatal("layout not restored in one undo")
	}
	run("page.select", "qaSouth")
	wait(`document.querySelector(".paper [data-id=sheet]")?.textContent.includes("8") && document.querySelector(".paper [data-id=ref]")?.textContent==="Plot 1"`)
	func() {
		defer isolatedClipboard()()
		click := func(selector string) {
			_, err := page.Eval(fmt.Sprintf("document.querySelector(%q).click()", selector))
			check(err)
		}
		for _, op := range []string{"page.duplicate", "page.paste", "page.continue"} {
			if op == "page.paste" {
				run("page.copy", O{"ids": []any{"qaSouth"}})
			}
			run(op, O{"ids": []any{"qaSouth"}})
			wait(`document.querySelector(".copy-associations input")?.checked && document.querySelector(".copy-associations")?.textContent.includes("QA North")`)
			if h.doc.Read().Plan != triples.Plan {
				log.Fatal("copied before reference review")
			}
			if op == "page.paste" {
				click(".copy-associations input")
				wait(`document.querySelector(".copy-associations input")?.checked===false`)
			}
			click(".editor-dialog[open] footer .primary")
			wait(`!document.querySelector(".editor-dialog[open]")`)
			copied := h.doc.Read()
			south, _ := copied.Book.Page("qaSouth")
			if len(copied.Book.Pages) != len(triples.Book.Pages)+1 {
				log.Fatal("reference review did not insert one page")
			}
			after := copied.Book.Pages[south.Number]
			newRef := store.Definition(copied.Book.Get("scenes", after.SceneID()), "ref")
			if op == "page.paste" {
				if newRef["type"] != "text" || newRef["content"] != "Plot 1" {
					log.Fatal("detached number changed")
				}
			} else if newRef["type"] != "reference" || store.Obj(newRef["referenceKey"])["sceneId"] != "qaSceneNorth" {
				log.Fatal("lost external reference")
			}
			source := store.Definition(copied.Book.Get("scenes", south.SceneID()), "ref")
			if op == "page.continue" && (source["continuityId"] == nil || newRef["continuityId"] != source["continuityId"]) {
				log.Fatal("missing continuity")
			}
			run("undo", "")
			if h.doc.Read().Plan != triples.Plan {
				log.Fatal("could not undo a confirmed copy")
			}
			run("page.select", "qaSouth")
		}
		log.Print("Native reference choices, duplicate, paste, continuation and undo passed")
	}()
	apply("qaSouth", f.Edits)
	wait(`document.querySelector(".paper [data-id=sheet]")?.textContent.includes("23") && document.querySelector(".paper [data-id=label]")?.style.fontFamily.includes("monospace")`)
	g := h.doc.Read().Book.Scenes["qaSceneSouth"].Base.Elements
	local, heading := store.Obj(g["local"]["style"]), store.Obj(g["label"]["style"])
	if local["fontFamily"] != "serif" || local["color"] != "#336699" || heading["fontFamily"] != "monospace" || heading["color"] != "#146850" {
		log.Fatal("local or inherited text styles")
	}
	for _, id := range []string{"plot", "sheet"} {
		rows := store.List(store.Obj(g[id]["x-dataset"])["rows"])
		if len(rows) != 2 || store.Num(store.Obj(store.Obj(rows[0])["values"])["y"], 0) != 23 {
			log.Fatal("stale dataset on ", id)
		}
	}
	func() {
		defer isolatedClipboard()()
		before := h.doc.Read()
		run("selection", `["plot","sheet"]`)
		run("copy", "")
		run("page.select", "qaLayout")
		run("paste", "")
		wait(`document.querySelector(".paper")?.textContent.includes("23")&&!!document.querySelector(".moveable-control")`)
		pasted := h.doc.Read()
		if len(store.List(pasted.Doc["datasets"])) != len(store.List(before.Doc["datasets"])) {
			log.Fatal("same-document paste duplicated data")
		}
		var copied []string
		mygo.RunOnMain(func() { copied = h.selection })
		if len(copied) != 2 {
			log.Fatal("pasted selection")
		}
		for i, kind := range []string{"chart", "table"} {
			o := store.Definition(pasted.Book.Get("scenes", "qaSceneLayout"), copied[i])
			if o["type"] != kind || o["datasetId"] != "qaData" {
				log.Fatal("pasted object is not editable")
			}
		}
		_, e := page.Eval(`window.dispatchEvent(new KeyboardEvent("keydown",{key:"x",ctrlKey:true,bubbles:true,cancelable:true}))`)
		check(e)
		wait(`!document.querySelector(".paper")?.textContent.includes("23")`)
		run("undo", "")
		if h.doc.Read().Plan != pasted.Plan {
			log.Fatal("cut undo")
		}
		run("undo", "")
		if h.doc.Read().Plan != before.Plan {
			log.Fatal("paste undo")
		}
		run("page.select", "qaSouth")
		wait(`document.querySelector(".paper [data-id=sheet]")?.textContent.includes("23")`)
		log.Print("Native structured object copy, selection, cut and single undo passed")
	}()
	run("page.move", O{"ids": []any{"qaSouth"}, "section": "qaSection", "after": "qaLayout"})
	run("page.edit", O{"id": "qaLayout", "patch": O{"hidden": true}})
	apply("qaSouth", f.Order[2:])
	run("page.route", "qaShort")
	wait(`document.querySelector('.slide-list .page')?.classList.contains('hidden-page') && document.querySelector('.page.active .thumbnail [data-id=ref]')?.textContent==="Plot 2" && document.querySelector('.paper [data-id=ref]')?.textContent==="Plot 2"`)
	run("page.select", "qaAgenda")
	wait(`(()=>{const s=document.querySelector('.paper [data-id=contents]')?.textContent;return !!s&&!s.includes("QA Layout")&&s.includes("QA South")&&s.indexOf("QA South")<s.indexOf("QA North")})()`)
	short := h.doc.Read()
	short.Plan, err = short.Route("qaShort", false)
	check(err)
	var ids []string
	for _, stop := range short.Stops {
		ids = append(ids, stop.SlideID)
	}
	if !reflect.DeepEqual(ids, []string{"qaNorth", "qaSouth", "qaAgenda"}) {
		log.Fatal("bad short route")
	}
	func() {
		s, _ := smokeScreen(h, short, false)
		defer mygo.RunOnMain(h.stopShow)
		for i, label := range []string{"Sample North", "Sample South", "QA South"} {
			if i > 0 {
				_, err = s.speaker.Page().Eval(`window.dispatchEvent(new KeyboardEvent("keydown",{key:"ArrowRight"}))`)
				check(err)
			}
			until(s.audience.Page(), fmt.Sprintf(`document.querySelector('#screen .frame')?.textContent.includes(%q)`, label))
			until(s.speaker.Page(), fmt.Sprintf(`document.querySelector('#main .frame')?.textContent.includes(%q)`, label))
		}
	}()
	run("page.route", route)
	for range 5 {
		run("undo", "")
	}
	run("page.select", slide)
	wait(fmt.Sprintf(`document.querySelectorAll('.slide-list .page').length===%d`, len(base.Book.Pages)))
	if h.doc.Read().Plan != base.Plan || h.doc.Read().Dirty != base.Dirty {
		log.Fatal("undo did not restore book")
	}
	log.Print("Native book layout, inheritance, references, previews, short route and undo passed")
}

// Exercise the real key routing and transactions without using the user's
// clipboard. The injected transport also covers failed clipboard writes.
func testChapters(h *host, until func(*mygo.Page, string), snapshot func(string)) {
	p := h.shell.Web.Peek().Page()
	base := h.doc.Read()
	wait := func(s string) { until(p, s) }
	exec := func(js string) {
		if _, e := p.Eval(js); e != nil {
			log.Fatal(e)
		}
	}
	count := func(n int) {
		wait(fmt.Sprintf(`document.querySelectorAll(".slide-list .section-heading").length===%d`, n))
	}
	act := func(k string) {
		mygo.RunOnMain(func() {
			if err := h.act(k, ""); err != nil {
				log.Fatal(err)
			}
		})
	}
	defer isolatedClipboard()()
	key := func(k string) {
		exec(fmt.Sprintf(`document.querySelector(".slide-list").dispatchEvent(new KeyboardEvent("keydown",{key:%q,ctrlKey:true,bubbles:true,cancelable:true}))`, k))
	}
	selectPair := func() {
		exec(`document.querySelectorAll(".section-heading")[1].click()`)
		wait(`document.querySelectorAll(".section-heading.picked").length===1`)
		exec(`document.querySelectorAll(".section-heading")[2].dispatchEvent(new MouseEvent("click",{shiftKey:true,bubbles:true}))`)
		wait(`document.querySelectorAll(".section-heading.picked").length===2 && !!document.querySelector(".picked-count")`)
	}
	act("page.section")
	count(2)
	act("page.section")
	count(3)
	original := h.doc.Read()
	selectPair()
	exec(`document.querySelectorAll(".section-heading .nav-more button")[1].click()`)
	wait(`(()=>{const m=document.querySelector(".page-menu");if(!m)return false;const r=m.getBoundingClientRect();return r.left>=0&&r.top>=0&&r.right<=innerWidth&&r.bottom<=innerHeight&&m.querySelectorAll("button:enabled").length>=9})()`)
	snapshot("chapters.png")
	wait(`(()=>{const m=document.querySelector(".page-menu"),r=m?.getBoundingClientRect(),last=m?.lastElementChild?.getBoundingClientRect();return !!last&&r.bottom<=innerHeight&&r.right<=innerWidth&&last.bottom<=innerHeight&&last.top>=0})()`)
	exec(`document.querySelector(".page-menu button:enabled").dispatchEvent(new KeyboardEvent("keydown",{key:"End",bubbles:true}))`)
	wait(`document.activeElement?.dataset.op==="sectionDelete"`)
	exec(`document.querySelector(".slide-list").dispatchEvent(new KeyboardEvent("keydown",{key:"Escape",bubbles:true}))`)
	wait(`!document.querySelector(".page-menu,.section-heading.picked")`)
	selectPair()
	key("d")
	count(5)
	act("undo")
	count(3)
	if h.doc.Read().Plan != original.Plan {
		log.Fatal("group duplicate was not atomic")
	}
	// Move both sections ahead of the first using the browser's drag payload.
	selectPair()
	exec(`(()=>{
    const nodes=document.querySelectorAll(".section-heading")
    const dataTransfer=new DataTransfer()
    for(const [target,type] of [[nodes[1],"dragstart"],[nodes[0],"dragover"],[nodes[0],"drop"],[nodes[1],"dragend"]])
      target.dispatchEvent(new DragEvent(type,{bubbles:true,cancelable:true,dataTransfer,clientY:0}))
 })()`)
	wait(`document.querySelectorAll(".slide-list .page")[2]?.querySelector("small")?.textContent==="5"`)
	act("undo")
	wait(`document.querySelectorAll(".slide-list .page")[0]?.querySelector("small")?.textContent==="5"`)
	selectPair()
	key("x")
	count(1)
	key("v")
	count(3)
	if len(h.doc.Read().Book.Pages) != 3 {
		log.Fatal("page count after chapter paste")
	}
	act("undo")
	count(1)
	act("undo")
	count(3)
	if h.doc.Read().Plan != original.Plan {
		log.Fatal("clipboard undo")
	}
	mygo.RunOnMain(func() {
		writeSlideClip = func(string) error { return fmt.Errorf("test write failed") }
		if h.act("page.cut", "") == nil || h.doc.Read().Plan != original.Plan {
			log.Fatal("cut after failed clipboard write")
		}
	})
	act("undo")
	count(2)
	act("undo")
	count(1)
	if h.doc.Read().Plan != base.Plan {
		log.Fatal("chapter undo")
	}
	log.Print("Native multi-section selection, menu bounds, drag, clipboard, duplicate and undo passed")
}

func isolatedClipboard() func() {
	savedWrite, savedRead := writeSlideClip, readSlideClip
	var clip string
	mygo.RunOnMain(func() {
		readSlideClip = func() string { return clip }
		writeSlideClip = func(s string) error { clip = s; return nil }
	})
	return func() { mygo.RunOnMain(func() { writeSlideClip, readSlideClip = savedWrite, savedRead }) }

}
