package main

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

// Keep planning, input decoding and evaluation off the event loop. On Linux
// two independent MyGo text engines can enter Cairo with the same cached
// scaled font. Finish glyph rasterization in the UI callback, after checking
// whether the result is still wanted. Elsewhere keep rasterizing off-thread.
type preparedPreview func() *ui.Bitmap

func readyPreview(bitmap *ui.Bitmap) preparedPreview {
	return func() *ui.Bitmap { return bitmap }
}
func stagePreview(draw preparedPreview) preparedPreview {
	if runtime.GOOS == "linux" {
		return draw
	}
	return readyPreview(draw())
}
func (p preparedPreview) bitmap() *ui.Bitmap {
	if p == nil {
		return nil
	}
	return p()
}
