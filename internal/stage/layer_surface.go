package stage

import "github.com/egoist/mygo/ui"

// A faceVersion identifies only the drawing at full opacity in local
// coordinates. It is distinct across objects, scenes and program binds.
// The nonzero size makes pointers unique. It keeps no link to a node,
// frame, timeline or mutable playback buffer.
type faceVersion byte

func (it *poseItem) bindFace() {
	const placement = poseX | poseY | poseZ | poseAngle | poseScale | poseAlpha
	it.base.faceID = nil
	if it.effect != nil {
		return
	}
	for _, e := range it.edits {
		if e.colors != nil || e.keys&^placement != 0 {
			return
		}
	}
	for i := range it.channels {
		switch it.channels[i].key {
		case "position", "x", "y", "opacity":
		default:
			return
		}
	}
	it.base.bindFace()
}

func (n *Node) bindFace() {
	n.faceID = nil
	if n.TimeFields || n.Asset != "" || n.Plot != nil || n.EditText != nil ||
		n.EditLabel != nil || n.ChartEdit != nil || n.EditingSource || n.Spawn != nil || n.Blur != 0 || len(n.Motion) != 0 {
		return
	}
	switch n.Kind {
	case "text", "equation", "shape", "table", "chart":
		n.faceID = new(faceVersion)
	}
}

// The existing budgeted surface owns both the recording and its identity.
// A cache hit still charges the per-frame pixel limit. A miss, a resize
// or a layer with unknown content always records a new drawing.
type layerSurface struct {
	*ui.Canvas
	id    *faceVersion
	frame uint64
}

func (r *Renderer) canvas(key string, w, h int, id *faceVersion) (*ui.Canvas, bool) {
	r.used += w * h
	layer, _ := r.composites.Get(key)
	if layer != nil {
		if cw, ch := layer.Size(); cw == w && ch == h {
			reuse := id != nil && id == layer.id
			// Commands recorded earlier in this frame can still read this
			// canvas. Do not overwrite it for a second copy of a layer.
			if reuse || r.frameID == 0 || layer.frame != r.frameID {
				layer.id, layer.frame = id, r.frameID
				return layer.Canvas, reuse
			}
		}
	}
	layer = &layerSurface{Canvas: ui.NewCanvas(w, h), id: id, frame: r.frameID}
	r.composites.Put(key, layer, int64(w)*int64(h)*4+208)
	return layer.Canvas, false
}
