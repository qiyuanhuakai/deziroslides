package pose

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type TransitionRow struct {
	Alphas [2]float64
	Pair   *TransitionPair
	Page   *PagePose
}
type TransitionPair struct {
	From, To     PagePose
	Order        int
	Fixed, Match bool
	Numbers      []struct {
		Key      string
		From, To float64
	}
	Colors []Color
}
type PagePose struct {
	Corners     [4][2]float64
	W, H, Depth float64
}

// TransitionDuration checks the shared eligibility rules before evaluating a midpoint.
func TransitionDuration(p *store.Plan, index int) float64 {
	if index <= 0 || index > len(p.Steps) {
		return 0
	}
	step := p.Steps[index-1]
	tr := step.Transition
	if tr == nil {
		return 0
	}

	switch tr.Type {
	case "morph", "fade", "pushIn", "pullOut", "slide", "cover":
	default:
		return 0
	}
	if step.Duration <= 0 || step.Hold != 0 || len(step.Tracks) > 0 || len(step.Motion) > 0 || index >= len(p.Stops) {
		return 0
	}
	n := len(tr.Base.Order) + len(p.At(index-1).S.Order)
	if n > 4096 {
		return 0
	}
	meta := store.Obj(p.Doc["meta"])
	if meta["x-spatial"] != nil || meta["x-layers"] != nil || meta["x-previewTargets"] != nil {
		return 0
	}
	for side, stop := range p.Stops[index-1 : index+1] {
		for k := range store.Obj(store.Obj(meta["x-scenes"])[stop.SceneID]) {
			switch k {
			case "id", "title", "events":
			case "simulations", "diagrams", "variables", "controls":
				// liveBoundary evaluates an outgoing, distinct scene at
				// its fixed end clock with a fresh local context. Never
				// freeze the active scene or user-controlled variables.
				if side != 0 || stop.SceneID == p.Stops[index].SceneID {
					return 0
				}
			default:
				return 0
			}
		}
	}

	return float64(step.Duration)
}

func isPoster(o store.O) bool {
	d := store.Obj(o["x-data"])
	if store.Str(o["x-assetId"]) == "" || store.Str(d["videoAssetId"]) == "" {
		return false
	}
	for k := range d {
		if k != "videoAssetId" && k != "playback" {
			return false
		}
	}
	return true
}

// CompileTransition binds the static portion of a resolved cross-page frame once. Opaque
// generated geometry and interactive scenes stay on the full sampler.
func CompileTransition(p *store.Plan, i int, s *engine.Surface) *Transition {
	if s == nil || i < 1 || i >= len(p.Stops) || i > len(p.Steps) || s.Step != i || s.Scene != p.Stops[i].SceneID || len(s.Panes) != 0 || len(s.Controls) != 0 || len(s.Issues) != 0 || len(s.Highlights) != 0 || s.Time != 0 || len(s.Nodes) == 0 || len(s.Nodes) > 4096 {
		return nil
	}

	frame := s.Sample
	m := frame.Mix
	if m == nil || s.Geo == nil || s.Geo.From == nil || s.Geo.To == nil || m.Ratio != .5 || frame.Parallax != nil {
		return nil
	}
	for id := range frame.FX {
		if frame.State.Elements[id]["type"] != "edge" {
			return nil
		}
	}
	moving := engine.PageZoom(m.Mode) != 0 || m.DX != 0 || m.DY != 0
	indices := make(map[string]int, len(s.Nodes))
	wires := map[string]bool{}
	for _, v := range s.Nodes {
		if v.Kind == "edge" {
			wires[v.ID] = true
		}
	}
	endpoints := func(id string) (*engine.Projection, *engine.Projection) {
		prev := m.Pairs[id]
		if prev == "" {
			prev = m.Prev[id]
		}
		return s.Geo.From.Objects[prev], s.Geo.To.Objects[id]
	}
	for _, id := range frame.State.Order {
		o := frame.State.Elements[id]
		if o["type"] == "group" {
			continue
		}
		if o["type"] == "edge" {
			if moving || m.Pairs[id] != "" || m.Pairs[store.Str(o["from"])] != "" || m.Pairs[store.Str(o["to"])] != "" || frame.FX[id] == nil || frame.Motion[id] != nil {
				return nil
			}
			if wires[id] {
				indices[id] = len(indices)
			}
			continue
		}
		// A single, unmatched local outline is unchanged throughout the
		// transition. Its pose and alpha move independently of the path.
		appearance := store.Obj(o["x-appearance"])
		outline := len(appearance) == 1 && appearance["geometry"] != nil && m.Pairs[id] == ""
		// An unpaired dataset stays local to its page. Its marks and
		// labels are sampled once, with only the page fade/pose changing.
		kind := store.Str(o["x-kind"])
		data := (kind == "chart" || kind == "table") && m.Pairs[id] == ""
		// A video poster has private playback state in its host. Only its
		// immutable image and launch options travel with an unpaired page.
		// Keep dataset/image transforms and live resources on the full path.
		localData := m.Pairs[id] == "" && (kind == "equation" || kind == "image" && isPoster(o))
		if (o["type"] != "shape" && o["type"] != "text") ||
			(kind != "" && kind != "image" && kind != "equation" && !data) ||
			o["x-crop"] != nil || o["x-appearance"] != nil && !outline ||
			o["x-slice"] == true || o["x-semanticZoom"] != nil ||
			!data && (o["x-dataset"] != nil || o["x-data"] != nil && !localData) ||
			o["x-anchor"] != nil || o["x-mask"] != nil ||
			store.Str(o["backContent"]) != "" || o["x-timeFields"] == true {
			return nil
		}
		a, b := endpoints(id)
		if a == nil && b == nil || a != nil && a.Alpha < 0 || b != nil && b.Alpha < 0 {
			return nil
		}
		if a != nil && a.Alpha > 0 || b != nil && b.Alpha > 0 {
			indices[id] = len(indices)
		}
	}
	if len(indices) != len(s.Nodes) {
		return nil
	}
	// Equal-depth ties at any point of the transition follow semantic order.
	q := &Transition{From: p.Stops[i-1].Background, To: p.Stops[i].Background, Rows: make([]TransitionRow, len(s.Nodes)), Order: make([]int, len(s.Nodes)), Duration: float64(p.Steps[i-1].Duration)}
	for j := range q.Order {
		q.Order[j] = j
	}
	slices.SortFunc(q.Order, func(a, b int) int { return cmp.Compare(indices[s.Nodes[a].ID], indices[s.Nodes[b].ID]) })
	q.Motion = m.PageMotion()
	if q.From == "" {
		q.From = "#ffffff"
	}
	if q.To == "" {
		q.To = "#ffffff"
	}
	pose := func(g *engine.Projection, o store.O) PagePose {
		v := PagePose{W: store.Num(o["w"], 0), H: store.Num(o["h"], 0), Depth: g.Depth}
		for j, pt := range g.Corners {
			v.Corners[j] = pt
		}
		return v
	}
	for j, at := range q.Order {
		n := &s.Nodes[at]
		order, ok := indices[n.ID]
		if !ok || n.Projected != nil && (n.Projected.Back || n.Projected.Outline != nil && m.Pairs[n.ID] != "") {
			return nil
		}
		row := &q.Rows[j]
		if n.Kind == "edge" {
			k := 1
			if m.Prev[n.ID] != "" {
				k = 0
			}
			row.Alphas[k] = store.Num(frame.State.Elements[n.ID]["opacity"], 1)
			continue
		}
		a, b := endpoints(n.ID)
		if a != nil {
			row.Alphas[0] = a.Alpha
		}
		if b != nil {
			row.Alphas[1] = b.Alpha
		}
		old := m.Pairs[n.ID]
		if old == "" {
			if moving {
				src := a
				if src == nil {
					src = b
				}
				if src == nil || a != nil && b != nil {
					return nil
				}
				pos := pose(src, frame.State.Elements[n.ID])
				if pos.W <= 0 || pos.H <= 0 {
					return nil
				}
				row.Page = &pos
			}
			continue
		}
		from, to := m.From.Elements[old], m.To.Elements[n.ID]
		if a == nil || b == nil || from == nil || to == nil {
			return nil
		}
		pair := &TransitionPair{From: pose(a, from), To: pose(b, to), Order: order, Fixed: to["x-screenFixed"] == true,
			Match: from["type"] == "text" && store.Str(from["x-kind"]) == "" && (from["content"] != to["content"] || from["text"] != to["text"])}
		if min(pair.From.W, pair.From.H, pair.To.W, pair.To.H) <= 0 {
			return nil
		}
		for k, x := range store.Obj(to["style"]) {
			prev := store.Obj(from["style"])[k]
			l, r := store.Num(prev, math.NaN()), store.Num(x, math.NaN())
			if !math.IsNaN(l+r) && l != r {
				pair.Numbers = append(pair.Numbers, struct {
					Key      string
					From, To float64
				}{k, l, r})
			} else if s, t := store.Str(prev), store.Str(x); s != t && strings.HasPrefix(s, "#") && strings.HasPrefix(t, "#") {
				pair.Colors = append(pair.Colors, Color{Key: k, From: s, To: t})
			}
		}
		row.Pair = pair
	}
	q.Background = Color{From: q.From, To: q.To}
	if !q.Background.Prepare() {
		return nil
	}
	for j, row := range q.Rows {
		n := &s.Nodes[q.Order[j]]
		if n.Comparison != nil || n.Plot != nil && (n.Kind != "table" || row.Pair != nil) || n.Spawn != nil || n.Blur != 0 {
			return nil
		}
		if pair := row.Pair; pair != nil {
			if n.Style == nil && len(pair.Numbers)+len(pair.Colors) > 0 {
				return nil
			}
			for k := range pair.Colors {
				if !pair.Colors[k].Prepare() {
					return nil
				}
			}
		}
	}
	return q
}
func (q *TransitionPair) project(n *Node, r, ms float64) {
	a, b := q.From, q.To
	w, h := Blend(a.W, b.W, r), Blend(a.H, b.H, r)
	var x, y [4]float64
	for i := range 4 {
		x[i] = Blend(a.Corners[i][0], b.Corners[i][0], r)
		y[i] = Blend(a.Corners[i][1], b.Corners[i][1], r)
	}
	ProjectCorners(n, x, y, w, h)
	n.Z = Order(Blend(a.Depth, b.Depth, r), q.Order, q.Fixed)
	if len(q.Numbers)+len(q.Colors) > 0 {
		n.Style = maps.Clone(n.Style)
		for _, v := range q.Numbers {
			n.Style[v.Key] = Blend(v.From, v.To, r)
		}
		for j := range q.Colors {
			v := &q.Colors[j]
			n.Style[v.Key] = v.At(r)
		}
	}
	if q.Match {
		n.Motion = slices.Clone(n.Motion)
		i := len(n.Motion) - 1
		action := maps.Clone(n.Motion[i])
		action["r"], action["raw"], action["t"] = r, r, ms
		n.Motion[i] = action
	}
}

// Transition records one authoritative ordering and the moving components
// of a pair of pages. Adapters retain their own immutable paint resources.
type Transition struct {
	From, To   string
	Duration   float64
	Motion     engine.PageMotion
	Background Color
	Rows       []TransitionRow
	Order      []int
}

func (row TransitionRow) Alpha(motion engine.PageMotion, r float64) float32 {
	if row.Pair != nil {
		return float32(Blend(row.Alphas[0], row.Alphas[1], r))
	}
	if motion.Shift != (engine.Point{}) {
		return float32(row.Alphas[0] + row.Alphas[1])
	}
	if row.Alphas[0] > 0 {
		return float32(row.Alphas[0] * (1 - r))
	}
	return float32(row.Alphas[1] * r)
}

// Apply updates a fresh copy of the immutable midpoint node.
func (row TransitionRow) Apply(node *Node, motion engine.PageMotion, r, ms float64) bool {
	node.Alpha = row.Alpha(motion, r)
	if row.Pair != nil {
		row.Pair.project(node, r, ms)
		if node.Back {
			return false
		}
	}
	if src := row.Page; src != nil {
		shift, zoom := motion.Offset(r, row.Alphas[0] == 0)
		var x, y [4]float64
		for j, pt := range src.Corners {
			x[j] = pt[0] + shift[0] + (pt[0]-motion.Center[0])*zoom
			y[j] = pt[1] + shift[1] + (pt[1]-motion.Center[1])*zoom
		}
		ProjectCorners(node, x, y, src.W, src.H)
	}

	return true
}
