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

func TestPowerPointPropertyTracks(t *testing.T) {
	doc := store.NewPresentation()
	scene := store.Find(doc, "scenes", "s1")
	base := store.Obj(scene["base"])
	page := &OfficePage{Version: OfficeVersion, Width: 1280, Height: 720}
	track := func(id, prop, ease string, from, to any) O {
		return O{"id": "keys_" + id, "kind": "keyframes", "targets": []any{id}, "version": 1., "durationMs": 2400., "at": 0., "property": prop, "keys": []any{
			O{"t": 0., "value": from, "ease": ease}, O{"t": 1., "value": to},
		}}
	}
	scene["steps"] = []any{O{"id": "run", "autoMotion": true, "ops": []any{}, "motion": []any{
		track("a", "x", "linear", 306., 1146.), track("b", "x", "smooth", 306., 1146.),
		track("c", "opacity", "linear", 0., 1.), track("d", "style.color", "linear", "#215ba1", "#e57612"),
		track("e", "visible", "hold", true, false),
	}}}
	for i, id := range []string{"a", "b", "c", "d", "e"} {
		y := 80. + float64(i)*80
		base["elements"] = append(store.List(base["elements"]), O{"type": "text", "id": id, "x": 306., "y": y, "w": 110., "h": 50., "content": id})
		page.Objects = append(page.Objects, &OfficeObject{Key: "s1/" + id, Name: id, Node: stage.Node{ID: id, Kind: "text", Alpha: 1}, MapKind: "text", Scale: 1, Box: [4]float64{306, y, 110, 50}, Text: &OfficeText{Paragraphs: []OfficeParagraph{{Runs: []OfficeRun{{Text: id, Size: 16}}}}}})
	}
	plan, err := store.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	d, err := PlanDelivery(plan, "pptx", Options{PPTXMode: "motion"})
	if err != nil || len(d.States) != 1 || !d.States[0].Build {
		t.Fatal("expected a single editable slide", err)
	}
	var buf bytes.Buffer
	writer, err := NewPowerPoint(&buf, 1280, 720)
	if err != nil {
		t.Fatal(err)
	}
	if err = writer.AppendObjects(d, 0, page); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err = VerifyPowerPoint(context.Background(), bytes.NewReader(buf.Bytes()), int64(buf.Len()), 1); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	xml, err := fs.ReadFile(z, "ppt/slides/slide1.xml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(xml)
	for needle, count := range map[string]int{
		`nodeType="clickEffect"`: 1, `nodeType="withEffect"`: 3, `<p:anim `: 2,
		`<p:tav `: 67, `val="#ppt_x+0.65625"`: 2, `val="#ppt_x+0.102539062"`: 1,
		`<p:animClr`: 1, `transition="in"`: 1,
	} {
		if got := strings.Count(s, needle); got != count {
			t.Errorf("%s: got %d, want %d", needle, got, count)
		}
	}
	if !strings.Contains(strings.Join(page.Warnings, ","), "PPTX_MOTION_SKIPPED") {
		t.Error("missing report for the unsupported discrete track", page.Warnings)
	}
}
