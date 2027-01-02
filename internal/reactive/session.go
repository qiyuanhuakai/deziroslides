package reactive

import (
	"maps"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
)

// Position is supplied by the host from the actual timeline, including
// visible child scenes. A negative clock restores a step's last commit.
type Position struct {
	Scene string
	Step  int
	MS    float64
}

// Command contains no code and never determines what the viewer can run.
// The route and the list of instances come from the validated public plan.
type Command struct {
	Action string           `json:"action"`
	Key    string           `json:"key,omitempty"`
	Event  *reaction.Event  `json:"event,omitempty"`
	Answer *reaction.Answer `json:"answer,omitempty"`
}

type Input struct {
	Name string `json:"name"`
	reaction.Trigger
	ValueNow any `json:"current"`
}

type Control struct {
	Key      string            `json:"key"`
	Instance string            `json:"instance"`
	Handler  string            `json:"handler"`
	Scene    string            `json:"scene"`
	Notice   string            `json:"notice"`
	SHA256   string            `json:"sha256"`
	Enabled  bool              `json:"enabled"`
	Blocked  bool              `json:"blocked,omitempty"`
	Failure  string            `json:"failure,omitempty"`
	Inputs   []Input           `json:"inputs"`
	Labels   map[string]string `json:"labels,omitempty"`
	Readout  Object            `json:"readout,omitempty"`
	Pending  *reaction.Event   `json:"pending,omitempty"`
	Failed   *reaction.Event   `json:"failed,omitempty"`
	CanUndo  bool              `json:"canUndo,omitempty"`
	Queued   int               `json:"queued,omitempty"`
}

type View struct {
	Revision     uint64    `json:"revision"`
	Controls     []Control `json:"controls"`
	CanRevokeAll bool      `json:"canRevokeAll,omitempty"`
}

// The host takes ownership of Job until it sends exactly one Finish or
// observes a cancellation. Only View is safe to forward to another window.
type Response struct {
	View
	Unavailable string        `json:"unavailable,omitempty"`
	Job         *reaction.Job `json:"job,omitempty"`
	Cancel      []string      `json:"cancel,omitempty"`
	Changed     bool          `json:"changed,omitempty"`
	Problem     string        `json:"problem,omitempty"`
}

type instance struct {
	key, scene string
	program    Program
	stream     *reaction.Stream
	snapshot   reaction.Snapshot
	patch      patch
}

type Session struct {
	mu       sync.Mutex
	closed   bool
	byScene  map[string][]*instance
	visible  map[string]*instance
	order    []string
	at       map[string]Position
	layer    atomic.Pointer[Layer]
	revision uint64
}

func New(session string, c Catalog) (*Session, error) {
	if len(c) == 0 {
		return nil, nil
	}
	if !contract.Key(session) {
		return nil, contract.Error("invalid_input", "session", "missing session key")
	}
	data, err := Parse(c)
	if err != nil {
		return nil, err
	}
	s := &Session{byScene: map[string][]*instance{}}
	for _, scene := range contract.Sorted(data) {
		page := "p" + contract.Digest([]byte(scene))[:24]
		for _, p := range data[scene] {
			stream, err := reaction.New(session, page, p.Handler)
			if err != nil {
				return nil, err
			}
			a := &instance{key: page + "/" + p.Handler.Instance, scene: scene, program: p, stream: stream}
			s.byScene[scene] = append(s.byScene[scene], a)
		}
	}
	return s, nil
}

func (s *Session) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	for _, all := range s.byScene {
		for _, a := range all {
			a.stream.Close()
		}
	}
	s.order, s.at, s.byScene, s.visible = nil, nil, nil, nil
	s.layer.Store(nil)
}

func (s *Session) Layer() *Layer {
	if s == nil {
		return nil
	}
	return s.layer.Load()
}

func (s *Session) view() View {
	v := View{Revision: s.revision, Controls: make([]Control, 0, len(s.order))}
	grants := 0
	for _, group := range s.byScene {
		for _, a := range group {
			if a.snapshot.Enabled {
				grants++
				if grants > 1 || s.visible[a.key] == nil {
					v.CanRevokeAll = true
				}
			}
		}
	}
	for _, key := range s.order {
		a := s.visible[key]
		d, snap := a.program.Handler, a.snapshot
		x := Control{Key: key, Scene: a.scene, Instance: d.Instance, Handler: d.ID, Notice: a.program.Notice, SHA256: d.SHA256, Enabled: snap.Enabled, Blocked: snap.Blocked, Failure: snap.Failure, Queued: snap.Queued, CanUndo: snap.CanUndo, Readout: make(Object)}
		if snap.Failed != nil {
			p := *snap.Failed
			x.Failed = &p
		}
		if snap.Pending != nil {
			p := *snap.Pending
			x.Pending = &p
		}
		for _, name := range contract.Sorted(d.Events) {
			trigger := d.Events[name]
			// Return scalar copies only. Do not share a mutable schema, private state,
			// source code or large data columns with a control panel.
			trigger, _ = contract.Copy(trigger)
			x.Inputs = append(x.Inputs, Input{name, trigger, snap.Current.Values[name]})
		}
		for key, out := range d.Outputs {
			if !out.Column && (out.Property == "count" || out.Property == "label") {
				x.Readout[key] = snap.Current.Result.Patch[key]
				if out.Label != "" {
					if x.Labels == nil {
						x.Labels = map[string]string{}
					}
					x.Labels[key] = out.Label
				}
			}
		}
		v.Controls = append(v.Controls, x)
	}
	return v
}

func (s *Session) refresh(a *instance) bool {
	prev := a.snapshot
	a.snapshot = a.stream.Snapshot()
	if prev.Revision == a.snapshot.Revision && prev.Enabled == a.snapshot.Enabled {
		return false
	}
	was := a.patch != nil
	a.patch = nil
	if a.snapshot.Enabled && a.snapshot.Current.Event.Name != "" {
		a.patch = compile(a.program.Handler, a.snapshot.Current.Result)
	}
	return was || a.patch != nil
}

func (s *Session) rebuild(r *Response) {
	var next *Layer
	for _, key := range s.order {
		a := s.visible[key]
		if a.patch == nil {
			continue
		}
		if next == nil {
			next = &Layer{scenes: map[string][]patch{}}
		}
		next.scenes[a.scene] = append(next.scenes[a.scene], a.patch)
	}
	r.Changed = next != nil || s.layer.Load() != nil
	s.layer.Store(next)
}

// Visit is a navigation barrier. Pending work cannot cross it, even if
// the destination has the same names. A normal clock tick never calls Visit.
func (s *Session) Visit(pos []Position) Response {
	if s == nil {
		return Response{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r := Response{}
	if s.closed {
		return Response{Problem: "closed"}
	}
	at := map[string]Position{}
	var scenes []string
	for _, p := range pos {
		if p.Step < 0 || !contract.Finite(p.MS) || p.MS > 86400000 {
			return Response{View: s.view(), Problem: "invalid_position"}
		}
		if _, ok := at[p.Scene]; ok || s.byScene[p.Scene] == nil {
			continue
		}
		scenes = append(scenes, p.Scene)
		at[p.Scene] = p
	}
	for _, key := range s.order {
		a := s.visible[key]
		if a.snapshot.Pending != nil {
			r.Cancel = append(r.Cancel, key)
		}
		if _, ok := at[a.scene]; !ok {
			_ = a.stream.Visit(0, -1)
			a.patch = nil
			// Keep only the per-show grant so a later page can offer revocation.
			a.snapshot = reaction.Snapshot{Enabled: a.snapshot.Enabled}
		}
	}
	s.at = at
	s.visible = make(map[string]*instance)
	s.order = nil
	for _, scene := range scenes {
		p := at[scene]
		for _, a := range s.byScene[scene] {
			_ = a.stream.Visit(p.Step, p.MS)
			s.refresh(a)
			s.visible[a.key] = a
			s.order = append(s.order, a.key)
		}
	}
	s.rebuild(&r)
	s.revision++
	r.View = s.view()
	return r
}

// Handle is serialized and contains no evaluation. A newer absolute input
// replaces an in-flight computation, while relative input stays ordered.
// The caller supplies the current clock, never a future step.
func (s *Session) Handle(c Command, ms float64) Response {
	if s == nil {
		return Response{Problem: "execution_disabled"}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return Response{Problem: "closed"}
	}
	r := Response{}
	if c.Action == "status" || c.Action == "" {
		r.View = s.view()
		return r
	}
	if c.Action == "revoke" || c.Action == "resetAll" {
		for _, scene := range contract.Sorted(s.byScene) {
			for _, a := range s.byScene[scene] {
				if a.snapshot.Pending != nil {
					r.Cancel = append(r.Cancel, a.key)
				}
				if c.Action == "revoke" {
					_ = a.stream.Allow(false)
				} else {
					a.stream.Reset()
				}
				if s.visible[a.key] != nil {
					s.refresh(a)
				} else if c.Action == "revoke" {
					a.snapshot = reaction.Snapshot{}
				}
			}
		}
		s.rebuild(&r)
		s.revision++
		r.View = s.view()
		return r
	}
	a := s.visible[c.Key]
	if a == nil {
		return Response{View: s.view(), Problem: "stale_result"}
	}
	var err error
	cancel := a.snapshot.Pending != nil
	switch c.Action {
	case "enable":
		cancel = false
		err = a.stream.Allow(true)
	case "disable":
		err = a.stream.Allow(false)
	case "reset":
		a.stream.Reset()
	case "undo":
		err = a.stream.Undo()
	case "event":
		if c.Event == nil {
			return Response{View: s.view(), Problem: "invalid_input"}
		}
		p := s.at[a.scene]
		if ms < 0 {
			ms = max(p.MS, 0)
		}
		// Returning to a step with the last result visible must branch from
		// that result even when playback restarted its animation at zero.
		if p.MS < 0 && a.snapshot.Current.Ticket.Step == p.Step {
			ms = max(ms, a.snapshot.Current.Ticket.MS)
		}
		r.Job, err = a.stream.Submit(*c.Event, p.Step, ms)
		cancel = cancel && r.Job != nil
	case "finish":
		cancel = false
		if c.Answer == nil {
			return Response{View: s.view(), Problem: "invalid_input"}
		}
		r.Job, err = a.stream.Finish(*c.Answer)
	default:
		return Response{View: s.view(), Problem: "unknown_action"}
	}
	if cancel {
		r.Cancel = []string{c.Key}
	}
	if err != nil {
		r.Problem = contract.Code(err)
	}
	if s.refresh(a) {
		s.rebuild(&r)
	}
	if r.Problem != "stale_result" {
		s.revision++
	}
	r.View = s.view()
	return r
}

// Read the committed state without changing any cursor or evaluating Lua.
func (s *Session) Sample(pos []Position) *Layer {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out *Layer
	seen := make(map[string]bool)
	for _, p := range pos {
		if seen[p.Scene] {
			continue
		}
		seen[p.Scene] = true
		for _, a := range s.byScene[p.Scene] {
			cp, err := a.stream.Sample(p.Step, p.MS)
			if err != nil || cp.Event.Name == "" {
				continue
			}
			if out == nil {
				out = &Layer{scenes: map[string][]patch{}}
			}
			out.scenes[p.Scene] = append(out.scenes[p.Scene], compile(a.program.Handler, cp.Result))
		}
	}
	return out
}

type patch map[string]Object

// Layer holds checked, immutable columns for the renderer. Only a Session
// can construct a nonempty layer. Readers never touch the queue or the VM.
type Layer struct{ scenes map[string][]patch }

func compile(d reaction.Definition, r reaction.Result) patch {
	out := make(patch)
	err := d.Visit(r, func(local, k string, x any) {
		id := Target(d, local)
		if out[id] == nil {
			out[id] = Object{}
		}
		o := out[id]
		switch k {
		case "count":
			n, _ := contract.Number(x)
			o["content"] = strconv.FormatInt(int64(n), 10)
		case "label":
			o["content"] = x
		case "fill", "stroke", "radius":
			st, _ := o["style"].(Object)
			if st == nil {
				st = Object{}
				o["style"] = st
			}
			switch k {
			case "fill":
				k = "bg"
			case "stroke":
				k = "border"
			}
			st[k] = x
		case "width":
			o["w"] = x
		case "height":
			o["h"] = x
		case "rotation":
			o["rotateZ"] = x
		default:
			o[k] = x
		}
	})
	if err != nil {
		return nil
	}
	return out
}

// Apply clones just the changed elements. Nothing from the host can inject
// a raw property map or mutate an existing frame through this API.
func (l *Layer) Apply(scene string, elements map[string]Object) map[string]Object {
	if l == nil || len(l.scenes[scene]) == 0 {
		return elements
	}
	next := maps.Clone(elements)
	for _, rows := range l.scenes[scene] {
		for id, delta := range rows {
			base := elements[id]
			if base == nil {
				continue
			}
			o := maps.Clone(base)
			maps.Copy(o, delta)
			if content, ok := delta["content"]; ok {
				o["text"] = content
			}
			if style, ok := delta["style"].(Object); ok {
				st, _ := base["style"].(Object)
				mix := make(Object, len(st)+len(style))
				maps.Copy(mix, st)
				maps.Copy(mix, style)
				if fill, ok := style["bg"]; ok && base["type"] == "text" {
					if old, exists := st["bg"]; exists {
						mix["bg"] = old
					} else {
						delete(mix, "bg")
					}
					mix["color"] = fill
				}
				o["style"] = mix
			}
			next[id] = o
		}
	}
	return next
}
