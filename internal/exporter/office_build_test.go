package exporter

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/png"
	"io/fs"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func buildBook(t *testing.T) *store.Plan {
	t.Helper()
	d := store.NewPresentation()
	scene := store.Find(d, "scenes", "s1")
	store.Obj(store.List(d["slides"])[0])["note"] = "Presenter only <note> & detail"
	base := store.Obj(scene["base"])
	for i, id := range []string{"a", "b", "c"} {
		base["elements"] = append(store.List(base["elements"]), O{"id": id, "type": "text", "x": 100. + float64(i)*200, "y": 160., "w": 180., "h": 80., "content": id})
	}
	cue := func(id, kind string, ids ...any) O {
		return O{"id": id, "kind": kind, "targets": ids, "version": 1., "durationMs": 260., "staggerMs": 40.}
	}
	steps := []any{}
	for i, c := range []O{cue("appear", "fade", "a", "b"), cue("reveal", "paragraphs", "c"), cue("hide", "fadeOut", "b"), cue("accent", "pulse", "a")} {
		steps = append(steps, O{"id": "step_" + store.Str(c["id"]), "note": "note " + store.Str(c["id"]), "enter": i == 0, "autoMotion": true, "ops": []any{}, "motion": []any{c}})
	}
	scene["steps"] = steps
	p, err := store.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPowerPointOrdinaryBuildSelection(t *testing.T) {
	p := buildBook(t)
	ms := 0.
	for _, tc := range []struct {
		format string
		o      Options
		count  int
		build  bool
	}{
		{"pptx", Options{}, 1, true},
		{"pptx", Options{PPTXMode: "editable"}, 1, true},
		{"pptx", Options{PPTXMode: "motion"}, 1, true},
		{"pptx", Options{PPTXMode: "editable", States: "all"}, 1, true},
		{"pptx", Options{PPTXMode: "image"}, 1, false},
		{"pptx", Options{PPTXMode: "motion", States: "base"}, 1, false},
		{"pptx", Options{PPTXMode: "motion", States: "1.1,1.2"}, 2, false},
		{"pptx", Options{PPTXMode: "motion", Position: &ms}, 4, false},
		{"png", Options{States: "all"}, 4, false},
		{"pdf", Options{States: "all"}, 4, false},
	} {
		d, err := PlanDelivery(p, tc.format, tc.o)
		if err != nil {
			t.Fatal(err)
		}
		if len(d.States) != tc.count || d.States[0].Build != tc.build || tc.build && !d.Editable() {
			t.Fatalf("%s %+v: %+v", tc.format, tc.o, d.States)
		}
	}
	if len(p.Steps[0].Motion) != 1 {
		t.Fatal("export modified playback")
	}
}

func TestPowerPointNativeClickGroupsAndNotes(t *testing.T) {
	p := buildBook(t)
	for _, mode := range []string{"motion", "image"} {
		for _, notes := range []bool{false, true} {
			d, err := PlanDelivery(p, "pptx", Options{PPTXMode: mode, Notes: notes})
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			w, err := NewPowerPoint(&out, 160, 90)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "image" {
				var pngData bytes.Buffer
				if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 160, 90))); err != nil {
					t.Fatal(err)
				}
				err = w.AppendStill(d, 0, pngData.Bytes())
			} else {
				page := &OfficePage{Version: OfficeVersion, Width: 160, Height: 90}
				for _, id := range []string{"a", "b", "c"} {
					page.Objects = append(page.Objects, &OfficeObject{Key: "s1/" + id, Name: id, Node: stage.Node{ID: id, Kind: "text", Alpha: 1}, MapKind: "text", Scale: 1, Box: [4]float64{1, 1, 20, 10}, Text: &OfficeText{Paragraphs: []OfficeParagraph{
						{Runs: []OfficeRun{{Text: "Intro", Size: 16}}},
						{Runs: []OfficeRun{{Text: "Detail", Size: 14}}},
					}}})
				}
				err = w.AppendObjects(d, 0, page)
			}
			if err != nil {
				t.Fatal(err)
			}
			if err = w.Close(); err != nil {
				t.Fatal(err)
			}
			if err = VerifyPowerPoint(context.Background(), bytes.NewReader(out.Bytes()), int64(out.Len()), 1); err != nil {
				t.Fatal(err)
			}
			z, _ := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
			xml, err := fs.ReadFile(z, "ppt/slides/slide1.xml")
			if err != nil {
				t.Fatal(err)
			}
			s := string(xml)
			if mode == "motion" {
				for _, token := range []string{`nodeType="mainSeq"`, `evt="onBegin"`, `delay="40"`, `dur="220"`, `<p:pRg st="1" end="1"`, `<p:animScale>`, `transition="out"`, `val="hidden"`} {
					if !strings.Contains(s, token) {
						t.Errorf("missing animation %q", token)
					}
				}
				if strings.Count(s, `nodeType="clickEffect"`) != 3 || strings.Count(s, `nodeType="withEffect"`) != 3 || strings.Count(s, "<p:bldP ") != 3 {
					t.Fatal("incorrect click or object count", s)
				}
			} else if strings.Contains(s, "p:timing") {
				t.Fatal("animations on image export")
			}
			note, err := fs.ReadFile(z, "ppt/notesSlides/notesSlide1.xml")
			if notes {
				if err != nil || !bytes.Contains(note, []byte("Presenter only &lt;note&gt; &amp; detail")) || mode == "motion" && !bytes.Contains(note, []byte("note reveal")) {
					t.Fatal("missing notes", err, string(note))
				}
			} else if err == nil {
				t.Fatal("leaked speaker notes")
			}
			if strings.Contains(s, "Presenter only") {
				t.Fatal("notes in slide content")
			}
		}
	}
}

func TestNativeOfficeTextUsesCharacterRuns(t *testing.T) {
	n := &stage.Node{Kind: "text", Style: O{"fontFamily": "Arial", "fontSize": 20., "fontWeight": "bold"}, Text: `<p>中文<span style="color:#ff8040;font-size:32px;font-weight:400">Mixed</span></p><p><i>End</i></p>`}
	m := stage.TextMetrics{Scale: .75, Lines: []stage.Line{{Start: 0}, {Start: 4}, {Start: 8}}}
	b := nativeOfficeText(n, "中文Mixed\nEnd", m, [4]float64{}, true)
	if len(b.Paragraphs) != 2 || len(b.Paragraphs[0].Runs) != 4 {
		t.Fatal(b.Paragraphs)
	}
	r := b.Paragraphs[0].Runs
	color, _ := colorValue(r[1].Color, 1)
	if r[0].Text != "中文" || !r[0].Bold || r[0].Size != 15 || r[1].Size != 24 || r[1].Bold || color != "FF8040" || r[1].Text != "Mi" || !r[2].Break || r[3].Text != "xed" || !b.Paragraphs[1].Runs[0].Italic {
		t.Fatalf("wrong styled runs: %+v", b.Paragraphs)
	}
}

// Office accepts spTgt references to grouped children in XML, but discards
// the effects when opening the presentation. Check both the group structure
// and the resulting clock, including a nested group animated as a unit.
func TestOfficeAnimatedGroupMembers(t *testing.T) {
	p := buildBook(t)
	d, err := PlanDelivery(p, "pptx", Options{PPTXMode: "motion"})
	if err != nil {
		t.Fatal(err)
	}
	d.Plan.Steps = d.Plan.Steps[:1]
	d.States[0].Index = 1
	d.Plan.Steps[0].Span = nil
	d.Plan.Steps[0].Motion = []store.MotionTrack{
		{Start: 0, End: 260, Spec: O{"id": "together", "kind": "fade", "targets": []any{"outer", "plain"}, "staggerMs": 40.}},
		{Start: 320, End: 580, Spec: O{"id": "alone", "kind": "pulse", "targets": "a"}},
	}
	page := &OfficePage{Version: OfficeVersion, Width: 160, Height: 90}
	for i, id := range []string{"a", "b", "c", "plain", "last"} {
		parents := [][]string{{"outer", "inner"}, {"outer", "unit"}, {"outer", "unit"}, nil, {"untouched"}}
		page.Objects = append(page.Objects, &OfficeObject{
			Key: "s1/" + id, Name: id, Node: stage.Node{ID: id, Kind: "shape", Shape: "rect", Alpha: 1, Box: [4]float32{float32(i) * 20, 5, 16, 12}},
			MapKind: "shape", Scale: 1, Box: [4]float64{float64(i) * 20, 5, 16, 12}, Parents: parents[i],
		})
	}
	var out bytes.Buffer
	w, err := NewPowerPoint(&out, 160, 90)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AppendObjects(d, 0, page); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	if err = VerifyPowerPoint(context.Background(), bytes.NewReader(out.Bytes()), int64(out.Len()), 1); err != nil {
		t.Fatal(err)
	}
	z, _ := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	raw, err := fs.ReadFile(z, "ppt/slides/slide1.xml")
	if err != nil {
		t.Fatal(err)
	}
	xml := string(raw)
	if strings.Count(xml, "<p:grpSp>") != 2 || strings.Count(xml, `<p:animEffect transition="in" filter="fade">`) != 3 || !strings.Contains(xml, `dur="220"`) || strings.Count(xml, `<p:bldP `) != 3 ||
		!strings.Contains(xml, `<p:bldP spid="7"`) || !strings.Contains(xml, `<p:bldP spid="2"`) ||
		strings.Contains(xml, `<p:bldP spid="3"`) || strings.Contains(xml, `<p:bldP spid="4"`) {
		t.Fatal("lost group timing or exposed a child as an external target", xml)
	}
}

func TestOfficeFallbackTransitions(t *testing.T) {
	d := &Delivery{
		Options: Options{PPTXMode: "motion", PPTXMorph: "auto", States: "all"},
		States:  []Still{{Index: 0, Page: 1, Route: 1, Scene: "a"}, {Index: 1, Page: 1, Route: 1, Scene: "a", Step: 1}},
		Plan: &store.Plan{Steps: []store.Step{{Duration: 770}, {Duration: 115, Transition: &store.Transition{Type: "fade"}}, {Duration: 270, Enter: true}},
			Stops: []store.Stop{{Number: 1, SceneID: "a"}, {Number: 1, SceneID: "a", Index: 1}, {Number: 2, SceneID: "b"}, {Number: 2, SceneID: "b", Index: 1}}},
	}
	w := &officeWriter{delivery: d}
	prev := &officeSlide{writer: w, n: 1, page: &OfficePage{Fallback: "view"}}
	cur := &officeSlide{writer: w, n: 2, page: &OfficePage{Fallback: "view"}}
	if ms := cur.pageFade(prev); ms <= 0 || ms > 260 {
		t.Fatal("missing or excessive dissolve", ms)
	}
	d.Options.PPTXMorph = "off"
	if cur.pageFade(prev) != 0 {
		t.Fatal("disabled transition")
	}
	d.Options.PPTXMorph = "auto"
	cur.page.Fallback = ""
	if cur.pageFade(prev) != 0 {
		t.Fatal("unrelated objects should not fade")
	}
	d.States = []Still{d.States[1], {Index: 3, Page: 2, Route: 2, Scene: "b", Step: 1, Build: true}}
	cur.fade = cur.pageFade(prev)
	if cur.fade != 115 || !strings.Contains(cur.transition(), `p14:dur="115"><p:fade/`) {
		t.Fatal("lost authored transition on automatic entrance", cur.transition())
	}
	d.Plan.Steps[1].Transition.Type = "morph"
	if cur.pageFade(prev) != 115 {
		t.Fatal("lost transition from composite slide")
	}
	prev.page.Fallback = ""
	if cur.pageFade(prev) != 0 {
		t.Fatal("unexpected composite fallback")
	}
	cur.page.ViewInfo = []O{{"id": "left"}}
	if cur.pageFade(prev) != 115 {
		t.Fatal("lost authored transition into editable comparison")
	}
	d.Plan.Steps[1].Transition.Type = "cut"
	if cur.pageFade(prev) != 0 {
		t.Fatal("converted a cut to a fade")
	}
	d.Plan.Steps[1].Transition.Type = "fade"
	d.Options.States = "1.1,2.1"
	if cur.pageFade(prev) != 0 {
		t.Fatal("invented a transition between snapshots")
	}
}
