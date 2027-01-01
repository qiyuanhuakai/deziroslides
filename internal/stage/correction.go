package stage

import (
	"fmt"
	"image"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type correctionKey struct {
	digest                           string
	side, orientation                int
	brightness, contrast, saturation float32
}

// Do color corrections after downsampling. Unadjusted frames and other
// instances of the source continue to share their original pixel buffers.
func (r *Renderer) corrected(id string, st store.O) *ui.Bitmap {
	src := r.cache.images[id]
	if src.lease == nil {
		return src.bitmap
	}
	scalar := func(k string) float32 { return min(4, max(0, value(st, k, 1))) }
	k := correctionKey{src.digest, src.side, store.Orientation(store.Obj(r.resources[id])), scalar("brightness"), scalar("contrast"), scalar("saturation")}
	if st["grayscale"] == true {
		k.saturation = 0
	}
	if k.brightness == 1 && k.contrast == 1 && k.saturation == 1 {
		return src.bitmap
	}
	ref := "\x00filter/" + fmt.Sprint(k)
	if v, ok := r.cache.images[ref]; ok {
		v.frame = r.frameID
		r.cache.images[ref] = v
		return v.bitmap
	}
	raw := src.lease.Value().(pixels).rgba
	key := resource.Key{Kind: resource.Pixels, ID: k}
	if k.digest == "" {
		key.Owner = r.scope
		k.digest = id
		key.ID = k
	}
	n := int64(len(raw.Pix))
	pin, err := resource.Shared.Acquire(key, n, func() (any, int64, error) {
		dst := image.NewRGBA(raw.Bounds())
		for i := 0; i+3 < len(raw.Pix); i += 4 {
			alpha := float32(raw.Pix[i+3])
			if alpha == 0 {
				continue
			}
			adjust := func(v byte) float32 {
				return max(0, min(alpha, (min(alpha, float32(v)*k.brightness)-alpha*.5)*k.contrast+alpha*.5))
			}
			red, green, blue := adjust(raw.Pix[i]), adjust(raw.Pix[i+1]), adjust(raw.Pix[i+2])
			white := red*.2126 + green*.7152 + blue*.0722
			channel := func(v float32) uint8 { return uint8(max(0, min(alpha, white+(v-white)*k.saturation)) + .5) }
			dst.Pix[i] = channel(red)
			dst.Pix[i+1] = channel(green)
			dst.Pix[i+2] = channel(blue)
			dst.Pix[i+3] = raw.Pix[i+3]
		}
		return dst, n, nil
	})
	if err != nil {
		return src.bitmap
	}
	bm := ui.NewBitmap(pin.Value().(*image.RGBA))
	r.cache.images[ref] = bitmapView{bitmap: bm, lease: pin, side: src.side, digest: src.digest, frame: r.frameID}
	return bm
}
