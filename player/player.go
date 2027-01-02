// Package player is the platform-independent DeziroSlides playback API.
// A Player owns its clock, interaction history and simulation checkpoints.
// Calls on the same Player should be serialized. Frames share immutable
// document data and may be retained across seeks, but must not be modified.
package player

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/engine/vector"
	"github.com/qiyuanhuakai/deziroslides/internal/reactive"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type (
	// Object contains JSON-compatible data, for example an input event.
	Object = engine.Object
	// Frame holds the projected paint list, viewport and nested view panes.
	Frame         = engine.Surface
	Node          = engine.PaintNode
	Pane          = engine.Pane
	Point         = engine.Point
	Spark         = engine.Spark
	VectorProgram = vector.Program
)

// CompileSVG prepares normalized draw layers for an SVG motion. Pass the
// original bytes and a nil target for a trace, or two assets and the action
// (including any explicit pairs) for a morph. Cache the result per asset
// pair. A nil result means the host should use the intact original artwork.
func CompileSVG(source, target []byte, action Object) VectorProgram {
	return vector.Compile(source, target, action)
}

type Player struct {
	controls *engine.Controls
	deck     *engine.Deck
	journey  *engine.Journey
	cursor   Object
}

// Open validates a DZS archive or a self-contained .deziro.json document,
// then builds its public route without presenter notes or edit history.
func Open(data []byte) (*Player, error) { return OpenRoute(data, "") }

// OpenRoute opens a named route. An empty name selects the default route.
func OpenRoute(data []byte, route string) (*Player, error) {
	// DZS resources are lazy. The caller is free to reuse their input buffer.
	if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		data = bytes.Clone(data)
	}
	p, err := store.LoadPlayback(data, dzs.Desktop(), route)
	if err != nil {
		return nil, err
	}
	pl := &Player{controls: engine.NewControls(p), deck: engine.NewDeck(p), journey: engine.NewJourney(p, false)}
	if err = pl.apply(Object{"type": "start", "value": 0.}); err != nil {
		return nil, err
	}
	return pl, nil
}

// PlanJSON serializes the public drawing plan, including embedded resources.
// It is a renderer transport, not an editable document.
func (p *Player) PlanJSON() ([]byte, error) { return json.Marshal(p.deck.Plan) }

// Position describes the current stop on the public route. Position and
// duration are local to the active step, including a focused pane's own clock.
type Position struct {
	Index                  int
	SceneID                string
	Step                   int
	Milliseconds, Duration float64
	Status, Direction      string
}

func (p *Player) Position() Position {
	x := store.Obj(p.cursor["explore"])
	l := store.Obj(x["local"])
	return Position{
		Index: int(store.Num(x["index"], 0)), SceneID: store.Str(l["sceneId"]), Step: int(store.Num(l["step"], 0)),
		Milliseconds: store.Num(p.cursor["positionMs"], 0), Duration: store.Num(p.cursor["durationMs"], 0),
		Status: store.Str(p.cursor["status"]), Direction: store.Str(p.cursor["direction"]),
	}
}

// Steps returns the number of stops after the initial pose.
func (p *Player) Steps() int { return len(p.deck.Plan.Steps) }
func (p *Player) apply(in Object) error {
	out, exit := p.journey.Run(p.cursor, in)
	if exit {
		return ErrEnd
	}
	if code := store.Str(store.Obj(out["explore"])["problem"]); code != "" {
		return errors.New(code)
	}
	p.cursor = out
	if p.controls != nil {
		action := "status"
		if in["type"] != "event" {
			action = "visit"
		}
		p.Control(ControlCommand{Action: action})
	}
	return nil
}

// ErrEnd means that continuing past the final stop would close the show.
var ErrEnd = errors.New("END_OF_SHOW")

// Next and Previous follow the same navigation and reversal rules as the
// presentation controls. Advance moves a playing step to the desired time.
func (p *Player) Next() error     { return p.apply(Object{"type": "next"}) }
func (p *Player) Previous() error { return p.apply(Object{"type": "prev"}) }

// Jump visits a completed stop by its route index. Zero is the initial pose.
func (p *Player) Jump(index int) error {
	return p.apply(Object{"type": "jump", "value": index, "static": true})
}

// Seek moves to a time in the current step and pauses, without changing
// its inputs. Stepping back through a simulation preserves the event log.
func (p *Player) Seek(ms float64) error {
	if !(ms >= 0 && ms <= p.Position().Duration) {
		return errors.New("INVALID_POSITION")
	}
	p.cursor["positionMs"], p.cursor["status"] = ms, "paused"
	if p.controls != nil {
		p.Control(ControlCommand{Action: "seek"})
	}
	return nil
}

// Advance drives the clock with an explicit delta. Stop at a boundary to
// allow the host to paint it before beginning any automatic next step.
func (p *Player) Advance(deltaMs float64) error {
	if !(deltaMs >= 0) || math.IsInf(deltaMs, 0) {
		return errors.New("INVALID_POSITION")
	}
	c := p.Position()
	if c.Status != "playing" {
		return nil
	}
	ms, limit := c.Milliseconds+deltaMs, c.Duration
	if c.Direction == "reverse" {
		ms, limit = c.Milliseconds-deltaMs, 0
	}
	p.cursor["positionMs"] = max(0., min(ms, c.Duration))
	if ms <= 0 && limit == 0 || ms >= c.Duration && limit == c.Duration {
		return p.apply(Object{"type": "settle"})
	}
	return nil
}

// Event dispatches one declarative input, such as a widget, click, undo,
// change of view or return from a temporary scene.
func (p *Player) Event(event Object) error { return p.apply(Object{"type": "event", "event": event}) }

// SetParameter applies the same bounds, quantization, event actions and
// simulation timing as changing a control in the current scene.
func (p *Player) SetParameter(id string, value any) error {
	def := engine.Scene(p.deck.Plan, p.Position().SceneID)
	controls := store.List(def["controls"])
	control := ""
	for _, row := range controls {
		w := store.Obj(row)
		if w["id"] == id {
			control = id
			break
		}
		if control == "" && w["variableId"] == id {
			control = store.Str(w["id"])
		}
	}
	if control == "" {
		return errors.New("DANGLING_CONTROL")
	}
	return p.Event(Object{"type": "widget", "controlId": control, "value": value})
}

// Evaluate projects the current pose, without consulting wall time.
func (p *Player) Evaluate() (*Frame, error) {
	pos := p.Position()
	return p.deck.Render(pos.Index, pos.Milliseconds, Object{"reactionLayer": p.controls.Layer(), "explore": p.cursor["explore"]})
}

// EvaluateWithText projects the current pose with glyph measurements from
// a custom painter. Keys come from Node.Spawn["key"]. Measure the given
// Node.Origin and return centers in the logical coordinates of its pane.
func (p *Player) EvaluateWithText(centers map[string]Point) (*Frame, error) {
	pos := p.Position()
	points := Object{}
	for key, pt := range centers {
		if math.IsNaN(pt[0]) || math.IsNaN(pt[1]) || math.IsInf(pt[0], 0) || math.IsInf(pt[1], 0) {
			return nil, errors.New("INVALID_POINT")
		}
		points[key] = []any{pt[0], pt[1]}
	}
	return p.deck.Render(pos.Index, pos.Milliseconds, Object{"reactionLayer": p.controls.Layer(), "explore": p.cursor["explore"], "textPoints": points})
}

// Sample projects an independent pose using the document's default inputs.
// It does not seek the active session or discard its interaction history.
func (p *Player) Sample(index int, ms float64) (*Frame, error) {
	if index < 0 || index > p.Steps() || !(ms >= 0 && ms <= engine.Duration(p.deck.Plan, index)) {
		return nil, errors.New("INVALID_POSITION")
	}
	return p.deck.Render(index, ms, nil)
}

// A host may present these controls and explicitly choose an isolated job
// runner. Opening, evaluating, sampling and seeking never execute scripts.
type ControlCommand = reactive.Command
type ControlResponse = reactive.Response
type Control = reactive.Control
type Input = reactive.Input

func (p *Player) Control(c ControlCommand) ControlResponse {
	pos := p.Position()
	return p.controls.Command(pos.Index, pos.Milliseconds, store.Obj(p.cursor["explore"]), c)
}

// SampleCommitted projects a historical checkpoint without moving playback.
// Use Sample to project only the saved state, ignoring the audience session.
func (p *Player) SampleCommitted(i int, ms float64) (*Frame, error) {
	if i < 0 || i > p.Steps() || !(ms >= 0 && ms <= engine.Duration(p.deck.Plan, i)) {
		return nil, errors.New("INVALID_POSITION")
	}
	return p.deck.Render(i, ms, Object{"reactionLayer": p.controls.Sample(i, ms, nil)})
}

func (p *Player) Close() { p.controls.Close() }
