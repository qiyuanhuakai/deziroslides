package stage

import (
	"maps"
	"reflect"
	"slices"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// The conversion boundary is deliberately small. Float64 projective math
// stays in the shared player, ui geometry is converted once per paint.
func nativeBox(a engine.Box) [4]float32 {
	return [4]float32{float32(a[0]), float32(a[1]), float32(a[2]), float32(a[3])}
}
func nativePoint(p engine.Point) [2]float32 { return [2]float32{float32(p[0]), float32(p[1])} }

func (e *Evaluator) node(v *engine.PaintNode, preview bool) *Node {
	o := v.Object
	kind := store.Str(o["type"])
	n := &Node{ID: v.ID, Source: v.Source, Parents: v.Parents, Kind: v.Kind, Type: kind, Z: v.Z, Alpha: float32(v.Alpha), Box: nativeBox(v.Box), Width: float32(v.Width), Height: float32(v.Height), Text: v.Text, Style: maps.Clone(v.Style),
		Role: store.Str(o["x-role"]), Name: store.Str(o["x-name"]), Alt: store.Str(o["x-alt"]), Master: o["x-master"] == true || store.Str(o["x-master"]) != "", AutoFit: o["x-autoFit"] == true,
		Appearance: store.Obj(o["x-appearance"]), Plot: v.Plot, Chart: v.Chart, Comparison: v.Comparison, ComparisonOnly: v.ComparisonOnly, Blur: float32(v.Blur), Spawn: v.Spawn}
	if v.Origin != nil {
		n.origin = e.node(v.Origin, false)
	}
	if n.Name == "" {
		n.Name = n.Role
	}
	if preview {
		n.Plane, n.ScreenFixed, n.ContinuityID = store.Str(o["x-planeId"]), o["x-screenFixed"] == true, store.Str(o["x-continuityId"])
	}
	if len(v.Motion) > 0 {
		n.Motion = make([]store.O, len(v.Motion))
		for i, m := range v.Motion {
			spec := store.Obj(m["a"])
			if frozen := e.cues[reflect.ValueOf(spec)]; frozen != nil {
				spec = frozen
			}
			act := make(store.O, len(spec)+7)
			maps.Copy(act, spec)
			for k, value := range m {
				if k != "a" {
					act[k] = value
				}
			}
			n.Motion[i] = act
		}
	}
	if l := v.Wire; l != nil {
		n.Anchor, n.From, n.To = store.Obj(o["x-anchor"]), store.Str(o["from"]), store.Str(o["to"])
		n.Arrow, n.Draw = l.Arrow, float32(l.Draw)
		if l.ArrowStart != nil {
			angle := float32(*l.ArrowStart)
			n.ArrowStart = &angle
		}
		for i, x := range l.Path {
			n.Path[i] = float32(x)
		}
		for _, a := range l.Route {
			n.Route = append(n.Route, nativePoint(a))
		}
	} else if p := v.Projected; p != nil {
		n.Back, n.Geometry = p.Back, (*ShapeGeometry)(p.Outline)
		for i, x := range p.Transform {
			n.Transform[i] = float32(x)
		}
		for i, pt := range p.Quad() {
			n.Quad[i] = nativePoint(pt)
		}
		n.bindContent(o)
	}
	n.TimeFields = o["x-timeFields"] == true && !n.Back
	return n
}

// Both the ordinary surface adapter and the prepared component pass bind
// static content the same way. Moving an object does not require knowledge
// of its text markup, formula language or media payload.
func (n *Node) bindContent(o store.O) {
	n.Shape, n.Layer, n.Asset, n.Fit = store.Str(o["shape"]), store.Str(o["x-layerId"]), store.Str(o["x-assetId"]), store.Str(o["x-fit"])
	n.Crop, n.Mask = o["x-crop"] != nil, store.Str(o["x-mask"])
	if !n.Back && store.Str(o["x-kind"]) != "" {
		n.GridCursor = store.Str(o["x-gridCursor"])
		n.Data, n.Dataset = maps.Clone(store.Obj(o["x-data"])), store.Obj(o["x-dataset"])
		n.SourceText, n.Caption, n.Language = store.Str(o["x-source"]), store.Str(o["x-caption"]), store.Str(o["x-language"])
		n.CodeLines, n.CropRect = o["x-codeLines"], store.Obj(o["x-crop"])
		for _, v := range store.List(o["x-chartColors"]) {
			n.ChartColors = append(n.ChartColors, store.Str(v))
		}
	}
}

func editSnapshot(s, base store.State) *EditFrame {
	result := &EditFrame{Camera: s.Camera, Order: s.Order, Fields: map[string]store.O{}, Unset: map[string][]string{}}
	for _, id := range s.Order {
		now, prior := s.Elements[id], base.Elements[id]
		if reflect.ValueOf(now) == reflect.ValueOf(prior) {
			continue
		}
		if prior == nil {
			result.Fields[id] = now
			continue
		}
		for k, x := range now {
			if y, ok := prior[k]; !ok || !reflect.DeepEqual(x, y) {
				if result.Fields[id] == nil {
					result.Fields[id] = store.O{}
				}
				result.Fields[id][k] = x
			}
		}
		for k := range prior {
			if !store.Has(now, k) {
				result.Unset[id] = append(result.Unset[id], k)
			}
		}
		slices.Sort(result.Unset[id])
	}
	return result
}

// A delta always owns a complete ordered list. Reuse only the exact approved
// base and only byte-equivalent nodes. A pane cannot inherit a sibling's IDs.
func (e *Evaluator) adapt(p *engine.Surface, options store.O, seq uint64, last *Delta, stat *SampleStats) *Delta {
	f := Frame{Version: Version, Scene: p.Scene, Step: p.Step, Time: p.Time, Background: p.Background, Width: float32(p.Width), Height: float32(p.Height), Camera: p.Camera, CameraState: p.CameraState, Nodes: make([]*Node, len(p.Nodes)),
		Composites: p.Composites, Events: p.Events, Controls: p.Controls, Variables: p.Variables, Highlights: p.Highlights, Issues: p.Issues, Misses: p.Misses, Matches: p.Matches, Preview: p.Preview, Placement: p.Placement, Edits: p.Edits, DragSpace: p.DragSpace, TimelineProbe: p.TimelineProbe, Mode: p.Mode}
	if p.GroupPivots != nil {
		f.GroupPivots = make(map[string][2]float32, len(p.GroupPivots))
		for id, pt := range p.GroupPivots {
			f.GroupPivots[id] = nativePoint(pt)
		}
	}
	if options["editClock"] == true {
		f.EditFrame = editSnapshot(p.Sample.State, p.Authored)
	}
	d := &Delta{Frame: f, Sequence: seq}
	if m := p.Sample.Mix; m != nil {
		d.movingPage = engine.PageZoom(m.Mode) != 0 || m.DX != 0 || m.DY != 0
	}
	preview := options["preview"] == true
	if seq == 0 {
		for i := range p.Nodes {
			d.Nodes[i] = e.node(&p.Nodes[i], preview)
		}
	} else {
		var start time.Time
		var convert time.Duration
		if stat.Detailed {
			start = time.Now()
		}
		if last != nil && last.Scene == d.Scene {
			d.Base = last.Sequence
		} else {
			last = nil
		}
		d.Order = make([]string, len(d.Nodes))
		r := &streamReceipt{revision: e.revision, sequence: seq, scene: d.Scene, preview: preview, stamps: make([]*engine.PaintID, len(d.Nodes))}
		d.receipt = r
		var byID map[string]*Node
		for i := range p.Nodes {
			paint := &p.Nodes[i]
			d.Order[i] = paint.ID
			r.stamps[i] = paint.Identity()
			var old *Node
			if last != nil {
				if i < len(last.Nodes) && last.Nodes[i].ID == paint.ID {
					old = last.Nodes[i]
					ack := last.receipt
					if ack != nil && ack.preview == preview && r.stamps[i] != nil && i < len(ack.stamps) && ack.stamps[i] == r.stamps[i] && old.Z == paint.Z && old.Source == paint.Source {
						d.Nodes[i] = old
						stat.Reused++
						continue
					}
				} else {
					if byID == nil {
						byID = make(map[string]*Node, len(last.Nodes))
						for _, n := range last.Nodes {
							byID[n.ID] = n
						}
					}
					old = byID[paint.ID]
				}
			}
			var began time.Time
			if stat.Detailed {
				began = time.Now()
			}
			n := e.node(paint, preview)
			if stat.Detailed {
				convert += time.Since(began)
			}
			d.Nodes[i] = n
			switch {
			case old == nil || n.Source != old.Source || old.Kind != n.Kind:
				stat.Replacements++
			case old.Alpha == n.Alpha && old.Transform == n.Transform && old.Z == n.Z && samePaintNode(old, n):
				d.Nodes[i] = old
				stat.Reused++
			default:
				stat.Changes++
			}
		}
		r.nodes = slices.Clone(d.Nodes)
		if len(p.Panes) > 0 {
			r.views = map[[2]string]*Delta{}
		}
		if stat.Detailed {
			stat.Diff += time.Since(start) - convert
		}
	}
	for i := range p.Panes {
		v := &p.Panes[i]
		pane := &Pane{ID: v.ID, SceneID: v.SceneID, Title: v.Title, Caption: v.Caption, Description: v.Description, Accent: v.Accent, Box: nativeBox(v.Box), Clip: nativeBox(v.Clip), Head: float32(v.Head), FontSize: float32(v.FontSize), Opacity: float32(v.Opacity), Priority: float32(v.Priority), Summary: float32(v.Summary), Missing: v.Missing, Roles: v.Roles}
		for j, q := range v.Pose {
			pane.Pose[j] = float32(q)
		}
		if v.Frame != nil {
			key := [2]string{v.ID, v.SceneID}
			var prev *Delta
			if last != nil && last.receipt != nil {
				if a := last.receipt.views[key]; a != nil && e.accepts(a) {
					prev = a
				}
			}
			next := e.adapt(v.Frame, options, seq, prev, stat)
			pane.Frame = &next.Frame
			if seq != 0 {
				d.receipt.views[key] = next
			}
		}
		d.Panes = append(d.Panes, pane)
	}
	return d
}

func (e *Evaluator) draft(index int, opts store.O) *Delta {
	d := &Delta{Frame: Frame{Version: Version}}
	switch {
	case opts["shapes"] != nil:
		for _, v := range store.List(opts["shapes"]) {
			o := store.Obj(v)
			shape := engine.BuildShape(store.Str(o["shape"]), store.Num(o["w"], 0), store.Num(o["h"], 0), store.Obj(o["params"]))
			d.Shapes = append(d.Shapes, (*ShapeGeometry)(shape))
		}
	case opts["chartDraft"] != nil:
		draft := engine.ChartDraft(store.Obj(opts["chartDraft"]))
		data := &ChartScene{Warnings: draft.Warnings, SVG: draft.SVG}
		for _, p := range draft.Parts {
			data.Parts = append(data.Parts, ChartPart(p))
		}
		d.ChartDraft = data
	case opts["spatialDraft"] != nil:
		d.Edits = e.eval.SpatialDraft(index, store.Obj(opts["spatialDraft"]))
	default:
		return nil
	}
	return d
}

// The general adapter can receive newly generated geometry at every
// sample. Compare flat commands first, before DeepEqual allocates a
// cycle table for every nested slice. Only the new, unpublished node
// can adopt an immutable geometry from the acknowledged frame. The
// adapter never receives a base backed by a transient playback slot.
func samePaintNode(old, n *Node) bool {
	if old.Text != n.Text || old.Width != n.Width || old.Height != n.Height || old.Box != n.Box {
		return false
	}
	if a, b := old.Geometry, n.Geometry; a != b {
		if a == nil || b == nil || a.Open != b.Open || a.Insets != b.Insets ||
			(a.Ops == nil) != (b.Ops == nil) || len(a.Ops) != len(b.Ops) ||
			!equalSlice(a.Ports, b.Ports) || !equalSlice(a.Grips, b.Grips) ||
			!slices.EqualFunc(a.Ops, b.Ops, equalSlice[float32]) {
			return false
		}
		n.Geometry = a
	}
	return reflect.DeepEqual(old, n)
}

func equalSlice[S comparable](a, b []S) bool {
	return (a == nil) == (b == nil) && slices.Equal(a, b)
}
