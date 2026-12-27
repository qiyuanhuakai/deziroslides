package stage

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"maps"
)

// EditFrame only accompanies an explicit clock sample in an authoring
// session. Identity is relative to the immutable plan, never a previous
// draw. A jump therefore cannot inherit fields from a superseded sample.
type EditFrame struct {
	Camera store.O             `json:"camera"`
	Order  []string            `json:"order"`
	Fields map[string]store.O  `json:"fields"`
	Unset  map[string][]string `json:"unset"`
}

func (f *EditFrame) State(base store.State) store.State {
	if f == nil {
		return base
	}
	out := store.State{Camera: f.Camera, Elements: make(map[string]store.O, len(f.Order)), Order: f.Order}
	for _, id := range f.Order {
		o := base.Elements[id]
		if p := f.Fields[id]; o == nil {
			o = p
		} else if len(p) != 0 || len(f.Unset[id]) != 0 {
			o = maps.Clone(o)
			maps.Copy(o, p)
			for _, k := range f.Unset[id] {
				delete(o, k)
			}
		}
		if o != nil {
			out.Elements[id] = o
		}
	}
	return out
}
