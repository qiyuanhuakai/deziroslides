package pose

import (
	"maps"

	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Bind the authored channels once, to the same slots as poses and traces.
// The source is immutable. Neither the last frame nor the direction of a
// seek participates in evaluating a slot.
type poseChannel struct {
	clock poseCue
	key   string
	spec  store.O
	keys  *engine.KeySampler
	tween *engine.VertexTween
}

// Only these paint properties can change independently of the pose. This
// comparable value allows a held contour to survive without deep comparison.
type posePaint struct {
	path       *poseChannel
	fraction   float64
	background string
	filling    bool
}

func (it *poseItem) bindGeometry(o store.O) bool {
	a := store.Obj(o["x-appearance"])
	if it.base.Shape != "polyline" && it.base.Shape != "freeform" {
		return o["x-appearance"] == nil
	}
	if it.base.Kind != "shape" || o["x-appearance"] != nil && (len(a) != 1 || a["geometry"] == nil) {
		return false
	}
	it.base.Appearance = a
	it.base.Geometry = (*ShapeGeometry)(engine.BuildShape(it.base.Shape, it.local.w, it.local.h, store.Obj(a["geometry"])))
	return it.base.Geometry != nil
}

func (it *poseItem) bindChannel(clock poseCue, spec store.O) bool {
	c := poseChannel{clock: clock, spec: spec}
	if spec["kind"] == "shapePath" {
		if it.base.Geometry == nil {
			return false
		}
		c.tween = engine.CompileVertexTween(spec)
		if c.tween == nil {
			return false
		}
	} else {
		c.key = store.Str(spec["property"])
		switch c.key {
		case "position", "x", "y", "opacity", "w", "h", "style.bg":
			c.keys = engine.BindMotionKeys(spec)
			if c.keys == nil {
				return false
			}
		default:
			return false
		}
	}
	it.channels = append(it.channels, c)
	return true
}

func (it *poseItem) channelsAt(ms float64, v *poseValues) posePaint {
	var out posePaint
	for i := range it.channels {
		c := &it.channels[i]
		t, phase := c.clock.time(ms)
		if phase < 0 {
			continue
		}
		raw := t / max(1, c.clock.duration)
		if phase > 0 {
			raw = 1
		}
		r := engine.Curve(c.spec, raw, true)
		if c.tween != nil {
			out.path, out.fraction = c, r
			continue
		}
		switch c.key {
		case "position":
			v.x, v.y = c.keys.Position(r, v.x, v.y)
		case "x":
			v.x = c.keys.Number(r, v.x)
		case "y":
			v.y = c.keys.Number(r, v.y)
		case "w":
			v.w = c.keys.Number(r, v.w)
		case "h":
			v.h = c.keys.Number(r, v.h)
		case "opacity":
			v.alpha = c.keys.Number(r, v.alpha)
		case "style.bg":
			out.background, out.filling = c.keys.Color(r), phase == 0
		}
	}
	return out
}

// Only independent values can enter the world state. A transient frame
// borrows the output storage of its reserved slot for changing components.
// Once a component settles, publish one immutable copy across future slots.
func (w *poseSample) applyPaint(n *Node, it *poseItem, slot *frameContent, stats *ComponentStats) bool {
	if w.w <= 0 || w.h <= 0 {
		return false
	}
	if w.styleReady {
		n.Style = w.style
	} else if w.colors != nil || w.paint.background != "" {
		var style store.O
		// Two consecutive samples may round to the same color while the
		// object is still moving. Do not promote the style to an immutable
		// map only to discard it when the next channel crosses a byte.
		borrow := slot != nil && (w.restyle || w.paint.filling)
		if borrow {
			style = slot.style
		}
		// A slot is bound to one immutable item. With no style edits
		// only the background channel can differ from the initial map.
		if style == nil || len(it.edits) != 0 || w.colors != nil {
			if style == nil {
				style = make(store.O, len(it.base.Style)+1)
			} else {
				clear(style)
			}
			if w.colors != nil {
				w.colors.apply(style, w.colorTime)
			} else {
				maps.Copy(style, it.base.Style)
			}
		}
		if w.paint.background != "" && style["bg"] != w.paint.background {
			style["bg"] = w.paint.background
		}
		n.Style = style
		if borrow {
			slot.style = style
		} else {
			w.style, w.styleReady = style, true
		}
		stats.Styles++
	} else {
		w.style, w.styleReady = it.base.Style, true
	}
	if it.base.Geometry == nil {
		return true
	}
	if w.geometryReady {
		n.Appearance, n.Geometry = w.appearance, w.geometry
		return true
	}
	if c := w.paint.path; c != nil {
		var dst *engine.VertexBuffer
		if slot != nil && w.reshape {
			if slot.vertices == nil {
				slot.vertices = &engine.VertexBuffer{}
				slot.appearance = store.O{}
			}
			dst = slot.vertices
			n.Appearance = slot.appearance
		} else {
			n.Appearance = store.O{}
		}
		data, shape := c.tween.Sample(w.paint.fraction, w.w, w.h, dst)
		n.Appearance["geometry"], n.Geometry = data, (*ShapeGeometry)(shape)
		stats.Geometry++
		if dst != nil {
			return true
		}
	} else if w.w != it.local.w || w.h != it.local.h {
		n.Geometry = (*ShapeGeometry)(engine.BuildShape(n.Shape, w.w, w.h, store.Obj(n.Appearance["geometry"])))
		if n.Geometry == nil {
			return false
		}
		stats.Geometry++
	}
	w.appearance, w.geometry, w.geometryReady = n.Appearance, n.Geometry, true
	return true
}
