package dzs

import "github.com/qiyuanhuakai/deziroslides/internal/trajectory"

// Only scene.steps[].motion[] can contain compact paths. Do not reinterpret
// a "path" property in extensions, datasets, presets or other user content.
type recordField byte

const (
	ordinary recordField = iota
	sceneField
	stepList
	stepField
	actionList
	actionField
	pointList
)

func (at recordField) field(k string) recordField {
	switch at {
	case sceneField:
		if k == "steps" {
			return stepList
		}
	case stepField:
		if k == "motion" {
			return actionList
		}
	case actionField:
		if k == "path" || k == "lookPath" || k == "controlPoints" {
			return pointList
		}
	}
	return ordinary
}

// Probe the canonical small, sorted maps written by our encoder. Reserve
// the same nodes (map plus keys and values) and nesting as value. On any
// mismatch leave the decoder untouched, including its resource limits, so
// mixed paths and corrupt input receive the exact ordinary diagnostics.
func (d *decoder) curve(count, depth int) *trajectory.Path {
	if len(d.b) == 0 || d.b[0] < 0x82 || d.b[0] > 0x86 || depth+2 > d.depth || count < 16 || count > 2048 {
		return nil
	}
	marker := d.b[0]
	width := int(marker & 15)
	nodes := count * (1 + 2*width)
	if nodes > d.nodes || count*(1+3*width) > len(d.b) {
		return nil
	}
	probe := *d
	path := trajectory.Read(count, width, func(_, j int) (byte, float64, bool) {
		if j == 0 {
			if len(probe.b) == 0 || probe.b[0] != marker {
				return 0, 0, false
			}
			probe.b = probe.b[1:]
		}
		if len(probe.b) < 3 || probe.b[0] != 0xa1 {
			return 0, 0, false
		}
		key, c := probe.b[1], probe.b[2]
		probe.b = probe.b[3:]
		switch {
		case c < 0x80:
			return key, float64(c), true
		case c >= 0xe0:
			return key, float64(int8(c)), true
		case c >= 0xca && c <= 0xd3:
			v, err := probe.number(c)
			return key, v, err == nil
		}
		return 0, 0, false
	})
	if path != nil {
		d.nodes -= nodes
		d.b = probe.b
	}
	return path
}
