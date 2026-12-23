package main

import (
	"bytes"
	"context"
	"maps"
	"reflect"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Compare the public, resolved inputs used by the static renderer. Source
// scene IDs alone cannot tell us about themes, data, numbering or subviews.
// Never consider a cached frame until both deliveries pass the privacy checks.
type previewInputs struct {
	base                     store.State
	enter                    *store.Step
	stop                     store.Stop
	runtime, children, media O
}

func sharedPreviewInputs(d *exporter.Delivery) O {
	m := maps.Clone(store.Obj(d.Plan.Doc["meta"]))
	// These collections are scoped to a page below. Keep the global variables,
	// table bindings, map, links and viewport in the shared comparison.
	for _, k := range []string{"x-scenes", "x-subplans", "x-assets"} {
		delete(m, k)
	}
	return m
}

func frameInputs(p *store.Plan, d *exporter.Delivery, st exporter.Still) previewInputs {
	plan := d.Plan
	meta := store.Obj(plan.Doc["meta"])
	out := previewInputs{stop: plan.Stops[st.Index], runtime: O{}, children: O{}, media: O{}}
	start := st.Index - st.Step
	if start == 0 {
		out.base = plan.Base
	} else {
		out.base = plan.Steps[start-1].Transition.Base
	}
	if st.Step > 0 {
		out.enter = &plan.Steps[st.Index-1]
	}
	var include func(string)
	include = func(id string) {
		if _, ok := out.runtime[id]; ok {
			return
		}
		info := store.Obj(store.Obj(meta["x-scenes"])[id])
		out.runtime[id] = info
		if sub := store.Obj(meta["x-subplans"])[id]; sub != nil {
			out.children[id] = sub
		}
		if local := p.Book.Scenes[id]; local != nil {
			for key := range store.Obj(store.Obj(local.Doc["meta"])["x-assets"]) {
				out.media[key] = store.Obj(meta["x-assets"])[key]
			}
		}
		for _, v := range store.List(info["views"]) {
			include(store.Str(store.Obj(v)["sceneId"]))
		}
	}
	include(out.stop.SceneID)
	return out
}

func reusePreviews(ctx context.Context, d *exporter.Delivery, p, saved *store.Plan, c dzs.Package, first string, names map[string]string, result map[string][]byte) error {
	prev, oldCover, err := previewDelivery(saved, store.Str(c.Meta["x-coverSlideId"]))
	if err != nil || d.Width != prev.Width || d.Height != prev.Height ||
		!reflect.DeepEqual(sharedPreviewInputs(d), sharedPreviewInputs(prev)) {
		return nil
	}
	old := map[string]exporter.Still{}
	for _, st := range prev.States {
		old[prev.Plan.Stops[st.Index].SlideID] = st
	}
	paths := map[string]string{}
	for _, v := range store.List(c.Archive.Index["slides"]) {
		row := store.Obj(v)
		paths[store.Str(row["id"])] = dzs.ThumbPath(store.Str(row["path"]))
	}
	pending := make([]exporter.Still, 0, len(d.States))
	for _, st := range d.States {
		if e := ctx.Err(); e != nil {
			return e
		}
		id := d.Plan.Stops[st.Index].SlideID
		before, ok := old[id]
		if ok && paths[id] != "" && names[id] != "" && (id != first || id == oldCover) &&
			reflect.DeepEqual(frameInputs(p, d, st), frameInputs(saved, prev, before)) {
			// Preview checks both the manifest digest and the decoded WebP.
			// A corrupt or missing entry is a cache miss for just this page.
			if thumb := c.Archive.Preview(paths[id]); len(thumb) > 0 {
				if id == first {
					cover := c.Archive.Cover()
					if len(cover) == 0 || bytes.Equal(cover, genericCover()) {
						pending = append(pending, st)
						continue
					}
					result[dzs.Cover] = cover
				}
				result[names[id]] = thumb
				continue
			}
		}
		pending = append(pending, st)
	}
	d.States = pending
	return ctx.Err()
}
