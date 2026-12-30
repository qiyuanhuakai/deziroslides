package stage

import (
	"context"

	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Arrange supplies the same proposed coordinates to the editor and MCP.
func Arrange(ctx context.Context, req store.O) ([]store.O, error) {
	return engine.Arrange(ctx, req)
}

// AuthorMotion creates edits using playback's own curves, times and paths.
func AuthorMotion(action string, req store.O) (store.O, error) {
	return engine.AuthorMotion(action, req)
}
