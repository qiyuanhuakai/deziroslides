package stage

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/jsruntime"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

// The catalog is local to a bound plan. Indexes never leave the private
// wire format. Drafts and generated actions can still send complete motion.
type cueSeries struct {
	Ordered bool   `json:"ordered,omitempty"`
	Key     string `json:"key"`
	Fields  string `json:"fields"`
	Index   int    `json:"index"`
}
type cueAddress struct {
	Series []cueSeries `json:"series,omitempty"`
	Scenes []string    `json:"scenes,omitempty"`
	Steps  []int       `json:"steps"`
	Action int         `json:"action"`
}
type motionCatalog struct {
	numbers   []jsruntime.NumberList
	addresses []cueAddress
	specs     []store.O
	paths     map[string]*motionPoints
	geometry  map[uint64][][]ui.Point
}

// Keep the original JSON as well as renderer coordinates. A generic consumer
// can read all point fields at full precision, without mutating later frames.
type motionPoints struct {
	raw    string
	path   *trajectory.Path
	coords []ui.Point
	digest uint64
}

func (p *motionPoints) MarshalJSON() ([]byte, error) {
	if p.path != nil {
		return p.path.MarshalJSON()
	}
	return []byte(p.raw), nil
}
func (p *motionPoints) JSONList() []any {
	if p.path != nil {
		return p.path.JSONList()
	}
	var list []any
	_ = json.Unmarshal([]byte(p.raw), &list)
	return list
}
func pointCount(v any) int {
	if pts, ok := v.(*motionPoints); ok {
		return len(pts.coords)
	}
	return len(store.List(v))
}

// The caller owns an isolated wire plan from withoutResources.
func indexMotion(root *store.Plan) (*motionCatalog, error) {
	seen := map[*trajectory.Path]int{}
	catalog := &motionCatalog{paths: make(map[string]*motionPoints), geometry: make(map[uint64][][]ui.Point)}
	var visit func(*store.Plan, []string) error
	visit = func(plan *store.Plan, scenes []string) error {
		var walk func([]store.Step, []int) error
		walk = func(steps []store.Step, prefix []int) error {
			for i := range steps {
				step := &steps[i]
				if len(step.Motion) == 0 && len(step.Span) == 0 {
					continue
				}
				at := append(slices.Clone(prefix), i)
				for j, track := range step.Motion {
					spec, err := catalog.freeze(track.Spec)
					if err != nil {
						return err
					}
					addr := cueAddress{Scenes: scenes, Steps: at, Action: j}
					for _, key := range []string{"path", "controlPoints"} {
						path, ok := track.Spec[key].(*trajectory.Path)
						if !ok || path.Len() == 0 {
							continue
						}
						if len(addr.Series) == 0 {
							step.Motion[j].Spec = maps.Clone(track.Spec)
						}
						delete(step.Motion[j].Spec, key)
						idx, ok := seen[path]
						if !ok {
							idx = len(catalog.numbers)
							seen[path] = idx
							catalog.numbers = append(catalog.numbers, path)
						}
						ordered := key == "path" && track.Spec["kind"] == "path" && (path.Fields() == "txy" || path.Fields() == "txyz") && path.InvalidTimeIndex() < 0
						addr.Series = append(addr.Series, cueSeries{Key: key, Fields: path.Fields(), Index: idx, Ordered: ordered})
					}
					catalog.addresses = append(catalog.addresses, addr)
					catalog.specs = append(catalog.specs, spec)
				}
				if len(step.Span) > 0 {
					if err := walk(step.Span, at); err != nil {
						return err
					}
				}
			}
			return nil
		}
		if err := walk(plan.Steps, nil); err != nil {
			return err
		}
		nested := store.Obj(store.Obj(plan.Doc["meta"])["x-subplans"])
		for _, id := range slices.Sorted(maps.Keys(nested)) {
			if sub, ok := nested[id].(*store.Plan); ok {
				if err := visit(sub, append(slices.Clone(scenes), id)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := visit(root, nil); err != nil {
		return nil, err
	}
	catalog.paths = nil
	catalog.geometry = nil
	return catalog, nil
}

// Native geometry is immutable even when the timing or depth of two
// tracks differs. Verify the coordinates before sharing a digest hit.
func (c *motionCatalog) coordinates(q []ui.Point) *motionPoints {
	digest := traceDigest(q)
	for _, candidate := range c.geometry[digest] {
		if slices.Equal(candidate, q) {
			return &motionPoints{coords: candidate, digest: digest}
		}
	}
	c.geometry[digest] = append(c.geometry[digest], q)
	return &motionPoints{coords: q, digest: digest}
}

func (c *motionCatalog) freeze(source store.O) (store.O, error) {
	if source == nil {
		return nil, errors.New("FRAME_MOTION")
	}
	plain := maps.Clone(source)
	paths := map[string]*motionPoints{}
	for _, key := range []string{"controlPoints", "path"} {
		if path, ok := source[key].(*trajectory.Path); ok && path.Len() >= 2 {
			x := strings.IndexByte(path.Fields(), 'x')
			y := strings.IndexByte(path.Fields(), 'y')
			points := make([]ui.Point, path.Len())
			for i := range points {
				points[i] = ui.Point{X: float32(path.At(i, x)), Y: float32(path.At(i, y))}
			}
			v := c.coordinates(points)
			v.path = path
			paths[key] = v
			delete(plain, key)
			continue
		}
		pts := store.List(source[key])
		if len(pts) < 2 {
			continue
		}
		b, err := json.Marshal(pts)
		if err != nil {
			return nil, err
		}
		v := c.paths[string(b)]
		if v == nil {
			var coordinates []struct{ X, Y float64 }
			// Mixed or non-XY payloads remain ordinary JSON.
			if err := json.Unmarshal(b, &coordinates); err != nil {
				continue
			}
			q := make([]ui.Point, len(coordinates))
			for i, xy := range coordinates {
				q[i] = ui.Point{X: float32(xy.X), Y: float32(xy.Y)}
			}
			v = c.coordinates(q)
			v.raw = string(b)
			c.paths[v.raw] = v
		}
		paths[key] = v
		delete(plain, key)
	}
	// Use the same numeric types as JSON decoded from the evaluator.
	data, err := json.Marshal(plain)
	if err != nil {
		return nil, err
	}
	var snapshot store.O
	if err = json.Unmarshal(data, &snapshot); err != nil {
		return nil, err
	}
	for k, v := range paths {
		snapshot[k] = v
	}
	return snapshot, nil
}

func (e *Evaluator) restoreMotion(f *Frame) error {
	for _, n := range f.Nodes {
		if n == nil {
			return errors.New("FRAME_NODE")
		}
		if n.MotionCues == nil {
			continue
		}
		n.Motion = make([]store.O, len(n.MotionCues))
		for i, row := range n.MotionCues {
			id := int(row[0])
			if id < 1 || id > len(e.cues) || row[0] != float64(id) || row[5] != -1 && row[5] != 0 && row[5] != 1 {
				return errors.New("FRAME_MOTION_REFERENCE")
			}
			action := store.Copy(e.cues[id-1])
			action["r"], action["raw"], action["t"], action["duration"] = row[1], row[2], row[3], row[4]
			action["future"], action["active"], action["past"] = row[5] < 0, row[5] == 0, row[5] > 0
			n.Motion[i] = action
		}
		n.MotionCues = nil
	}
	for _, pane := range f.Panes {
		if pane != nil && pane.Frame != nil {
			if err := e.restoreMotion(pane.Frame); err != nil {
				return err
			}
		}
	}
	return nil
}
