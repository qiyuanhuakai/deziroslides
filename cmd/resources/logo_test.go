package main

import (
	"image/png"
	"os"
	"testing"
)

func TestLogoAndInstallerSizes(t *testing.T) {
	f, err := os.Open("../../docs/icon.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	image, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range logoSizes {
		im := logo(size)
		if im.Bounds().Dx() != size || im.Bounds().Dy() != size {
			t.Fatal(size)
		}
		if _, _, _, a := im.At(0, 0).RGBA(); a != 0 {
			t.Fatal("nontransparent corner", size)
		}
		if _, _, _, a := im.At(size/2, size/2).RGBA(); a != 65535 {
			t.Fatal("missing screen", size)
		}
		if size != 256 {
			continue
		}
		if image.Bounds() != im.Bounds() {
			t.Fatal("regenerate docs/icon.png with go run ./cmd/resources")
		}
		for y := range size {
			for x := range size {
				r, g, b, a := image.At(x, y).RGBA()
				r1, g1, b1, a1 := im.At(x, y).RGBA()
				for _, d := range []int{int(r) - int(r1), int(g) - int(g1), int(b) - int(b1), int(a) - int(a1)} {
					if d < -520 || d > 520 {
						t.Fatal("regenerate docs/icon.png with go run ./cmd/resources", x, y)
					}
				}
			}
		}
	}
}
