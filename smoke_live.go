//go:build e2e

package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Use only a public, synthetic diagram. Exercise both browser surfaces, not
// just the leader, to catch key routing, notes, layout and rejoin failures.
func testExploration(h *host, until func(*mygo.Page, string)) {
	raw, err := os.ReadFile("examples/explore.deziro.json")
	if err != nil {
		log.Fatal(err)
	}
	d, err := store.Parse(raw)
	if err != nil {
		log.Fatal(err)
	}
	store.Find(d, "slides", "first")["note"] = "PRIVATE_LIVE_SENTINEL"
	store.Find(d, "scenes", "origin")["note"] = "PRIVATE_NESTED_SENTINEL"
	desk, err := store.New(d, "")
	if err != nil {
		log.Fatal(err)
	}
	s, makeWindow := smokeScreen(h, desk.Read(), false)
	defer mygo.RunOnMain(h.stopShow)
	a, b := s.audience.Page(), s.speaker.Page()
	eval := func(page *mygo.Page, js string) any {
		v, e := page.Eval(js)
		if e != nil {
			log.Fatal(e)
		}
		return v
	}
	key := func(page *mygo.Page, k string) {
		eval(page, fmt.Sprintf(`window.dispatchEvent(new KeyboardEvent("keydown",{key:%q}))`, k))
	}
	activate := func(page *mygo.Page, selector string) {
		until(page, fmt.Sprintf(`document.querySelector(%q)?.getAttribute("role")==="button"`, selector))
		eval(page, fmt.Sprintf(`document.querySelector(%q).dispatchEvent(new KeyboardEvent('keydown',{key:'Enter',bubbles:true}))`, selector))
	}
	until(a, `document.querySelector("#screen .frame")?.dataset.scene==="root"`)
	until(b, `document.querySelector("#notes")?.textContent.includes("PRIVATE_LIVE_SENTINEL")`)
	eval(a, `window.mygo.call("Bridge.Sync").then(s=>document.body.dataset.privacy=JSON.stringify(s).includes("PRIVATE_")?"fail":"ok")`)
	until(a, `document.body.dataset.privacy==="ok"`)
	activate(b, "#main [data-id=count]")
	until(a, `document.querySelector("#screen [data-id=number]")?.textContent?.includes("1")`)
	key(a, "ArrowRight")
	until(b, `document.querySelector("#main .frame")?.dataset.playback==="playing"`)
	time.Sleep(230 * time.Millisecond)
	activate(a, "#screen [data-id=tick1]")
	until(b, `document.querySelector("#notes")?.textContent.includes("PRIVATE_NESTED_SENTINEL")`)
	activate(b, "#main [data-id=middle]")
	until(a, `document.querySelector("#screen .frame")?.dataset.depth==="2"`)
	var ms float64
	mygo.RunOnMain(func() {
		stack := store.List(s.leader.Explore["stack"])
		if len(stack) != 2 {
			log.Fatal("return frames")
		}
		ms = store.Num(store.Obj(stack[0])["positionMs"], -1)
		if ms <= 0 || ms >= 1600 {
			log.Fatal("missing mid-step snapshot")
		}
	})
	key(b, "Escape")
	until(a, `document.querySelector("#screen .frame")?.dataset.depth==="1"`)
	key(a, "Escape")
	for _, window := range []*mygo.Page{a, b} {
		until(window, fmt.Sprintf(`(()=>{const f=document.querySelector(".frame");return f?.dataset.depth==="0" && f.dataset.playback==="paused" && Math.abs(+f.dataset.positionMs-%f)<.001 && f.querySelector("[data-id=number]")?.textContent.includes("1")})()`, ms))
	}
	key(b, "ArrowLeft")
	until(a, fmt.Sprintf(`+document.querySelector("#screen .frame").dataset.positionMs < %f`, ms))
	key(b, "ArrowRight")
	until(a, `document.querySelector("#screen .frame")?.dataset.playback==="playing"`)
	key(a, "2")
	key(a, "Enter")
	until(b, `document.querySelectorAll("#main .compare-cell").length===4`)
	until(a, `document.querySelectorAll("#screen .compare-cell").length===4`)
	eval(b, `(()=>{const el=document.querySelector("[data-live=phaseTrack]");el.value="580";el.dispatchEvent(new Event("input",{bubbles:true}))})()`)
	until(a, `document.querySelectorAll("#screen .compare-gap:not([hidden])").length===1`)
	activate(a, "#screen [data-view=view1] [data-id=dot]")
	until(b, `document.querySelectorAll("#main .linked-mark").length===3`)
	eval(b, `document.querySelector("[data-live=lockTrack]").click()`)
	until(a, `!!document.querySelector("[data-live=unlockTrack]")`)
	eval(a, `document.querySelector("[data-focus-view=view1]").click()`)
	until(b, `document.querySelectorAll("#main .compare-cell").length===1`)
	eval(b, `(()=>{const el=document.querySelector("[data-live=compareViews]");el.value="pair";el.dispatchEvent(new Event("change"))})()`)
	until(a, `document.querySelectorAll("#screen .compare-cell").length===2`)
	eval(b, `(()=>{const el=document.querySelector("[data-live=compareViews]");el.value="four";el.dispatchEvent(new Event("change"))})()`)
	until(a, `document.querySelectorAll("#screen .compare-cell").length===4`)
	const geom = `document.querySelector(".frame [data-view=view1] [data-id=dot]")?.style.transform`
	before := eval(a, geom)
	eval(b, `document.querySelector("#main [data-view=view1] [data-id=dot]").dispatchEvent(new KeyboardEvent("keydown",{altKey:true,key:"ArrowRight",bubbles:true}))`)
	until(a, fmt.Sprintf(`%s!==%q`, geom, before))
	after := eval(a, geom)
	mygo.RunOnMain(func() { s.speaker.Destroy(); s.speaker = makeWindow("speaker") })
	until(s.speaker.Page(), fmt.Sprintf(`document.querySelectorAll("#main .linked-mark").length===3 && document.querySelector("[data-live=phaseTrack]")?.value==="580" && !!document.querySelector("[data-live=unlockTrack]") && %s===%q`, geom, after))
	log.Printf("Native dual-window exploration, private notes, nested return at %.2f ms, stage tracking and reconnect passed", ms)
}
