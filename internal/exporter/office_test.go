package exporter

import (
	"archive/zip"
	"bytes"
	"context"
	"io/fs"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestOfficeModes(t *testing.T) {
	p, e := store.Compile(testBook(t))
	if e != nil {
		t.Fatal(e)
	}
	for _, test := range []struct {
		opt  Options
		want int
	}{
		{Options{}, 3}, {Options{PPTXMode: "motion"}, 5}, {Options{PPTXMode: "motion", States: "base"}, 3},
		{Options{PPTXMode: "image", PPTXText: "editable"}, 0}, {Options{PPTXMode: "editable", PPTXMorph: "auto"}, 0},
		{Options{PPTXMode: "motion", PPTXVideo: true}, 0}, {Options{PPTXMode: "editable", PPTXClips: []string{"2.0"}}, 0},
		{Options{PPTXMode: "editable", PPTXRaster: []string{"mistake/missing"}}, 0},
	} {
		d, err := PlanDelivery(p, "pptx", test.opt)
		if (err != nil) != (test.want == 0) || err == nil && len(d.States) != test.want {
			t.Fatalf("options %#v: %v", test.opt, err)
		}
	}
	if _, e = PlanDelivery(p, "png", Options{PPTXMode: "editable"}); e == nil {
		t.Fatal("accepted PPTX options on PNG")
	}
}
func TestOfficeShapesAndLinks(t *testing.T) {
	p, e := store.Compile(testBook(t))
	if e != nil {
		t.Fatal(e)
	}
	d, e := PlanDelivery(p, "pptx", Options{PPTXMode: "motion"})
	if e != nil {
		t.Fatal(e)
	}
	var file bytes.Buffer
	writer, e := NewPowerPoint(&file, 1280, 720)
	if e != nil {
		t.Fatal(e)
	}
	for i := range d.States {
		page := &OfficePage{Version: 1, Width: 1280, Height: 720}
		for j, id := range []string{"headline", "box"} {
			off := float32(32 + 120*j)
			n := stage.Node{ID: id, Alpha: 1, Width: 100, Height: 45, Kind: "shape", Box: [4]float32{off, 20, 100, 45}, Quad: [4][2]float32{{off, 20}, {off + 100, 20}, {off + 100, 65}, {off, 65}}, Text: "A < B"}
			obj := &OfficeObject{Node: n, Text: &OfficeText{Paragraphs: []OfficeParagraph{{Runs: []OfficeRun{{Text: "A < B", Size: 32, Family: "ABC & Co"}, {Text: "x", Size: 18, Baseline: .3}}}}}}
			page.Objects = append(page.Objects, obj)
		}
		page.Objects = append(page.Objects, &OfficeObject{Node: stage.Node{ID: "wire", Alpha: 1, Kind: "edge", From: "headline", To: "box", Path: [7]float32{132, 42.5, 142, 42.5, 152, 42.5}, Draw: 1, Arrow: true, Box: [4]float32{132, 42.5, 20, 0}}})
		if e = d.ResolvePage(i, page, nil); e != nil {
			t.Fatal(e)
		}
		if e = writer.AppendObjects(d, i, page); e != nil {
			t.Fatal(e)
		}
	}
	if e = writer.Close(); e != nil {
		t.Fatal(e)
	}
	verify := func(n int) error {
		return VerifyPowerPoint(context.Background(), bytes.NewReader(file.Bytes()), int64(file.Len()), n)
	}
	if e = verify(5); e != nil {
		t.Fatal(e)
	}
	if verify(4) == nil {
		t.Fatal("incorrect number of slides accepted")
	}
	z, _ := zip.NewReader(bytes.NewReader(file.Bytes()), int64(file.Len()))
	read := func(name string) string {
		b, err := fs.ReadFile(z, "ppt/slides/"+name+".xml")
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	a, b, c := read("slide1"), read("slide2"), read("slide3")
	if strings.Contains(a, "!!") || strings.Contains(b, "p159:morph") || !strings.Contains(c, "p159:morph") || !strings.Contains(c, "!!headline") || strings.Contains(c, "<p:pic>") {
		t.Fatalf("unrelated pages matched or adjacent steps lost: %v", d.OfficeReport)
	}
	for _, want := range []string{"<p:cxnSp>", "<a:stCxn", "<a:endCxn", "A &lt; B", "ABC &amp; Co", `sz="2400"`, `baseline="30000"`} {
		if !strings.Contains(b, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, what := range []string{"id=\"3\"", "rId1", "slideLayout1.xml"} {
		var out bytes.Buffer
		w := zip.NewWriter(&out)
		for _, f := range z.File {
			raw, err := fs.ReadFile(z, f.Name)
			if err != nil {
				t.Fatal(err)
			}
			if f.Name == "ppt/slides/slide1.xml" && strings.HasPrefix(what, "id=") {
				raw = bytes.Replace(raw, []byte(what), []byte(`id="2"`), 1)
			}
			if f.Name == "ppt/slides/_rels/slide1.xml.rels" {
				raw = bytes.Replace(raw, []byte(what), []byte("Missing"), 1)
			}
			part, _ := w.Create(f.Name)
			_, _ = part.Write(raw)
		}
		_ = w.Close()
		if VerifyPowerPoint(context.Background(), bytes.NewReader(out.Bytes()), int64(out.Len()), 5) == nil {
			t.Fatal("corruption not detected", what)
		}
	}
}
func TestOfficeCurves(t *testing.T) {
	data, ok := editablePath(OfficePath{Data: "M0 0 H120 V180l50 20c20 20 20 -20 60 -20s20 10 80 10q8 6 12 12t5 5z"})
	if !ok || strings.Count(data, "<a:cubicBezTo>") != 2 || strings.Count(data, "<a:quadBezTo>") != 2 {
		t.Fatal(data)
	}
	for _, source := range []string{"M0 0 A25 25 45 0 1 50 100", "M0", "...", "M0 0 Z 1 2"} {
		if _, valid := editablePath(OfficePath{Data: source}); valid {
			t.Fatal("unsupported path", source)
		}
	}
}
