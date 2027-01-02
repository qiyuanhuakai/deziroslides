package webplayer

import "github.com/qiyuanhuakai/deziroslides/internal/pose"

// A small value snapshot. Never keep a pointer into the pose program's
// transient slots. Only placement is borrowed, not DOM content or style.
type domPose struct {
	slot, z int
	alpha   float32
	matrix  [8]float32
	box     [4]float32
	corners [4][2]float32
}

func (s *Session) newSequence() uint32 {
	s.sequence++
	if s.sequence == 0 {
		s.sequence++
	}
	return s.sequence
}
func (s *Session) domPatch(b *sheetProgram, r Request, p *Packet, nodes []*pose.Node) {
	reuse := r.Stream && r.Sheet == b.id && r.Base != 0 && r.Base == b.base && r.Base == s.sequence && len(b.dom) == len(b.order) && len(b.dom) > 0
	if reuse {
		for i, z := range b.order {
			if nodes[z].Slot != b.dom[i].slot {
				reuse = false
				break
			}
		}
	}
	b.base = 0
	if r.Stream {
		p.Sequence = s.newSequence()
		b.base = p.Sequence
		if !reuse {
			if cap(b.dom) < len(b.order) {
				b.dom = make([]domPose, len(b.order))
			} else {
				b.dom = b.dom[:len(b.order)]
			}
		} else {
			p.Patch = &Patch{Slots: []int{}}
		}
	}
	for i, z := range b.order {
		n := nodes[z]
		if !r.Stream {
			p.addDOM(n, z)
			continue
		}
		old := b.dom[i]
		now := domPose{n.Slot, z, n.Alpha, n.Transform, n.Box, n.Quad}
		b.dom[i] = now
		if !reuse || !n.StableFace {
			p.addDOM(n, z)
			if reuse {
				p.Patch.Slots = append(p.Patch.Slots, i)
			}
			continue
		}
		if now == old {
			continue
		}
		a := p.Patch.Values
		if now.z != old.z {
			a = append(a, zOrder, float64(i), float64(z))
		}
		if now.matrix != old.matrix || now.corners != old.corners || now.box != old.box {
			a = append(a, poseDelta, float64(i), float64(n.Alpha))
			for _, v := range n.Transform {
				a = append(a, float64(v))
			}
			for _, v := range n.Box {
				a = append(a, float64(v))
			}
			for _, v := range n.Quad {
				a = append(a, float64(v[0]), float64(v[1]))
			}
		} else if now.alpha != old.alpha {
			a = append(a, fade, float64(i), float64(n.Alpha))
		}
		p.Patch.Values = a
	}
}
