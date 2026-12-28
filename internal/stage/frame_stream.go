package stage

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/MoeForge/moejs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Identity only, never an evaluator reference. Old frames must not keep a
// script VM alive, and a rebound plan can restart its sequence at one.
type streamRevision struct{ nonzero byte }

// A shallow copy of Delta is fine (the main thread may change its View).
// Missing/reordered nodes, a recycled sequence, or an unrelated revision are
// not a usable acknowledgement. Keep only one extra slice of pointers.
type streamReceipt struct {
	slot     *streamRevision // no pointer back into the window or its sampler
	revision *streamRevision
	sequence uint64
	scene    string
	nodes    []*Node
	views    map[[2]string]*Delta
}

func (e *Evaluator) accepts(d *Delta) bool {
	r := d.receipt
	if r == nil || r.revision != e.revision || r.sequence != d.Sequence || d.Sequence < e.acknowledged || d.Scene != r.scene || d.Version != Version || d.Order == nil || len(d.Order) != len(d.Nodes) || !slices.Equal(r.nodes, d.Nodes) {
		return false
	}
	for i, n := range d.Nodes {
		if n == nil || n.ID != d.Order[i] {
			return false
		}
	}
	return true
}

type nodeChange struct {
	Axis      *[6]float64    `json:"a"`
	ID        string         `json:"i"`
	Transform *[8]float32    `json:"t"`
	Box       *[4]float32    `json:"b"`
	Quad      *[4][2]float32 `json:"q"`
	Cues      [][6]float64   `json:"m"`
}
type framePacket struct {
	SampleTimes *[6]int64 `json:"sampleTimes"`
	Delta
	Children []*framePacket `json:"children"`
	Changes  []nodeChange   `json:"changes"`
}

type SampleStats struct {
	Detailed                                        bool
	Locate, Motion, Projection, Nodes, Diff, Encode time.Duration
	Sequence, Base                                  uint64
	Bytes, Replacements, Changes, Reused            int
	Evaluate, Decode                                time.Duration
	Resynced                                        bool
}

func (e *Evaluator) LastSample() SampleStats { return e.latest }

// SampleDelta only uses the revision and sequence explicitly acknowledged
// by the caller. A superseded or dropped sample cannot become the base.
// Treat the resolved nodes as immutable. Each returned list is complete.
func (e *Evaluator) SampleDelta(index int, ms float64, options store.O, last *Delta) (*Delta, error) {
	return e.SamplePlayback(index, ms, options, last, nil)
}

// SamplePlayback has the same acknowledgement protocol as SampleDelta.
// A non-nil buffer may be reused only after retiring its previous frame.
func (e *Evaluator) SamplePlayback(index int, ms float64, options store.O, last *Delta, b *PlaybackBuffer) (*Delta, error) {
	if b.Uses(last) {
		return nil, errors.New("FRAME_BUFFER_BUSY")
	}
	reset := last != nil && !e.accepts(last)
	if reset {
		last = nil
	} else if last != nil {
		e.acknowledged = last.Sequence
	}
	e.sequence++
	d, err := e.sample(index, ms, options, e.sequence, last, b)
	if errors.Is(err, errFrameBase) && last != nil {
		e.sequence++
		d, err = e.sample(index, ms, options, e.sequence, nil, b)
		reset = true
	}
	if err == nil {
		e.latest.Resynced = reset || last != nil && d.Base == 0
	}
	return d, err
}

var errFrameBase = errors.New("FRAME_BASE")

func (e *Evaluator) sample(index int, ms float64, options store.O, sequence uint64, last *Delta, b *PlaybackBuffer) (*Delta, error) {
	if index < 0 || index > e.count && options["subplan"] == nil || ms < 0 || math.IsNaN(ms) {
		return nil, errors.New("INVALID_TIME")
	}
	if e.live != nil {
		if d := e.tryTransition(index, ms, options, sequence, last, b); d != nil {
			return d, nil
		}
		if d := e.tryPoses(index, ms, options, sequence, last, b); d != nil {
			return d, nil
		}
		// A scripted delta may share unchanged nodes with its base for
		// many frames. Never carry live slot data across this boundary.
		b.bind(nil)
		if last != nil && last.receipt != nil && last.receipt.slot != nil {
			last = nil
		}
		if err := e.bindPage(index, options); err != nil {
			return nil, err
		}
	}
	raw := ""
	if len(options) > 0 {
		b, err := json.Marshal(options)
		if err != nil {
			return nil, err
		}
		raw = string(b)
	}
	var base uint64
	if last != nil {
		base = last.Sequence
	}
	profile := int64(0)
	if e.Profile {
		profile = 1
	}
	t := time.Now()
	out, err := e.eval.Call(moejs.Int(int64(index)), moejs.Number(ms), moejs.String(raw), moejs.Int(int64(sequence)), moejs.Int(int64(base)), moejs.Int(profile))
	if err != nil {
		return nil, err
	}
	stat := SampleStats{Bytes: len(out), Evaluate: time.Since(t)}
	t = time.Now()
	var packet framePacket
	if err := json.Unmarshal(out, &packet); err != nil {
		return nil, fmt.Errorf("FRAME_DECODE: %w", err)
	}
	if code := store.Str(packet.Preview["error"]); code != "" {
		return nil, &store.Problem{Code: code, Path: "/interactions"}
	}
	if packet.Version != Version || packet.Sequence != sequence {
		return nil, errors.New("FRAME_VERSION")
	}
	if times := packet.SampleTimes; times != nil {
		stat.Detailed = true
		for i, d := range []*time.Duration{&stat.Locate, &stat.Motion, &stat.Projection, &stat.Nodes, &stat.Diff, &stat.Encode} {
			*d = time.Duration(times[i]) * time.Millisecond
		}
	}
	stat.Sequence, stat.Base = sequence, packet.Base
	d, err := e.unpack(&packet, sequence, last, &stat)
	if err != nil {
		return nil, err
	}
	stat.Decode = time.Since(t)
	e.latest = stat
	return d, nil
}

func (e *Evaluator) unpack(packet *framePacket, sequence uint64, last *Delta, stat *SampleStats) (*Delta, error) {
	if packet.Sequence != sequence || packet.Version != Version {
		return nil, errors.New("FRAME_VERSION")
	}
	replaced, changed := len(packet.Nodes), len(packet.Changes)
	stat.Replacements += replaced
	stat.Changes += changed
	if sequence != 0 {
		if packet.Base == 0 {
			last = nil
		} else if last == nil || last.Sequence != packet.Base || last.Scene != packet.Scene {
			return nil, errFrameBase
		}
		if err := packet.expand(last); err != nil {
			return nil, err
		}
	}
	if err := e.restoreMotion(&packet.Frame); err != nil {
		return nil, err
	}
	d := packet.Delta
	if sequence == 0 {
		return &d, nil
	}
	if err := d.Resolve(last); err != nil {
		if d.Base != 0 {
			return nil, errFrameBase
		}
		return nil, err
	}
	d.receipt = &streamReceipt{revision: e.revision, sequence: sequence, scene: d.Scene, nodes: slices.Clone(d.Nodes)}
	stat.Reused += len(d.Nodes) - replaced - changed
	if len(packet.Children) != len(d.Panes) {
		return nil, errFrameBase
	}
	if len(d.Panes) > 0 {
		d.receipt.views = make(map[[2]string]*Delta, len(d.Panes))
		for i, sub := range packet.Children {
			if sub == nil {
				continue
			}
			pane := d.Panes[i]
			if pane == nil || pane.Frame != nil {
				return nil, errFrameBase
			}
			key := [2]string{pane.ID, pane.SceneID}
			var prior *Delta
			if last != nil {
				prior = last.receipt.views[key]
			}
			if sub.Base != 0 && (prior == nil || !e.accepts(prior)) {
				return nil, errFrameBase
			}
			view, err := e.unpack(sub, sequence, prior, stat)
			if err != nil {
				return nil, err
			}
			pane.Frame = &view.Frame
			d.receipt.views[key] = view
		}
	}
	return &d, nil
}

// Expand compact pose or timing patches into complete node replacements
// before using the ordinary Delta.Resolve ordering and validation rules.
func (d *framePacket) expand(last *Delta) error {
	if len(d.Changes) == 0 {
		return nil
	}
	if d.Base == 0 || last == nil || d.Base != last.Sequence {
		return errFrameBase
	}
	prev := make(map[string]*Node, len(last.Nodes))
	for _, n := range last.Nodes {
		if n == nil {
			return errFrameBase
		}
		prev[n.ID] = n
	}
	for _, n := range d.Nodes {
		if n == nil {
			return errFrameBase
		}
		delete(prev, n.ID)
	}
	for _, p := range d.Changes {
		old := prev[p.ID]
		if old == nil {
			return errFrameBase
		}
		delete(prev, p.ID)
		n := *old
		if a := p.Axis; a != nil {
			if p.Transform != nil || p.Quad != nil || p.Box != nil {
				return errFrameBase
			}
			x, y, u, v := float32(a[0]), float32(a[1]), float32(a[2]), float32(a[3])
			n.Quad = [4][2]float32{{x, y}, {u, y}, {u, v}, {x, v}}
			n.Transform = [8]float32{float32(a[4]), 0, 0, float32(a[5]), x, y, 0, 0}
			// Subtract at the same precision as the JS projection, before rounding.
			n.Box = [4]float32{x, y, float32(a[2] - a[0]), float32(a[3] - a[1])}
		} else if p.Transform != nil || p.Quad != nil || p.Box != nil {
			if p.Transform == nil || p.Quad == nil || p.Box == nil {
				return errFrameBase
			}
			n.Transform, n.Quad, n.Box = *p.Transform, *p.Quad, *p.Box
		}
		if p.Cues != nil {
			n.MotionCues = p.Cues
		}
		d.Nodes = append(d.Nodes, &n)
	}
	return nil
}
