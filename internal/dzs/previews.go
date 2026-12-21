package dzs

import (
	"bytes"
	"image"
	"math"
	"strings"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

// ThumbnailNames resolves storage keys independently of user-provided IDs.
func (p Package) ThumbnailNames(d Object) (map[string]string, error) {
	idx, _, err := makeIndex(d, p)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, raw := range array(idx["slides"]) {
		item := obj(raw)
		names[str(item["id"])] = ThumbPath(str(item["path"]))
	}
	return names, nil
}
func ThumbPath(record string) string {
	return "previews/" + strings.TrimSuffix(record, ".msgpack") + ".webp"
}
func FitImage(src image.Image, longest int) image.Image {
	b := src.Bounds()
	if max(b.Dx(), b.Dy()) <= longest {
		return src
	}
	k := float64(longest) / float64(max(b.Dx(), b.Dy()))
	w := max(1, int(math.Round(float64(b.Dx())*k)))
	h := max(1, int(math.Round(float64(b.Dy())*k)))
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(out, out.Bounds(), src, b, draw.Src, nil)
	return out
}

// ReadCover never opens document.msgpack and never evaluates slide content.
// It can be called in a shell helper with no editor or web engine installed.
func ReadCover(a *Archive) (image.Image, error) {
	if a.Meta["cover"] != Cover {
		return nil, invalid(Cover)
	}
	raw, e := a.Bytes(Cover)
	if e != nil {
		return nil, e
	}
	cfg, e := webp.DecodeConfig(bytes.NewReader(raw))
	if e != nil || cfg.Width < 1 || cfg.Height < 1 || max(cfg.Width, cfg.Height) > 1280 {
		return nil, invalid(Cover)
	}
	img, e := webp.Decode(bytes.NewReader(raw))
	if e != nil {
		return nil, invalid(Cover)
	}
	return img, nil
}
