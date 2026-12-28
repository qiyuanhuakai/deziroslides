//go:build e2e

package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/audiocapture"
	"github.com/qiyuanhuakai/deziroslides/internal/recording"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Synthetic samples use the real recorder, level meter, and pause logic.
type testInput struct {
	audiocapture.Stream
	unplugged atomic.Bool
}

func (d *testInput) Read(buf []float32) (int, error) {
	if d.unplugged.Load() {
		return 0, errors.New("disconnected")
	}
	return d.Stream.Read(buf)
}
func (r desktopRun) recording() {
	r.example("flow")
	run := func(k string, q O) {
		if q == nil {
			q = O{}
		}
		_, err := r.editor.api.Recordings(r.doc.Read().Revision, k, jsonText(q))
		if err != nil {
			log.Fatal("recording ", k, ": ", err)
		}
	}
	run("start", nil)
	var s *show
	mygo.RunOnMain(func() {
		s = r.show
		requireDesktop(s.canRecord() && s.surface.speaker.setup.Peek(), "missing private microphone setup")
	})
	r.capture("record-setup", s.speaker)
	mygo.RunOnMain(func() {
		s.recordAction("start", false)
		requireDesktop(s.take.capture != nil && !s.take.voice, "silent recording did not start")
		s.surface.command("next")
	})
	r.wait("capture first stop", func() bool { return s.surface.current != nil && s.surface.current.Step == 1 })
	var before float64
	mygo.RunOnMain(func() {
		s.recordAction("pause", false)
		before = s.now()
		s.surface.command("next")
	})
	time.Sleep(245 * time.Millisecond)
	r.capture("record-paused", s.speaker)
	mygo.RunOnMain(func() {
		requireDesktop(s.now() == before && s.leader.Step != nil && *s.leader.Step == s.public.ID(1), "pause moved the show")
		s.recordAction("resume", false)
	})
	r.wait("resume", func() bool { return s.now() > before+400 && s.leader.Status == "idle" })
	save := func() {
		var draft string
		mygo.RunOnMain(func() {
			s.recordAction("stop", false)
			requireDesktop(r.pendingTake != nil && r.show == nil, "missing draft")
			draft = r.pendingTake.ID
		})
		r.capture("record-draft", r.win)
		run("save", O{"id": draft, "title": "Test"})
		mygo.RunOnMain(func() { requireDesktop(r.pendingTake == nil, "draft survived save") })
	}
	save()
	r.actOn("recordings", "")
	r.capture("record-saved", r.win)
	take, err := recording.Read(store.Obj(store.List(r.doc.Read().Doc["recordings"])[0]))
	checkDesktop(err)
	mygo.RunOnMain(func() {
		if d := r.editor.dialog.Peek(); d != nil && r.editor.dialogOpen.Peek() {
			d.dismiss()
		}
	})
	run("play", O{"id": take.ID})
	anchor := take.Duration() / 2
	mygo.RunOnMain(func() {
		requireDesktop(r.show.review != nil && r.show.speaker == nil, "replay exposed private views")
		r.show.review.paused, r.show.review.pauseTime = true, anchor
		r.show.emit()
	})
	r.wait("reviewed frame", func() bool {
		return r.show != nil && r.show.review.displayed && r.show.review.videoMS == anchor
	})
	var bookmark recording.Bookmark
	mygo.RunOnMain(func() {
		r.show.surface.choose("recEditSource")
		requireDesktop(r.show == nil && r.editor.returnTo.Peek() != nil, "source bookmark was not retained")
		bookmark = r.editor.returnTo.Peek().mark
		requireDesktop(bookmark.VideoMS == anchor, "captured a different review frame")
		r.editor.resumeReplay(r.editor.returnTo.Peek())
	})
	r.wait("returned to reviewed frame", func() bool {
		if r.show == nil || r.show.review == nil || !r.show.review.displayed || r.editor.returnTo.Peek() != nil {
			return false
		}
		review := r.show.review
		// ReturnMS reconstructs the time from visit and pose offsets. Requiring
		// bit equality after subtraction and addition can reject the same
		// instant. Keep the check within one nanosecond and verify occurrence.
		if math.Abs(review.videoMS-anchor) > 1e-6 {
			return false
		}
		got, err := review.replay.Locate(review.videoMS)
		checkDesktop(err)
		requireDesktop(got.VisitID == bookmark.VisitID && got.Pose == bookmark.Pose &&
			got.SceneID == bookmark.SceneID && got.StepID == bookmark.StepID, "returned to a different recording occurrence")
		return true
	})
	mygo.RunOnMain(func() {
		requireDesktop(r.show.review.paused, "return resumed playback")
		r.show.surface.command("hold")
	})
	r.wait("replay completed", func() bool { return r.show == nil })
	q := O{"id": take.ID, "visit": take.Visits[0].ID}
	data := normalizeData[O](takeReport(r.doc.Read(), nil))
	visit := recAt(store.List(recAt(store.List(data["takes"]), 0)["visits"]), 0)
	holds := store.List(visit["rests"])
	requireDesktop(len(holds) > 0, "recording has no adjustable hold")
	last := recAt(holds, len(holds)-1)
	run("rest", O{"id": take.ID, "visit": take.Visits[0].ID, "event": last["event"], "durationMs": store.Num(last["durationMs"], 0) + 125})
	updated, err := recording.Read(r.doc.Read().Book.Get("recordings", take.ID))
	checkDesktop(err)
	delta := updated.Duration() - take.Duration()
	requireDesktop(delta > 124.999 && delta < 125.001, "hold did not persist")
	log.Print("Edited a recorded hold without retiming the source")
	snap := r.doc.Read()
	plan, err := snap.Playback(false)
	checkDesktop(err)
	entry := updated.Visits[0].Events[0].Pose
	index := -1
	for i, stop := range plan.Stops {
		if stop.SlideID == entry.SlideID && stop.SceneID == entry.SceneID && stop.StepID == entry.StepID {
			index = i
			break
		}
	}
	requireDesktop(index >= 0, "recorded entry could not be located")
	entry.StepID = "removed-for-test"
	broken, err := updated.Object()
	checkDesktop(err)
	_, err = r.doc.EditRecording(snap.Revision, take.ID, broken, nil)
	checkDesktop(err)
	run("rebind", O{"id": take.ID, "visit": take.Visits[0].ID, "event": 0, "stepId": entry.StepID, "index": index})
	fixed, err := recording.Read(r.doc.Read().Book.Get("recordings", take.ID))
	checkDesktop(err)
	requireDesktop(fixed.Duration() == updated.Duration() && len(recording.Resolve(plan, fixed).Issues) == 0, "repair changed recording time or failed to restore references")
	log.Print("Repaired a broken recorded interval")
	run("retake", q)
	mygo.RunOnMain(func() {
		requireDesktop(r.show.take.visit != "", "missing retake")
		r.show.recordAction("discard", false)
		requireDesktop(r.show == nil && r.pendingTake == nil, "retake did not cancel")
	})
	if os.Getenv("SLIDES_TEST_VOICE") != "" {
		tone := audiocapture.NewToneBackend(440, .16, audiocapture.PresetSpeech, 0, true)
		devices, err := tone.Devices()
		checkDesktop(err)
		var calls atomic.Int32
		source := &testInput{}
		microphoneBackend = audiocapture.NewFakeBackend(devices, func(req audiocapture.StreamRequest) (audiocapture.Stream, error) {
			if calls.Add(1) == 1 {
				return nil, audiocapture.ErrPermissionDenied
			}
			stream, err := tone.Open(req)
			source.Stream = stream
			return source, err
		})
		run("retake", q)
		mygo.RunOnMain(func() {
			s = r.show
			requireDesktop(calls.Load() == 0, "device opened before consent")
			s.startMic("", true)
		})
		r.wait("denied", func() bool { return s.surface.speaker.problem.Peek() == r.prefs.T("MIC_DENIED") })
		mygo.RunOnMain(func() {
			requireDesktop(s.take.capture == nil && len(s.take.audio) == 0, "samples transferred after denial")
			s.startMic("", true)
		})
		r.wait("test signal", func() bool { return s.microphone != nil && s.microphone.rec.Level().PeakDB > -40 })
		r.capture("record-mic", s.speaker)
		mygo.RunOnMain(func() {
			requireDesktop(s.take.capture == nil && len(s.take.audio) == 0, "level check stored samples")
			s.recordAction("start", true)
		})
		r.wait("test voice", func() bool { return s.take.voice && len(s.take.audio) > 10000 })
		var length int
		mygo.RunOnMain(func() { s.recordAction("pause", false); length = len(s.take.audio) })
		time.Sleep(220 * time.Millisecond)
		mygo.RunOnMain(func() {
			requireDesktop(length == len(s.take.audio), "voice continued during pause")
			s.recordAction("resume", false)
		})
		r.wait("resumed signal", func() bool { return len(s.take.audio) > length+10000 })
		source.unplugged.Store(true)
		r.wait("disconnected", func() bool { return !s.take.voice && s.take.problem == "MIC_DISCONNECTED" && s.take.capture != nil })
		save()
		requireDesktop(store.RecordingSummaries(r.doc.Read().Doc)[0]["voice"] == true, "retake lost voice")
		run("play", O{"id": take.ID, "voice": true})
		var replay *liveReplay
		mygo.RunOnMain(func() { replay = r.show.review })
		data, err := replay.sound(0)
		checkDesktop(err)
		requireDesktop(len(data) > 0, "replay lost audio")
		mygo.RunOnMain(r.stopShow)
		log.Print("Microphone denial, synthetic level, recording, pause, disconnect, replacement and replay passed")
	}
	requireDesktop(len(store.List(r.doc.Read().Doc["recordings"])) == 1, "retake duplicated recording")
	path := filepath.Join(r.dir, fmt.Sprintf("smoke-record-%d.dzs", time.Now().UnixNano()))
	checkDesktop(r.doc.SaveProject(context.Background(), path, store.SaveOptions{}))
	opened, err := store.OpenProject(path, true)
	checkDesktop(err)
	requireDesktop(store.Obj(store.List(opened.Doc["recordings"])[0])["documentId"] == opened.Origin.ID(), "lost recording identity")
	log.Print("Record, pause, resume, preview, retake and save passed")
}
