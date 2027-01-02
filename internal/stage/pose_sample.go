package stage

import (
	"slices"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/pose"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type ComponentStats = pose.ComponentStats

// Materialize only the fields that can vary during playback. Each slot
// owns its mutable nodes. Stable nodes are derived from immutable samples
// and can be retained by the speaker or an acknowledged frame.
func (e *Evaluator) samplePoses(q *poseProgram, index int, ms float64, sequence uint64, last *Delta, canvas *pose.Edits, b *PlaybackBuffer) *Delta {
	started := time.Now()
	var buf *pose.Buffer
	if b != nil {
		buf = &b.buffer
	}
	f := q.Sample(index, ms, canvas, buf)
	if f == nil {
		return nil
	}
	d := &Delta{Sequence: sequence, Frame: Frame{
		Version: Version, Scene: f.Scene, Step: f.Step, Time: f.Time, Width: f.Width, Height: f.Height, Background: f.Background, Camera: f.Camera, CameraState: f.CameraState, Events: f.Events, Issues: []string{}, Highlights: []store.O{}, DragSpace: f.DragSpace, GroupPivots: f.GroupPivots, Edits: f.Edits,
	}}
	if last != nil && last.Scene == d.Scene && last.Step == d.Step {
		d.Base = last.Sequence
	}
	if b != nil {
		d.Nodes = b.list[:len(f.Nodes)]
	} else {
		d.Nodes = make([]*Node, len(f.Nodes))
	}
	for i, src := range f.Nodes {
		item := &q.items[src.Slot]
		if !src.Borrowed && item.previous == src {
			d.Nodes[i] = item.native
			continue
		}
		var n *Node
		if src.Borrowed {
			n = &b.nodes[src.Slot]
			item.previous, item.native = nil, nil
		} else {
			n = new(Node)
			item.previous, item.native = src, n
		}
		*n = item.base
		n.Style, n.Appearance, n.Geometry = src.Style, src.Appearance, (*ShapeGeometry)(src.Geometry)
		n.Text, n.Alpha, n.Z, n.Motion = src.Text, src.Alpha, src.Z, src.Motion
		n.Width, n.Height, n.Transform, n.Quad, n.Box = src.Width, src.Height, src.Transform, src.Quad, src.Box
		d.Nodes[i] = n
	}
	out := e.finishPlayback(d, last, b, started)
	e.latest.Components = f.Components
	return out
}
func (e *Evaluator) finishPlayback(d, last *Delta, b *PlaybackBuffer, started time.Time) *Delta {
	sequence := d.Sequence
	stat := SampleStats{Sequence: sequence, Base: d.Base}
	if b != nil {
		d.Order = b.order[:len(d.Nodes)]
	} else {
		d.Order = make([]string, len(d.Nodes))
	}
	for i, n := range d.Nodes {
		d.Order[i] = n.ID
		switch {
		case d.Base == 0 || i >= len(last.Nodes) || last.Nodes[i].ID != n.ID:
			stat.Replacements++
		case last.Nodes[i] == n:
			stat.Reused++
		default:
			stat.Changes++
		}
	}
	d.receipt = &streamReceipt{revision: e.revision, sequence: sequence, scene: d.Scene}
	if b != nil {
		d.receipt.slot = b.slot
		copy(b.receipt, d.Nodes)
		d.receipt.nodes = b.receipt[:len(d.Nodes)]
	} else {
		d.receipt.nodes = slices.Clone(d.Nodes)
	}
	stat.Evaluate = time.Since(started)
	e.latest = stat
	return d
}
