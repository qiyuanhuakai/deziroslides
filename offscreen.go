package main

import (
	"bytes"
	"context"
	"image/png"
	"os"

	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// The same planner is used for headless delivery and layout gates. An HTML
// check always runs Chromium, even when MyGo could display the source.
func runHeadless(ctx context.Context, d *exporter.Delivery, minFont float64, write func(int, []byte) error) ([]any, error) {
	d.Observations = nil
	d.Fallback = []any{}
	d.Renderer = "chromium.headless"
	choice := d.Options.Target
	if d.Format != "png" && d.Format != "pptx" {
		if choice == "mygo" || choice == "native" {
			d.Fallback = append(d.Fallback, stage.Reason{Code: "stageFormat", Detail: d.Format})
		}
	} else if choice != "html" && choice != "web" && (choice != "" || os.Getenv("DZS_BROWSER") == "") {
		selectResult, r := stage.Select(d.Plan, "stageAuto")
		for _, reason := range selectResult.Reasons {
			d.Fallback = append(d.Fallback, reason)
		}
		if r != nil {
			issues, reason, err := nativeDelivery(ctx, d, minFont, r, write)
			if err != nil {
				return nil, err
			}
			if reason == nil {
				d.Renderer = "mygo.offscreen"
				return issues, nil
			}
			d.Fallback = append(d.Fallback, *reason)
			d.Observations = nil
		}
	}
	return runBrowser(ctx, d, minFont, write)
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
	if s.Snapshot != nil {
		opts["explore"] = s.Snapshot["explore"]
	}
	return opts
}

// Preflight all target poses before opening a writer. A requested Web
// fallback can therefore never append duplicate frames to an output.
func nativeDelivery(ctx context.Context, d *exporter.Delivery, minFont float64, r *stage.Renderer, write func(int, []byte) error) ([]any, *stage.Reason, error) {
	e, err := stage.NewEvaluator(d.Plan)
	if err != nil {
		return nil, &stage.Reason{Code: "stageRuntime"}, nil
	}
	frames := make([]*stage.Delta, 0, len(d.States))
	issues := []any{}
	total := 0
	for i, v := range d.States {
		if write == nil {
			progressDelivery(ctx, "visualBusy", i, len(d.States))
		}
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if v.Variant != "" || d.Options.Stage != "" || d.Options.Mode != "" {
			return nil, &stage.Reason{Code: "stageComparison", Scene: v.Scene}, nil
		}
		t := stopTime(d, v)
		f, err := e.Sample(v.Index, t, frameOptions(d, v))
		if err != nil {
			return nil, &stage.Reason{Code: "stageRuntime", Scene: v.Scene}, nil
		}
		if reason := r.Check(f); reason != nil {
			return nil, reason, nil
		}
		total += len(f.Nodes)
		if total > 160000 && write != nil {
			return nil, &stage.Reason{Code: "stageBudget", Scene: v.Scene}, nil
		}
		if write != nil {
			frames = append(frames, &stage.Delta{Frame: *f})
		} else {
			// Rasterize to exercise the actual native drawing path as well as
			// inspecting the shaped text and projected boxes.
			bitmap := r.Render(&stage.Delta{Frame: *f}, d.Width, d.Height)
			if bitmap == nil || bitmap.Bounds().Dx() != d.Width || bitmap.Bounds().Dy() != d.Height {
				return nil, &stage.Reason{Code: "stageSurface", Scene: v.Scene}, nil
			}
		}
		sample, findings := r.Measure(f, minFont, d.Options.Visual)
		sample.Sample = i
		if sample.Scene == "" {
			sample.Scene = v.Scene
		}
		if d.Options.Visual {
			d.Observations = append(d.Observations, sample)
		}
		for _, a := range findings {
			finding := store.Obj(a)
			finding["scene"], finding["step"], finding["page"], finding["sample"] = sample.Scene, v.Step, v.Page, i
			issues = append(issues, finding)
		}
	}
	var buffer bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	for i, f := range frames {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		bitmap := r.Render(f, d.Width, d.Height)
		buffer.Reset()
		if err := enc.Encode(&buffer, bitmap); err != nil {
			return nil, nil, err
		}
		if err := write(i, buffer.Bytes()); err != nil {
			return nil, nil, err
		}
	}
	return issues, nil, nil
}
