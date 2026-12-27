package main

import (
	"github.com/qiyuanhuakai/deziroslides/internal/recording"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"testing"
)

func TestRecordedSourceClock(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		e, w := nativeEditorTest(t, timeDoc(), lang, 1330, 828)
		h := e.h
		snap := h.doc.Read()
		before := store.Digest(snap.Doc)
		at := &replayReturn{replaySource: replaySource{workspace: h.token, takeID: "track", only: "again", start: 22000, before: 2}, mark: recording.Bookmark{
			VisitID: "again", SlideID: e.cv.Navigator.Current, SceneID: "s1", StepID: "generate", Ordinal: 1, SourceMS: 6200, VideoMS: 4400, Direction: "reverse", Status: "playing",
		}}
		if err := e.openReplaySource(at); err != nil {
			t.Fatal(err)
		}
		w.Frame()
		if !e.inTime() || e.clock.ms != 6200 || e.cv.Index != 1 || e.frame.ByID("headline").Text != "Complete" || e.returnTo.Peek() != at {
			t.Fatal(e.clock.ms, e.cv.Index, e.hint.Peek())
		}
		if h.doc.Read().Revision != snap.Revision || store.Digest(h.doc.Read().Doc) != before {
			t.Fatal("navigation changed source")
		}
		saveNativeUI(t, w, "replay-source-"+lang)
		e.choose([]string{"headline"})
		if err := h.act("patch", jsonText(O{"revision": e.cv.Revision, "patches": O{"headline": O{"content": "Shared"}}})); err != nil {
			t.Fatal(err)
		}
		w.Frame()
		if e.frame.ByID("headline").Text != "Shared" || e.clock.ms != 6200 || e.returnTo.Peek() != at || at.mark.VideoMS != 4400 {
			t.Fatal("lost return point")
		}
		other := *at
		other.mark.VisitID = "first"
		other.mark.VideoMS = 6200
		other.mark.Direction = "forward"
		if err := e.openReplaySource(&other); err != nil || e.frame.ByID("headline").Text != "Shared" {
			t.Fatal(err, "edits were copied to a visit")
		}
		invalid := other
		invalid.mark.StepID = "gone"
		if e.openReplaySource(&invalid) == nil || e.returnTo.Peek() != &other || e.clock.ms != 6200 {
			t.Fatal("missing source relocated")
		}
		other.mark.StepID = ""
		other.mark.SourceMS = 450
		if err := e.openReplaySource(&other); err != nil || e.cv.Index != 0 || e.inTime() {
			t.Fatal(err, "page entry changed the first action")
		}
	}
}
func TestReplayVisibleTime(t *testing.T) {
	r := &liveReplay{}
	a := &audienceSurface{show: &show{review: r}}
	a.ink.Timer.Value = 9000
	a.commitReplayTime(sampleJob{videoMS: 6650})
	if !r.displayed || r.videoMS != 6650 {
		t.Fatal("used the leading clock")
	}
	if replayTime(59999.9) != "01:00.000" || replayTime(3600105) != "1:00:00.105" {
		t.Fatal("timestamp rounding")
	}
}
