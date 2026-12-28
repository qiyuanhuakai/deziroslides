package main

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

// Keep planning, input decoding and evaluation off the event loop. On Linux
// two MyGo text engines can share a Cairo scaled font. On Windows they can
// also update the same DirectWrite font's lazy PPEM flags. Rasterize in the
// UI callback after checking that the preview is still wanted.
type preparedPreview func() *ui.Bitmap

func readyPreview(bitmap *ui.Bitmap) preparedPreview {
	return func() *ui.Bitmap { return bitmap }
}
func stagePreview(draw preparedPreview) preparedPreview {
	if runtime.GOOS == "linux" || runtime.GOOS == "windows" {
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
