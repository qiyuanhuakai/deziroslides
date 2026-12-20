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
