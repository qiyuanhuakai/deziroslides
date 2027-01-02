package dzs

import "github.com/qiyuanhuakai/deziroslides/internal/trajectory"

// Visit only action geometry and scene.base.elements[].appearance.geometry.
// A property called "points" or "path" elsewhere is ordinary user data.
type recordField byte

const (
	ordinary recordField = iota
	sceneField
	stepList
	stepField
	actionList
	actionField
	pointList
	shapeKeys
	shapeKey
	vertices
	keyframes
	baseField
	elementList
	elementField
	appearanceField
	geometryField
	staticVertices
)

func (at recordField) field(k string) recordField {
	switch at {
	case sceneField:
		if k == "base" {
			return baseField
		}
		if k == "steps" {
			return stepList
		}
	case stepField:
		if k == "motion" {
			return actionList
		}
	case baseField:
		if k == "elements" {
			return elementList
		}
	case elementField:
		if k == "appearance" {
			return appearanceField
		}
	case appearanceField:
		if k == "geometry" {
			return geometryField
		}
	case geometryField:
		if k == "points" {
			return staticVertices
		}
	case actionField:
		if k == "keys" {
			return keyframes
		}
		if k == "shapeKeys" {
			return shapeKeys
		}
		if k == "path" || k == "lookPath" || k == "controlPoints" {
			return pointList
		}
	case shapeKey:
		if k == "points" {
			return vertices
		}
	}
	return ordinary
}

// Probe the canonical small, sorted maps written by our encoder. Reserve
// the same nodes (map plus keys and values) and nesting as value. On any
// mismatch leave the decoder untouched, including its resource limits, so
// mixed paths and corrupt input receive the exact ordinary diagnostics.
func (d *decoder) coordinates(count, depth int, at recordField) *trajectory.Path {
	if len(d.b) == 0 || d.b[0] < 0x82 || d.b[0] > 0x86 || depth+2 > d.depth || count < 2 || count > 2048 {
		return nil
	}
	marker := d.b[0]
	width := int(marker & 15)
	nodes := count * (1 + 2*width)
	if nodes > d.nodes || count*(1+3*width) > len(d.b) {
		return nil
	}
	probe := *d
	next := func(_, j int) (byte, float64, bool) {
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
	}
	var path *trajectory.Path
	if at == vertices || at == staticVertices {
		if width == 2 {
			path = trajectory.ReadVertices(count, next)
		}
	} else {
		path = trajectory.Read(count, width, next)
	}
	if path != nil {
		d.nodes -= nodes
		d.b = probe.b
	}
	return path
}

func (at recordField) item() recordField {
	switch at {
	case stepList:
		return stepField
	case actionList:
		return actionField
	case shapeKeys:
		return shapeKey
	case elementList:
		return elementField
	}
	return ordinary
}

// Older archives encode each key as an individual map. Feed small maps
// directly into the same validated columns as compact archives. Map keys,
// duplicate checks, values and extension budgets use the normal decoder.
// Commit the cursor only on success; otherwise decode the full JSON tree.
func (d *decoder) keyTrack(count, depth int, at recordField) trajectory.Track {
	if count < 2 || depth+2 > d.depth || count > d.nodes/5 {
		return nil
	}
	probe := *d
	row := make(Object, 4)
	next := func(_ int) map[string]any {
		if len(probe.b) == 0 || probe.b[0] < 0x82 || probe.b[0] > 0x84 {
			return nil
		}
		size := int(probe.b[0] & 15)
		probe.nodes--
		probe.b = probe.b[1:]
		if size > probe.nodes || size > len(probe.b)/2 {
			return nil
		}
		clear(row)
		fields, err := probe.mapFields(row, size, depth+1, at.item())
		if err != nil {
			return nil
		}
		return fields
	}
	if at == shapeKeys {
		if t := trajectory.ReadContours(count, next); t != nil {
			d.nodes, d.b, d.words = probe.nodes, probe.b, probe.words
			return t
		}
	} else if t := trajectory.ReadLinear(count, next); t != nil {
		d.nodes, d.b, d.words = probe.nodes, probe.b, probe.words
		return t
	}
	return nil
}
