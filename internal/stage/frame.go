// Package stage evaluates versioned display lists without a browser, and
// adapts them for MyGo. No document data is ever executed as a program.
package stage

import (
	_ "embed"
	"encoding/json"
	"errors"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/jsruntime"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

const Version = 1

// Pane describes one clipped comparison view in parent slide coordinates.
// Pose is the translation and uniform scale of its child scene. Paint and
// interaction use identical geometry, including during interpolated layouts.
type Pane struct {
	ID          string      `json:"id"`
	SceneID     string      `json:"sceneId"`
	Title       string      `json:"title"`
	Caption     string      `json:"caption"`
	Description string      `json:"description"`
	Accent      string      `json:"accent"`
	Box         [4]float32  `json:"box"`
	Clip        [4]float32  `json:"clip"`
	Pose        [3]float32  `json:"pose"`
	Head        float32     `json:"head"`
	FontSize    float32     `json:"fontSize"`
	Opacity     float32     `json:"opacity"`
	Priority    float32     `json:"priority"`
	Summary     float32     `json:"summary"`
	Missing     bool        `json:"missing"`
	Roles       [][2]string `json:"roles,omitempty"`
	Frame       *Frame      `json:"frame,omitempty"`
}

type Comparison struct {
	ID        string  `json:"id"`
	Reference string  `json:"reference"`
	Fraction  float32 `json:"fraction"`
}
type Node struct {
	Equation      *Equation      `json:"-"`
	EditingSource bool           `json:"-"`
	Geometry      *ShapeGeometry `json:"geometry,omitempty"`
	Route         [][2]float32   `json:"route,omitempty"`
	ArrowStart    *float32       `json:"arrowStart,omitempty"`
	ChartEdit     *ChartScene    `json:"-"`
	EditLabel     *LabelPart     `json:"-"`
	// EditText is a live, private replacement for exactly one label.
	// Only an editor frame can supply it.
	EditText       *Node  `json:"-"`
	EditKey        string `json:"-"`
	draftLayout    *draftLayout
	Comparison     *Comparison   `json:"comparison,omitempty"`
	ComparisonOnly bool          `json:"comparisonOnly,omitempty"`
	Plane          string        `json:"plane,omitempty"`
	ScreenFixed    bool          `json:"screenFixed,omitempty"`
	ContinuityID   string        `json:"continuityId,omitempty"`
	Master         bool          `json:"master,omitempty"`
	AutoFit        bool          `json:"autoFit,omitempty"`
	Type           string        `json:"type,omitempty"`
	Role           string        `json:"role,omitempty"`
	Data           store.O       `json:"data,omitempty"`
	Dataset        store.O       `json:"dataset,omitempty"`
	ChartColors    []string      `json:"chartColors,omitempty"`
	Plot           *DataPlot     `json:"plot,omitempty"`
	Chart          string        `json:"chart,omitempty"`
	TimeFields     bool          `json:"timeFields,omitempty"`
	SourceText     string        `json:"sourceText,omitempty"`
	Caption        string        `json:"caption,omitempty"`
	Language       string        `json:"language,omitempty"`
	CodeLines      any           `json:"codeLines,omitempty"`
	CropRect       store.O       `json:"cropRect,omitempty"`
	Appearance     store.O       `json:"appearance,omitempty"`
	Motion         []store.O     `json:"motion,omitempty"`
	MotionCues     [][6]float64  `json:"motionCues,omitempty"`
	Spawn          store.O       `json:"spawn,omitempty"`
	Blur           float32       `json:"blur,omitempty"`
	Parents        []string      `json:"parents,omitempty"`
	Name           string        `json:"name,omitempty"`
	Alt            string        `json:"alt,omitempty"`
	From           string        `json:"from,omitempty"`
	To             string        `json:"to,omitempty"`
	Anchor         store.O       `json:"anchor,omitempty"`
	Mask           string        `json:"mask,omitempty"`
	Crop           bool          `json:"crop,omitempty"`
	ID             string        `json:"id"`
	Source         string        `json:"source"`
	Kind           string        `json:"kind"`
	Z              int64         `json:"z"`
	Alpha          float32       `json:"alpha"`
	Box            [4]float32    `json:"box"`
	Transform      [8]float32    `json:"transform,omitempty"`
	Quad           [4][2]float32 `json:"quad,omitempty"`
	Width          float32       `json:"width,omitempty"`
	Height         float32       `json:"height,omitempty"`
	Path           [7]float32    `json:"path,omitempty"`
	Arrow          bool          `json:"arrow,omitempty"`
	Draw           float32       `json:"draw,omitempty"`
	Shape          string        `json:"shape,omitempty"`
	Text           string        `json:"text,omitempty"`
	Asset          string        `json:"asset,omitempty"`
	Fit            string        `json:"fit,omitempty"`
	Style          store.O       `json:"style,omitempty"`
	Back           bool          `json:"back,omitempty"`
	Layer          string        `json:"layer,omitempty"`
}
type Frame struct {
	Composites    []store.O             `json:"composites,omitempty"`
	EditFrame     *EditFrame            `json:"editFrame,omitempty"`
	TimelineProbe map[string]store.O    `json:"timelineProbe,omitempty"`
	Shapes        []*ShapeGeometry      `json:"shapes,omitempty"`
	ChartDraft    *ChartScene           `json:"chartDraft,omitempty"`
	Matches       []store.O             `json:"matches,omitempty"`
	Placement     store.O               `json:"placement,omitempty"`
	DragSpace     map[string][4]float64 `json:"dragSpace,omitempty"`
	GroupPivots   map[string][2]float32 `json:"groupPivots,omitempty"`
	Edits         store.O               `json:"edits,omitempty"`
	Panes         []*Pane               `json:"panes,omitempty"`
	Mode          string                `json:"frameMode,omitempty"`
	Events        []store.O             `json:"events,omitempty"`
	Controls      []store.O             `json:"controls,omitempty"`
	Highlights    []store.O             `json:"highlights,omitempty"`
	CameraState   store.O               `json:"cameraState,omitempty"`
	Misses        [][2]string           `json:"misses,omitempty"`
	Preview       store.O               `json:"preview,omitempty"`
	Camera        bool                  `json:"camera,omitempty"`
	Version       int                   `json:"version"`
	Scene         string                `json:"scene"`
	Step          int                   `json:"step"`
	Time          float64               `json:"time"`
	Width         float32               `json:"width"`
	Height        float32               `json:"height"`
	Background    string                `json:"background"`
	Nodes         []*Node               `json:"nodes"`
	Issues        []string              `json:"issues,omitempty"`
}

// Delta is relative to the last acknowledged frame, not the last sample.
// New and changed nodes replace the entire old node. Order is stable at equal
// depth, including when a wire or master layer is added or removed.
type Delta struct {
	Frame
	receipt  *streamReceipt
	Sequence uint64   `json:"sequence"`
	Base     uint64   `json:"base"`
	Order    []string `json:"order"`
	View     struct {
		Zoom   float32    `json:"zoom"`
		Center [2]float32 `json:"center"`
	} `json:"view"`
}

func (d *Delta) Resolve(last *Delta) error {
	if d.Version != Version || d.Width < 1 || d.Height < 1 || d.Width > 1e5 || d.Height > 1e5 || d.Sequence == 0 || d.Sequence <= d.Base || d.Base != 0 && (last == nil || last.Sequence != d.Base) {
		return errors.New("FRAME_VERSION")
	}
	entries := map[string]*Node{}
	if d.Base != 0 {
		for _, p := range last.Nodes {
			if p == nil || p.ID == "" {
				return errors.New("FRAME_REFERENCE")
			}
			entries[p.ID] = p
		}
		if d.Order == nil {
			d.Order = last.Order
		}
	}
	for _, p := range d.Nodes {
		if p == nil || p.ID == "" || p.Width > 1e6 || p.Height > 1e6 || p.Width < 0 || p.Height < 0 {
			return errors.New("FRAME_NODE")
		}
		entries[p.ID] = p
	}
	if d.Order == nil {
		return errors.New("FRAME_ORDER")
	}
	ordered := make([]*Node, 0, len(d.Order))
	for _, id := range d.Order {
		op := entries[id]
		if op == nil {
			return errors.New("FRAME_REFERENCE")
		}
		ordered = append(ordered, op)
		delete(entries, id)
	}
	d.Nodes = ordered
	return nil
}

//go:embed frame.js
var bundle string
var program = jsruntime.Bundle("frame.js", bundle)

type Evaluator struct {
	// Profile enables the stage-by-stage clock inside the evaluator.
	Profile      bool
	revision     *streamRevision
	sequence     uint64
	acknowledged uint64
	latest       SampleStats
	eval         *jsruntime.Instance
	cues         []store.O
	count        int
	live         *playbackPlan
}

// NewEvaluator binds the same scene data Deck consumes on the Web. Asset
// bytes reside only in the target's resource table. No timers or host APIs.
func NewEvaluator(p *store.Plan) (*Evaluator, error) {
	plan := withoutResources(p)
	catalog, err := indexMotion(plan)
	if err != nil {
		return nil, err
	}
	spec, err := json.Marshal(store.O{"version": Version, "plan": plan, "cueIndex": catalog.addresses})
	if err != nil {
		return nil, err
	}
	run, err := program.BindNumbers(spec, catalog.numbers)
	if err != nil {
		return nil, err
	}
	return &Evaluator{revision: new(streamRevision), eval: run, count: len(p.Steps), cues: catalog.specs}, nil
}

// The wire catalog replaces packed paths in this private copy. Share all
// non-motion data and copy a spec only when a field actually moves out.
func wireSteps(source []store.Step) []store.Step {
	steps := slices.Clone(source)
	for i := range steps {
		s := &steps[i]
		s.Motion = slices.Clone(s.Motion)
		if len(s.Span) > 0 {
			s.Span = wireSteps(s.Span)
		}
	}
	return steps
}

func withoutResources(p *store.Plan) *store.Plan {
	clone := *p
	clone.Steps = wireSteps(p.Steps)
	m := store.O{}
	for k, v := range store.Obj(p.Doc["meta"]) {
		if k == "x-assets" {
			continue
		}
		if k == "x-subplans" {
			sub := store.O{}
			for id, q := range store.Obj(v) {
				if local, ok := q.(*store.Plan); ok {
					sub[id] = withoutResources(local)
				}
			}
			v = sub
		}
		m[k] = v
	}
	// Compiled tracks and motion specs already live in Plan.Steps. Sending
	// the editor's source operations as well doubles dense trajectory data
	// in the VM. The evaluator reads only the step descriptors here.
	steps := store.List(p.Doc["steps"])
	defs := make([]any, len(steps))
	for i, v := range steps {
		step := store.Obj(v)
		row := store.O{}
		for _, k := range []string{"id", "title", "note", "advanceMs"} {
			if value, ok := step[k]; ok {
				row[k] = value
			}
		}
		defs[i] = row
	}
	clone.Doc = store.O{"meta": m, "steps": defs}
	return &clone
}

// Sample is random-access. Each evaluator belongs to one goroutine.
func (e *Evaluator) Sample(index int, ms float64, options store.O) (*Frame, error) {
	d, err := e.sample(index, ms, options, 0, nil, nil)
	if err != nil {
		return nil, err
	}
	return &d.Frame, nil
}
func (f *Frame) ByID(id string) *Node {
	i := slices.IndexFunc(f.Nodes, func(n *Node) bool { return n.ID == id })
	if i < 0 {
		return nil
	}
	return f.Nodes[i]
}
