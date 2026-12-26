package main

import (
	"bytes"
	"context"
	"image/png"

	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// The measured native pose is sampled in an isolated VM. Neither the editor
// nor a live audience surface participates in a candidate preview.
func (c *captures) nativePreview(ctx context.Context, p *store.Plan, index, width, height int, opts O) (O, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	failed := func() (O, error) { return nil, &store.Problem{Code: "CAPTURE_UNAVAILABLE", Path: "/target"} }
	_, renderer := stage.Select(p, "stageAuto")
	if renderer == nil {
		return failed()
	}
	e, err := stage.NewEvaluator(p)
	if err != nil {
		return failed()
	}
	sample := O{"preview": true}
	for _, key := range []string{"camera", "named_view", "interactions", "stage", "mode", "progress", "view_ids"} {
		if store.Has(opts, key) {
			sample[key] = opts[key]
		}
	}
	ms := store.Num(opts["position_ms"], float64(p.At(index).Duration))
	frame, err := e.Sample(index, ms, sample)
	if err != nil || renderer.Check(frame) != nil {
		return failed()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bitmap := renderer.Render(&stage.Delta{Frame: *frame}, width, height)
	if bitmap == nil {
		return failed()
	}
	var bytes bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&bytes, bitmap); err != nil {
		return failed()
	}
	_, layout := renderer.Measure(frame, store.Num(opts["min_font_px"], 0), true)
	layers, bounds := []O{}, O{}
	for i, n := range frame.Nodes {
		if n.Alpha <= 0 {
			continue
		}
		bounds[n.ID] = n.Box
		layers = append(layers, O{"id": n.ID, "order": i, "depth": n.Z, "layer": n.Layer})
	}
	return c.keep(ctx, O{"layout": layout, "layers": layers, "bounds": bounds, "issues": frame.Issues, "state": frame.Preview,
		"views": O{}, "renderers": []O{{"backend": "mygo.offscreen"}}}, bytes.Bytes(), "mygo.offscreen")
}
