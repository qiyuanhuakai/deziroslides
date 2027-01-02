package reaction

import (
	"encoding/json"
	"slices"
	"sync"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

// Ticket binds a result to the exact input snapshot requested by a host.
// Session and Page are public ephemeral keys, never filenames.
type Ticket struct {
	Session  string  `json:"session"`
	Page     string  `json:"page"`
	Instance string  `json:"instance"`
	Handler  string  `json:"handler"`
	Digest   string  `json:"digest"`
	Revision string  `json:"revision"`
	Epoch    uint64  `json:"epoch"`
	Base     uint64  `json:"base"`
	Request  uint64  `json:"request"`
	Step     int     `json:"step"`
	MS       float64 `json:"ms"`
}
type Job struct {
	Ticket     Ticket     `json:"ticket"`
	Definition Definition `json:"definition"`
	State      Object     `json:"state"`
	Event      Event      `json:"event"`
}
type Answer struct {
	Ticket  Ticket  `json:"ticket"`
	Result  *Result `json:"result,omitempty"`
	Failure string  `json:"failure,omitempty"`
}

// Checkpoint includes only public data. The execution source is held once,
// outside the history. Absolute changes record complete confirmed columns.
type Checkpoint struct {
	Ticket Ticket `json:"ticket"`
	Seed   uint32 `json:"seed"`
	Event  Event  `json:"event"`
	Result Result `json:"result"`
	Values Object `json:"values"`
}
type Snapshot struct {
	Enabled  bool       `json:"enabled"`
	Revision uint64     `json:"revision"`
	Current  Checkpoint `json:"current"`
	Pending  *Event     `json:"pending,omitempty"`
	Queued   int        `json:"queued"`
	Blocked  bool       `json:"blocked,omitempty"`
	Failure  string     `json:"failure,omitempty"`
	Failed   *Event     `json:"failed,omitempty"`
	CanUndo  bool       `json:"canUndo,omitempty"`
}
type pending struct {
	event Event
	ms    float64
	step  int
}

// Each past checkpoint is a single owned wire buffer. Holding decoded
// interface slices for every point of every event would make maxLog
// underestimate retained memory by an order of magnitude.
type stamp struct {
	Ticket Ticket
	data   []byte
}

const (
	maxQueue = 32
	maxSteps = 2048
	maxLog   = 8 << 20
)

// Stream serializes one instance. Its immutable public copies allow separate
// instances to be evaluated concurrently. Submit, Visit and Allow never run
// user code. A non-nil job supersedes any active job held by the caller.
type Stream struct {
	mu              sync.Mutex
	definition      Definition
	key             Ticket
	enabled, closed bool
	active          *Ticket
	queue           []pending
	history         []stamp
	current         Checkpoint
	cursor, bytes   int
	failure         string
	failed          Event
	failures        int
}

func New(session, page string, d Definition) (*Stream, error) {
	if !contract.Key(session) || !contract.Key(page) {
		return nil, invalid("session", "session and page keys required")
	}
	if err := d.Check(); err != nil {
		return nil, err
	}
	frozen, err := contract.Copy(d)
	if err != nil {
		return nil, err
	}
	s := &Stream{definition: frozen, key: Ticket{Session: session, Page: page, Instance: d.Instance, Handler: d.ID, Digest: d.SHA256, Revision: d.Revision, Epoch: 1}}
	s.reset()
	return s, nil
}
func (s *Stream) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.invalidate()
	s.enabled = false
	s.closed = true
	s.definition = Definition{}
	s.history = nil
	s.current = Checkpoint{}
}
func (s *Stream) invalidate() {
	s.key.Epoch++
	s.failed = Event{}
	if s.failures < 3 {
		s.failure = ""
	}
	s.active = nil
	s.queue = nil
}
func (s *Stream) reset() {
	s.invalidate()
	s.failure = ""
	s.failures = 0
	s.key.Base++
	s.history = []stamp{{Ticket: s.key}}
	s.current = s.initial()
	s.cursor = 0
	s.bytes = 0
}
func (s *Stream) initial() Checkpoint {
	v := make(Object, len(s.definition.Events))
	for name, tr := range s.definition.Events {
		v[name] = tr.Initial
	}
	return Checkpoint{Ticket: s.history[0].Ticket, Seed: s.definition.Seed, Result: s.definition.Initial, Values: v}
}

// Only the current checkpoint remains decoded. A seek reads at most one
// older buffer; it never runs a generator or the playback interpreter.
func (s *Stream) at(index int) (Checkpoint, error) {
	if index == s.cursor {
		return s.current.copy(), nil
	}
	if index == 0 {
		return s.initial().copy(), nil
	}
	var c Checkpoint
	if err := json.Unmarshal(s.history[index].data, &c); err != nil {
		return Checkpoint{}, invalid("checkpoint", "unreadable history")
	}
	return c, nil
}

func (s *Stream) move(index int) error {
	if index == s.cursor {
		return nil
	}
	c, err := s.at(index)
	if err != nil {
		return err
	}
	s.cursor, s.current = index, c
	return nil
}

func (s *Stream) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.reset()
	}
}
func (s *Stream) Allow(enable bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return invalid("session", "closed")
	}
	if !enable {
		s.enabled = false
		s.reset()
		return nil
	}
	if s.definition.Source == "" {
		return contract.Error("execution_disabled", s.key.Handler, "no source supplied")
	}
	s.enabled = true
	return nil
}

// Visit invalidates all pending work even on a seek within the same step.
// A negative timestamp means restore the latest confirmed result on the step.
func (s *Stream) Visit(step int, ms float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || step < 0 || !contract.Finite(ms) {
		return invalid("cursor", "invalid destination")
	}
	s.invalidate()
	s.key.Base++
	s.key.Step, s.key.MS = step, max(ms, 0)
	return s.move(s.index(step, ms))
}

func (s *Stream) index(step int, ms float64) int {
	for i := len(s.history) - 1; i > 0; i-- {
		t := s.history[i].Ticket
		if t.Step < step || t.Step == step && (ms < 0 || t.MS <= ms) {
			return i
		}
	}
	return 0
}
func (s *Stream) Sample(step int, ms float64) (Checkpoint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || step < 0 || !contract.Finite(ms) {
		return Checkpoint{}, invalid("cursor", "invalid position")
	}
	return s.at(s.index(step, ms))
}
func (s *Stream) canUndo() bool {
	return s.enabled && (len(s.queue) > 0 || s.cursor > 0 && s.key.Step == s.current.Ticket.Step)
}

// Undo cancels outstanding requests first. A subsequent undo removes one
// committed change on this step, without re-executing it or touching the
// previous step. Canceled tickets cannot be committed on the new branch.
func (s *Stream) Undo() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || !s.canUndo() {
		return invalid("history", "no input to undo on this step")
	}
	if len(s.queue) == 0 {
		if err := s.move(s.cursor - 1); err != nil {
			return err
		}
		s.trim()
		s.key.Base++
	}
	s.invalidate()
	return nil
}
func (s *Stream) trim() {
	for _, st := range s.history[s.cursor+1:] {
		s.bytes -= len(st.data)
	}
	s.history = slices.Delete(s.history, s.cursor+1, len(s.history))
}
func (s *Stream) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return Snapshot{Failure: "closed"}
	}
	x := Snapshot{Enabled: s.enabled, Blocked: s.failures >= 3, Revision: s.key.Base, Current: s.current.copy(), Queued: len(s.queue), Failure: s.failure}
	x.CanUndo = s.canUndo()
	if s.failed.Name != "" && !x.Blocked && len(s.queue) == 0 {
		v := s.failed
		x.Failed = &v
	}
	if len(s.queue) > 0 {
		v := s.queue[len(s.queue)-1].event
		x.Pending = &v
	}
	return x
}
func (s *Stream) Log() []Checkpoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Checkpoint, len(s.history))
	for i := range out {
		out[i], _ = s.at(i)
	}
	return out
}
func (s *Stream) Submit(e Event, step int, ms float64) (*Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || !s.enabled || s.failures >= 3 {
		return nil, contract.Error("execution_disabled", s.key.Handler, "enable playback or reset the failed control")
	}
	if step < 0 || !contract.Finite(ms) || ms < 0 || ms > 86400000 {
		return nil, invalid("event", "invalid clock")
	}
	if err := s.definition.CheckEvent(e); err != nil {
		return nil, err
	}
	// Floats and integer inputs receive identical treatment across bridges.
	e, _ = contract.Copy(e)
	q := pending{e, ms, step}
	n := len(s.queue)
	if n > 0 {
		last := s.queue[n-1]
		if step != last.step || ms < last.ms {
			return nil, invalid("event", "visit the destination before changing the timeline")
		}
		if s.definition.Events[e.Name].Latest && last.event.Name == e.Name {
			if last.event.Value == e.Value {
				return nil, nil
			}
			s.queue[n-1] = q
			if n == 1 {
				s.active = nil
			}
			return s.next()
		}
	}
	if n >= maxQueue {
		return nil, contract.Error("budget_exceeded", "queue", "too many pending inputs")
	}
	if n == 0 {
		index := s.index(step, ms)
		if index != s.cursor {
			if err := s.move(index); err != nil {
				return nil, err
			}
			s.key.Base++
		}
		if s.definition.Events[e.Name].Latest && s.current.Values[e.Name] == e.Value {
			return nil, nil
		}
	}
	s.queue = append(s.queue, q)
	return s.next()
}
func (s *Stream) next() (*Job, error) {
	if s.active != nil || len(s.queue) == 0 {
		return nil, nil
	}
	n := s.queue[0]
	s.key.Request++
	s.key.Step, s.key.MS = n.step, n.ms
	t := s.key
	d, err := s.definition.forJob()
	if err != nil {
		return nil, err
	}
	s.active = &t
	return &Job{t, d, copyRecord(s.current.Result.State), n.event}, nil
}
func (s *Stream) fail(code string) (*Job, error) {
	if !contract.Key(code) || code == "stale_result" {
		code = "execution_failed"
	}
	s.failure = code
	s.failed = s.queue[0].event
	s.failures++
	// A failed relative edit must never be silently skipped.
	s.active = nil
	s.queue = nil
	return nil, contract.Error(code, s.key.Handler, "retained last confirmed result")
}
func (s *Stream) Finish(a Answer) (*Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || !s.enabled || s.active == nil || *s.active != a.Ticket {
		return nil, contract.Error("stale_result", s.key.Handler, "expired or duplicate reply")
	}
	if a.Failure != "" {
		return s.fail(a.Failure)
	}
	if a.Result == nil {
		return s.fail("invalid_output")
	}
	if err := s.definition.CheckResult(*a.Result); err != nil {
		return s.fail(contract.Code(err))
	}
	event := s.queue[0].event
	values := make(Object)
	for k, x := range s.current.Values {
		values[k] = x
	}
	values[event.Name] = event.Value
	cp := Checkpoint{Ticket: a.Ticket, Seed: s.definition.Seed, Event: event, Result: *a.Result, Values: values}
	b, err := json.Marshal(cp)
	if err != nil {
		return s.fail("invalid_output")
	}
	cost := s.bytes + len(b)
	for _, v := range s.history[s.cursor+1:] {
		cost -= len(v.data)
	}
	if cost > maxLog || s.cursor >= maxSteps {
		return s.fail("history_full")
	}
	// Decode the exact committed bytes, detaching mutable reply data and
	// normalizing numeric types just as a restored checkpoint would.
	var current Checkpoint
	if json.Unmarshal(b, &current) != nil {
		return s.fail("invalid_output")
	}
	s.current = current
	s.history = slices.Delete(s.history, s.cursor+1, len(s.history))
	s.history = append(s.history, stamp{cp.Ticket, b})
	s.bytes = cost
	s.cursor++
	s.key.Base++
	s.failures = 0
	s.failed = Event{}
	s.failure = ""
	s.active = nil
	s.queue = slices.Delete(s.queue, 0, 1)
	return s.next()
}
