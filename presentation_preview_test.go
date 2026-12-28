package main

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
)

func TestSpeakerPreviewLatestWins(t *testing.T) {
	var s speakerPreview
	start := previewKey{&stage.Delta{}, 140, 80}
	end := previewKey{&stage.Delta{}, 140, 80}
	bitmap := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 140, 80)))
	if !s.request(start) || s.request(start) || s.request(end) {
		t.Fatal("started duplicate raster")
	}
	s.complete(start, bitmap)
	if s.bitmap != nil || !s.request(end) {
		t.Fatal("outdated step was published")
	}
	s.complete(end, bitmap)
	if s.request(end) || s.bitmap != bitmap {
		t.Fatal("static pose was not retained")
	}
	large := end
	large.w *= 2
	if !s.request(large) || s.bitmap != bitmap {
		t.Fatal("resize should retain the same step only")
	}
	s.clear()
	if s.bitmap != nil || s.request(start) {
		t.Fatal("closing or changing the monitor lost the in-flight reservation")
	}
	s.complete(large, bitmap)
	if s.bitmap != nil || !s.request(start) {
		t.Fatal("late completion replaced a new step")
	}
}

func TestSpeakerPreviewStaticOnly(t *testing.T) {
	f := &stage.Delta{}
	for _, n := range []*stage.Node{
		{TimeFields: true, Text: "{time:seconds}"},
		{Data: O{"videoAssetId": "clip"}},
		{Comparison: &stage.Comparison{}},
	} {
		f.Nodes = []*stage.Node{n}
		if staticPreview(f) {
			t.Fatal("live data cannot be frozen")
		}
	}
	f.Nodes = nil
	f.Panes = []*stage.Pane{{}}
	if staticPreview(f) {
		t.Fatal("dynamic panel layout cannot be frozen")
	}
	f.Panes = nil
	if !staticPreview(f) {
		t.Fatal("static frame rejected")
	}
}

func TestSpeakerPreviewDetachedRenderer(t *testing.T) {
	r := stage.NewRenderer()
	r.PrewarmTraces = true
	r.Media = func(id string) *ui.Bitmap { t.Error("live video provider on preview worker"); return nil }
	k := previewKey{&stage.Delta{Frame: stage.Frame{Width: 160, Height: 90, Background: "#1c47e3"}}, 320, 180}
	p := r.StaticPreview()
	r.Release()
	result := make(chan *ui.Bitmap, 1)
	go func() { result <- k.render(p) }()
	b := <-result
	if w, h := b.Size(); w != k.w || h != k.h {
		t.Fatalf("got %d × %d pixels", w, h)
	}
	out := ui.RenderDraw(k.w, k.h, 1, func(d *ui.Painter, box ui.Rect) { d.ImageRegion(b, ui.Rect{}, box) })
	if got := out.RGBAAt(160, 90); got.B < 200 || got.G > 90 || got.R > 50 {
		t.Fatalf("blank preview %v", got)
	}
}
