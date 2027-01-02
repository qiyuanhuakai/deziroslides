package webplayer

// pathExtent is an optional idle allocation hint, in logical pixels. The
// display checks the actual vertices before every draw. A missed extremum,
// a skipped idle callback or an expired acknowledgment cannot clip a path.
//
// Use the already bound pose sampler. Never bind another step, advance the
// playback clock, hand out its scratch data, or change a DOM delta receipt.
func (s *Session) pathExtent(index int, ack uint32) [2]float32 {
	var extent [2]float32
	b := &s.sheet
	if ack == 0 || ack != b.id || b.program == nil || b.at != index+1 ||
		b.at > len(s.deck.Plan.Steps) || len(b.faces) > 256 {
		return extent
	}
	if b.probed {
		return b.extent
	}
	b.probed = true
	duration := float64(s.deck.Plan.Steps[index].Duration)
	if duration <= 0 {
		return extent
	}
	// A few interior samples suffice. A single plane moves independently
	// of its backing store, so a translation need not reserve the swept area.
	for _, fraction := range [...]float64{.22, .5, .76, .92} {
		f := b.program.Sample(b.at, duration*fraction, nil, &b.scratch)
		if f == nil {
			continue
		}
		l, t, r, bot := f.Width, f.Height, float32(0), float32(0)
		vertices := 0
		for _, n := range f.Nodes {
			if n.Geometry == nil || b.faces[n.Slot].Ink != nil {
				continue
			}
			m := n.Transform
			for _, op := range n.Geometry.Ops {
				if len(op) != 3 {
					continue
				}
				vertices++
				if vertices > 8192 {
					return [2]float32{}
				}
				x, y := m[0]*op[1]+m[2]*op[2]+m[4], m[1]*op[1]+m[3]*op[2]+m[5]
				l, r = min(l, x), max(r, x)
				t, bot = min(t, y), max(bot, y)
			}
		}
		if vertices >= 800 {
			extent[0] = max(extent[0], min(f.Width, r)-max(float32(0), l))
			extent[1] = max(extent[1], min(f.Height, bot)-max(float32(0), t))
		}
	}
	b.extent = extent
	return extent
}
