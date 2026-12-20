//go:build e2e

package main

import (
	"bytes"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"image"
	"image/draw"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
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
			until := func(page *mygo.Page, code string) {
				for range 150 {
					ok, _ := page.Eval(code)
					if ok == true {
						return
					}
					time.Sleep(120 * time.Millisecond)
				}
				status, err := page.Eval(`[document.readyState, location.href, typeof window.mygo, navigator.userAgent,
					innerWidth, innerHeight, document.visibilityState,
					document.querySelector(".editor-dialog .problem")?.textContent,
					document.querySelector(".editor-dialog[open]")?.getAttribute("aria-label"),
					document.querySelector(".slide-list .page[aria-current]")?.textContent,
					[...document.querySelectorAll(".paper .atom")].map(x=>x.dataset.kind||x.querySelector("[data-kind]")?.dataset.kind||x.dataset.id).slice(0,8),
					...["#main", "#next", "#next .frame", "#next [data-id=slot0]"].map(selector => {
						const element = document.querySelector(selector);
						if (!element) return selector + " missing";
						const {x, y, width, height} = element.getBoundingClientRect();
						return [selector, x, y, width, height, element.style.transform, element.textContent.slice(0, 12)];
					})]`)
				log.Fatalf("WebView check timed out: %s, page=%v, error=%v", code, status, err)
			}
			wait := func(code string) { until(v.Page(), code) }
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
			snapshot := func(name string) {
				// Hidden WebView2 hosts can defer a resize until the native frame
				// is painted. Let the embedded surface adopt those bounds first.
				chrome := capture(h.win.CapturePage)
				var size string
				mygo.RunOnMain(func() {
					r := h.shell.Surface.Bounds()
					size = fmt.Sprintf("Math.abs(innerWidth-%f)<3 && Math.abs(innerHeight-%f)<3", r.W, r.H)
				})
				wait(size)
				web := capture(v.CapturePage)
				out := image.NewRGBA(chrome.Bounds())
				draw.Draw(out, out.Bounds(), chrome, image.Point{}, draw.Src)
				mygo.RunOnMain(func() {
					r := h.shell.Surface.Bounds()
					scale := float64(web.Bounds().Dx()) / float64(r.W)
					xy := image.Pt(int(math.Round(float64(r.X)*scale)), int(math.Round(float64(r.Y)*scale)))
					draw.Draw(out, web.Bounds().Add(xy), web, image.Point{}, draw.Src)
				})
				file, err := os.Create(filepath.Join(dir, name))
				if err != nil {
					log.Fatal(err)
				}
				if err = png.Encode(file, out); err != nil {
					log.Fatal(err)
				}
				file.Close()
			}
			snapshot("editor.png")
			eval := func(js string) {
				if _, err := v.Page().Eval(js); err != nil {
					log.Fatal(err)
				}
			}
			accept := func() {
				wait(`!!document.querySelector(".editor-dialog[open] footer .primary:enabled")`)
				eval(`document.querySelector(".editor-dialog footer .primary").click()`)
				wait(`!document.querySelector(".editor-dialog[open]")`)
			}

			run("author", "timeEditor")
			wait(`document.querySelectorAll(".track-list button").length===8 && document.querySelector(".playhead")?.max==="730"`)
			eval(`document.querySelector(".track-list button").click()`)
			wait(`document.querySelector(".playhead").value==="275"`)
			eval(`(() => {
				const el=document.querySelectorAll(".timeline-grid input[type=number]")[1];
				Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value").set.call(el,900);
				el.dispatchEvent(new Event("input",{bubbles:true}));
			})()`)
			wait(`document.querySelector(".playhead").max==="900"`)
			snapshot("timeline.png")
			wait(`document.querySelector(".timeline-grid .preview-card").clientHeight>=120 && document.querySelector(".track-list b").clientWidth>100 && document.querySelector(".playhead").getBoundingClientRect().bottom<=document.querySelector(".editor-dialog footer").getBoundingClientRect().top`)
			eval(`document.querySelectorAll(".playback-buttons button")[1].click()`)
			wait(`document.querySelector(".playhead").value==="0"`)
			eval(`document.querySelectorAll(".playback-buttons button")[2].click()`)
			wait(`document.querySelector(".playhead").value==="900"`)
			if h.doc.Read().Dirty {
				log.Fatal("preview wrote to document")
			}
			accept()
			if h.doc.Read().Steps[0].Duration != 900 {
				log.Fatal("step timing not committed")
			}
			run("undo", "")
			if h.doc.Read().Dirty || h.doc.Read().Steps[0].Duration != 730 {
				log.Fatal("step timing undo failed")
			}
			run("seek", "1")
			run("select", "B")
			log.Print("Native timeline editing, scrubbing, reverse playback and undo passed")
			run("selection", `["B","C"]`)
			run("author", "spaceMotion")
			wait(`document.querySelectorAll(".space-targets input:checked").length===2 && document.querySelector(".playhead")?.max==="720"`)
			snapshot("space.png")
			accept()
			if r := h.doc.Read(); len(r.Steps) != 6 || r.At(2).S.Elements["B"]["z"] != 0. || r.At(2).S.Elements["C"]["z"] != 96. {
				log.Fatal("spatial movement")
			}
			run("author", "spaceMotion")
			wait(`!!document.querySelector(".editor-dialog option[value=assemble]")`)
			eval(`(() => { const o=document.querySelector(".editor-dialog option[value=assemble]").parentElement;o.value="assemble";o.dispatchEvent(new Event("change",{bubbles:true})); })()`)
			wait(`!document.querySelector(".space-targets") && !!document.querySelector(".playhead")`)
			accept()
			if r := h.doc.Read(); len(r.Steps) != 7 || r.At(3).S.Elements["B"]["z"] != 0. || r.At(3).S.Elements["C"]["z"] != 0. {
				log.Fatal("spatial assembly")
			}
			run("undo", "")
			run("undo", "")
			run("seek", "0")
			run("select", "B")
			run("author", "spacePlanes")
			wait(`!!document.querySelector(".space-targets input:checked")`)
			accept()
			if r := h.doc.Read(); r.Base.Elements["B"]["parentId"] == nil {
				log.Fatal("plane membership")
			}
			run("undo", "")
			if h.doc.Read().Dirty {
				log.Fatal("spatial undo")
			}
			spatialStep := func(action string) {
				run("author", "spaceMotion")
				wait(fmt.Sprintf(`!!document.querySelector(".editor-dialog option[value=%s]")`, action))
				eval(fmt.Sprintf(`(() => { const o=document.querySelector(".editor-dialog option[value=%s]").parentElement;o.value="%s";o.dispatchEvent(new Event("change",{bubbles:true})); })()`, action, action))
				wait(`!!document.querySelector(".playhead")`)
				accept()
			}
			run("seek", "1")
			run("select", "B")
			origin := h.doc.Read().At(1).S.Camera
			spatialStep("focus")
			if s := h.doc.Read().At(2).S; s.Camera["zoom"].(float64) <= 1 {
				log.Fatal("focus should magnify a single small shape")
			}
			spatialStep("restoreCamera")
			for k, v := range origin {
				if h.doc.Read().At(3).S.Camera[k] != v {
					log.Fatal("camera restore mismatch ", k)
				}
			}
			run("undo", "")
			run("undo", "")
			for _, action := range []string{"orbit", "stack", "peel", "flip"} {
				run("seek", "1")
				run("selection", `["B","C"]`)
				spatialStep(action)
				r := h.doc.Read()
				s := r.At(2).S
				if len(r.Steps) != 6 || action == "orbit" && s.Camera["tiltX"] != 16. || action == "flip" && s.Elements["B"]["rotateY"] != 180. || action == "stack" && s.Elements["C"]["z"] != 96. || action == "peel" && (s.Elements["B"]["z"] != 96. || r.Steps[1].Duration <= 720) {
					log.Fatal("wrong preset result ", action)
				}
				run("undo", "")
			}
			run("seek", "1")
			run("select", "B")
			log.Print("Native plane assignment and reversible spatial effects passed")

			// Exercise live native surface changes without writing real preferences.
			var original desktop.Prefs
			mygo.RunOnMain(func() { original = h.prefs })
			applyAppearance := func(next desktop.Prefs) {
				mygo.RunOnMain(func() {
					h.prefs = next
					h.win.SetVibrancy(next.Vibrancy())
					h.refresh()
				})
				canvas := next.CanvasTheme()
				wait(fmt.Sprintf(`(() => {
					const style = document.querySelector('.workspace')?.style;
					return style?.getPropertyValue('--bg') === %q &&
						style.getPropertyValue('--panel') === %q &&
						Math.abs(parseFloat(style.getPropertyValue('--blur')) - %f) < 0.0001 &&
						document.querySelector('[data-id="slot0"]')?.textContent === 'B' &&
						!!document.querySelector('.moveable-control');
				})()`, canvas.Background, canvas.Surface, canvas.Blur))
			}
			for _, material := range []string{"flat", "glass", "mica", "acrylic"} {
				next := original
				next.Material, next.Dark = material, false
				applyAppearance(next)
				next.Dark = true
				next.Language = "en"
				applyAppearance(next)
				if material == "glass" {
					time.Sleep(450 * time.Millisecond)
					snapshot("liquid-glass.png")
				}
			}
			applyAppearance(original)
			log.Print("Native theme switches kept the selected node and canvas in sync")
			run("add", "")
			run("text", "")
			run("undo", "")
			run("undo", "")
			if h.doc.Read().Dirty {
				log.Fatal("undo did not restore")
			}
			run("page.add", "")
			wait(`document.querySelectorAll(".slide-list .page").length===2 && !document.querySelector(".paper .atom")`)
			for _, kind := range []string{"equation", "code", "chart", "table", "markdown"} {
				run("author", kind)
				wait(`!!document.querySelector(".editor-dialog[open] .preview-card .atom")`)
				if kind == "chart" {
					time.Sleep(200 * time.Millisecond)
					snapshot("chart.png")
				}
				if _, err := v.Page().Eval(`document.querySelector(".editor-dialog footer .primary").click()`); err != nil {
					log.Fatal(err)
				}
				wait(fmt.Sprintf(`!document.querySelector(".editor-dialog[open]") && !!document.querySelector('.paper [data-kind="%s"]')`, kind))
				run("undo", "")
				wait(`!document.querySelector(".paper .atom")`)
			}
			run("author", "citation")
			wait(`!!document.querySelector(".library-list")`)
			eval(`(() => {
			   const text = document.querySelector(".editor-dialog details textarea");
			   Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,"value").set.call(text, '@book{a, title={Demo},year=2026, author={Author}}');
			   text.dispatchEvent(new Event("input", {bubbles:true}));
			})()`)
			wait(`!!document.querySelector(".editor-dialog details button:enabled")`)
			eval(`document.querySelector(".editor-dialog details button").click()`)
			wait(`!!document.querySelector(".library-list input:checked")`)
			time.Sleep(185 * time.Millisecond)
			snapshot("citations.png")
			accept()
			wait(`document.querySelector(".paper [data-kind=citation]")?.textContent==="[1]"`)
			run("author", "bibliography")
			accept()
			wait(`document.querySelectorAll(".slide-list .page").length===3 && document.querySelector(".paper [data-kind=reference]")?.textContent.includes("Demo")`)
			run("undo", "")
			wait(`document.querySelectorAll(".slide-list .page").length===2`)
			run("undo", "")
			wait(`!document.querySelector(".paper .atom")`)
			run("page.layout", "compare")
			wait(`document.querySelectorAll(".paper .atom").length>=3`)
			time.Sleep(240 * time.Millisecond)
			snapshot("pages.png")
			eval(`(() => {
				const ids=[...document.querySelectorAll(".paper .atom")].map(e=>e.dataset.id);
				window.mygo.call("Bridge.Action","selection",JSON.stringify(ids.slice(1,3))).then(()=>window.mygo.call("Bridge.Action","author","layoutBox"));
			})()`)
			wait(`!!document.querySelector(".editor-dialog[open] footer .primary:enabled")`)
			snapshot("container.png")
			accept()
			run("undo", "")
			run("selection", "[]")
			run("author", "masters")
			wait(`!!document.querySelector(".editor-dialog .preview-card .atom")`)
			accept()
			wait(`document.querySelector(".paper")?.textContent.includes("2 / 2")`)
			cancel := func() {
				eval(`document.querySelector(".editor-dialog header button").click()`)
				wait(`!document.querySelector(".editor-dialog[open]")`)
			}
			run("author", "fontsAndAssets")
			wait(`!!document.querySelector(".editor-dialog .resource-use") && !!document.querySelector(".editor-dialog .preview-card .atom")`)
			eval(`(() => {
				const field=document.querySelector(".editor-dialog input[list]");
				Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value").set.call(field,"monospace");
				field.dispatchEvent(new Event("input",{bubbles:true}));
			})()`)
			wait(`!!document.querySelector(".editor-dialog footer .primary:enabled") && [...document.querySelectorAll(".editor-dialog .preview-card .atom")].some(node=>node.style.fontFamily.includes("monospace"))`)
			snapshot("fonts.png")
			cancel()
			run("author", "layoutProblems")
			wait(`!!document.querySelector(".editor-dialog .panel-line button")`)
			eval(`document.querySelectorAll(".editor-dialog .panel-line button")[1].click()`)
			wait(`document.querySelector(".editor-dialog .panel-line .hint")?.textContent.includes("·")`)
			wait(`!document.querySelector(".editor-dialog .resource-use")||!!document.querySelector(".editor-dialog .preview-card .stage")`)
			snapshot("inspection.png")
			cancel()
			run("author", "pageSize")
			wait(`!!document.querySelector(".editor-dialog .preview-card")`)
			eval(`(() => {
			  const input=document.querySelector(".editor-dialog .fields select");
			  input.value="1";input.dispatchEvent(new Event("change",{bubbles:true}));
			})()`)
			wait(`document.querySelector(".editor-dialog .preview-card .stage")?.style.width==="960px"`)
			snapshot("page-size.png")
			accept()
			wait(`document.querySelector(".paper .stage")?.style.width==="960px"`)
			run("undo", "")
			wait(`document.querySelector(".paper .stage")?.style.width==="1280px"`)
			run("undo", "")
			wait(`!document.querySelector(".paper")?.textContent.includes("2 / 2")`)
			run("undo", "")
			run("undo", "")
			wait(`document.querySelectorAll(".slide-list .page").length===1 && !!document.querySelector('.paper [data-id=slot0]')`)
			if h.doc.Read().Dirty {
				log.Fatal("undo page edit did not restore")
			}
			log.Print("Native multi-page, layout, rich media and single-step undo passed")
			testWindows(h, until)
			log.Print("smoke complete")
		}()
	})
}

// GTK allocates a zero-size viewport for unmapped WebKit windows. Map them on
// the test display so that resize observers run against the real layout.
func testWindows(h *host, until func(*mygo.Page, string)) {
	r := h.doc.Read()
	plan, err := r.Playback(true)
	if err != nil {
		log.Fatal(err)
	}
	public, err := r.Playback(false)
	if err != nil {
		log.Fatal(err)
	}
	r.Plan = plan
	s := &show{leader: presenter.New(r, 0, true), public: public, start: time.Now(), stop: make(chan struct{}), release: func() {}}
	makeWindow := func(role string) *mygo.Window {
		return mygo.NewWindow(mygo.WindowOptions{Title: role, Width: 1100, Height: 720, Hidden: runtime.GOOS != "linux", SkipTaskbar: true, DisableFocus: true, URL: "/?mode=" + role})
	}
	mygo.RunOnMain(func() { h.show = s; s.audience = makeWindow("audience"); s.speaker = makeWindow("speaker") })
	a, b := s.audience.Page(), s.speaker.Page()
	until(a, `document.querySelector('#screen [data-id="slot0"]')?.textContent==="A"`)
	until(b, `document.querySelector("#counter")?.textContent==="0 / 5"`)
	until(b, `(() => {
		const viewport = document.querySelector("#next").getBoundingClientRect();
		const preview = document.querySelector("#next .frame")?.getBoundingClientRect();
		return innerWidth > 0 && innerHeight > 0 &&
			document.querySelector("#next [data-id=slot0]")?.textContent === "B" &&
			preview?.width > 0 && preview.height > 0 &&
			preview.left >= viewport.left - 1 && preview.right <= viewport.right + 1 &&
			preview.top >= viewport.top - 1 && preview.bottom <= viewport.bottom + 1;
	})()`)
	press := func(page *mygo.Page, key string) {
		if _, err := page.Eval(`window.dispatchEvent(new KeyboardEvent('keydown',{key:'` + key + `'}))`); err != nil {
			log.Fatal(err)
		}
	}
	press(b, "ArrowRight")
	until(a, `document.querySelector("#screen .frame")?.dataset.stepIndex==="1"`)
	// Stimulate frames explicitly since the OS can throttle animation callbacks
	// in a hidden window. Read the two last painted positions concurrently.
	peak := 0.
	count := 0
	for range 10 {
		mygo.RunOnMain(s.emit)
		time.Sleep(24 * time.Millisecond)
		measures := make(chan float64, 2)
		for _, page := range []*mygo.Page{a, b} {
			go func() {
				value, err := mygo.EvalAs[float64](page, `Number(document.querySelector(".frame").dataset.positionMs)`)
				if err != nil {
					log.Fatal(err)
				}
				measures <- value
			}()
		}
		x, y := <-measures, <-measures
		if min(x, y) > 0 && max(x, y) < float64(s.leader.Plan.At(1).Duration) {
			count++
			peak = max(peak, math.Abs(x-y))
		}
	}
	log.Printf("Native windows: %d in-motion samples, max frame offset %.2f ms", count, peak)
	press(a, "2")
	press(a, "Enter")
	until(b, `document.querySelector("#counter").textContent==="2 / 5" && document.querySelector("#main [data-id=slot0]").textContent==="C"`)
	press(b, "b")
	until(a, `!document.querySelector("#mask").hidden`)
	mygo.RunOnMain(func() { s.speaker.Destroy(); s.speaker = makeWindow("speaker") })
	until(s.speaker.Page(), `document.querySelector("#counter")?.textContent==="2 / 5" && document.querySelector("[data-cmd=black]")?.classList.contains("on")`)
	mygo.RunOnMain(h.stopShow)
}
