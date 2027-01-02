package compose

import (
	"context"
	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/luaauthor"
)

// SamplePlan projects an already baked snapshot through the same editable
// scene adapter as a normal insertion. Only for inspecting sample outputs:
// it does not register an installed package or retain a generator.
func SamplePlan(ctx context.Context, model core.Snapshot) (*store.Plan, error) {
	h, err := NewDocument("sample")
	if err != nil {
		return nil, err
	}
	x := newBuilder(ctx, h, "sample", Options{}, nil, Binding{ID: "sample", Kind: "package", API: luaauthor.API})
	if err = x.materialize(Instance{ID: "sample", Scale: 1}, model, ""); err != nil {
		return nil, err
	}
	c := &Candidate{Head: h}
	if err = x.finish(c, luaauthor.Scene{ID: "sample", Title: "Sample", Background: model.Background}, true, 0); err != nil {
		return nil, err
	}
	for _, raw := range c.Commands {
		cmd := store.Obj(raw)
		if cmd["type"] == "set_scene" {
			delete(store.Obj(cmd["patch"]), Bindings)
		}
	}
	author, err := c.Preview(store.Task{})
	if err != nil {
		return nil, err
	}
	return author.Playback(false)
}
