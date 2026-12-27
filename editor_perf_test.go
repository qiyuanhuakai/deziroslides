package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPerformanceLocalTracePrivacy(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		e, w := nativeEditorTest(t, gestureFixture(t), lang, 1430, 947)
		t.Run(lang, func(t *testing.T) {
			if e.perf != nil {
				t.Fatal("tracing by default")
			}
			rev := e.cv.Revision
			e.do("perfView", "")
			w.Frame()
			if !w.HasText(e.h.prefs.T("perfView")) {
				t.Fatal(w.Texts())
			}
			if err := w.Click(e.h.prefs.T("perfStart")); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			e.choose([]string{"B"})
			w.Frame()
			if e.perf == nil || !e.perf.active || len(e.perf.samples) != 1 || e.perf.count < 1 || e.renderer.Trace != nil {
				t.Fatal("opt-in trace missing")
			}
			e.do("perfView", "")
			w.Frame()
			if err := w.Click(e.h.prefs.T("perfStop")); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			if e.perf.active || e.perf.stop != nil || e.cv.Revision != rev {
				t.Fatal("leaked timer or edit")
			}
			data := e.performanceJSON(e.measureNow())
			if !json.Valid([]byte(data)) || strings.Contains(data, "square.svg") || strings.Contains(data, "甲") || strings.Contains(data, "workspaceName") || !strings.Contains(data, "\"goLiveAfterGCBytes\"") {
				t.Fatal("diagnostics not anonymous")
			}
		})
	}
}
