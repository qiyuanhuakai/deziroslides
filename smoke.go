//go:build e2e

package main

import (
	"bytes"
	"github.com/egoist/mygo"
	"image"
	"image/draw"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"time"
)

func init() {
	ready = append(ready, func(h *host) {
		dir := os.Getenv("SLIDES_SMOKE")
		if dir == "" {
			return
		}
		v := h.shell.Web.Peek()
		v.Page().OnDidFailLoad(func(err *mygo.LoadError) { log.Printf("load failed: %v", err) })
		go func() {
			defer mygo.App.Quit()
			wait := func(code string) {
				for range 150 {
					ok, _ := v.Page().Eval(code)
					if ok == true {
						return
					}
					time.Sleep(120 * time.Millisecond)
				}
				status, err := v.Page().Eval(`[document.readyState, location.href, typeof window.mygo, document.documentElement.outerHTML.slice(0,900),performance.getEntriesByType("resource").map(r=>r.name),navigator.userAgent]`)
				log.Fatalf("WebView check timed out: %s, page=%v, error=%v", code, status, err)
			}
			run := func(k, val string) {
				mygo.RunOnMain(func() {
					if e := h.act(k, val); e != nil {
						log.Fatal(e)
					}
				})
			}
			wait("!!document.querySelector('.atom')")
			run("seek", "1")
			run("select", "B")
			wait(`document.querySelector('[data-id="slot0"]')?.textContent==="B" && !!document.querySelector('.moveable-control')`)
			time.Sleep(450 * time.Millisecond)
			// Capture both native composition surfaces. MyGo's native content readback
			// has a hole where WebView2 supplies the child surface.
			capture := func(f func() ([]byte, error)) image.Image {
				data, e := f()
				if e != nil {
					log.Fatal(e)
				}
				img, e := png.Decode(bytes.NewReader(data))
				if e != nil {
					log.Fatal(e)
				}
				return img
			}
			web, chrome := capture(v.CapturePage), capture(h.win.CapturePage)
			out := image.NewRGBA(chrome.Bounds())
			draw.Draw(out, out.Bounds(), chrome, image.Point{}, draw.Src)
			mygo.RunOnMain(func() {
				r := h.shell.Surface.Bounds()
				scale := float64(web.Bounds().Dx()) / float64(r.W)
				xy := image.Pt(int(math.Round(float64(r.X)*scale)), int(math.Round(float64(r.Y)*scale)))
				draw.Draw(out, web.Bounds().Add(xy), web, image.Point{}, draw.Src)
			})
			file, err := os.Create(filepath.Join(dir, "editor.png"))
			if err != nil {
				log.Fatal(err)
			}
			if err = png.Encode(file, out); err != nil {
				log.Fatal(err)
			}
			file.Close()
			run("add", "")
			run("text", "")
			run("undo", "")
			run("undo", "")
			if h.doc.Read().Dirty {
				log.Fatal("undo did not restore")
			}
			log.Print("smoke complete")
		}()
	})
}
