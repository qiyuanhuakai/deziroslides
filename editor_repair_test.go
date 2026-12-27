package main

import (
	"fmt"
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/recording"
)

func TestRecordingEditInterval(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		e, w := nativeEditorTest(t, timeDoc(), lang, 1350, 850)
		snap := e.h.doc.Read()
		plan, err := snap.Playback(false)
		if err != nil {
			t.Fatal(err)
		}
		old := *plan
		old.Steps = slices.Clone(plan.Steps)
		old.Steps[0].Duration /= 2
		cap := recording.New(&old, snap.DocumentID(), snap.Revision, "", "Motion")
		step := plan.ID(1)
		st := presenter.State{Step: &step, Direction: "forward", Duration: 5300, Position: 3100, Status: "paused"}
		cap.Sample(0, st, presenter.Input{})
		st.Direction, st.Status = "reverse", "playing"
		cap.Sample(240, st, presenter.Input{})
		take := cap.End(1100)
		row := normalizeData[O](recording.Report(plan, take))
		d := e.newDialog("recordings", 755)
		var action string
		var args O
		d.build = func() { d.takeDetail(row, false, func(cmd string, data O) { action, args = cmd, data }) }
		d.show()
		w.Frame()
		w.Frame()
		if !w.HasText(d.T("recAffected")) || !w.HasText(d.T("recInspectTarget")) {
			t.Fatal(row, w.Texts())
		}
		saveNativeUI(t, w, "interval-"+lang)
		if err := w.Click(fmt.Sprintf(d.T("recRelated"), 2)); err != nil {
			t.Fatal(err)
		}
		w.Frame()
		if err := w.Click(d.T("recRebind")); err != nil {
			t.Fatal(err)
		}
		if action != "rebind" || args["id"] != take.ID || args["visit"] != take.Visits[0].ID || args["event"] != 0. || args["stepId"] != "generate" || args["index"] != 1. || args["all"] != true {
			t.Fatal(action, args)
		}
		if err := w.Click(d.T("recInspectTarget")); err != nil {
			t.Fatal(err)
		}
		w.Frame()
		w.Frame()
		if d.active() || !e.inTime() || e.clock.ms != 6200 || e.returnTo.Peek() != nil || e.h.doc.Read().Revision != snap.Revision {
			t.Fatal(d.err.Peek(), e.clock.ms)
		}
	}
}
