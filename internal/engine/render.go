package engine

import (
	"cmp"
	"errors"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/reactive"
)

// Render samples a cursor and all its active panes. With no live cursor,
// replay the public interactions from a clean stop, as for headless exports.
func (d *Deck) Render(index int, position float64, opts Object) (*Surface, error) {
	return d.RenderObserved(index, position, opts, nil)
}

// SampleObserver separates the logical pose from the drawing pass for host
// diagnostics. The sampler never reads a wall clock or a profiler result.
type SampleObserver interface {
	BeginPose()
	EndPose()
}

func (d *Deck) RenderObserved(index int, position float64, opts Object, observer SampleObserver) (*Surface, error) {

	root := d
	if id := str(opts["subplan"]); id != "" {
		root = d.Child(id)
	}
	x := obj(opts["explore"])
	ms := position
	if x == nil {
		cursor, err := root.Replay(index, position, opts)
		if err != nil {
			return nil, err
		}
		x = obj(cursor["explore"])
		ms = num(cursor["positionMs"], position)
	}
	loc := obj(x["local"])
	sid := str(loc["sceneId"])
	if sid == "" {
		sid, _ = Address(root.Plan, index)
	}
	page, i := root, int(num(x["index"], float64(index)))
	if LocalTimeline(root.Plan, x) {
		page = root.Child(sid)
		i = int(num(loc["step"], 0))
	}
	if i < 0 || i >= len(page.lines) {
		return nil, errors.New("INVALID_STATES")
	}
	solo := obj(loc["soloClock"])
	host := num(obj(solo["parent"])["positionMs"], ms)
	info := Scene(root.Plan, sid)
	if truth(loc["followMs"]) {
		resolved, err := AtStageTime(root.Plan, info, loc, host)
		if err != nil {
			return nil, err
		}
		loc = resolved
	}
	camera, err := root.cameraOverride(sid, opts)
	if err != nil {
		return nil, err
	}
	session := render{root: root.Plan, main: page, opts: opts, x: x, camera: camera, observer: observer}
	frame := session.get(page, i, host, loc, 1)
	if loc != nil && len(list(info["simulations"])) > 0 {
		loc = merge(loc, Object{"vars": SimulationVars(loc, info, num(frame.Clock["sceneMs"], 0))})
	}
	sample := frame
	if truth(opts["canvasOverview"]) {
		sample.State.Camera = merge(sample.State.Camera, Object{"x": page.Width * .5, "y": page.Height * .5, "zoom": 1., "tiltX": 0., "tiltY": 0., "roll": 0.})
	}
	out := page.paint(i, sample, opts, 1, func(lag float64) Frame {
		return session.get(page, i, num(frame.Clock["stepMs"], 0)-lag, loc, 1)
	})
	out.CameraState = frame.State.Camera
	// Publish the variables sampled on this frame. The journey cursor advances
	// on input, not on every painted frame of reverse playback.
	if len(list(info["simulations"])) > 0 {
		out.Variables = obj(loc["vars"])
	}
	if targets := list(opts["timelineProbe"]); targets != nil {
		out.TimelineProbe = timelineProbe(frame.State, targets)
	}
	if loc != nil && len(list(info["views"])) != 0 && !truth(opts["noViews"]) {
		out.Layout, out.Panes = root.layoutPanes(info, loc, frame.Layout, opts)
		out.Mode = str(loc["mode"])
		if info["viewLayout"] == nil && !truth(loc["override"]) {
			out.Nodes = []PaintNode{}
		}
		for j := range out.Panes {
			p := &out.Panes[j]
			if p.Missing {
				continue
			}
			c := obj(obj(loc["columns"])[p.ID])
			sub := root.Child(p.SceneID)
			step := int(num(c["step"], 0))
			scale := p.Pose[2]
			t := num(c["ms"], host)
			if solo["viewId"] == p.ID {
				t = ms
			}
			if step < 0 || step >= len(sub.lines) {
				return nil, errors.New("INVALID_STATES")
			}
			state := session.get(sub, step, t, c, scale)
			p.Frame = sub.paint(step, state, opts, scale, func(lag float64) Frame { return session.get(sub, step, min(Duration(sub.Plan, step), t)-lag, c, scale) })
			if subInfo := Scene(root.Plan, p.SceneID); len(list(subInfo["simulations"])) > 0 {
				p.Frame.Variables = SimulationVars(c, subInfo, num(state.Clock["sceneMs"], 0))
			}
			if p.Narrow {
				target := session.get(sub, step, Duration(sub.Plan, step), c, 1)
				p.Roles = roleList(target.State, obj(c["layers"]))
			}
		}
	}
	out.Highlights = rows(loc["highlights"])
	if truth(opts["preview"]) {
		out.preview(i, ms, host, sid, loc, x, opts)
	}
	out.Issues = session.issues
	out.Edits = session.edits
	return out, nil
}

type render struct {
	observer        SampleObserver
	root            *Plan
	main            *Deck
	opts, x, camera Object
	edits           Object
	issues          []string
}

func (r *render) get(d *Deck, i int, ms float64, local Object, scale float64) Frame {
	if r.observer != nil {
		r.observer.BeginPose()
		defer r.observer.EndPose()
	}
	opts := r.opts
	var f Frame
	viewport := num(opts["viewportScale"], 1) * scale
	boundary := false
	live := r.x != nil && local != nil
	if live && !truth(opts["contentOnly"]) && opts["timelineDraft"] == nil {
		f, boundary = d.liveBoundary(r.root, i, ms, local, r.x, &r.issues, viewport)
	}
	if !boundary {
		switch {
		case d == r.main && truth(opts["contentOnly"]):
			f = Empty(d.State(i))
		case d == r.main && opts["timelineDraft"] != nil:
			f = d.Draft(i, ms, list(opts["timelineDraft"]))
		default:
			f = d.Sample(i, ms)
		}
	}
	f.Scale = viewport
	if d == r.main {
		if additions := list(opts["poseAdds"]); len(additions) > 0 {
			s := fork(f.State)
			s.Order = slices.Clone(s.Order)
			for _, v := range additions {
				o := obj(v)
				id := str(o["id"])
				if id != "" && s.Elements[id] == nil {
					s.Elements[id] = o
					s.Order = append(s.Order, id)
				}
			}
			f.State, f.Constrained = s, false
		}
		if edits := obj(opts["edit"]); edits != nil {
			start := f.State
			f.State, f.Constrained = fork(start), false
			for id, v := range edits {
				if el := start.Elements[id]; el != nil {
					delta := obj(v)
					after := merge(el, delta)
					if style := obj(delta["style"]); style != nil {
						after["style"] = merge(obj(el["style"]), style)
					}
					f.State.Elements[id] = after
				}
			}
			r.edits = constraintDrag(start, i, edits, &f.State)
		}
	}
	if !boundary && live {
		f = d.Live(r.root, f, local, r.x, &r.issues)
	}
	if layer, _ := opts["reactionLayer"].(*reactive.Layer); layer != nil {
		id := str(local["sceneId"])
		if id == "" {
			id, _ = Address(d.Plan, i)
		}
		f.State.Elements = layer.Apply(id, f.State.Elements)
		f.Constrained = false
	}
	if r.camera != nil {
		f.State.Camera = merge(f.State.Camera, r.camera)
	}
	if q := num(opts["quality"], 0); q != 0 {
		f.Quality = q
	}
	if p := list(opts["parallax"]); len(p) >= 2 {
		f.Parallax = []float64{num(p[0], 0), num(p[1], 0)}
	}
	return f
}
func roleList(s State, layers Object) [][2]string {
	var roles []Object
	for _, id := range s.Order {
		o := s.Elements[id]
		if oneOf(o["x-role"], "Heading", "Title", "Body", "Caption") && o["visible"] != false && num(o["opacity"], 1) > 0 && layers[str(o["x-layerId"])] != false {
			roles = append(roles, o)
		}
	}
	slices.SortStableFunc(roles, func(a, b Object) int { return cmp.Compare(num(a["y"], 0), num(b["y"], 0)) })
	out := make([][2]string, len(roles))
	for i, o := range roles {
		out[i] = [2]string{str(o["x-role"]), str(or(o["x-source"], or(o["content"], o["text"])))}
	}
	return out
}
func timelineProbe(state State, ids []any) map[string]Object {
	out := map[string]Object{}
	for _, v := range ids {
		id := str(v)
		o := state.Elements[id]
		if o == nil {
			continue
		}
		row := Object{}
		copyFields(row, o, "x", "y", "z", "w", "h", "scale", "rotateX", "rotateY", "rotateZ", "opacity", "visible")
		if style := obj(o["style"]); style != nil {
			q := Object{}
			copyFields(q, style, "bg", "color", "fontSize", "strokeWidth")
			row["style"] = q
		}
		out[id] = row
	}
	return out
}
func (d *Deck) matches(i int) []Object {
	st := d.step(i)
	out := []Object{}
	if st.Transition != nil && st.Transition.Type == "morph" {
		b := d.boundary(i)
		// Use authored order, independent of Go's randomized map iteration.
		lookup := map[string]string{}
		for to, from := range b.pairs {
			lookup[from] = to
		}
		for _, from := range b.source.State.Order {
			if to := lookup[from]; to != "" {
				out = append(out, Object{"from": from, "to": to, "kind": "morph"})
			}
		}
	}
	for _, t := range st.Motion {
		if truth(t.Spec["to"]) {
			q := Object{"start": float64(t.Start), "end": float64(t.End)}
			copyFields(q, t.Spec, "id", "kind", "targets", "to", "match", "pairs")
			out = append(out, q)
		}
	}
	return out
}
func (p *Surface) preview(i int, ms, host float64, sid string, loc, x, opts Object) {
	if sid == "" {
		sid = p.Scene
	}
	info := Object{"camera": p.CameraState, "step_index": float64(i), "position_ms": ms, "scene_id": sid}
	copyFields(info, loc, "progress", "mode", "columns", "selected", "highlights", "tracking")
	if stage, ok := loc["stageId"]; ok {
		info["stage"] = stage
	}
	if x != nil {
		info["interaction_sequence"] = x["serial"]
		stack := []any{}
		for _, v := range list(x["stack"]) {
			stack = append(stack, obj(obj(v)["local"])["sceneId"])
		}
		info["stack"] = stack
	}
	if truth(opts["simulate"]) {
		info["variables"] = merge(obj(x["shared"]), obj(loc["vars"]))
		if id, ok := loc["stageId"]; ok {
			info["stage_id"] = id
		}
		if truth(opts["captureSimulation"]) && loc != nil && x != nil {
			local := merge(loc, Object{"step": float64(i)})
			delete(local, "soloClock")
			info["branch"] = Object{"state": Object{"serial": x["serial"], "index": float64(i), "local": local, "shared": x["shared"], "stack": []any{}, "undoDepth": 0.}, "ms": host}
		}
	}
	p.Preview = info
}
func (p *Surface) placement(req Object) {
	target, source := str(req["target"]), str(req["source"])
	s := p.Sample.State
	anchor := req["kind"] == "anchor"
	o := s.Elements[target]
	fields := Object{}
	copyFields(fields, o, "x", "y", "visible", "to", "from", "opacity", "w", "h", "text", "content", "label", "style")
	p.Placement = Object{"fields": fields, "offset": placementOffset(s, target, source, anchor, p.Width, p.Height, obj(req["params"]))}
	if anchor && o != nil {
		p.Placement["freeze"] = freezeLabel(s, target, p.Width, p.Height)
	}
}
func (p *Surface) handles(flat bool) {
	s := p.Sample.State
	c := s.Camera
	p.DragSpace = map[string][4]float64{}
	p.GroupPivots = map[string]Point{}
	for id, g := range p.Geo.Objects {
		o := s.Elements[id]
		if o == nil || g == nil {
			continue
		}
		z := num(c["zoom"], 1)
		if truth(o["x-screenFixed"]) {
			z = 1
		} else if !flat {
			d := num(c["perspective"], 1000)
			z = z * d / max(100, d-g.Depth)
		}
		if o["type"] == "group" {
			pt := g.Mat.Transform(num(o["pivotX"], 0), num(o["pivotY"], 0), 0)
			p.GroupPivots[id] = Point{p.Width/2 + z*pt[0] + g.Offset[0], p.Height/2 + z*pt[1] + g.Offset[1]}
		}
		if z == 0 {
			z = 1
		}
		u, v := p.Geo.LocalDelta(1, 0, o, z), p.Geo.LocalDelta(0, 1, o, z)
		p.DragSpace[id] = [4]float64{u[0] + 0, u[1] + 0, v[0] + 0, v[1] + 0}
	}
}
