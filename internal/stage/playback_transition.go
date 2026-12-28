package stage

import (
	"cmp"
	"encoding/hex"
	"encoding/json"
	"maps"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/MoeForge/moejs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Deck computes correspondence, cue ownership, projections, captions and
// layer order once. Keep the ordinary middle frame as the immutable source
// for all constant fields. Only the open interval is eligible. At the two
// endpoints the outgoing ID namespace and future cues change.
type transitionRecipe struct {
	From, To string
	Rows     []transitionRow

	identity   *streamRevision
	frame      Frame
	duration   float64
	background transitionColor
}
type transitionRow struct {
	Alphas [2]float64
	Pair   *transitionPair
}
type transitionPair struct {
	From, To     transitionPose
	Order        int
	Fixed, Match bool
	Numbers      []struct {
		Key      string
		From, To float64
	}
	Colors []transitionColor
}
type transitionPose struct {
	Corners     [4][2]float64
	W, H, Depth float64
}

// Native and Web interpolate premultiplied colors before rounding channels.
type transitionColor struct {
	Key, From, To string
	a, b          [4]byte
}

func transitionRGBA(s string) ([4]byte, bool) {
	var v [4]byte
	if len(s) == 0 || s[0] != '#' {
		return v, false
	}
	s = s[1:]
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 && len(s) != 8 {
		return v, false
	}
	v[3] = 255
	_, err := hex.Decode(v[:], []byte(s))
	return v, err == nil
}

func (c *transitionColor) prepare() bool {
	var ok bool
	if c.a, ok = transitionRGBA(c.From); !ok {
		return false
	}
	c.b, ok = transitionRGBA(c.To)
	return ok
}

func (c *transitionColor) at(r float64) string {
	alpha := blendPose(float64(c.a[3]), float64(c.b[3]), r)
	var rgba [4]byte
	if alpha != 0 {
		for i := range 3 {
			x, y := float64(c.a[i])*float64(c.a[3]), float64(c.b[i])*float64(c.b[3])
			rgba[i] = byte(math.Floor(blendPose(x, y, r)/alpha + .5))
		}
	}
	rgba[3] = byte(math.Floor(alpha + .5))
	var buf [9]byte
	buf[0] = '#'
	hex.Encode(buf[1:], rgba[:])
	return string(buf[:])
}

// Use only the playback copy of the plan and the worker-owned VM. Failure
// to prepare is non-fatal. The regular evaluator owns error reporting.
func (e *Evaluator) PrepareTransition(index int) {
	l := e.live
	if l == nil || l.author || index <= 0 || index > len(l.source.Steps) || index == l.transitionAt {
		return
	}
	p := l.source
	step := p.Steps[index-1]
	tr := step.Transition
	if tr == nil {
		return
	}
	l.transition, l.transitionAt = nil, index
	if (tr.Type != "morph" && tr.Type != "fade") || step.Duration <= 0 || step.Hold != 0 || len(step.Tracks) > 0 || len(step.Motion) > 0 || index >= len(p.Stops) {
		return
	}
	n := len(tr.Base.Order) + len(p.At(index-1).S.Order)
	if n < minPoseTracks || n > 4096 {
		return
	}
	meta := store.Obj(p.Doc["meta"])
	if meta["x-spatial"] != nil || meta["x-layers"] != nil || meta["x-previewTargets"] != nil {
		return
	}
	for _, stop := range p.Stops[index-1 : index+1] {
		for k := range store.Obj(store.Obj(meta["x-scenes"])[stop.SceneID]) {
			if k != "id" && k != "title" && k != "events" {
				return
			}
		}
	}
	if e.bindPage(index, nil) != nil {
		return
	}
	duration := float64(step.Duration)
	raw, err := e.eval.Call(moejs.Int(int64(index)), moejs.Number(duration/2), moejs.String(""), moejs.Int(0), moejs.Int(0), moejs.Int(0), moejs.Int(1))
	if err != nil {
		return
	}
	var middle struct {
		Frame
		Recipe *transitionRecipe `json:"transitionRecipe"`
	}
	if json.Unmarshal(raw, &middle) != nil || middle.Recipe == nil || middle.Version != Version || middle.Step != index || middle.Scene != p.Stops[index].SceneID ||
		len(middle.Panes) != 0 || len(middle.Controls) != 0 || len(middle.Issues) != 0 || len(middle.Highlights) != 0 || middle.Time != 0 {
		return
	}
	q := middle.Recipe
	if len(q.Rows) == 0 || len(q.Rows) != len(middle.Nodes) || len(q.Rows) > 4096 || e.restoreMotion(&middle.Frame) != nil {
		return
	}
	q.background = transitionColor{From: q.From, To: q.To}
	if !q.background.prepare() {
		return
	}
	for i, row := range q.Rows {
		node := middle.Nodes[i]
		if node == nil || node.Back || node.Comparison != nil || (node.Plot != nil && (node.Kind != "table" || row.Pair != nil)) || node.Spawn != nil || node.Blur != 0 {
			return
		}
		pair := row.Pair
		if pair == nil {
			continue
		}
		if pair.Match {
			m := node.Motion
			if len(m) == 0 || m[len(m)-1]["kind"] != "match" {
				return
			}
		}
		if node.Style == nil && len(pair.Numbers)+len(pair.Colors) > 0 {
			return
		}
		for j := range pair.Colors {
			if !pair.Colors[j].prepare() {
				return
			}
		}
	}
	q.frame, q.duration, q.identity = middle.Frame, duration, new(streamRevision)
	l.transition = q
}

func (q *transitionPair) project(n *Node, r, ms float64) {
	a, b := q.From, q.To
	w, h := blendPose(a.W, b.W, r), blendPose(a.H, b.H, r)
	var x, y [4]float64
	for i := range 4 {
		x[i] = blendPose(a.Corners[i][0], b.Corners[i][0], r)
		y[i] = blendPose(a.Corners[i][1], b.Corners[i][1], r)
	}
	projectCorners(n, x, y, w, h)
	n.Z = poseOrder(blendPose(a.Depth, b.Depth, r), q.Order, q.Fixed)
	if len(q.Numbers)+len(q.Colors) > 0 {
		n.Style = maps.Clone(n.Style)
		for _, v := range q.Numbers {
			n.Style[v.Key] = blendPose(v.From, v.To, r)
		}
		for j := range q.Colors {
			v := &q.Colors[j]
			n.Style[v.Key] = v.at(r)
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

// The wire evaluator prints the shortest decimal and the decoder reads
// float32 directly. Only an exact halfway value can round differently from
// a direct cast, notably just before an object has faded out.
func transitionAlpha(x float64) float32 {
	if math.Float64bits(x)&((1<<29)-1) == 1<<28 {
		var buf [32]byte
		v, _ := strconv.ParseFloat(string(strconv.AppendFloat(buf[:0], x, 'g', -1, 64)), 32)
		return float32(v)
	}
	return float32(x)
}

func (e *Evaluator) tryTransition(index int, ms float64, options store.O, seq uint64, last *Delta, b *PlaybackBuffer) *Delta {
	l := e.live
	if index <= 0 || l.author || index > len(l.source.Steps) || ms <= 0 || !localPlayback(index, options) {
		return nil
	}
	step := l.source.Steps[index-1]
	if step.Transition == nil || ms >= float64(step.Duration) || index >= len(l.source.Stops) || !compatibleScene(l.source.Stops[index].SceneID, index, options) {
		return nil
	}
	start := time.Now()
	e.PrepareTransition(index)
	q := l.transition
	if q == nil || q.frame.Step != index {
		return nil
	}
	r := poseEase("inOutQuad", ms/q.duration)
	if r <= 0 || r >= 1 {
		return nil
	}
	b.bindSize(q.identity, len(q.Rows))
	d := &Delta{Frame: q.frame, Sequence: seq}
	d.Background = q.background.at(r)
	if len(options) > 0 {
		d.Highlights = []store.O{}
	}
	if last != nil && last.Scene == d.Scene && last.Step == d.Step {
		d.Base = last.Sequence
	}
	if b != nil {
		d.Nodes = b.list[:len(q.Rows)]
	} else {
		d.Nodes = make([]*Node, len(q.Rows))
	}
	ordered := true
	for i, row := range q.Rows {
		var node *Node
		if b != nil {
			node = &b.nodes[i]
		} else {
			node = new(Node)
		}
		*node = *q.frame.Nodes[i]
		if row.Pair != nil {
			node.Alpha = transitionAlpha(blendPose(row.Alphas[0], row.Alphas[1], r))
			row.Pair.project(node, r, ms)
			if node.Back {
				return nil
			}
		} else if row.Alphas[0] > 0 {
			node.Alpha = transitionAlpha(row.Alphas[0] * (1 - r))
		} else {
			node.Alpha = transitionAlpha(row.Alphas[1] * r)
		}
		if i > 0 && d.Nodes[i-1].Z > node.Z {
			ordered = false
		}
		d.Nodes[i] = node
	}
	if !ordered {
		slices.SortStableFunc(d.Nodes, func(a, b *Node) int { return cmp.Compare(a.Z, b.Z) })
	}
	return e.finishPlayback(d, last, b, start)
}
