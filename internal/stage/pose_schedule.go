package stage

import (
	"cmp"
	"slices"
)

// The schedule knows only element slots and time intervals. It does not
// inspect the property, shape, paint or motion kind. At a seek we visit
// crossed boundaries in either direction, then sample the affected slots
// at the requested absolute time. No integration or frame history is used.
type poseSchedule struct {
	events []poseBoundary
	slots  []poseActivity
	prior  map[int]poseEdit
	cursor int
	at     float64
	ready  bool
}

type poseBoundary struct {
	at           float64
	slot, change int
}

type poseActivity struct {
	active  int
	crossed bool
}

func (s *poseSchedule) add(slot int, start, end float64) {
	s.events = append(s.events, poseBoundary{start, slot, 1}, poseBoundary{end, slot, -1})
}

func (s *poseSchedule) prepare(n int) {
	s.slots = make([]poseActivity, n)
	slices.SortFunc(s.events, func(a, b poseBoundary) int { return cmp.Compare(a.at, b.at) })
}

func (s *poseSchedule) cross(b poseBoundary, direction int) {
	a := &s.slots[b.slot]
	a.active += b.change * direction
	a.crossed = true
}

func (s *poseSchedule) seek(ms float64, canvas *canvasPose) (first, advance bool) {
	first, advance = !s.ready, ms != s.at
	for s.cursor < len(s.events) && s.events[s.cursor].at <= ms {
		s.cross(s.events[s.cursor], 1)
		s.cursor++
	}
	for s.cursor > 0 && s.events[s.cursor-1].at > ms {
		s.cursor--
		s.cross(s.events[s.cursor], -1)
	}
	// Authoring overrides last for one sample, even at a paused clock.
	for i := range s.prior {
		s.slots[i].crossed = true
	}
	s.prior = nil
	if canvas != nil {
		for i := range canvas.changes {
			s.slots[i].crossed = true
		}
		s.prior = canvas.changes
	}
	s.ready, s.at = true, ms
	return
}

// ComponentStats counts actual work on a prepared frame. A parent may
// move a stationary child without evaluating that child's channels again.
type ComponentStats struct {
	Entities, Local, World, Projected, Geometry, Styles int
}

// Only the numeric projection is retained. In particular no borrowed
// frame slot, mutable renderer state or transition surface is captured.
type poseProjection struct {
	transform [8]float32
	quad      [4][2]float32
	box       [4]float32
	ready     bool
}

func (q *poseProgram) updateComponents(ms float64, canvas *canvasPose, viewChanged bool) ComponentStats {
	s := &q.schedule
	first, advance := s.seek(ms, canvas)
	stats := ComponentStats{Entities: len(q.items)}
	for _, i := range q.order {
		a := &s.slots[i]
		w := &q.world[i]
		it := &q.items[i]
		local := first || a.crossed || advance && a.active > 0
		a.crossed = false
		parentChanged := it.parent >= 0 && q.world[it.parent].propagate
		w.restyle, w.reshape = false, false
		w.propagate = false
		w.steady = true
		if viewChanged && !it.fixed {
			w.projection.ready, w.steady = false, false
		}
		if local {
			stats.Local++
			v, text, colors, t, ink := it.at(ms, canvas, i)
			if first || w.colors != colors || w.colorTime != t || w.paint.background != ink.background {
				w.restyle = true
				w.styleReady, w.steady = false, false
			}
			if first || w.w != v.w || w.h != v.h || w.paint.path != ink.path || w.paint.fraction != ink.fraction {
				w.reshape = true
				w.geometryReady, w.steady = false, false
			}
			if first || w.w != v.w || w.h != v.h {
				w.projection.ready = false
			}
			if w.text != text {
				w.steady = false
			}
			local = first || v != w.local
			w.local, w.text, w.colors, w.colorTime, w.paint = v, text, colors, t, ink
			w.w, w.h = v.w, v.h
		}
		if local || parentChanged {
			stats.World++
			m := poseMatrix{a: 1, d: 1, scaleZ: 1, alpha: 1}
			if it.parent >= 0 {
				m = q.world[it.parent].poseMatrix
			}
			m = it.transform(m, w.local)
			if first || m != w.poseMatrix {
				// Alpha propagates through groups but has no effect on corners.
				prev := w.poseMatrix
				prev.alpha = m.alpha
				if first || m != prev {
					w.projection.ready = false
				}
				w.poseMatrix, w.propagate, w.steady = m, true, false
			}
		}
		if !w.steady {
			w.node = nil
		}
	}
	return stats
}
