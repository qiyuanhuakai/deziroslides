package stage

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/MoeForge/moejs"
	"github.com/qiyuanhuakai/deziroslides/internal/jsruntime"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

//go:embed layout.js
var layoutSource string
var graphLayout = jsruntime.Bundle("layout", layoutSource)

// Arrange routes already validated graphs through the same engine for the
// editor and an unattended agent. Each evaluation gets its own graph and VM.
func suggest(ctx context.Context, req store.O) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	vm, err := graphLayout.Bind(nil)
	if err != nil {
		return nil, err
	}
	output, err := vm.Call(moejs.String(string(data)))
	if err != nil {
		return nil, fmt.Errorf("LAYOUT_UNAVAILABLE: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return output, nil
}

func Arrange(ctx context.Context, req store.O) ([]store.O, error) {
	output, err := suggest(ctx, req)
	if err != nil {
		return nil, err
	}
	var positions []store.O
	if err = json.Unmarshal(output, &positions); err != nil {
		return nil, err
	}
	for _, xy := range positions {
		if xy["x"] == nil || xy["y"] == nil {
			return nil, fmt.Errorf("LAYOUT_UNAVAILABLE")
		}
	}
	return positions, nil
}

// AuthorMotion shares selection rules, stagger grouping and transition
// matching with the plan compiler. No document-supplied script is executed.
func AuthorMotion(action string, req store.O) (store.O, error) {
	args := store.With(req, store.O{"author": action})
	output, err := suggest(context.Background(), args)
	if err != nil {
		return nil, err
	}
	var response store.O
	if err = json.Unmarshal(output, &response); err != nil {
		return nil, err
	}
	return response, nil
}
