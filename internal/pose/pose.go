// Package pose samples independent object animation for the desktop, editor
// and WebAssembly player. It owns the prepared numeric channels and hierarchy,
// not a window, renderer or JavaScript bridge. Unsupported scenes fall back
// to engine.Deck on both hosts.
package pose

import (
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type ShapeGeometry = engine.ShapeGeometry

// Node is a resolved object. Input is the immutable element from which an adapter binds static content.
// Slot addresses the object even when it is invisible or changes draw order.
type Node struct {
	Input                                          store.O
	Slot                                           int
	StableFace, Borrowed                           bool
	ID, Source, Type, Kind, Shape, Role, Name, Alt string
	Master, AutoFit, TimeFields, Back              bool
	Text                                           string
	Parents                                        []string
	Motion                                         []store.O
	Appearance, Style                              store.O
	Geometry                                       *ShapeGeometry
	Width, Height, Alpha                           float32
	Z                                              int64
	Transform                                      [8]float32
	Quad                                           [4][2]float32
	Box                                            [4]float32
}

type Frame struct {
	Scene, Background  string
	Step               int
	Width, Height      float32
	Time               float64
	Camera             bool
	CameraState, Edits store.O
	Events             []store.O
	DragSpace          map[string][4]float64
	GroupPivots        map[string][2]float32
	Nodes              []*Node
	Components         ComponentStats
}

// A buffer belongs to one display slot. Nodes marked Borrowed remain
// valid until that slot is resubmitted. Other nodes are immutable.
type Buffer struct {
	program *Program
	content []frameContent
	nodes   []Node
	actions []store.O
	list    []*Node
}
type frameContent struct {
	style, appearance store.O
	vertices          *engine.VertexBuffer
}

func (b *Buffer) bind(q *Program) {
	if b == nil || b.program == q {
		return
	}
	n := len(q.items)
	*b = Buffer{program: q, content: make([]frameContent, n), nodes: make([]Node, n), actions: make([]store.O, n), list: make([]*Node, n)}
}

type Freeze func(store.O) (store.O, error)

// Effect returns the immutable brush specification, without a clock or a sampled path.
func (q *Program) Effect(i int) store.O {
	if c := q.items[i].effect; c != nil {
		return c.spec
	}
	return nil
}
func (q *Program) Len() int         { return len(q.items) }
func (q *Program) Base(i int) *Node { return &q.items[i].base }
func (q *Program) Step() int        { return q.template.Step }
func (q *Program) Scene() string    { return q.template.Scene }
func (q *Program) HasCamera() bool  { return len(q.camera) != 0 }
func (q *Program) HasEvents() bool  { return len(q.entryEvents) > 0 || len(q.template.Events) > 0 }
