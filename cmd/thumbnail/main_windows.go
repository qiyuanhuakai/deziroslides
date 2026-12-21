//go:build windows && cgo

// Command thumbnail is a shell-only COM server for the isolated Windows
// thumbnail host. It never links the editor, presentation runtime or WebView.
package main

/*
#cgo LDFLAGS: -lgdi32 -lole32 -luuid
#include <stdint.h>
int dz_read(void *, int64_t, void *, unsigned int);
void *dz_bitmap(int, int, void *);
*/
import "C"

import (
	"io"
	"runtime"
	"unsafe"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

type stream struct {
	value unsafe.Pointer
	size  int64
}

func (s stream) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off > s.size {
		return 0, io.EOF
	}
	n := 0
	for len(p) > 0 {
		count := min(len(p), 64<<10, int(s.size-off))
		if count == 0 {
			return n, io.EOF
		}
		got := int(C.dz_read(s.value, C.int64_t(off), unsafe.Pointer(&p[0]), C.uint(count)))
		if got <= 0 || got > count {
			return n, io.ErrUnexpectedEOF
		}
		n += got
		off += int64(got)
		p = p[got:]
	}
	return n, nil
}

// The COM stream is apartment-bound. All calls back into it stay on the
// initiating thread. C copies the final premultiplied BGRA pixels into a DIB.
//
//export dz_cover
func dz_cover(input unsafe.Pointer, length C.int64_t, side C.uint) (result unsafe.Pointer) {
	defer func() {
		if recover() != nil {
			result = nil
		}
	}()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if length <= 0 || side < 1 {
		return nil
	}
	l := dzs.Desktop()
	l.Cache = 0
	a, err := dzs.OpenReader(stream{input, int64(length)}, int64(length), l)
	if err != nil {
		return nil
	}
	img, err := dzs.ReadCover(a)
	if err != nil {
		return nil
	}
	img = dzs.FitImage(img, min(int(side), 1280))
	b := img.Bounds()
	pixels := make([]byte, 4*b.Dx()*b.Dy())
	i := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, blue, alpha := img.At(x, y).RGBA()
			pixels[i], pixels[i+1], pixels[i+2], pixels[i+3] = byte(blue>>8), byte(g>>8), byte(r>>8), byte(alpha>>8)
			i += 4
		}
	}
	return C.dz_bitmap(C.int(b.Dx()), C.int(b.Dy()), unsafe.Pointer(&pixels[0]))
}
func main() {}
