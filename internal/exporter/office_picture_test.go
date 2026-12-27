package exporter

import (
	"archive/zip"
	"bytes"
	"context"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"strings"
	"testing"
)

func TestPictureCroppedPackage(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 120, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 120; x++ {
			v := color.RGBA{20, 223, 20, 255}
			if x < 30 || x >= 90 {
				v = color.RGBA{255, 0, 0, 255}
			}
			img.SetRGBA(x, y, v)
		}
	}
	var source bytes.Buffer
	if err := png.Encode(&source, img); err != nil {
		t.Fatal(err)
	}
	asset, err := store.Resource("hidden.png", "image/png", "", source.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	doc := store.NewPresentation()
	doc["assets"] = []any{asset}
	base := store.Obj(store.Find(doc, "scenes", "s1")["base"])
	for i, id := range []string{"crop1", "crop2"} {
		base["elements"] = append(store.List(base["elements"]), O{"id": id, "type": "image", "assetId": asset["id"], "style": O{"flipX": i == 1}, "fit": "contain", "x": 40. + float64(i)*340, "y": 90., "w": 300., "h": 200., "crop": O{"x": .25, "y": 0., "width": .5, "height": 1., "space": "source"}})
	}
	plan, err := store.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	d, err := PlanDelivery(plan, "pptx", Options{PPTXMode: "editable"})
	if err != nil {
		t.Fatal(err)
	}
	renderer := stage.NewRenderer()
	defer renderer.Release()
	renderer.Bind(d.Plan)
	evaluator, err := stage.NewEvaluator(d.Plan)
	if err != nil {
		t.Fatal(err)
	}
	f, err := evaluator.Sample(0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	page := NativeOffice(f, renderer, false)
	if err = d.ResolvePage(0, page, nil); err != nil {
		t.Fatal(err)
	}
	if len(page.Objects) != 2 || page.Objects[0].MapKind != "image" || len(page.Objects[0].Visual) == 0 {
		t.Fatal("PPTX not editable", page.Objects)
	}
	if &page.Objects[0].Visual[0] != &page.Objects[1].Visual[0] {
		t.Fatal("duplicate visible pixel bytes")
	}
	var out bytes.Buffer
	writer, err := NewPowerPoint(&out, 1280, 720)
	if err != nil {
		t.Fatal(err)
	}
	if err = writer.AppendObjects(d, 0, page); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err = VerifyPowerPoint(context.Background(), bytes.NewReader(out.Bytes()), int64(out.Len()), 1); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	xml, err := fs.ReadFile(z, "ppt/slides/slide1.xml")
	if err != nil || bytes.Count(xml, []byte(`flipH="1"`)) != 1 {
		t.Fatal("missing editable flip", err, string(xml))
	}
	count := 0
	for _, f := range z.File {
		if !strings.HasPrefix(f.Name, "ppt/media/") {
			continue
		}
		raw, err := fs.ReadFile(z, f.Name)
		if err != nil {
			t.Fatal(err)
		}
		image, err := png.Decode(bytes.NewReader(raw))
		if err != nil || bytes.Equal(raw, source.Bytes()) || image.Bounds().Dx() != 60 || image.Bounds().Dy() != 40 {
			t.Fatal("source image revealed", err)
		}
		for x := 0; x < 60; x++ {
			red, _, _, _ := image.At(x, 14).RGBA()
			if red > 128*257 {
				t.Fatal("hidden edge")
			}
		}
		count++
	}
	if count != 1 {
		t.Fatal("same image stored", count)
	}
}
