package app

import (
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"math"
	"testing"
)

// Decode the displayed mass centre from the actual video paint path. This
// catches mismatches between the export timeline, solver and rasteriser.
func TestSimulationMovieClock(t *testing.T) {
	doc, err := store.NewExample("spring", "en", "")
	if err != nil {
		t.Fatal(err)
	}
	sc := store.Obj(store.List(doc["scenes"])[0])
	model := store.Obj(store.List(sc["simulations"])[0])
	model["events"] = []any{O{"atMs": 1173.25, "property": "damping", "value": .22}}
	p, err := store.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	hold := 0.
	d, err := exporter.PlanDelivery(p, "mp4", exporter.Options{Timing: "fixed", FPS: 60, Resolution: "720p", HoldMS: &hold})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	engine, err := newMovieEngine(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.close()
	public, err := p.Playback(false)
	if err != nil {
		t.Fatal(err)
	}
	live, err := stage.NewEvaluator(public)
	if err != nil {
		t.Fatal(err)
	}
	if d.Timeline.Frames != 481 || d.Renderer != "mygo.offscreen" {
		t.Fatal(d.Timeline.Frames, d.Renderer)
	}
	for _, i := range []int{23, 71, 120, 241, 388, 76, 4, 241, 479} {
		v := d.FrameAt(i+1, nil) // The initial stop occupies one frame.
		img, err := engine.paint(ctx, v)
		if err != nil {
			t.Fatal(i, err)
		}
		f, err := live.Sample(i/240+1, float64(i%240)*1000/60, O{})
		if err != nil {
			t.Fatal(err)
		}
		rect := f.ByID("mass").Box
		expected := float64(rect[0] + rect[2]*.5)
		total, count := 0., 0.
		for y := 284; y < 316; y++ {
			for x := 210; x < 734; x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				if r>>8 == 0x65 && g>>8 == 0xe8 && b>>8 == 0xce {
					total += float64(x) + .5
					count++
				}
			}
		}
		if count < 400 || math.Abs(expected-total/count) > .75 {
			t.Fatalf("movie frame %d t=%g rendered %.3f (%.0f samples), live %.3f", i, v.Time, total/count, count, expected)
		}
	}
}
