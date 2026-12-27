package main

import (
	"errors"
	"fmt"
	"math"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/recording"
)

type replaySource struct {
	workspace, takeID, only string
	before                  int
	start                   float64
	voice, draft, locked    bool
}
type replayReturn struct {
	replaySource
	mark    recording.Bookmark
	loading bool
}

func replayTime(ms float64) string {
	n := max(0, int(math.Round(ms)))
	return fmt.Sprintf("%s.%03d", elapsedTime(float64(n)), n%1000)
}
func clockPair(t func(string) string, video, step float64) string {
	return t("recVideoClock") + " " + replayTime(video) + "   ·   " + t("recStepClock") + " " + replayTime(step)
}
func (a *audienceSurface) commitReplayTime(job sampleJob) {
	if a.show == nil || a.show.review == nil {
		return
	}
	r := a.show.review
	r.videoMS, r.displayed = job.videoMS, true
	if a.clock != nil && a.awake != nil && a.awake.Peek() {
		a.clock.Set(clockPair(a.prefs.T, r.source.start+r.videoMS, job.key.ms))
	}
}
func (a *audienceSurface) transportPaused() bool {
	if a.show != nil && a.show.review != nil {
		return a.show.review.paused || a.show.review.finished
	}
	return a.ink.Status == "paused"
}
func (a *audienceSurface) canEditReplay() bool {
	if a.show == nil || a.show.review == nil || a.show.host == nil {
		return false
	}
	src, h := a.show.review.source, a.show.host
	return !src.locked && src.takeID != "" && !h.readonly && src.workspace == h.token && h.editor != nil
}
func (a *audienceSurface) editReplaySource() {
	if !a.canEditReplay() {
		return
	}
	h, r := a.show.host, a.show.review
	if h.show != a.show || !r.displayed {
		return
	}
	mark, err := r.replay.Locate(r.videoMS)
	if err != nil {
		h.report(err)
		return
	}
	at := &replayReturn{replaySource: r.source, mark: mark}
	if err = h.editor.openReplaySource(at); err != nil {
		h.report(err)
		return
	}
	h.stopShow()
}
func (e *nativeEditor) openReplaySource(at *replayReturn) error {
	h, b := e.h, at.mark
	snap := h.doc.Read()
	if snap.Book == nil || at.workspace != h.token || h.readonly {
		return errors.New("RECORDING_CONFLICT")
	}
	if err := e.focusRecordedSource(b); err != nil {
		return err
	}
	e.returnTo.Set(at)
	return nil
}
func (e *nativeEditor) focusRecordedSource(b recording.Bookmark) error {
	h := e.h
	snap := h.doc.Read()
	if snap.Book == nil || h.readonly {
		return errors.New("RECORDING_CONFLICT")
	}
	plan := snap.Book.Scenes[b.SceneID]
	if plan == nil || plan.Index(b.StepID) < 0 {
		return errors.New("RECORDING_RETURN_MISSING")
	}
	step := plan.Index(b.StepID)
	// A slide transition belongs to its page entry. Never reinterpret its
	// progress (or the elapsed video time) as time in the first source step.
	if step > 0 && b.SourceMS > float64(plan.At(step).Duration)+1 {
		return errors.New("RECORDING_MOTION_LONGER")
	}
	if err := h.act("page.locate", jsonText(O{"id": b.SlideID, "scene": b.SceneID, "step": step})); err != nil {
		return err
	}
	e.sort.Set(false)
	if e.cv == nil || e.cv.Navigator.Scene != b.SceneID || e.cv.Plan.ID(e.cv.Index) != b.StepID {
		return errors.New("RECORDING_RETURN_MISSING")
	}
	if step > 0 && !e.seekMoment(int(math.Round(b.SourceMS))) {
		return errors.New("RECORDING_RETURN_MISSING")
	}
	return nil
}
func (e *nativeEditor) resumeReplay(at *replayReturn) {
	if at.loading || e.returnTo.Peek() != at || at.workspace != e.h.token || e.h.show != nil || !e.prepareSeek() {
		return
	}
	busy := *at
	busy.loading = true
	e.returnTo.Set(&busy)
	db := e.h.doc
	rev := db.Visible().Revision
	action := "play"
	if at.draft {
		action = "preview"
	}
	data := jsonText(O{"id": at.takeID, "visit": at.only, "voice": at.voice, "bookmark": at.mark, "workspace": at.workspace})
	go func() {
		_, err := e.api.Recordings(rev, action, data)
		mygo.RunOnMain(func() {
			if e.h.doc != db || e.h.win == nil || e.h.win.IsDestroyed() || e.returnTo.Peek() != &busy {
				return
			}
			if err != nil {
				e.returnTo.Set(at)
				e.fail(err)
				return
			}
			e.returnTo.Set(nil)
		})
	}()
}
func (e *nativeEditor) recordingBar() {
	ui.Dynamic(func() {
		at := e.returnTo.Get()
		if at == nil {
			return
		}
		p := e.h.prefs
		b := at.mark
		kind := "recForward"
		switch {
		case b.StepID == "":
			kind = "recSourcePage"
		case b.Status != "playing":
			kind = "recHold"
		case b.Direction == "reverse":
			kind = "recReverse"
		}
		line := fmt.Sprintf(p.T("recVisitAt"), at.before+b.Ordinal) + "   ·   " + p.T(kind) + "   ·   " + clockPair(p.T, at.start+b.VideoMS, b.SourceMS)
		ui.Row().Style(centeredRow, p.Chrome(), s.NoShrink(true), s.Padding(4, 8)).Children(func() {
			ui.Text(line).Style(fillRest, s.SingleLine(true), s.FontSize(13)).Tooltip(line + "\n" + p.T("recBookmarkInfo"))
			p.Button(p.T("recReturn"), true, at.loading, func() { e.resumeReplay(at) }).Tooltip(p.T("recBookmarkInfo"))
			p.ToolIcon("closeWindow", p.T("recForget"), false, at.loading, func() { e.returnTo.Set(nil) })
		})
	})
}
