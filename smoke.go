//go:build e2e

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func init() {
	if os.Getenv("SLIDES_ISOLATED") != "" && runtime.GOOS == "windows" {
		testWindowOptions = func(o *mygo.WindowOptions) { o.DisableFocus = true; o.SkipTaskbar = true; o.Hidden = true }
	}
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
					document.querySelector(".editor-dialog .problem, .rec-warning")?.textContent,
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
			eval := func(js string) {
				if _, err := v.Page().Eval(js); err != nil {
					log.Fatal(err)
				}
			}
			wait(`document.querySelectorAll(".start-panel .slot-preview").length===4 && !document.querySelector(".paper .atom")`)
			if os.Getenv("SLIDES_ONLY_AUTHOR") != "" {
				testAuthoring(h, wait, eval, run, snapshot)
				return
			}
			if os.Getenv("SLIDES_ONLY_RECORDING") != "" {
				testRecording(h, until, dir)
				return
			}
			testAudienceStage(h, until, dir)
			if os.Getenv("SLIDES_ONLY_STAGE") != "" {
				return
			}
			if snap := h.doc.Read(); snap.Dirty || len(snap.Book.Pages) != 1 || len(snap.Book.Scenes["s1"].Steps) != 0 {
				log.Fatal("startup slide is not a clean static page")
			}
			readableOptions := `[...document.querySelectorAll(".start-panel .start-option")].length===4 && [...document.querySelectorAll(".start-panel .start-option")].every(el=>{
				const box=el.getBoundingClientRect(),text=el.querySelector("span").getBoundingClientRect(),diagram=el.querySelector("svg").getBoundingClientRect()
				return diagram.width>40&&diagram.height>22&&diagram.top>=box.top&&diagram.bottom<=text.top&&text.height>9&&text.bottom<=box.bottom&&text.width>30&&box.left>0&&box.right<innerWidth&&box.bottom<innerHeight
			})`
			wait(readableOptions)
			snapshot("welcome.png")
			var original desktop.Prefs
			mygo.RunOnMain(func() { original = h.prefs })
			setAppearance := func(next desktop.Prefs) {
				mygo.RunOnMain(func() {
					h.prefs = next
					h.win.SetVibrancy(next.Vibrancy())
					h.refresh()
				})
			}
			originalPlan := h.doc.Read().Plan
			for _, material := range []string{"flat", "glass", "mica", "acrylic"} {
				for _, dark := range []bool{false, true} {
					for _, language := range []string{"zh", "en"} {
						next := original
						next.Material, next.Dark, next.Language = material, dark, language
						setAppearance(next)
						wait(fmt.Sprintf(`document.querySelector(".starter .more-layouts")?.textContent===%q && document.querySelector(".workspace")?.style.getPropertyValue("--bg")===%q`, next.T("allLayouts"), next.CanvasTheme().Background))
						wait(readableOptions)
						if material == "glass" && dark && language == "en" {
							snapshot("welcome-glass.png")
						}
					}
				}
			}
			setAppearance(original)
			wait(fmt.Sprintf(`document.querySelector(".starter .more-layouts")?.textContent===%q`, original.T("allLayouts")))
			if h.doc.Read().Plan != originalPlan {
				log.Fatal("appearance changed the new slide")
			}
			eval(`document.querySelector(".more-layouts").click()`)
			wait(`document.querySelectorAll(".layout-gallery .slot-preview").length===15`)
			snapshot("layouts.png")
			eval(`document.querySelector(".layout-gallery [data-layout=cover]").click()`)
			wait(`document.querySelectorAll(".paper .atom").length===3 && !document.querySelector(".starter")`)
			run("undo", "")
			wait(`!document.querySelector(".paper .atom")`)
			if h.doc.Read().Dirty {
				log.Fatal("choosing a layout should have one undo record")
			}
			run("exampleReport", "")
			wait(`document.querySelectorAll(".slide-list .page").length===5 && document.querySelector(".paper [data-id=title]")?.textContent.includes("半圆")`)
			run("select", "title")
			run("author", "motionEditor")
			wait(`!!document.querySelector(".fx-studio [data-effect=float]") && !!document.querySelector(".fx-studio .stage .atom")`)
			snapshot("motion-panel.png")
			eval(`document.querySelector(".fx-studio [data-effect=float]").click()`)
			wait(`!document.querySelector(".editor-dialog[open]") && !!document.querySelector(".motion-badge") && !!document.querySelector(".paper [data-id=title]")?.offsetWidth`)
			snapshot("motion-badge.png")
			eval(`document.querySelector(".motion-badge").click()`)
			wait(`!!document.querySelector(".fx-item[aria-pressed=true]") && !!document.querySelector(".fx-detail")`)
			snapshot("motion-detail.png")
			eval(`document.querySelector(".editor-dialog header .tool").click()`)
			wait(`!document.querySelector(".editor-dialog[open]")`)
			run("undo", "")
			wait(`!document.querySelector(".motion-badge")`)
			if h.doc.Read().Dirty {
				log.Fatal("applying a preset should have one undo record")
			}
			run("author", "spaceMap")
			wait(`document.querySelectorAll(".atlas-edit .atlas-tile").length>=5 && !!document.querySelector(".editor-dialog footer .primary:enabled")`)
			snapshot("space-map.png")
			eval(`document.querySelector(".atlas-field").dispatchEvent(new KeyboardEvent("keydown",{key:"ArrowRight",bubbles:true,cancelable:true}))`)
			wait(`document.querySelector(".atlas-edit aside input[type=number]")?.value==="8"`)
			eval(`document.querySelector(".editor-dialog footer .primary").click()`)
			wait(`!document.querySelector(".editor-dialog[open]")`)
			if store.Num(store.Obj(h.doc.Read().Book.Pages[0].Slide["frame"])["x"], 0) != 8 {
				log.Fatal("frame edit did not persist")
			}
			run("undo", "")
			run("author", "motionLibrary")
			wait(`document.querySelectorAll(".gallery-list button").length===8 && !!document.querySelector(".motion-gallery main .stage .atom")`)
			eval(`document.querySelector(".gallery-list [data-example=series]").click()`)
			wait(`!!document.querySelector(".motion-gallery main .motion-chart") && !!document.querySelector(".editor-dialog footer .primary:enabled")`)
			wait(`document.querySelector(".gallery-cover").clientHeight>30 && !!document.querySelector(".gallery-cover .atom")`)
			snapshot("motion-gallery.png")
			eval(`document.querySelector(".gallery-list [data-example=panes]").click()`)
			wait(`document.querySelectorAll(".motion-gallery main .compare-cell").length===4 && !!document.querySelector(".editor-dialog footer .primary:enabled")`)
			snapshot("motion-compare.png")
			eval(`document.querySelector(".editor-dialog footer .primary").click()`)
			wait(`document.querySelectorAll(".slide-list .page").length===6 && !document.querySelector(".editor-dialog[open]")`)
			run("undo", "")
			wait(`document.querySelectorAll(".slide-list .page").length===5`)
			if h.doc.Read().Dirty {
				log.Fatal("example insertion should have one undo record")
			}
			run("page.select", "threshold")
			wait(`document.querySelector(".paper [data-id=trend] svg") && document.querySelector(".paper [data-id=values] table")?.textContent.includes("0.96")`)
			snapshot("report.png")
			run("author", "motionTransition")
			wait(`!!document.querySelector(".editor-dialog [data-transition=morph]")`)
			eval(`document.querySelector(".editor-dialog [data-transition=morph]").click()`)
			wait(`!!document.querySelector(".fx-match") && !!document.querySelector(".editor-dialog footer .primary:enabled")`)
			snapshot("motion-match.png")
			eval(`document.querySelector(".editor-dialog footer .primary").click()`)
			wait(`!document.querySelector(".editor-dialog[open]")`)
			if store.Obj(h.doc.Read().Book.Get("slides", "threshold")["transition"])["type"] != "morph" {
				log.Fatal("apply transition")
			}
			run("undo", "")
			run("select", "trend")
			run("author", "motionAdvanced")
			wait(`!!document.querySelector(".fx-presets")`)
			eval(`(()=>{const o=document.querySelector(".fx-studio main option[value=data]").parentElement;o.value="data";o.dispatchEvent(new Event("change",{bubbles:true}));})()`)
			wait(`!!document.querySelector(".fx-studio [data-effect=dataMorph]")`)
			eval(`document.querySelector(".fx-studio [data-effect=dataMorph]").click()`)
			wait(`!!document.querySelector(".fx-detail") && !!document.querySelector(".motion-chart")`)
			snapshot("motion-data.png")
			eval(`document.querySelector(".editor-dialog header .tool").click()`)
			wait(`!document.querySelector(".editor-dialog[open]")`)
			smokePreviewDuringInput(h, wait, eval)
			run("exampleExplore", "")
			wait(`document.querySelectorAll(".slide-list .page").length===2 && !!document.querySelector(".paper [data-id=tick0]")`)
			run("page.select", "second")
			wait(`document.querySelectorAll(".paper .compare-cell").length===4`)
			snapshot("explore.png")
			run("new", "")
			wait(`!!document.querySelector(".start-example")`)
			eval(`document.querySelector(".start-example").click()`)
			wait("!!document.querySelector('.atom')")
			log.Print("Native blank project, layout picker, undo and sample shortcut passed")
			run("seek", "1")
			run("select", "B")
			wait(`document.querySelector('[data-id="slot0"]')?.textContent==="B" && !!document.querySelector('.moveable-control')`)
			time.Sleep(450 * time.Millisecond)
			snapshot("editor.png")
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
			run("author", "subsceneLibrary")
			wait(`!!document.querySelector(".child-scenes [data-create=scene]")`)
			eval(`document.querySelector(".child-scenes [data-create=scene]").click()`)
			wait(`!!document.querySelector(".child-scenes .check input:checked")`)
			accept()
			wait(`document.querySelectorAll(".scene-path button").length >= 2 && document.querySelector(".scene-path button:nth-child(2)")?.getAttribute("aria-pressed")==="true"`)
			if len(store.List(h.doc.Read().Book.Get("scenes", "s1")["events"])) != 1 {
				log.Fatal("scene was created without entry")
			}
			run("pageNote", "PRIVATE_CHILD_SENTINEL")
			for _, notes := range []bool{true, false} {
				p, err := h.doc.Read().Playback(notes)
				if err != nil {
					log.Fatal(err)
				}
				b, err := json.Marshal(p)
				if err != nil || bytes.Contains(b, []byte("PRIVATE_CHILD_SENTINEL")) != notes {
					log.Fatal("child note privacy")
				}
			}
			snapshot("scene.png")
			run("undo", "")
			wait(`!!document.querySelector(".scene-path button")`)
			eval(`document.querySelector(".scene-path button").click()`)
			wait(`!!document.querySelector(".paper [data-id=B]")`)
			run("seek", "1")
			run("author", "simulateEvents")
			wait(`!!document.querySelector(".interactive-card [data-id=B][role=button]")`)
			eval(`document.querySelector(".interactive-card [data-id=B]").click()`)
			wait(`!!document.querySelector("[data-sim=return]")`)
			eval(`document.querySelector("[data-sim=return]").click()`)
			wait(`!!document.querySelector(".interactive-card [data-id=B][role=button]") && !document.querySelector("[data-sim=return]")`)
			accept()
			run("undo", "")
			if h.doc.Read().Dirty {
				log.Fatal("subscene undo")
			}
			log.Print("Native subscenes, simulation, note privacy and exact undo passed")
			run("seek", "1")
			run("select", "B")
			run("author", "dataBindings")
			wait(`!!document.querySelector(".bindings-form .entry-select .tool")`)
			eval(`document.querySelector(".bindings-form .entry-select .tool").click()`)
			wait(`!!document.querySelector(".bindings-form input[type=number]")`)
			eval(`document.querySelector("[data-group=bindingGroup]").click()`)
			wait(`!document.querySelector(".bindings-form input[type=number]")`)
			eval(`document.querySelector(".bindings-form .entry-select .tool").click()`)
			wait(`!!document.querySelector(".expr-variable select")`)
			wait(`document.querySelector(".interactive-card [data-id=B] .face")?.textContent==="0" && !!document.querySelector(".editor-dialog footer .primary:enabled")`)
			snapshot("bindings.png")
			accept()
			wait(`document.querySelector(".paper [data-id=B] .face")?.textContent==="0"`)
			run("select", "B")
			run("author", "eventsEditor")
			wait(`!!document.querySelector(".rule-list .entry-select .tool")`)
			eval(`document.querySelector(".rule-list .entry-select .tool").click()`)
			wait(`!!document.querySelector(".rule-actions input[type=number]")`)
			eval(`(() => {
				const el=document.querySelector(".rule-actions input[type=number]");
				Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value").set.call(el,7);
				el.dispatchEvent(new Event("input",{bubbles:true}));
			})()`)
			wait(`!!document.querySelector(".editor-dialog footer .primary:enabled") && !!document.querySelector("[data-sim=run]")`)
			eval(`document.querySelector("[data-sim=run]").click()`)
			wait(`document.querySelector(".variable-values")?.textContent.includes("= 7")`)
			wait(`document.querySelector("[data-sim=run]").getBoundingClientRect().bottom<document.querySelector(".editor-dialog footer").getBoundingClientRect().top`)
			snapshot("rules.png")
			accept()
			run("author", "simulateEvents")
			wait(`!!document.querySelector(".interactive-card [data-id=B][role=button]")`)
			eval(`document.querySelector(".interactive-card [data-id=B]").click()`)
			wait(`document.querySelector(".interactive-card [data-id=B] .face")?.textContent==="7"`)
			eval(`document.querySelector("[data-sim=reset]").click()`)
			wait(`document.querySelector(".interactive-card [data-id=B] .face")?.textContent==="0"`)
			accept()
			run("undo", "")
			run("undo", "")
			if h.doc.Read().Dirty {
				log.Fatal("binding undo")
			}
			run("seek", "1")
			run("select", "B")
			log.Print("Native binding, variable, click actions, simulation and reset passed")

			// Exercise live native surface changes without writing real preferences.
			mygo.RunOnMain(func() { original = h.prefs })
			applyAppearance := func(next desktop.Prefs) {
				setAppearance(next)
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
			run("author", "compareEditor")
			wait(`!!document.querySelector(".compare-form [data-create=sample]")`)
			eval(`document.querySelector("[data-create=sample]").click()`)
			wait(`document.querySelectorAll(".interactive-card .compare-cell").length===4 && document.querySelectorAll(".map-row").length===4`)
			eval(`(() => {
			  const s=document.querySelector(".tryout input[type=range]");
			  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value").set.call(s,0.72);
			  s.dispatchEvent(new Event("input",{bubbles:true}));
			})()`)
			wait(`document.querySelector(".tryout").textContent.includes("72%")`)
			snapshot("compare.png")
			accept()
			wait(`document.querySelectorAll(".paper .compare-cell").length===4`)
			run("seek", "1")
			wait(`document.querySelector(".paper .compare-cell:last-child .compare-state")?.textContent.includes("4 / 4")`)
			snapshot("matrix.png")
			eval(`document.querySelector(".paper .compare-cell:last-child").dispatchEvent(new MouseEvent("dblclick",{bubbles:true}))`)
			wait(`!document.querySelector(".paper .compare-cell") && document.querySelectorAll(".paper .atom").length===3 && !!document.querySelector(".scene-path button")`)
			eval(`document.querySelector(".scene-path button").click()`)
			wait(`document.querySelector(".paper .compare-cell:last-child .compare-state")?.textContent.includes("4 / 4")`)
			run("author", "semanticLinks")
			wait(`document.querySelectorAll(".interactive-card .preview-pick").length===4`)
			eval(`document.querySelector(".interactive-card .preview-pick").click()`)
			wait(`document.querySelectorAll(".linked-list button").length===3 && document.querySelectorAll(".interactive-card .preview-pick").length===3`)
			snapshot("links.png")
			accept()
			if l := store.List(h.doc.Read().Doc["links"]); len(l) != 1 || len(store.List(store.Obj(l[0])["members"])) != 3 {
				log.Fatal("semantic links")
			}
			run("undo", "")
			if l := store.List(h.doc.Read().Doc["links"]); len(l) != 1 || len(store.List(store.Obj(l[0])["members"])) != 4 {
				log.Fatal("semantic links undo")
			}
			run("undo", "")
			wait(`!document.querySelector(".paper .compare-cell") && !document.querySelector(".paper .atom")`)
			if len(h.doc.Read().Book.Scenes) != 2 {
				log.Fatal("sample scene undo left auxiliary scenes")
			}
			log.Print("Native four views, stage mapping, semantic links, subscene editing and undo passed")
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
			testBook(h, until)
			testChapters(h, until, snapshot)
			testWindows(h, until)
			testExploration(h, until)
			rehearsal, _ := smokeScreen(h, h.doc.Read(), true)
			until(rehearsal.speaker.Page(), `document.querySelector("#pace")?.hidden===false`)
			time.Sleep(250 * time.Millisecond)
			if _, err := rehearsal.audience.Page().Eval(`window.dispatchEvent(new KeyboardEvent("keydown",{key:"ArrowRight"}))`); err != nil {
				log.Fatal(err)
			}
			until(rehearsal.speaker.Page(), `document.querySelector("#main .frame")?.dataset.stepIndex==="1"`)
			time.Sleep(925 * time.Millisecond)
			mygo.RunOnMain(h.finishShow)
			wait(`document.querySelectorAll(".timing-form .timing-item input[type=checkbox]:checked").length===2 && !!document.querySelector(".timing-form.measured")`)
			snapshot("rehearsal.png")
			accept()
			root := h.doc.Read()
			if store.Num(root.Book.Get("slides", "p1")["advanceMs"], 0) < 100 || store.Num(store.Obj(store.List(root.Book.Get("scenes", "s1")["steps"])[0])["advanceMs"], 0) < 100 {
				log.Fatal("missing applied rehearsal timing")
			}
			run("timings", "")
			wait(`document.querySelectorAll(".timing-form .timing-item input[type=number]").length===6`)
			eval(`document.querySelector(".timing-bulk button:last-child").click()`)
			accept()
			if store.Has(h.doc.Read().Book.Get("slides", "p1"), "advanceMs") {
				log.Fatal("manual hold was not restored")
			}
			run("undo", "")
			run("undo", "")
			if h.doc.Read().Dirty {
				log.Fatal("rehearsal undo")
			}
			log.Print("Native rehearse, review, apply, manual holds and undo passed")
			testNativeFile(h, dir, wait, eval, snapshot)
			log.Print("smoke complete")
		}()
	})
}

// GTK allocates a zero-size viewport for unmapped WebKit windows. Map them on
// the test display so that resize observers run against the real layout.
func testWindows(h *host, until func(*mygo.Page, string)) {
	s, makeWindow := smokeScreen(h, h.doc.Read(), false)
	defer mygo.RunOnMain(h.stopShow)
	a, b := s.audience.Page(), s.speaker.Page()
	until(a, `document.querySelector('#screen [data-id="slot0"]')?.textContent==="A"`)
	until(b, `document.querySelector("#counter")?.textContent==="0 / 5"`)
	checkWindowSync(h, s, a, b, makeWindow, until)
}
func smokeScreen(h *host, r store.Snapshot, rehearse bool) (*show, func(string) *mygo.Window) {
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
	s.rehearse = rehearse
	makeWindow := func(role string) *mygo.Window {
		return mygo.NewWindow(mygo.WindowOptions{Title: role, Width: 1100, Height: 720, Hidden: runtime.GOOS != "linux", SkipTaskbar: true, DisableFocus: true, URL: "/?mode=" + role})
	}
	mygo.RunOnMain(func() { h.show = s; s.audience = makeWindow("audience"); s.speaker = makeWindow("speaker") })
	go h.broadcast(s)
	return s, makeWindow
}
func checkWindowSync(h *host, s *show, a, b *mygo.Page, makeWindow func(string) *mygo.Window, until func(*mygo.Page, string)) {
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
	if count == 0 || peak > 50 {
		log.Fatal("dual-window timeline skew outside budget")
	}
	press(a, "2")
	press(a, "Enter")
	until(b, `document.querySelector("#counter").textContent==="2 / 5" && document.querySelector("#main [data-id=slot0]").textContent==="C"`)
	press(b, "b")
	until(a, `!document.querySelector("#mask").hidden`)
	mygo.RunOnMain(func() { s.speaker.Destroy(); s.speaker = makeWindow("speaker") })
	until(s.speaker.Page(), `document.querySelector("#counter")?.textContent==="2 / 5" && document.querySelector("[data-cmd=black]")?.classList.contains("on")`)
}
