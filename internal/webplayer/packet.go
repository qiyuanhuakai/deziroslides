package webplayer

import (
	"maps"
	"reflect"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Packet contains only the parts of a sampled surface that a browser paints.
// The object snapshot also retains hidden objects for accessibility checks,
// DOM reuse and interactive handles. Group matrices and solver caches never
// cross the ABI. One invocation yields all visible panes, including gaps.
type Packet struct {
	effects    *engine.Surface
	Sheet      *Sheet              `json:"sheet,omitempty"`
	Particles  *Batch              `json:"particles,omitempty"`
	Sequence   uint32              `json:"sequence,omitempty"`
	Patch      *Patch              `json:"patch,omitempty"`
	Scene      string              `json:"scene"`
	Step       int                 `json:"step"`
	Time       float64             `json:"time"`
	State      store.State         `json:"state"`
	Background string              `json:"background"`
	Camera     bool                `json:"camera,omitempty"`
	Nodes      []Node              `json:"nodes"`
	Panes      []View              `json:"panes,omitempty"`
	Layout     engine.Layout       `json:"layout,omitempty"`
	Mode       string              `json:"mode,omitempty"`
	Composites []Object            `json:"composites,omitempty"`
	Motion     map[string][]Object `json:"motion,omitempty"`
	Misses     [][2]string         `json:"misses,omitempty"`
	Issues     []string            `json:"issues,omitempty"`
	Events     []Object            `json:"events,omitempty"`
	Variables  Object              `json:"variables,omitempty"`
	Highlights []Object            `json:"highlights,omitempty"`
	Settings   Object              `json:"settings,omitempty"`
	Matches    []Object            `json:"matches,omitempty"`
	Quality    float64             `json:"quality,omitempty"`
}

type View struct {
	engine.Pane
	Packet *Packet `json:"packet,omitempty"`
}
type Node struct {
	ID        string                `json:"id"`
	Source    string                `json:"source"`
	Parents   []string              `json:"parents,omitempty"`
	Z         int64                 `json:"z"`
	Alpha     float64               `json:"alpha"`
	Box       engine.Box            `json:"box"`
	Transform *[8]float64           `json:"transform,omitempty"`
	Corners   *[4]engine.Point      `json:"corners,omitempty"`
	Depth     float64               `json:"depth,omitempty"`
	FlipY     bool                  `json:"flipY,omitempty"`
	Back      bool                  `json:"back,omitempty"`
	Outline   *engine.ShapeGeometry `json:"outline,omitempty"`
	Wire      *engine.Wire          `json:"wire,omitempty"`
	Detail    string                `json:"detail,omitempty"`
	Text      *string               `json:"text,omitempty"`
	Blur      float64               `json:"blur,omitempty"`
	Spawn     Object                `json:"spawn,omitempty"`
	Plot      *engine.DataPlot      `json:"plot,omitempty"`
	Chart     string                `json:"chart,omitempty"`
}

// The base must be explicitly acknowledged. A changed document order needs
// a new snapshot, but visibility and depth can reorder just the paint list.
func changes(f, prev *engine.Surface) (map[string]Object, *Patch) {
	if prev == nil || f.Scene != prev.Scene {
		return nil, nil
	}
	a, b := f.Sample.State, prev.Sample.State
	if len(a.Elements) != len(b.Elements) || !slices.Equal(a.Order, b.Order) {
		return nil, nil
	}
	patch := &Patch{Slots: []int{}}
	if !patch.reindex(f.Nodes, prev.Nodes) {
		return nil, nil
	}
	changed := make(map[string]Object)
	if reflect.ValueOf(a.Elements) != reflect.ValueOf(b.Elements) {
		for id, item := range a.Elements {
			prior, ok := b.Elements[id]
			if !ok {
				return nil, nil
			}
			if reflect.ValueOf(prior) != reflect.ValueOf(item) {
				changed[id] = item
			}
		}
		// Use the acknowledged order to address ordinary object transforms.
		// Elements outside it (e.g. hidden handles) stay in the JSON map.
		if len(changed) >= 4 {
			for i, id := range a.Order {
				if item := changed[id]; item != nil && patch.transform(i, item, b.Elements[id]) {
					delete(changed, id)
				}
			}
		}
	}
	return changed, patch
}
func (s *Session) packet(f, prev *engine.Surface) *Packet {
	sample := f.Sample
	p := &Packet{Scene: f.Scene, Step: f.Step, Time: f.Time, State: sample.State, Background: f.Background, Camera: f.Camera, Layout: f.Layout, Mode: f.Mode, Issues: f.Issues, Misses: f.Misses, Composites: f.Composites, Events: f.EventRules, Matches: f.Matches, Settings: f.Settings, Variables: f.Variables, Highlights: f.Highlights, Quality: sample.Quality, Nodes: nil}
	if f.HasParticles() {
		p.effects = f
	}
	if changed, patch := changes(f, prev); patch != nil {
		p.Patch = patch
		p.State.Elements = changed
		p.State.Order = nil
		p.Nodes = []Node{}
	} else {
		p.Nodes = make([]Node, 0, len(f.Nodes))
	}
	if spec := store.Obj(sample.Layout["a"]); spec != nil {
		p.Mode = store.Str(spec["layout"])
	}
	if len(sample.Motion) > 0 {
		p.Motion = make(map[string][]Object, len(sample.Motion))
		for id, items := range sample.Motion {
			for _, m := range items {
				a := store.Obj(m["a"])
				ref, named := s.specs[reflect.ValueOf(m["a"])]
				trace := a["kind"] == "trace" || a["kind"] == "write" || a["controlPoints"] != nil
				if named || trace {
					m = maps.Clone(m)
				}
				if trace {
					m["ink"] = engine.ResolveShapeTrace(store.Str(sample.State.Elements[id]["shape"]), a, store.Obj(sample.State.Elements[id]["style"]), store.Num(m["r"], 0))
				}
				if named {
					delete(m, "a")
					m["ref"] = ref
				}
				p.Motion[id] = append(p.Motion[id], m)
			}
		}
	}
	for i := range f.Nodes {
		n := &f.Nodes[i]
		if p.Patch != nil {
			j := i
			if p.Patch.Sources != nil {
				j = p.Patch.Sources[i]
			}
			if j >= 0 {
				old := &prev.Nodes[j]
				if key := n.Identity(); key != nil && key == old.Identity() && n.Source == old.Source {
					p.Patch.depth(i, n, old)
					continue
				}
				if p.Patch.projected(i, n, old) {
					continue
				}
			}
			p.Patch.Slots = append(p.Patch.Slots, i)
		}
		v := paintNode(n)
		if n.Origin != nil {
			v.Spawn = maps.Clone(n.Spawn)
			v.Spawn["node"] = paintNode(n.Origin)
			v.Spawn["element"] = n.Origin.Object
		}
		p.Nodes = append(p.Nodes, v)
	}
	for i, pane := range f.Panes {
		var child *Packet
		if pane.Frame != nil {
			var prior *engine.Surface
			if prev != nil && prev.Scene == f.Scene && i < len(prev.Panes) && prev.Panes[i].ID == pane.ID {
				prior = prev.Panes[i].Frame
			}
			child = s.packet(pane.Frame, prior)
			pane.Frame = nil
		}
		p.Panes = append(p.Panes, View{pane, child})
	}
	return p
}

func paintNode(n *engine.PaintNode) Node {
	v := Node{ID: n.ID, Detail: n.Detail, Source: n.Source, Parents: n.Parents, Z: n.Z, Alpha: n.Alpha, Box: n.Box, Blur: n.Blur, Spawn: n.Spawn, Wire: n.Wire, Plot: n.Plot, Chart: n.Chart}
	if g := n.Projected; g != nil {
		q := g.Quad()
		v.FlipY = g.Mat[1][1] < 0
		v.Transform, v.Corners, v.Depth, v.Back, v.Outline = &g.Transform, &q, g.Depth, g.Back, g.Outline
		if explicitText(n) {
			// Decouple the packet from the reusable engine paint list.
			text := n.Text
			v.Text = &text
		}
	}
	return v
}
