//go:build e2e

package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Synthetic input only. The test never asks the OS for microphone access.
func testRecording(h *host, until func(*mygo.Page, string), dir string) {
	check := func(e error) {
		if e != nil {
			log.Fatal(e)
		}
	}
	d, e := store.NewExample("flow", "en", "")
	check(e)
	p, e := store.Compile(d)
	check(e)
	editor := h.shell.Web.Peek().Page()
	run := func(page *mygo.Page, js string) {
		_, err := page.Eval(js)
		if err != nil {
			log.Fatal(js[:min(100, len(js))], err)
		}
	}
	wait := func(match func() bool) {
		for range 180 {
			ok := false
			mygo.RunOnMain(func() { ok = match() })
			if ok {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		log.Fatal("missing native recording state")
	}
	capture := func(name string, fn func() ([]byte, error)) {
		data, e := fn()
		check(e)
		check(os.WriteFile(filepath.Join(dir, name+".png"), data, 0600))
	}
	mygo.RunOnMain(func() {
		if !h.openEditor(&store.Project{Plan: p}, false) {
			log.Fatal("opening recording example")
		}
	})
	until(editor, `document.querySelector(".paper .atom")!==null`)
	mygo.RunOnMain(func() { check(h.act("recordings", "")) })
	until(editor, `!!document.querySelector(".rec-heading button.primary:enabled")`)
	run(editor, `document.querySelector(".rec-heading button.primary").click()`)
	wait(func() bool { return h.show != nil && h.show.speaker != nil })
	var speaker, audience *mygo.Page
	mygo.RunOnMain(func() { speaker = h.show.speaker.Page(); audience = h.show.audiencePage() })
	until(speaker, `!!document.querySelector(".rec-dialog[open] .primary:enabled")`)
	until(audience, `!!document.querySelector("#screen .frame") && !document.querySelector(".record-bar")`)
	capture("record-setup", h.show.speaker.CapturePage)
	run(speaker, `document.querySelector(".rec-dialog .primary").click()`)
	until(speaker, `!document.querySelector(".rec-dialog[open]") && document.querySelector(".rec-stop")?.hidden===false`)
	wait(func() bool { return h.show.take.capture != nil && !h.show.take.voice })
	run(speaker, `document.querySelector(".bottom [data-cmd=next]").click()`)
	until(audience, `document.querySelector("#screen .frame")?.dataset.stepIndex==="1"`)
	run(speaker, `document.querySelector(".rec-toggle").click()`)
	wait(func() bool { return h.show.take.paused != nil })
	var before float64
	mygo.RunOnMain(func() { before = h.show.now() })
	run(speaker, `document.querySelector(".bottom [data-cmd=next]").click()`)
	time.Sleep(250 * time.Millisecond)
	mygo.RunOnMain(func() {
		if h.show.now() != before || h.show.leader.Step == nil || *h.show.leader.Step != h.show.public.ID(1) {
			log.Fatal("capture pause moved the show")
		}
	})
	capture("record-paused", h.show.speaker.CapturePage)
	run(speaker, `document.querySelector(".rec-toggle").click()`)
	wait(func() bool { return h.show.take.paused == nil && h.show.now()-before > 350 })
	run(speaker, `setTimeout(()=>document.querySelector(".rec-stop").click(),40)`)
	wait(func() bool { return h.show == nil && h.pendingTake != nil })
	until(editor, `!!document.querySelector(".rec-list li")&&!!document.querySelector(".editor-dialog footer button.primary:enabled")`)
	capture("record-draft", h.shell.Web.Peek().CapturePage)
	run(editor, `document.querySelector(".editor-dialog footer button.primary").click()`)
	until(editor, `!!document.querySelector(".rec-buttons button:nth-child(2):enabled")`)
	wait(func() bool { return h.pendingTake == nil && len(store.List(h.doc.Read().Doc["recordings"])) == 1 })
	capture("record-saved", h.shell.Web.Peek().CapturePage)
	run(editor, `document.querySelector(".rec-buttons button").click()`)
	wait(func() bool { return h.show != nil && h.show.review != nil })
	mygo.RunOnMain(func() {
		if h.show.speaker != nil {
			log.Fatal("replay exposed private views")
		}
		audience = h.show.audiencePage()
	})
	until(audience, `document.body.classList.contains("recording-replay") && !!document.querySelector("#screen .frame") && !document.querySelector(".record-bar,#console")`)
	wait(func() bool { return h.show == nil })
	run(editor, `document.querySelector(".rec-buttons button:nth-child(2)").click()`)
	wait(func() bool { return h.show != nil && h.show.take != nil && h.show.take.visit != "" })
	mygo.RunOnMain(func() { speaker = h.show.speaker.Page() })
	until(speaker, `!!document.querySelector(".rec-dialog[open] .primary:enabled")`)
	run(speaker, `setTimeout(()=>document.querySelector(".rec-actions button").click(),40)`)
	wait(func() bool { return h.show == nil && h.pendingTake == nil })
	if os.Getenv("SLIDES_TEST_VOICE") != "" {
		// Use a synthetic MediaStream with a constant signal. Override both
		// device discovery and permission in this disposable test window.
		until(editor, `!!document.querySelector(".rec-buttons button:nth-child(2):enabled")`)
		run(editor, `document.querySelector(".rec-buttons button:nth-child(2)").click()`)
		wait(func() bool { return h.show != nil && h.show.take != nil && h.show.take.visit != "" })
		mygo.RunOnMain(func() { speaker = h.show.speaker.Page(); audience = h.show.audiencePage() })
		until(speaker, `!!document.querySelector(".rec-dialog[open] .primary:enabled")`)
		run(speaker, `(()=>{
       window.fakeCalls=0;
       const fake={enumerateDevices:async()=>[{deviceId:"mock",kind:"audioinput",label:"Test input"}],getUserMedia:async()=>{
         if(!window.fakeCalls++)throw new DOMException("Test denial","NotAllowedError");
         const ac=window.mockAudio=new AudioContext({sampleRate:16000});
         const signal=ac.createConstantSource();signal.offset.value=0.16;
         const dest=ac.createMediaStreamDestination();signal.connect(dest);signal.start();await ac.resume();
         window.fakeTrack=dest.stream.getAudioTracks()[0];return dest.stream
       }};
       Object.defineProperty(navigator,"mediaDevices",{value:fake,configurable:true});
       if(navigator.mediaDevices!==fake)throw new Error("mock not active");
       document.querySelector(".rec-switch input").click()
    })()`)
		until(speaker, `window.fakeCalls===0&&document.querySelector(".rec-microphone select")?.options.length===2`)
		run(speaker, `document.querySelector(".rec-microphone button").click()`)
		until(speaker, `window.fakeCalls===1&&document.querySelector(".rec-warning")?.textContent.length>0&&!document.querySelector(".rec-actions button:nth-child(2)").hidden`)
		mygo.RunOnMain(func() {
			if h.show.take.capture != nil || len(h.show.take.audio) != 0 {
				log.Fatal("captured without consent")
			}
		})
		run(speaker, `document.querySelector(".rec-microphone button").click()`)
		until(speaker, `window.fakeCalls===2 && document.querySelector(".rec-microphone meter")?.value>0.05`)
		capture("record-mic", h.show.speaker.CapturePage)
		mygo.RunOnMain(func() {
			if h.show.take.capture != nil || len(h.show.take.audio) != 0 {
				log.Fatal("stored level-test samples")
			}
		})
		run(speaker, `document.querySelector(".rec-dialog .primary").click()`)
		wait(func() bool { return h.show.take.capture != nil && h.show.take.voice && len(h.show.take.audio) >= 10000 })
		run(speaker, `document.querySelector(".rec-toggle").click()`)
		until(speaker, `!window.fakeTrack.enabled&&document.querySelector(".record-bar.rec-paused")!=null`)
		var length int
		mygo.RunOnMain(func() { length = len(h.show.take.audio) })
		time.Sleep(300 * time.Millisecond)
		mygo.RunOnMain(func() {
			if length != len(h.show.take.audio) {
				log.Fatal("audio advanced while paused")
			}
		})
		run(speaker, `document.querySelector(".rec-toggle").click()`)
		wait(func() bool { return len(h.show.take.audio) > length+10000 })
		run(speaker, `window.fakeTrack.dispatchEvent(new Event("ended"))`)
		wait(func() bool {
			return !h.show.take.voice && h.show.take.problem == "MIC_DISCONNECTED" && h.show.take.capture != nil
		})
		until(speaker, `!document.querySelector(".rec-fault").hidden && window.fakeTrack.readyState==="ended"`)
		run(speaker, `setTimeout(()=>document.querySelector(".rec-stop").click(),40)`)
		wait(func() bool { return h.show == nil && h.pendingTake != nil })
		until(editor, `!!document.querySelector(".editor-dialog footer button.primary:enabled")`)
		run(editor, `document.querySelector(".editor-dialog footer button.primary").click()`)
		wait(func() bool {
			return h.pendingTake == nil && store.RecordingSummaries(h.doc.Read().Doc)[0]["voice"] == true
		})
		until(editor, `!!document.querySelector(".rec-heading .check input")`)
		run(editor, `document.querySelector(".rec-heading .check input").click()`)
		until(editor, `document.querySelector(".rec-heading .check input").checked`)
		run(editor, `document.querySelector(".rec-buttons button").click()`)
		wait(func() bool { return h.show != nil && h.show.review != nil && h.show.review.voice })
		mygo.RunOnMain(func() { audience = h.show.audiencePage() })
		until(audience, `document.body.classList.contains("recording-replay")&&document.querySelector(".sound-ready")!=null`)
		wait(func() bool { return h.show == nil })
		log.Print("synthetic microphone test, denial, pause, disconnect, replacement and audio replay passed")
	}
	r := h.doc.Read()
	if len(store.List(r.Doc["recordings"])) != 1 {
		log.Fatal("cancelled retake changed the recording")
	}
	path := filepath.Join(dir, fmt.Sprintf("smoke-record-%d.dzs", time.Now().UnixNano()))
	check(h.doc.SaveProject(context.Background(), path, store.SaveOptions{}))
	opened, e := store.OpenProject(path, true)
	check(e)
	if store.Obj(store.List(opened.Doc["recordings"])[0])["documentId"] != opened.Origin.ID() {
		log.Fatal("lost recording identity")
	}
	log.Printf("record, pause, resume, preview, retake and save complete: %s", filepath.Base(path))
}
