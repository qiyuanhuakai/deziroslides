package compose

import (
	"maps"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Temporal selectors are evaluated by the same Go sampler used for playback.
// The scene contains only this binding's commands up to :select, before
// manual overrides are merged. A script cannot query the editor, other
// instances or private pages by testing which objects happen to overlap.
type sampledSelection map[string]*engine.PaintNode
type selectionBudget struct{ frames, records int }

func (x *builder) selectionAt(q selection) (sampledSelection, error) {
	b := x.options.selectionBudget
	if b == nil {
		b = &selectionBudget{}
		x.options.selectionBudget = b
	}
	b.frames++
	b.records += x.count
	for _, l := range x.layers {
		b.records += len(l.Keys)
	}
	if b.frames > 24 || b.records > 1<<20 {
		return nil, budget("selection")
	}
	if err := x.ctx.Err(); err != nil {
		return nil, err
	}
	if err := x.freezeLayers(); err != nil {
		return nil, err
	}
	// Use the ordinary step/operation ordering without recording a baseline
	// or registering an authoring command for this transient sample.
	isolated := *x
	isolated.old, isolated.prior, isolated.report = nil, nil, Report{}
	isolated.binding.Baseline = map[string]O{}
	patch, err := isolated.patch()
	if err != nil {
		return nil, err
	}
	d := store.NewPresentation()
	store.Obj(d["meta"])["viewport"] = O{"width": x.width, "height": x.height}
	slide := store.Find(d, "slides", "p1")
	slide["sceneId"], slide["hideMaster"] = x.scene, true
	sc := store.Find(d, "scenes", "s1")
	sc["id"] = x.scene
	maps.Copy(sc, patch)
	if err = x.sampleInputs(d); err != nil {
		return nil, err
	}
	plan, err := store.Compile(d)
	if err != nil {
		return nil, err
	}
	if err = x.ctx.Err(); err != nil {
		return nil, err
	}
	plan, err = plan.Playback(false)
	if err != nil {
		return nil, err
	}
	index := slices.IndexFunc(plan.Stops, func(s store.Stop) bool { return s.StepID == q.Step })
	if index <= 0 {
		return nil, invalid("step_id", "unknown sample stop")
	}
	duration := engine.Duration(plan, index)
	at := duration
	if q.Region != nil {
		at = *q.Region.MS
	} else if q.At != nil {
		at = *q.At
	}
	if !contract.Finite(at) || at < 0 || at > duration {
		return nil, invalid("at_ms", "sample time is outside the step")
	}
	surface, err := engine.NewDeck(plan).Render(index, at, nil)
	if err != nil {
		return nil, err
	}
	if err = x.ctx.Err(); err != nil {
		return nil, err
	}
	found := make(sampledSelection, len(surface.Nodes))
	for i := range surface.Nodes {
		n := &surface.Nodes[i]
		if n.Alpha > 0 {
			found[n.ID] = n
		}
	}
	if len(x.report.Samples) < 24 {
		x.report.Samples = append(x.report.Samples, Frame{x.scene, q.Step, at})
	}
	return found, nil
}

// Assets and data records can either have been supplied by this generation
// or already exist by ID. Only copy records referenced by generated objects.
func (x *builder) sampleInputs(d O) error {
	for _, pair := range [][2]string{{"assets", "assetId"}, {"datasets", "datasetId"}} {
		list, field := pair[0], pair[1]
		rows := map[string]O{}
		for _, cmd := range x.commands {
			c := store.Obj(cmd)
			if c["type"] == "upsert_record" && c["collection"] == list {
				rec := store.Obj(c["record"])
				rows[store.Str(rec["id"])] = rec
			}
		}
		added := map[string]bool{}
		for _, el := range x.elements {
			id := store.Str(el[field])
			if id == "" || added[id] {
				continue
			}
			rec := rows[id]
			if rec == nil {
				rec = store.Find(x.head.Doc, list, id)
			}
			if rec == nil {
				return invalid(id, "missing selection input")
			}
			d[list] = append(store.List(d[list]), rec)
			added[id] = true
		}
	}
	return nil
}

func (f sampledSelection) contains(id string, el O, r batch.Region) bool {
	if f == nil {
		return r.Contains(store.Num(el["x"], 0)+store.Num(el["w"], 0)*.5, store.Num(el["y"], 0)+store.Num(el["h"], 0)*.5)
	}
	if p := f[id].Projected; p != nil {
		at := p.At(.5, .5)
		return r.Contains(at[0], at[1])
	}
	box := f[id].Box
	return r.Contains(box[0]+box[2]*.5, box[1]+box[3]*.5)
}

func (f sampledSelection) marks(id string, el O, r *batch.Region) func(batch.Mark) bool {
	cfg := store.Obj(el["data"])
	w, h := store.Num(cfg["viewWidth"], 0), store.Num(cfg["viewHeight"], 0)
	projection := f[id].Projected
	return func(m batch.Mark) bool {
		if m.Opacity <= 0 {
			return false
		}
		if r == nil {
			return true
		}
		if projection == nil || w <= 0 || h <= 0 {
			return false
		}
		at := projection.At(m.X/w, m.Y/h)
		return r.Contains(at[0], at[1])
	}
}
