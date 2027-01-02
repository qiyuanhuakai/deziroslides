package webplayer

import (
	"encoding/binary"
	"math"

	"github.com/qiyuanhuakai/deziroslides/internal/engine"
)

// Batch addresses an interleaved float32 drawing buffer. Both WebGL and
// Canvas read exactly these commands. No per-particle JSON or callbacks.
type Batch struct {
	Offset int     `json:"offset"`
	Count  int     `json:"count"`
	Blur   float32 `json:"blur"`
}

// AppendBuffers writes particles first so their offsets, including those in
// child views, are identical in full and incremental snapshots. Call once.
func (p *Packet) AppendBuffers(dst []byte) []byte {
	if p.Sheet != nil {
		p.Sheet.packPalette()
		if len(dst) == 0 {
			return p.Sheet.data
		}
		return append(dst, p.Sheet.data...)
	}
	return p.appendEdits(p.appendParticles(dst))
}

func (p *Packet) appendEdits(dst []byte) []byte {
	if p.Patch != nil {
		dst = p.Patch.write(dst)
	}
	for i := range p.Panes {
		if child := p.Panes[i].Packet; child != nil {
			dst = child.appendEdits(dst)
		}
	}
	return dst
}

func (p *Packet) appendParticles(dst []byte) []byte {
	if p.effects != nil {
		start := len(dst)
		count, blur := p.effects.Particles(engine.ParticleBudget, func(s engine.Spark) {
			for _, v := range [...]float32{s.X, s.Y, s.U, s.V, s.Diameter, s.R, s.G, s.B, s.A} {
				dst = binary.LittleEndian.AppendUint32(dst, math.Float32bits(v))
			}
		})
		if count > 0 {
			p.Particles = &Batch{start, count, blur}
		}
	}
	for i := range p.Panes {
		if child := p.Panes[i].Packet; child != nil {
			dst = child.appendParticles(dst)
		}
	}
	return dst
}
