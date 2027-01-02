package stage

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// NewCanvasEvaluator accepts an immutable local authoring plan. Edit mode
// also needs the unprojected parent bases and origins, even for transparent
// elements and groups that do not contribute pixels of their own.
func NewCanvasEvaluator(p *store.Plan) (*Evaluator, error) {
	if p.Book != nil || len(p.Stops) != 0 {
		return NewEvaluator(p)
	}
	e, err := NewPlaybackEvaluator(p)
	if err == nil && e.live != nil {
		e.live.author = true
	}
	return e, err
}
