//go:build e2e

package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Exercise the native WebView's resource transport, input flush, renderer,
// asynchronous commit, and the exact bytes that a second process will open.
func testNativeFile(h *host, dir string, wait func(string), snapshot func(string)) {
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
	mygo.RunOnMain(func() {
		h.selection = []string{"headline", "badge"}
		check(h.act("patch", fmt.Sprintf(`{"revision":%d,"patches":{"headline":{"w":478,"h":156},"badge":{"w":309,"h":268}},"lock":true}`, h.doc.Read().Revision)))
	})
	wait(`document.querySelector(".paper [data-id=badge]")?.style.width==="309px" && document.querySelector(".paper [data-id=headline]")?.style.height==="156px"`)
	wait(photo)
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
	if len(a.Cover()) == 0 || len(a.Preview(dzs.ThumbPath("slides/00000001.msgpack"))) == 0 || next.Base.Elements["badge"]["w"] != float64(309) || next.Base.Elements["headline"]["h"] != float64(156) {
		log.Fatal("DZS saved incorrect sizes or previews")
	}
	mygo.RunOnMain(func() {
		if !h.openEditor(next, false) {
			log.Fatal("cannot reopen DZS")
		}
	})
	wait(photo)
	log.Print("Native DZS image transport, resize, save and reopen with WebP cover passed")
}
