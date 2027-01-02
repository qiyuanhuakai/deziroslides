package app

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"maps"

	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// The measured native pose is sampled by an isolated evaluator. Neither the editor
// nor a live audience surface participates in a candidate preview.
func (c *captures) nativePreview(ctx context.Context, p *store.Plan, index, width, height int, opts O) (O, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	failed := func() (O, error) { return nil, &store.Problem{Code: "CAPTURE_UNAVAILABLE", Path: "/target"} }
	_, renderer, err := stage.Offscreen(p)
	if err != nil {
		return nil, err
	}
	defer renderer.Release()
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
	var issue *store.Problem
	if errors.As(err, &issue) {
		return nil, issue
	}
	if err != nil || renderer.Check(frame) != nil {
		return failed()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if opts["measure_only"] == true {
		return nativeFrameReport(renderer, frame, store.Num(opts["min_font_px"], 0)), nil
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
	return c.keep(ctx, nativeFrameReport(renderer, frame, store.Num(opts["min_font_px"], 0)), bytes.Bytes(), "mygo.offscreen")
}

// Keep object identity scoped to a view. The public bounds are projected
// to the slide, clipped to the visible pane like a pointer hit. The scene's
// layout warnings remain in local coordinates for the authoring tools.
func nativeFrameReport(r *stage.Renderer, root *stage.Frame, minimum float64) O {
	layers, matches, fonts, backends := []O{}, []O{}, []O{}, []O{}
	bounds, views := O{}, O{}
	layout := []any{}

	var visit func(*stage.Frame, string, float32, float32, float32, [4]float32)
	visit = func(f *stage.Frame, view string, ox, oy, scale float32, clip [4]float32) {
		tag := func(v O) O {
			if view != "" {
				v["view_id"] = view
				v["scene_id"] = f.Scene
			}
			return v
		}
		if view != "" {
			views[view] = O{"camera": f.CameraState, "scene_id": f.Scene, "step_index": f.Step}
		}
		backends = append(backends, tag(O{"backend": "mygo.offscreen"}))
		_, findings := r.Measure(f, minimum, true)
		for _, raw := range findings {
			it := tag(store.Obj(raw))
			if it["code"] == "FONT_MISSING" {
				fonts = append(fonts, it)
			} else {
				layout = append(layout, it)
			}
		}
		for _, entry := range f.Matches {
			matches = append(matches, tag(maps.Clone(entry)))
		}
		for i, n := range f.Nodes {
			if n.Alpha <= 0 {
				continue
			}
			layer := O{"id": n.ID, "order": i, "depth": n.Z, "layer": n.Layer, "screen_fixed": n.ScreenFixed}
			if n.Plane != "" {
				layer["plane"] = n.Plane
			}
			if n.ContinuityID != "" {
				layer["continuity_id"] = n.ContinuityID
			}
			layers = append(layers, tag(layer))
			box := n.Box
			key := n.ID
			if view != "" {
				key = view + "/" + n.ID
				x, y := ox+scale*box[0], oy+scale*box[1]
				right, bottom := min(x+scale*box[2], clip[0]+clip[2]), min(y+scale*box[3], clip[1]+clip[3])
				x, y = max(x, clip[0]), max(y, clip[1])
				if right <= x || bottom <= y {
					continue
				}
				box = [4]float32{x, y, right - x, bottom - y}
			}
			bounds[key] = box
		}
		for _, p := range f.Panes {
			if p == nil || p.Frame == nil || p.Missing || p.Opacity <= 0 || p.Pose[2] <= 0 {
				continue
			}
			id := p.ID
			if view != "" {
				id = view + "/" + id
			}
			b := [4]float32{ox + p.Clip[0]*scale, oy + p.Clip[1]*scale, p.Clip[2] * scale, p.Clip[3] * scale}
			if view != "" {
				x, y := max(clip[0], b[0]), max(clip[1], b[1])
				b = [4]float32{x, y, min(clip[0]+clip[2], b[0]+b[2]) - x, min(clip[1]+clip[3], b[1]+b[3]) - y}
			}
			if b[2] > 0 && b[3] > 0 {
				visit(p.Frame, id, ox+scale*p.Pose[0], oy+scale*p.Pose[1], scale*p.Pose[2], b)
			}
		}
	}
	visit(root, "", 0, 0, 1, [4]float32{})
	return O{"layout": layout, "fonts": fonts, "layers": layers, "bounds": bounds, "matches": matches, "issues": root.Issues, "state": root.Preview, "views": views, "renderers": backends}
}
