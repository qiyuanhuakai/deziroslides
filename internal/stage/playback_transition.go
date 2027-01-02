package stage

import (
	"cmp"
	"slices"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/pose"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Deck computes correspondence, cue ownership, projections, captions and
// layer order once. Keep the ordinary middle frame as the immutable source
// for all constant fields. Only the open interval is eligible. At the two
// endpoints the outgoing ID namespace and future cues change.
type transitionRecipe struct {
	Rows []transitionRow

	identity   *streamRevision
	frame      Frame
	duration   float64
	background transitionColor
	motion     engine.PageMotion
}
type transitionRow = pose.TransitionRow
type transitionPair = pose.TransitionPair
type transitionColor = pose.Color

// Use only the playback copy of the plan and the worker-owned deck. Failure
// to prepare is non-fatal. The regular evaluator owns error reporting.
func (e *Evaluator) PrepareTransition(index int) {
	l := e.live
	if l == nil || l.author || index <= 0 || index > len(l.source.Steps) || index == l.transitionAt {
		return
	}
	p := l.source
	if p.Steps[index-1].Transition == nil {
		return
	}
	l.transition, l.transitionAt = nil, index
	duration := pose.TransitionDuration(p, index)
	if duration == 0 {
		return
	}
	if e.bindPage(index, nil) != nil {
		return
	}
	surface, err := e.eval.Render(index, duration/2, nil)
	if err != nil {
		return
	}
	plan := pose.CompileTransition(p, index, surface)
	if plan == nil {
		return
	}
	middle := e.adapt(surface, nil, 0, nil, &SampleStats{})
	q := &transitionRecipe{Rows: plan.Rows, background: plan.Background, motion: plan.Motion}
	nodes := make([]*Node, len(plan.Order))
	for j, at := range plan.Order {
		n := middle.Nodes[at]
		if n == nil {
			return
		}
		if pair := q.Rows[j].Pair; pair == nil {
			n.bindFace()
		} else if pair.Match && (len(n.Motion) == 0 || n.Motion[len(n.Motion)-1]["kind"] != "match") {
			return
		}
		nodes[j] = n
	}
	middle.Nodes = nodes
	q.frame, q.duration, q.identity = middle.Frame, duration, new(streamRevision)
	l.transition = q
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
	explore := store.Obj(options["explore"])
	local := store.Obj(explore["local"])
	if len(store.Obj(explore["shared"])) != 0 || len(store.List(local["simulationInputs"])) != 0 {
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
	d := &Delta{Frame: q.frame, Sequence: seq, movingPage: q.motion.Zoom != 0 || q.motion.Shift != (engine.Point{})}
	d.Background = q.background.At(r)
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
		if row.Page == nil && row.Pair == nil {
			node.Alpha = row.Alpha(q.motion, r)
		} else {
			v := pose.Node{Motion: node.Motion, Style: node.Style, Z: node.Z}
			if !row.Apply(&v, q.motion, r, ms) {
				return nil
			}
			node.Width, node.Height, node.Quad, node.Box, node.Transform, node.Back = v.Width, v.Height, v.Quad, v.Box, v.Transform, v.Back
			node.Style, node.Motion, node.Z, node.Alpha = v.Style, v.Motion, v.Z, v.Alpha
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
