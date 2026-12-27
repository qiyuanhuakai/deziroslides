package stage

import (
	"bytes"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func TestEXIFRotationAndClipping(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 60, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 60; x++ {
			c := color.RGBA{255, 0, 0, 255}
			if x > 30 {
				c = color.RGBA{0, 0, 255, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if e := jpeg.Encode(&buf, img, nil); e != nil {
		t.Fatal(e)
	}
	jpegRaw := buf.Bytes()
	for o := 1; o <= 8; o++ {
		exif := []byte{'E', 'x', 'i', 'f', 0, 0, 'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 18, 1, 3, 0, 1, 0, 0, 0, byte(o), 0, 0, 0, 0, 0, 0, 0}
		raw := append([]byte{255, 216, 255, 225, 0, byte(len(exif) + 2)}, exif...)
		raw = append(raw, jpegRaw[2:]...)
		a, err := store.Resource("camera.jpg", "image/jpeg", "", raw)
		if err != nil {
			t.Fatal(err)
		}
		if store.Orientation(a) != o {
			t.Fatal("unread exif", o)
		}
		scaled, _, err := decodeImage(store.PublicAsset(a), 30)
		if err != nil {
			t.Fatal(err)
		}
		px := scaled.(pixels)
		w, h := 60, 20
		if o >= 5 {
			w, h = h, w
		}
		if px.w != w || px.h != h || px.rgba.Bounds().Dx() != w/2 || store.Num(a["width"], 0) != float64(w) {
			t.Fatal(o, px.w, px.h)
		}
		red := px.rgba.RGBAAt(3, 3).R
		if (red > 160) != (o == 1 || o == 4 || o == 5 || o == 6) {
			t.Fatal("orientation", o, red)
		}
	}
	f, vis := PictureGeometry(ui.Rect{W: 100, H: 100}, 300, 200, "contain", store.O{"space": "source", "x": .25, "width": .5, "height": .5})
	if vis.W != 100 || vis.H < 66 || vis.H > 67 || f.X != -50 {
		t.Fatal(f, vis)
	}
}
