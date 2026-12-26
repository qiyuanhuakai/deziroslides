//go:build e2e

package main

import (
	"bytes"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Exercise a real native composition window. Its control surface contains
// empty hit regions, so a DOM screenshot alone can't pass this smoke test.
func testAudienceStage(h *host, until func(*mygo.Page, string), dir string) {
	doc, err := store.NewExample("flow", "en", "")
	if err != nil {
		log.Fatal(err)
	}
	d, err := store.New(doc, "")
	if err != nil {
		log.Fatal(err)
	}
	r := d.Read()
	public, err := r.Playback(false)
	if err != nil {
		log.Fatal(err)
	}
	r.Plan = public
	sh := &show{leader: presenter.New(r, 0, false), public: public, stop: make(chan struct{}), start: time.Now(), release: func() {}}
	mygo.RunOnMain(func() {
		h.show = sh
		sh.createAudience("MyGo rendering check", "stageAuto")
		if sh.surface == nil {
			log.Fatalf("unexpected fallback: %+v", sh.selection)
		}
		if runtime.GOOS == "linux" {
			sh.audience.Show()
		}
	})
	defer mygo.RunOnMain(h.stopShow)
	go h.broadcast(sh)
	page := sh.audiencePage()
	until(page, `document.body.dataset.renderer==="mygo"&&document.querySelectorAll("#screen .atom").length>4`)
	until(page, `document.querySelector('#screen [data-id=part1]')?.textContent===""`)
	var delivered bool
	for i := 0; i < 90; i++ {
		mygo.RunOnMain(func() {
			if f := sh.surface.current; f != nil && len(f.Nodes) > 4 && f.ByID("part1") != nil && f.ByID("part1").Text == "Order" {
				delivered = true
			}
		})
		if delivered {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	if !delivered {
		log.Fatal("native frames were not delivered")
	}
	data, err := sh.audience.CapturePage()
	if err != nil {
		log.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		log.Fatal(err)
	}
	var blue int
	for y := 0; y < img.Bounds().Dy(); y += 6 {
		for x := 0; x < img.Bounds().Dx(); x += 6 {
			red, _, b, a := img.At(x, y).RGBA()
			if a > 32768 && b > red+10000 {
				blue++
			}
		}
	}
	if blue < 20 {
		log.Fatal("Native stage obscured by the input surface")
	}
	if err := os.WriteFile(filepath.Join(dir, "native-stage.png"), data, 0600); err != nil {
		log.Fatal(err)
	}
	_, err = page.Eval(`document.getElementById("screen").dispatchEvent(new MouseEvent("contextmenu",{bubbles:true,cancelable:true,clientX:250,clientY:300}))`)
	if err != nil {
		log.Fatal(err)
	}
	until(page, `document.querySelector(".playback-menu")?.childElementCount>0`)
	var menu bool
	for range 120 {
		mygo.RunOnMain(func() {
			for _, r := range sh.surface.windows {
				if r[3] > .15 {
					menu = true
				}
			}
		})
		if menu {
			break
		}
		time.Sleep(45 * time.Millisecond)
	}
	if !menu {
		log.Fatal("native menu hidden")
	}
	_, err = page.Eval(`document.dispatchEvent(new KeyboardEvent("keydown",{key:"Escape",bubbles:true}))`)
	if err != nil {
		log.Fatal(err)
	}
	until(page, `!document.querySelector(".playback-menu")`)
	_, err = page.Eval(`window.dispatchEvent(new KeyboardEvent("keydown",{key:"ArrowRight"}))`)
	if err != nil {
		log.Fatal(err)
	}
	until(page, `document.querySelector("#screen .frame")?.dataset.stepIndex==="1"`)
	mygo.RunOnMain(func() { sh.surface.lost = true; sh.emit() })
	until(page, `document.body.dataset.renderer==="web"&&document.querySelector("#screen [data-id=part1]")?.textContent==="Order"`)
	until(page, `document.querySelector("#screen .frame")?.dataset.playback==="idle"`)
	for i := 0; i < 90; i++ {
		restored := false
		mygo.RunOnMain(func() {
			restored = sh.frozen == nil && sh.selection.Backend == "web" && sh.leader.Step != nil && *sh.leader.Step == public.ID(1)
		})
		if restored {
			log.Print("native audience and fallback complete")
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	log.Fatal("native handoff did not resume at the same stop")
}
