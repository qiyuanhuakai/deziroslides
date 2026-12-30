package stage

import (
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

// Point paths are shared by source identity. The Go evaluator keeps its
// original packed trajectories. Only the drawing adapter needs ui.Point.
type motionCatalog struct {
	paths    map[string]*motionPoints
	geometry map[uint64][][]ui.Point
}

// Keep the original JSON as well as renderer coordinates. A generic consumer
// can read all point fields at full precision, without mutating later frames.
type motionPoints struct {
	particlePaths [2]*engine.Path
	raw           string
	path          *trajectory.Path
	coords        []ui.Point
	digest        uint64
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

func indexMotion(root *store.Plan) (map[reflect.Value]store.O, error) {
	c := motionCatalog{paths: map[string]*motionPoints{}, geometry: map[uint64][][]ui.Point{}}
	out := map[reflect.Value]store.O{}
	var walk func([]store.Step) error
	walk = func(steps []store.Step) error {
		for _, step := range steps {
			for _, track := range step.Motion {
				source := track.Spec
				if source == nil {
					return errors.New("FRAME_MOTION")
				}
				if source["path"] == nil && source["controlPoints"] == nil {
					continue
				}
				id := reflect.ValueOf(source)
				if out[id] != nil {
					continue
				}
				spec, err := c.freeze(source)
				if err != nil {
					return err
				}
				out[id] = spec
			}
			if len(step.Span) > 0 {
				if err := walk(step.Span); err != nil {
					return err
				}
			}
		}
		return nil
	}
	seen := map[*store.Plan]bool{}
	var visit func(*store.Plan) error
	visit = func(plan *store.Plan) error {
		if plan == nil || seen[plan] {
			return nil
		}
		seen[plan] = true
		if err := walk(plan.Steps); err != nil {
			return err
		}
		for _, v := range store.Obj(store.Obj(plan.Doc["meta"])["x-subplans"]) {
			if sub, ok := v.(*store.Plan); ok {
				if err := visit(sub); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return out, visit(root)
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

func pathSlot(curve any) int {
	if curve == nil || curve == "" || curve == "bezier" {
		return 0
	}
	return 1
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
	snapshot := engine.Options(plain)
	for k, v := range paths {
		if k == "path" && source["kind"] == "particles" {
			slot := pathSlot(source["curve"])
			if v.particlePaths[slot] == nil {
				v.particlePaths[slot] = engine.NewPath(source[k], store.Str(source["curve"]))
			}
		}
		snapshot[k] = v
	}
	return snapshot, nil
}
