package app

import (
	"bytes"
	"context"
	"fmt"
	"image/png"

	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// The same planner is used for headless delivery and layout gates. An HTML
// check always runs Chromium, even when MyGo could display the source.
func runHeadless(ctx context.Context, d *exporter.Delivery, minFont float64, write func(int, []byte) error) ([]any, error) {
	d.Observations = nil
	d.Fallback = []any{}
	if d.Options.Target == "web" || d.Options.Target == "html" {
		d.Renderer = "chromium.headless"
		return runBrowser(ctx, d, minFont, write)
	}
	d.Renderer = "mygo.offscreen"
	selected, r, err := stage.Offscreen(d.Plan)
	if err != nil {
		return nil, err
	}
	for _, reason := range selected.Reasons {
		d.Fallback = append(d.Fallback, reason)
	}
	return nativeDelivery(ctx, d, minFont, r, write)
}
func stopTime(d *exporter.Delivery, v exporter.Still) float64 {
	if v.Position != nil {
		return *v.Position
	}
	if d.Options.Position != nil {
		return *d.Options.Position
	}
	p := d.Plan
	if v.Subplan {
		p, _ = store.Obj(store.Obj(d.Plan.Doc["meta"])["x-subplans"])[v.Scene].(*store.Plan)
	}
	if p == nil || v.Index < 0 || v.Index > len(p.Steps) {
		return 0
	}
	return float64(p.At(v.Index).Duration)
}
func frameOptions(d *exporter.Delivery, s exporter.Still) O {
	opts := O{}
	if d.Plan != nil && d.Width > 0 && d.Height > 0 {
		w, h := store.Viewport(d.Plan.Doc)
		opts["viewportScale"] = min(float64(d.Width)/w, float64(d.Height)/h)
	}
	if s.Build {
		opts["contentOnly"] = true
	}
	if s.Subplan {
		opts["subplan"] = s.Scene
	}
	if len(d.Options.Camera) > 0 {
		opts["camera"] = d.Options.Camera
	}
	if d.Options.NamedView != "" {
		opts["named_view"] = d.Options.NamedView
	}
	if len(d.Options.Interactions) > 0 {
		opts["interactions"] = d.Options.Interactions
	}
	if v := d.Options.Stage; v != "" {
		opts["stage"] = v
		if d.Options.Progress != nil {
			opts["progress"] = *d.Options.Progress
		}
	}
	if s.ViewStep != nil {
		opts["view_step"] = *s.ViewStep
	}
	if s.Variant != "" {
		opts["mode"] = s.Variant
		opts["view_ids"] = s.ViewIDs
	} else if d.Options.Mode != "" {
		opts["mode"] = d.Options.Mode
		opts["view_ids"] = d.Options.ViewIDs
	}
	if s.Snapshot != nil {
		opts["explore"] = s.Snapshot["explore"]
	}
	return opts
}

// Delivery writers stage their output before publication. Stream each frame
// directly so long projects never retain a second copy of the scene graph.
func nativeDelivery(ctx context.Context, d *exporter.Delivery, minFont float64, r *stage.Renderer, write func(int, []byte) error) ([]any, error) {
	e, err := stage.NewEvaluator(d.Plan)
	if err != nil {
		return nil, fmt.Errorf("STAGE_RUNTIME: %w", err)
	}
	var buffer bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	issues := []any{}
	var pdf *exporter.NativePDF
	if d.Format == "pdf" && write != nil {
		pdf = exporter.NewNativePDF()
	}
	for i, v := range d.States {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if write == nil {
			progressDelivery(ctx, "visualBusy", i, len(d.States))
		}
		f, err := e.Sample(v.Index, stopTime(d, v), frameOptions(d, v))
		if err != nil {
			return nil, fmt.Errorf("STAGE_SAMPLE %d: %w", i, err)
		}
		if problem := r.Check(f); problem != nil {
			d.Fallback = append(d.Fallback, *problem)
			if write != nil {
				return nil, fmt.Errorf("STAGE_RENDER %d: %s %s %s", i+1, problem.Code, problem.ID, problem.Detail)
			}
			issues = append(issues, store.O{"code": problem.Code, "id": problem.ID, "detail": problem.Detail, "scene": f.Scene, "step": v.Step, "page": v.Page, "sample": i})
		}
		samples, findings := r.MeasureScene(f, minFont, d.Options.Visual)
		if d.Options.Visual {
			for _, sample := range samples {
				sample.Sample = i
				if sample.Scene == "" {
					sample.Scene = v.Scene
				}
				d.Observations = append(d.Observations, sample)
			}
		}
		for _, a := range findings {
			item := store.Obj(a)
			item["step"], item["page"], item["sample"] = v.Step, v.Page, i
			if store.Str(item["scene"]) == "" {
				item["scene"] = v.Scene
			}
			issues = append(issues, item)
		}
		if pdf != nil {
			if err := pdf.Add(ctx, f, r, d.Width, d.Height); err != nil {
				return nil, err
			}
			continue
		}
		// The same surface actually paints during validation. Do not infer
		// output quality solely from the document's structural validation.
		bitmap := r.Render(&stage.Delta{Frame: *f}, d.Width, d.Height)
		if bitmap == nil || bitmap.Bounds().Dx() != d.Width || bitmap.Bounds().Dy() != d.Height {
			return nil, fmt.Errorf("STAGE_SURFACE %d", i+1)
		}
		if write == nil {
			continue
		}
		buffer.Reset()
		if err := enc.Encode(&buffer, bitmap); err != nil {
			return nil, err
		}
		if err := write(i, buffer.Bytes()); err != nil {
			return nil, err
		}
	}
	if pdf != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := write(0, pdf.Finish()); err != nil {
			return nil, err
		}
	}
	return issues, nil
}
