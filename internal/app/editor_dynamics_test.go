package app

import (
	"math"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestDynamicsEditor(t *testing.T) {
	for _, existing := range []bool{false, true} {
		doc := store.NewPresentation()
		var err error
		if existing {
			doc, err = store.NewExample("spring", "en", "")
			if err != nil {
				t.Fatal(err)
			}
		}
		e, w := nativeEditorTest(t, doc, "en", 1450, 910)
		before := store.Digest(e.h.doc.Read().Doc)
		e.tool("dynamicsEditor")
		w.Frame()
		w.Frame()
		d := e.dialog.Peek()
		if d == nil || d.draft == nil {
			t.Fatal("missing editor")
		}
		if _, _, err := d.draft(); err != nil {
			t.Fatal(err)
		}
		d.showDraft()
		waitForm(t, w, d)
		if before != store.Digest(e.h.doc.Read().Doc) {
			t.Fatal("preview changed source")
		}
		if existing {
			saveNativeUI(t, w, "dynamics-editor")
			d.dismiss()
			continue
		}
		d.submit()
		w.Frame()
		if d.err.Peek() != "" || len(store.List(e.h.doc.Read().Book.Get("scenes", e.h.sceneID)["simulations"])) != 1 || len(e.cv.Plan.Steps) == 0 {
			t.Fatal("commit", d.err.Peek())
		}
		e.do("undo", "")
		if before != store.Digest(e.h.doc.Read().Doc) {
			t.Fatal("undo")
		}
	}
}
func TestSimulationBranchAcceptOrDiscard(t *testing.T) {
	d, err := store.NewExample("spring", "zh", "")
	if err != nil {
		t.Fatal(err)
	}
	e, w := nativeEditorTest(t, d, "zh", 1480, 950)
	e.do("seek", "1")
	before := store.Digest(e.h.doc.Read().Doc)
	get := func(ms int, input []any) float64 {
		t.Helper()
		f, err := e.eval.Sample(1, float64(ms), O{"preview": true, "simulate": true, "interactions": input, "captureSimulation": true})
		if err != nil || len(f.Issues) > 0 {
			t.Fatal(err, f)
		}
		return float64(f.ByID("mass").Box[0])
	}
	normal, past := get(3200, nil), get(870, nil)
	for i := 0; i < 2; i++ {
		f, err := e.eval.Sample(1, 1000, O{"preview": true, "simulate": true, "captureSimulation": true, "interactions": []any{O{"type": "widget", "controlId": "damping", "value": .5}, O{"type": "seekMs", "value": 3200.}}})
		if err != nil || !canEditBranch(f) {
			t.Fatal(err)
		}
		if err = e.editBranchAt(f, e.cv.Revision); err != nil {
			t.Fatal(err)
		}
		w.Frame()
		w.Frame()
		current := float64(f.ByID("mass").Box[0])
		if math.Abs(current-normal) < 1 || len(store.List(store.Obj(e.clock.branch.state["local"])["simulationInputs"])) != 1 {
			t.Fatal("missing branch", normal, current, e.clock.branch.state)
		}
		if !e.seekMoment(870) || float64(e.frame.ByID("mass").Box[0]) != past {
			t.Fatal("late control changed past")
		}
		if !e.seekMoment(3200) || float64(e.frame.ByID("mass").Box[0]) != current {
			t.Fatal("scrub lost branch")
		}
		if before != store.Digest(e.h.doc.Read().Doc) {
			t.Fatal("simulation persisted before acceptance")
		}
		action := "branchKeep"
		if i == 0 {
			action = "branchLeave"
		}
		if err := w.Click(e.h.prefs.T(action)); err != nil {
			t.Fatal(err)
		}
		w.Frame()
		w.Frame()
		if e.clock.branch != nil {
			t.Fatal("branch not released")
		}
		if i == 1 {
			if get(3200, nil) != current || get(870, nil) != past {
				t.Fatal("accepted event did not replay at the original time")
			}
			e.do("undo", "")
		}
		if before != store.Digest(e.h.doc.Read().Doc) {
			t.Fatal("unexpected source changes")
		}
	}
}

func TestSimulationTrialControls(t *testing.T) {
	for _, size := range []struct {
		width, height float32
		suffix        string
	}{{1450, 950, ""}, {1152, 720, "-small"}} {
		t.Run("window"+size.suffix, func(t *testing.T) {
			doc, err := store.NewExample("spring", "zh", "")
			if err != nil {
				t.Fatal(err)
			}
			e, w := nativeEditorTest(t, doc, "zh", size.width, size.height)
			before := store.Digest(e.h.doc.Read().Doc)
			e.tool("simulateEvents")
			w.Frame()
			w.Frame()
			d := e.dialog.Peek()
			if d == nil || !w.HasText(e.h.prefs.T("dynPosition")) {
				t.Fatal(w.Texts())
			}
			saveNativeUI(t, w, "simulation-trial"+size.suffix)
			if err := w.Click("阻尼比"); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			w.Frame()
			if err := w.Click(e.h.prefs.T("branchUse")); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			w.Frame()
			if e.clock.branch == nil || len(store.List(store.Obj(e.clock.branch.state["local"])["simulationInputs"])) != 1 || before != store.Digest(e.h.doc.Read().Doc) {
				t.Fatal("no trial", e.clock.branch)
			}
		})
	}
}

func TestSimulationVariableFollowsSeek(t *testing.T) {
	doc, err := store.NewExample("spring", "en", "")
	if err != nil {
		t.Fatal(err)
	}
	e, _ := nativeEditorTest(t, doc, "en", 1450, 910)
	for _, x := range []struct {
		ms   int
		want float64
	}{{3400, .5}, {910, .075}, {1000, .5}, {0, .075}} {
		frame, err := e.eval.Sample(1, 1000, O{"preview": true, "simulate": true, "interactions": []any{O{"type": "widget", "controlId": "damping", "value": .5}, O{"type": "seekMs", "value": x.ms}}})
		if err != nil {
			t.Fatal(err)
		}
		if got := store.Num(store.Obj(frame.Preview["variables"])["damping"], -1); math.Abs(got-x.want) > 1e-6 {
			t.Fatalf("seek %d expected %f got %f", x.ms, x.want, got)
		}
	}
}
