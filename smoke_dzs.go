//go:build e2e

package main

import (
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Exercise the native WebView's resource transport, input flush, renderer,
// asynchronous commit, and the exact bytes that a second process will open.
func testNativeFile(h *host, dir string, wait, eval, snapshot func(string)) {
	check := func(e error) {
		if e != nil {
			log.Fatal(e)
		}
	}
	source, err := os.MkdirTemp(dir, "native-")
	check(err)
	file := filepath.Join(source, "尺寸 测试.dzs")
	defer os.Remove(source)
	defer os.Remove(file)
	d := store.NewPresentation()
	item, err := store.Resource("logo.png", "image/png", "logo", icon)
	check(err)
	d["assets"] = []any{item}
	scene := store.Obj(store.List(d["scenes"])[0])
	store.Obj(scene["base"])["elements"] = []any{
		O{"id": "headline", "type": "text", "x": 90, "y": 160, "w": 360, "h": 90, "content": "DeziroSlides", "style": O{"fontSize": 52, "fontWeight": 700}},
		O{"id": "badge", "type": "image", "x": 665, "y": 120, "w": 120, "h": 120, "assetId": item["id"]},
	}
	seed, err := store.New(d, "")
	check(err)
	check(seed.Save(file))
	project, err := store.OpenProject(file, false)
	check(err)
	mygo.RunOnMain(func() {
		h.prefs.NoPreviews = false
		// Keep the disposable test path out of the real recent files list.
		h.files.noHistory = true
		if !h.openEditor(project, false) {
			log.Fatal("cannot load native DZS")
		}
	})
	photo := `(()=>{const p=document.querySelector(".paper [data-id=badge] img");return !!p&&p.src.includes("/__dzs/")&&p.complete&&p.naturalWidth>0})()`
	wait(photo)
	// Exercise the same Moveable handles and WebView → Go bridge as a drag.
	// Native display scale and snap points differ across the runners.
	for _, id := range []string{"headline", "badge"} {
		before := h.doc.Read()
		mygo.RunOnMain(func() { h.selection = []string{id}; h.refresh() })
		wait(fmt.Sprintf(`!!document.querySelector(".hit[data-target='%s']") && !!document.querySelector(".moveable-control[data-direction=se]")`, id))
		wait(fmt.Sprintf(`(()=>{
			const grip = document.querySelector(".moveable-control[data-direction=se]").getBoundingClientRect()
			const rect = document.querySelector(".paper [data-id='%s']").getBoundingClientRect()
			return Math.abs(grip.left+grip.width/2-rect.right)<4 && Math.abs(grip.top+grip.height/2-rect.bottom)<4
		})()`, id))
		eval(`(()=>{
			const grip = document.querySelector(".moveable-control[data-direction=se]")
			const r = grip.getBoundingClientRect()
			const fire = (el, type, f)=>el.dispatchEvent(new MouseEvent(type,{
				view:window,bubbles:true,cancelable:true,button:0,buttons:type==="mouseup"?0:1,
				clientX:r.x+r.width/2+72*f,clientY:r.y+r.height/2+46*f
			}))
			fire(grip,"mousedown",0)
			for (let i=1;i<=8;i++) fire(document,"mousemove",i/8)
			fire(document,"mouseup",1)
		})()`)
		wait(fmt.Sprintf(`(()=>{
			const item = document.querySelector(".paper [data-id='%s']")
			return parseFloat(item.style.width)>%f && parseFloat(item.style.height)>%f
		})()`, id, store.Num(before.Base.Elements[id]["w"], 0)+10, store.Num(before.Base.Elements[id]["h"], 0)+10))
		for range 200 {
			if h.doc.Read().Revision != before.Revision {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		after := h.doc.Read()
		old, cur := before.Base.Elements[id], after.Base.Elements[id]
		n := func(o O, key string) float64 { return store.Num(o[key], 0) }
		if after.Revision != before.Revision+1 || n(cur, "w") <= n(old, "w")+10 || n(cur, "h") <= n(old, "h")+10 ||
			math.Abs(n(cur, "x")-n(old, "x")) > 2 || math.Abs(n(cur, "y")-n(old, "y")) > 2 {
			log.Fatalf("native resize gesture for %s did not preserve the opposite corner or commit one size change", id)
		}
		log.Printf("Native %s resized from %.1f x %.1f to %.1f x %.1f", id, n(old, "w"), n(old, "h"), n(cur, "w"), n(cur, "h"))
	}
	resized := h.doc.Read()
	wait(photo)
	wait(`!!document.querySelector(".hit[data-target=badge]") && !document.querySelector(".selection-tools input[type=color]")`)
	mygo.RunOnMain(func() { check(h.act("author", "editContent")) })
	wait(`!!document.querySelector(".editor-dialog[open] option[value=stretch]")`)
	eval(`(()=>{
		const fit = document.querySelector(".editor-dialog[open] option[value=stretch]").closest("select")
		fit.value = "stretch"
		fit.dispatchEvent(new Event("change", {bubbles:true}))
	})()`)
	wait(`document.querySelector(".editor-dialog option[value=stretch]").selected && !!document.querySelector(".editor-dialog footer .primary:enabled")`)
	eval(`document.querySelector(".editor-dialog footer .primary").click()`)
	wait(`!document.querySelector(".editor-dialog[open]")`)
	wait(photo)
	if r := h.doc.Read(); len(r.Base.Elements) != 2 || r.Base.Elements["badge"]["x-fit"] != "stretch" {
		log.Fatal("image inspector did not edit the selected image")
	}
	snapshot("resize-dzs.png")
	mygo.RunOnMain(func() { check(h.requestSave(false)) })
	for range 600 {
		var ready bool
		mygo.RunOnMain(func() { ready = h.files.pending == "" && h.files.cancel == nil && !h.doc.Read().Dirty })
		if ready {
			break
		}
		time.Sleep(80 * time.Millisecond)
	}
	if h.doc.Read().Dirty {
		log.Fatal("DZS save did not commit")
	}
	next, err := store.OpenProject(file, true)
	check(err)
	a := next.Origin.Container.Archive
	if len(a.Cover()) == 0 || len(a.Preview(dzs.ThumbPath("slides/00000001.msgpack"))) == 0 {
		log.Fatal("DZS preview missing")
	}
	if len(next.Base.Elements) != 2 || next.Base.Elements["badge"]["x-fit"] != "stretch" {
		log.Fatal("image fit was not saved")
	}
	for _, id := range []string{"headline", "badge"} {
		for _, key := range []string{"x", "y", "w", "h"} {
			if next.Base.Elements[id][key] != resized.Base.Elements[id][key] {
				log.Fatal("size or position lost after saving", id, key)
			}
		}
	}
	mygo.RunOnMain(func() {
		if !h.openEditor(next, false) {
			log.Fatal("cannot reopen DZS")
		}
	})
	wait(photo)
	log.Print("Native DZS image transport, resize, save and reopen with WebP cover passed")
}
