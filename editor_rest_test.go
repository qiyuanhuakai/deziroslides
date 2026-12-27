package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestRecordingEditOneRest(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		e, w := nativeEditorTest(t, timeDoc(), lang, 1350, 850)
		d := e.newDialog("recordings", 755)
		row := O{"id": "live", "visits": []any{O{"id": "third", "title": "Motion", "startMs": 1200., "durationMs": 6300., "rests": []any{
			O{"event": 4., "stepId": "a", "startMs": 2800., "durationMs": 1300.},
			O{"event": 7., "stepId": "b", "startMs": 6500., "durationMs": 1000.},
		}}}}
		var action string
		var args O
		d.build = func() { d.takeDetail(row, false, func(cmd string, data O) { action, args = cmd, data }) }
		d.show()
		w.Frame()
		w.Frame()
		if err := w.Click(d.T("recEditRest")); err != nil {
			t.Fatal(err)
		}
		w.Frame()
		w.Frame()
		if !w.HasText(d.T("recRestWindow")) || !w.HasText(d.T("recApplyRest")) {
			t.Fatal(w.Texts())
		}
		saveNativeUI(t, w, "rest-"+lang)
		label, found := w.Find(d.T("recRestSeconds"))
		if !found {
			t.Fatal("missing duration label")
		}
		w.ClickAt(ui.Point{X: label.X + label.W + 28, Y: label.Y + label.H/2})
		w.Key(ui.Ctrl, ui.KeyA)
		w.Type("625ms")
		w.Frame()
		w.Frame()
		if err := w.Click(d.T("recApplyRest")); err != nil {
			t.Fatal(err)
		}
		if action != "rest" || args["visit"] != "third" || args["id"] != "live" || store.Num(args["event"], 0) != 4 || store.Num(args["durationMs"], 0) != 625 {
			t.Fatal(action, args, w.Texts())
		}
	}
}
