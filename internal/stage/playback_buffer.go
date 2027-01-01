package stage

import (
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Temporary outputs are owned by the same reservation as the node list.
// The renderer and speaker may retain a whole slot, never individual
// fields of a slot that has been returned to the sampler.
type frameContent struct {
	style, appearance store.O
	vertices          *engine.VertexBuffer
}

// PlaybackBuffer holds transient pose data for one live display slot. The
// playback owner must not submit this slot again until the last reader of
// its delta (including the monitor) has finished. Regular SampleDelta and
// speaker previews never borrow memory, so their lifetime is unrestricted.
type PlaybackBuffer struct {
	content       []frameContent
	program, slot *streamRevision
	nodes         []Node
	actions       []store.O
	list, receipt []*Node
	order         []string
}

// Uses reports ownership without reading or writing the underlying storage.
func (b *PlaybackBuffer) Uses(d *Delta) bool {
	return b != nil && d != nil && d.receipt != nil && b.slot != nil && d.receipt.slot == b.slot
}

func (b *PlaybackBuffer) bind(q *poseProgram) {
	if b == nil {
		return
	}
	if q == nil {
		*b = PlaybackBuffer{}
		return
	}
	b.bindSize(q.identity, len(q.items))
	if b.content == nil {
		b.content = make([]frameContent, len(q.items))
	}
}

func (b *PlaybackBuffer) bindSize(identity *streamRevision, n int) {
	if b != nil && b.program != identity {
		*b = PlaybackBuffer{
			program: identity, slot: new(streamRevision), nodes: make([]Node, n), actions: make([]store.O, n),
			list: make([]*Node, n), receipt: make([]*Node, n), order: make([]string, n),
		}
	}
}

func (e *Evaluator) tryPoses(index int, ms float64, options store.O, sequence uint64, last *Delta, b *PlaybackBuffer) *Delta {
	canvas := e.live.author && options["handles"] == true
	if !canvas && !localPlayback(index, options) {
		return nil
	}
	q := e.live.locate(index, ms, sequence == 0 && !canvas)
	if q == nil {
		return nil
	}
	var edit *canvasPose
	if canvas {
		edit = q.editPose(options)
		if edit == nil {
			return nil
		}
	} else if !q.compatibleAt(index, options) {
		return nil
	}
	// Avoid pinning a very large sparse page in every display slot.
	if len(q.items) > 4096 {
		b.bind(nil)
		b = nil
	}
	b.bind(q)
	d := e.samplePoses(q, index, ms, sequence, last, edit, b)
	if d != nil && sequence != 0 && e.eval != nil && len(e.live.pages) != 0 {
		// A fallback on a previous page can hold large motion arrays in
		// a compiled page. Its last delta is self-contained, including frozen cues.
		page, bound := e.live.pages[index], e.live.bound
		// A prepared page turn binds both sides. Once the last motion of
		// the destination is self-contained, the old two-page binding cannot
		// serve the next page. Keep the small recipe for a reverse turn.
		done := index == page.last && page.first > bound.first && bound.last == page.last &&
			e.live.transition != nil && e.live.transitionAt == page.first
		if done || bound.last < page.first || bound.first > page.last {
			e.eval, e.cues = nil, nil
			e.live.bound = playbackRange{}
		}
	}
	return d
}
