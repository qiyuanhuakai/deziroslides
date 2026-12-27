package stage

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func testRasterAsset(t *testing.T, id string, c color.RGBA) store.O {
	img := image.NewRGBA(image.Rect(0, 0, 900, 450))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	return store.PublicAsset(store.O{"id": id, "mediaType": "image/png", "data": base64.StdEncoding.EncodeToString(data.Bytes())})
}
func TestSharedPixelsAreIndependentViews(t *testing.T) {
	a, b := NewRenderer(), NewRenderer()
	defer a.Release()
	defer b.Release()
	red := testRasterAsset(t, "a", color.RGBA{R: 255})
	blue := testRasterAsset(t, "a", color.RGBA{B: 255})
	bind := func(r *Renderer, obj store.O) {
		r.Bind(&store.Plan{Doc: store.O{"meta": store.O{"x-assets": store.O{"a": obj}}}})
	}
	bind(a, red)
	bind(b, red)
	if err := a.ensureSize("a", 768); err != nil {
		t.Fatal(err)
	}
	if err := b.ensureSize("a", 256); err != nil {
		t.Fatal(err)
	}
	left, right := a.cache.images["a"], b.cache.images["a"]
	raw := left.lease.Value().(pixels).rgba
	if raw.Rect.Dx() != 768 || raw != right.lease.Value().(pixels).rgba || left.bitmap == right.bitmap {
		t.Fatal("an editor and a thumbnail should share pixels, never mutable bitmaps")
	}
	bind(a, blue)
	if err := a.ensureSize("a", 512); err != nil {
		t.Fatal(err)
	}
	if a.cache.images["a"].lease.Value().(pixels).rgba.RGBAAt(0, 0).B != 255 || right.lease.Value().(pixels).rgba.RGBAAt(0, 0).R != 255 {
		t.Fatal("same ID replacement did not isolate old frames")
	}
	if err := b.ensure("a"); err != nil {
		t.Fatal(err)
	}
	w, h := b.cache.images["a"].bitmap.Size()
	if w != 900 || h != 450 {
		t.Fatal("full resolution lost", w, h)
	}
	b.Release()
	if count, _ := resource.Shared.Measure(a.scope, resource.Pixels); count != 0 {
		t.Fatal("shared image charged per window")
	}
}
