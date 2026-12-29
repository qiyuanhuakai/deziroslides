package app

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestIncrementalPreviews(t *testing.T) {
	p, err := store.OpenProject(filepath.Join("../../examples", "geometry.deziro.json"), true)
	if err != nil {
		t.Fatal(err)
	}
	var rendered []int
	render := func(ctx context.Context, d *exporter.Delivery, write func(int, []byte) error) ([]any, error) {
		if len(d.States) == 0 {
			t.Fatal("empty renderer launch")
		}
		for i, st := range d.States {
			rendered = append(rendered, st.Page)
			img := image.NewRGBA(image.Rect(0, 0, 24, 16))
			img.Set(1, 1, color.RGBA{R: uint8(st.Page), A: 255})
			var buf bytes.Buffer
			if e := png.Encode(&buf, img); e != nil {
				return nil, e
			}
			if e := write(i, buf.Bytes()); e != nil {
				return nil, e
			}
		}
		return nil, nil
	}
	ctx := t.Context()
	pkg := dzs.New(dzs.Presentation)
	pkg.Previews, err = makePreviews(ctx, p.Plan, pkg, "", render)
	if err != nil || len(rendered) != 5 {
		t.Fatal("fresh", rendered, err)
	}
	path := filepath.Join(t.TempDir(), "project.dzs")
	if err = store.WriteProject(ctx, dzs.Transaction{Path: path}, p.Doc, pkg); err != nil {
		t.Fatal(err)
	}
	saved, err := store.OpenProject(path, true)
	if err != nil {
		t.Fatal(err)
	}
	s := &store.Store{}
	s.Adopt(saved)
	c := saved.Origin.Container
	names, err := c.ThumbnailNames(saved.Doc)
	if err != nil {
		t.Fatal(err)
	}
	check := func(d O, cover string, want ...int) map[string][]byte {
		t.Helper()
		rendered = nil
		plan, e := store.Compile(d)
		if e != nil {
			t.Fatal(e)
		}
		out, e := savePreviews(ctx, plan, c, cover, render, s.PreviewBaseline(c))
		if e != nil || !slices.Equal(rendered, want) {
			t.Fatalf("got pages %v want %v, %v", rendered, want, e)
		}
		return out
	}
	doc := store.Copy(saved.Doc)
	slides := store.List(doc["slides"])
	store.Obj(slides[1])["note"] = "speaker notes only"
	same := check(doc, "")
	if len(same) != 6 {
		t.Fatal("lost cached previews")
	}
	for path, b := range pkg.Previews {
		if !bytes.Equal(same[path], b) {
			t.Fatal("cache changed", path)
		}
	}
	cover := saved.Book.Pages[3].ID()
	out := check(doc, cover, 4)
	if !bytes.Equal(out[dzs.Cover], pkg.Previews[names[cover]]) {
		t.Fatal("stale cover")
	}
	store.Obj(slides[1])["background"] = "#567abc"
	check(doc, "", 2)
	store.Obj(slides[1])["hidden"] = true
	out = check(doc, "", 1, 3, 4, 5)
	if _, ok := out[names[saved.Book.Pages[1].ID()]]; ok {
		t.Fatal("leaked hidden slide")
	}
	doc = store.Copy(saved.Doc)
	store.Obj(doc["meta"])["viewport"] = O{"width": 1024, "height": 768}
	check(doc, "", 1, 2, 3, 4, 5)
	delete(c.Archive.Files, names[cover])
	check(store.Copy(saved.Doc), "", 4)
}
