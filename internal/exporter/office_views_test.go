package exporter

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func officeComparisonFixture(t *testing.T) *store.Plan {
	t.Helper()
	doc, err := store.NewExample("matrix", "en", "")
	if err != nil {
		t.Fatal(err)
	}
	// The host has no steps. Two columns have independent timelines of
	// different lengths. Other columns keep the same local IDs.
	for _, name := range []string{"viewA", "viewB"} {
		sc := store.Find(doc, "scenes", name)
		sc["note"] = "speaker-" + name
		sc["steps"] = []any{O{"id": "move", "ops": []any{O{"op_id": "shift", "action": "update", "targetId": "bar", "set": O{"y": 320.}, "anim": O{"type": "morph", "duration": 330.}}}, "note": "move-" + name}}
		if name == "viewB" {
			sc["steps"] = append(store.List(sc["steps"]), O{"id": "wait", "ops": []any{}, "note": "wait-B"})
		}
	}
	p, err := store.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPowerPointComparisonSelection(t *testing.T) {
	p := officeComparisonFixture(t)
	for _, test := range []struct {
		o    Options
		size int
	}{
		{Options{PPTXMode: "editable"}, 1},
		{Options{PPTXMode: "motion"}, 1},
		{Options{PPTXViews: "layout"}, 1},
		{Options{PPTXMode: "editable", PPTXViews: "sequential"}, 8},
		{Options{PPTXMode: "motion", PPTXViews: "sequential", PPTXMorph: "off"}, 8},
		{Options{PPTXViews: "sequential", States: "base"}, 5},
		{Options{PPTXViews: "sequential", States: "final"}, 5},
		{Options{PPTXViews: "sequential", States: "1.0"}, 5},
		{Options{PPTXMode: "editable", PPTXRaster: []string{"viewA/bar", "scene/view/paneB/object/number"}}, 1},
		{Options{PPTXMode: "editable", PPTXRaster: []string{"viewA/missing"}}, 0},
		{Options{PPTXMode: "image", PPTXViews: "sequential"}, 0},
		{Options{PPTXViews: "unknown"}, 0},
		{Options{PPTXViews: "sequential", Mode: "single"}, 0},
		{Options{PPTXViews: "sequential", PPTXVideo: true}, 0},
	} {
		d, e := PlanDelivery(p, "pptx", test.o)
		if (e != nil) != (test.size == 0) || e == nil && (len(d.States) != test.size || !d.Editable()) {
			t.Fatalf("options %+v, expected %d slides, error %v", test.o, test.size, e)
		}
		if e == nil && test.o.PPTXViews == "sequential" && (test.o.States == "final" || test.o.States == "base") {
			for _, s := range d.States {
				end := 0
				if test.o.States == "final" {
					end = len(d.officeChild(s.ViewScene).Steps)
				}
				if s.ViewStep == nil || *s.ViewStep != end {
					t.Fatalf("%s did not choose local step %d for %s", test.o.States, end, s.ViewScene)
				}
			}
		}
	}
	if _, e := PlanDelivery(p, "pdf", Options{PPTXViews: "layout"}); e == nil {
		t.Fatal("accepted PPTX option in PDF")
	}
}

func TestPowerPointSequentialFocus(t *testing.T) {
	p := officeComparisonFixture(t)
	d, err := PlanDelivery(p, "pptx", Options{PPTXViews: "sequential", Notes: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w, err := NewPowerPoint(&buf, 1280, 720)
	if err != nil {
		t.Fatal(err)
	}
	evaluator, err := stage.NewEvaluator(d.Plan)
	if err != nil {
		t.Fatal(err)
	}
	_, r := stage.Select(d.Plan, "stageNative")
	want := []string{"paneA/0", "paneA/1", "paneB/0", "paneB/1", "paneB/2", "paneC/0", "paneD/0", "paneE/0"}
	for i, s := range d.States {
		if s.ViewStep == nil || len(s.ViewIDs) != 1 || fmt.Sprint(s.ViewIDs[0], "/", *s.ViewStep) != want[i] {
			t.Fatalf("wrong order %+v", s)
		}
		frame, err := evaluator.Sample(s.Index, 0, O{"mode": s.Variant, "view_ids": s.ViewIDs, "view_step": *s.ViewStep})
		if err != nil {
			t.Fatal(err)
		}
		if len(frame.Panes) != 1 || frame.Panes[0].ID != s.ViewIDs[0] || frame.Panes[0].Frame.Step != *s.ViewStep {
			t.Fatalf("incorrect focused view %d", i)
		}
		sheet := NativeOffice(frame, r, false)
		if err := d.ResolvePage(i, sheet, nil); err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(sheet.Objects, func(o *OfficeObject) bool {
			return o.MapKind == "shape" && o.LocalID == "bar" && o.ViewID == s.ViewIDs[0]
		}) {
			t.Fatalf("missing editable bar on slide %d", i+1)
		}
		if err := w.AppendObjects(d, i, sheet); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := VerifyPowerPoint(context.Background(), bytes.NewReader(buf.Bytes()), int64(buf.Len()), len(want)); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		b, e := fs.ReadFile(z, name)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	if !strings.Contains(read("ppt/notesSlides/notesSlide5.xml"), "wait-B") {
		t.Fatal("wrong child note")
	}
	d.Options.Notes = false
	if d.officeNotes(1) != "" {
		t.Fatal("notes ignored opt-in")
	}
	for i, info := range d.OfficeReport["pages"].([]O) {
		morph := i == 1 || i == 3 || i == 4
		if info["morph"] != morph || (!morph && i > 0 && info["fadeMs"] != 180) {
			t.Fatalf("incorrect transition %d: %v %v", i, info["morph"], info["fadeMs"])
		}
	}
}

func TestPowerPointPaneClippingAndNamespaces(t *testing.T) {
	d := &Delivery{Options: Options{PPTXMode: "editable"}, Format: "pptx", States: []Still{{Scene: "matrix"}}}
	page := &OfficePage{Version: OfficeVersion, Width: 420, Height: 120}
	for k, id := range []string{"a", "b"} {
		dx := float32(k * 210)
		box := [4]float32{dx, 0, 200, 120}
		v := OfficePane{Pane: stage.Pane{ID: id, SceneID: "same", Box: box, Opacity: 1, Clip: box, Pose: [3]float32{dx, 0, .5}}}
		add := func(id string, x float32) *OfficeObject {
			obj := &OfficeObject{Node: stage.Node{ID: id, Kind: "shape", Alpha: 1, Box: [4]float32{x, 20, 40, 40}, Width: 40, Height: 40, Quad: [4][2]float32{{x, 20}, {x + 40, 20}, {x + 40, 60}, {x, 60}}}}
			v.Objects = append(v.Objects, obj)
			return obj
		}
		add("left", 20)
		add("right", 260)
		add("hidden", -90)
		add("crop", 370)
		caption := add("label", -.35)
		caption.Node.Kind = "text"
		caption.Text = &OfficeText{}
		caption.TextBounds = &[4]float64{2, 4, 35, 35}
		v.Objects = append(v.Objects, &OfficeObject{Node: stage.Node{ID: "wire", Kind: "edge", Alpha: 1, Draw: 1, From: "left", To: "right", Box: [4]float32{60, 40, 200, 0}, Path: [7]float32{60, 40, 160, 40, 260, 40}}})
		page.Panes = append(page.Panes, v)
	}
	if e := d.ResolvePage(0, page, nil); e != nil {
		t.Fatal(e)
	}
	ids := map[string]bool{}
	for _, obj := range page.Objects {
		if ids[obj.Node.ID] {
			t.Fatal("duplicate", obj.Node.ID)
		}
		ids[obj.Node.ID] = true
		switch obj.LocalID {
		case "hidden":
			t.Fatal("offscreen object included")
		case "crop":
			if obj.MapKind != "raster" || obj.Reason != "PPTX_CLIPPED" || obj.Clip == nil {
				t.Fatal("unclipped content")
			}
		case "label":
			if obj.MapKind != "text" {
				t.Fatal("rounded empty margin discarded text")
			}
		case "wire":
			if obj.Scale != .5 || !ids[obj.From] || !ids[obj.To] || !strings.HasPrefix(obj.From, "view/"+obj.ViewID+"/") || obj.Node.Path[4]-obj.Node.Path[0] != 100 {
				t.Fatal("bad connection", obj)
			}
		}
	}
	if len(ids) != 12 {
		t.Fatal("expected two sets of objects", ids)
	}
}
