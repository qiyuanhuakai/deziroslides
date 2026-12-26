package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type visualRequest struct {
	Revision uint64
	Options  exporter.Options
	Sample   *int
	Commands []any
}

func (b *editorServices) Visual(raw string) (O, error) {
	var a visualRequest
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		return nil, err
	}
	r := b.h.doc.Read()
	if r.Revision != a.Revision {
		return nil, errors.New("CONFLICT")
	}
	ctx, end, err := b.h.visualStatus.start()
	if err != nil {
		return nil, err
	}
	defer end()
	out, err := visualReview(ctx, r, a)
	if ctx.Err() != nil {
		return nil, errors.New("VISUAL_CANCELLED")
	}
	return out, err
}

func visualReview(ctx context.Context, r store.Snapshot, request visualRequest) (O, error) {
	opts := request.Options
	opts.Visual = true
	opts.States = "all"
	check := func(p *store.Plan, wide bool) (O, error) {
		opt := opts
		if wide {
			opt.Elements = nil
		}
		result := O{"revision": r.Revision}
		err := measureLayout(ctx, p, opt, 0, result)
		return store.Obj(result["layout"]), err
	}
	if request.Sample == nil {
		return check(r.Plan, false)
	}
	var address *exporter.Still
	capture := func(p *store.Plan) (string, error) {
		d, e := exporter.PlanDelivery(p, "png", opts)
		if e != nil {
			return "", e
		}
		d.VisualSamples()
		i := *request.Sample
		if address == nil {
			if i < 0 || i >= len(d.States) {
				return "", errors.New("INVALID_POSITION")
			}
			state := d.States[i]
			address = &state
		}
		d.States = []exporter.Still{*address}
		var image string
		_, e = runHeadless(ctx, d, 0, func(_ int, data []byte) error {
			image = "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
			return nil
		})
		return image, e
	}
	before, err := capture(r.Plan)
	if err != nil {
		return nil, err
	}
	out := O{"before": before}
	if len(request.Commands) == 0 {
		return out, nil
	}
	// No write through this endpoint. Check indirect effects against all
	// objects in this delivery (including unselected neighbors and all stops).
	next, summary, e := r.Candidate(request.Commands, store.Task{Mode: "suggest", Reason: "visual review"})
	if e != nil {
		return nil, e
	}
	if summary.Applied == 0 || len(summary.Skipped) != 0 {
		return nil, errors.New("PROTECTED_FIELD")
	}
	out["summary"] = summary
	after, e := capture(next)
	if e != nil {
		return nil, e
	}
	out["after"] = after
	original, e := check(r.Plan, true)
	if e != nil {
		return nil, e
	}
	revised, e := check(next, true)
	if e != nil {
		return nil, e
	}
	out["severity"] = revised["severity"]
	key := func(o O) string {
		return store.Digest([]any{o["scene"], o["step"], o["id"], o["other"], o["code"], o["variant"], o["position_ms"]})
	}
	prior := map[string]bool{}
	for _, v := range store.List(original["issues"]) {
		if issue := store.Obj(v); issue["severity"] == "block" {
			prior[key(issue)] = true
		}
	}
	var faults []any
	outstanding := []any{}
	for _, v := range store.List(revised["issues"]) {
		x := store.Obj(v)
		if x["severity"] == "block" && !prior[key(x)] {
			faults = append(faults, x)
		}
		if slices.ContainsFunc(request.Commands, func(c any) bool {
			o := store.Obj(c)
			return x["scene"] == o["scene_id"] && (x["id"] == o["element_id"] || x["other"] == o["element_id"])
		}) {
			outstanding = append(outstanding, x)
		}
	}
	out["remaining"] = outstanding
	out["newBlocks"] = faults
	return out, nil
}
