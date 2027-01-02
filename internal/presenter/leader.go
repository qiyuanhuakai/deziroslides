// Package presenter advances a read-only deck on the calling thread.
package presenter

import (
	"github.com/google/uuid"
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"math"
	"slices"
)

type Point [2]float64
type Stroke struct {
	ID     string  `json:"id"`
	Tool   string  `json:"tool"`
	Points []Point `json:"points"`
}
type Timer struct {
	Mode    string  `json:"mode"`
	Running bool    `json:"running"`
	Value   float64 `json:"valueMs"`
}
type View struct {
	Zoom   float64 `json:"zoom"`
	Center Point   `json:"center"`
}
type Laser struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Active bool    `json:"active"`
}
type State struct {
	ClockHold   bool     `json:"clockHold,omitempty"`
	Session     string   `json:"sessionId"`
	Revision    uint64   `json:"revision"`
	Sequence    uint64   `json:"sequence"`
	Sent        float64  `json:"sentAt"`
	Step        *string  `json:"stepId"`
	Direction   string   `json:"direction"`
	Status      string   `json:"status"`
	Position    float64  `json:"positionMs"`
	Duration    float64  `json:"durationMs"`
	Blackout    string   `json:"blackout"`
	Laser       Laser    `json:"laser"`
	Strokes     []Stroke `json:"strokes"`
	View        View     `json:"view"`
	Timer       Timer    `json:"timer"`
	Tool        string   `json:"tool"`
	ClipID      string   `json:"clipId,omitempty"`
	ClipMS      float64  `json:"clipMs,omitempty"`
	ClipPlaying bool     `json:"clipPlaying,omitempty"`
	Explore     store.O  `json:"explore,omitempty"`
	Automatic   bool     `json:"automatic,omitempty"`
	Rehearsing  bool     `json:"rehearsing,omitempty"`
	Remaining   float64  `json:"remainingMs,omitempty"`
}
type Input struct {
	ID       string  `json:"inputId"`
	StrokeID string  `json:"strokeId,omitempty"`
	Type     string  `json:"type"`
	Value    float64 `json:"value,omitempty"`
	Point    Point   `json:"point,omitempty"`
	Tool     string  `json:"tool,omitempty"`
	ClipID   string  `json:"clipId,omitempty"`
	Event    store.O `json:"event,omitempty"`
}
type Leader struct {
	State
	Plan      *store.Plan
	index     int
	seen      map[string]bool
	keep      bool
	countdown float64
	journey   *engine.Journey
	pace      pace
	published bool
}

var normal = View{1, Point{.5, .5}}

func New(r store.Snapshot, start int, keep bool) *Leader {
	l := &Leader{Plan: r.Plan, seen: map[string]bool{}, keep: keep, countdown: 600000}
	l.State = State{Session: uuid.NewString(), Revision: r.Revision, Direction: "forward", Blackout: "none", Timer: Timer{"up", true, 0}, Tool: "pointer", Strokes: []Stroke{}, View: normal}
	l.seek(start)
	if store.Obj(store.Obj(l.Plan.Doc["meta"])["x-scenes"]) != nil {
		l.journey = engine.NewJourney(l.Plan, keep)
		l.apply(Input{Type: "start", Value: float64(l.index)})
	}
	return l
}
func (l *Leader) seek(i int) {
	l.index = max(0, min(i, len(l.Plan.Steps)))
	l.Step = nil
	if l.index != 0 {
		id := l.Plan.ID(l.index)
		l.Step = &id
	}
	l.Status = "idle"
	l.Duration = float64(l.Plan.At(l.index).Duration)
	l.Position = l.Duration
}
func (l *Leader) advance(ms float64) {
	dt := math.Max(0, ms-l.Sent)
	l.chargeTime(dt)
	l.Sent = math.Max(l.Sent, ms)
	if l.ClipPlaying {
		l.ClipMS += dt
	}
	if l.Timer.Running {
		if l.Timer.Mode == "down" {
			l.Timer.Value = math.Max(0, l.Timer.Value-dt)
			l.Timer.Running = l.Timer.Value > 0
		} else {
			l.Timer.Value += dt
		}
	}
	if l.Status != "playing" {
		return
	}
	if l.journey != nil {
		left := l.Duration - l.Position
		if l.Direction == "reverse" {
			l.Position = math.Max(0, l.Position-dt)
		} else {
			l.Position = math.Min(l.Duration, l.Position+dt)
		}
		if l.Direction == "reverse" && l.Position == 0 || l.Direction == "forward" && l.Position == l.Duration {
			forward := l.Direction == "forward"
			l.apply(Input{Type: "settle"})
			l.syncTiming()
			if forward && l.waiting() {
				l.chargeTime(math.Min(100, math.Max(0, dt-left)))
			}
		}
		return
	}
	if l.Direction == "reverse" {
		l.Position -= dt
		if l.Position <= 0 {
			l.seek(l.index - 1)
		}
	} else {
		l.Position += dt
		if l.Position >= l.Duration {
			l.seek(l.index)
		}
	}
}

// RefreshClock advances an already published, stationary frame. No playback
// sample is emitted, so the surface can keep its private copy of the ink.
// A changed timer button or any navigation requires a fresh Snapshot.
func (l *Leader) RefreshClock(st *State, ms float64) bool {
	if !l.published || st.Sequence != l.Sequence || st.Sent != l.Sent || st.Session != l.Session ||
		l.Automatic || l.Rehearsing || l.Status == "playing" || l.ClipID != "" || l.ClipPlaying || l.ClockHold {
		return false
	}
	l.advance(ms)
	if st.Timer.Running != l.Timer.Running {
		return false
	}
	st.Sent, st.Timer = l.Sent, l.Timer
	return true
}

func (l *Leader) Snapshot(ms float64) State {
	l.advance(ms)
	l.autoAdvance()
	l.Sequence++
	l.published = true
	state := l.State
	// Points are append-only. Copy the stroke headers so a point appended on
	// the main thread cannot change a snapshot being serialized to a window.
	state.Strokes = slices.Clone(l.Strokes)
	return state
}
func (l *Leader) page(forward bool) bool {
	dir := "forward"
	if !forward {
		dir = "reverse"
	}
	if l.Status == "playing" {
		if l.Direction != dir {
			l.Direction = dir
			return false
		}
		if forward {
			l.seek(l.index)
		} else {
			l.seek(l.index - 1)
		}
	}
	if forward {
		if l.Status == "ended" {
			return true
		}
		if l.index == len(l.Plan.Steps) {
			l.Status = "ended"
			return false
		}
		l.seek(l.index + 1)
		l.Position = 0
	} else if l.index == 0 {
		return false
	}
	l.Direction = dir
	l.Status = "playing"
	l.advance(l.Sent)
	return false
}
func (l *Leader) Dispatch(in Input, ms float64) (exit bool) {
	if in.ID == "" || l.seen[in.ID] {
		return false
	}
	l.seen[in.ID] = true
	l.published = false
	l.advance(ms)
	defer l.syncTiming()
	if in.Type == "next" || in.Type == "prev" || in.Type == "jump" {
		l.Automatic = false
	}
	if in.Type == "jump" && l.index == int(in.Value) && l.index < len(l.pace.delays) {
		l.Remaining = l.pace.delays[l.index]
	}
	if l.journey != nil && slices.Contains([]string{"event", "next", "prev", "jump", "reset"}, in.Type) {
		return l.apply(in)
	}
	switch in.Type {
	case "auto":
		if !l.Rehearsing && l.pace.enabled {
			l.Automatic = !l.Automatic
		}
	case "exit":
		return true
	case "next", "prev", "jump":
		l.ClipID, l.ClipPlaying, l.ClipMS = "", false, 0
		if !l.keep {
			l.Strokes = []Stroke{}
		}
		l.View = normal
		l.Laser.Active = false
		if in.Type == "jump" {
			l.seek(int(in.Value))
			return false
		}
		return l.page(in.Type == "next")
	case "clip":
		assets := store.Obj(store.Obj(l.Plan.Doc["meta"])["x-assets"])
		if store.Obj(assets[in.ClipID])["mediaType"] == "video/mp4" {
			if l.ClipID != in.ClipID || in.Value == 1 {
				l.ClipID, l.ClipPlaying, l.ClipMS = in.ClipID, true, 0
			} else {
				l.ClipPlaying = !l.ClipPlaying
			}
		}
	case "black", "white":
		if l.Blackout == in.Type {
			l.Blackout = "none"
		} else {
			l.Blackout = in.Type
		}
	case "tool":
		if slices.Contains([]string{"laser", "pen", "highlighter", "eraser", "pointer"}, in.Tool) {
			l.Tool = in.Tool
			l.Laser.Active = false
		}
	case "erase":
		if l.Tool == "eraser" && in.StrokeID != "" {
			l.Strokes = slices.DeleteFunc(l.Strokes, func(s Stroke) bool { return s.ID == in.StrokeID })
		}
	case "clear":
		l.Strokes = []Stroke{}
	case "reset":
		l.View = normal
	case "hold":
		if l.Status == "playing" {
			l.Status = "paused"
		} else if l.Status == "paused" {
			l.Status = "playing"
		}
	case "timer":
		l.Timer.Running = !l.Timer.Running
	case "up", "down", "restart":
		if in.Type != "restart" {
			l.Timer.Mode = in.Type
		}
		l.Timer.Value = 0
		if l.Timer.Mode == "down" {
			if in.Value > 0 {
				l.countdown = min(86400000, in.Value)
			}
			l.Timer.Value = l.countdown
		}
	case "off":
		l.Laser.Active = false
	case "laser", "stroke", "point", "zoom":
		x, y := in.Point[0], in.Point[1]
		if x < 0 || x > 1 || y < 0 || y > 1 {
			return false
		}
		switch in.Type {
		case "zoom":
			l.View = View{max(1, min(8, in.Value)), in.Point}
			if l.View.Zoom == 1 {
				l.View = normal
			}
		case "laser":
			l.Laser = Laser{x, y, true}
		case "stroke":
			if l.Tool == "pen" || l.Tool == "highlighter" {
				l.Strokes = append(l.Strokes, Stroke{in.ID, l.Tool, []Point{in.Point}})
			}
		case "point":
			if n := len(l.Strokes); n > 0 && l.Tool == l.Strokes[n-1].Tool {
				last := &l.Strokes[n-1]
				last.Points = append(last.Points, in.Point)
			}
		}
	}
	return false
}
