package core

import (
	"bytes"
	"context"
	"slices"
	"sort"
	"sync"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

// Scene may be sampled from several views concurrently. The last reference to
// a compiled frame keeps its immutable backing alive, even across Close.
type Scene struct {
	mu      sync.RWMutex
	live    *compiled
	release func()
}

// Open takes ownership of a copy. Decode is the untrusted wire entry point.
func Open(ctx context.Context, s Snapshot) (*Scene, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := s.Bytes()
	if err != nil {
		return nil, err
	}
	return Decode(ctx, raw)
}
func Decode(ctx context.Context, raw []byte) (*Scene, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var s Snapshot
	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		return nil, invalid("scene", "expected object")
	}
	if err := contract.Decode(raw, &s, MaxBytes); err != nil {
		return nil, err
	}
	c, err := compile(ctx, s)
	if err != nil {
		return nil, err
	}
	return &Scene{live: c}, nil
}
func (s *Scene) view() *compiled {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.live
}
func (s *Scene) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.live = nil
	if s.release != nil {
		s.release()
		s.release = nil
	}
	return nil
}
func (s *Scene) Steps() int {
	if c := s.view(); c != nil {
		return len(c.doc.Stops)
	}
	return 0
}
func (s *Scene) Timeline() []Stop {
	if c := s.view(); c != nil {
		return slices.Clone(c.doc.Stops)
	}
	return nil
}

// HasEvent resolves a cursor without materializing a frame or a tile.
func (s *Scene) HasEvent(id string) bool {
	c := s.view()
	return c != nil && c.eventByID[id] != 0
}
func (s *Scene) Events() int {
	if c := s.view(); c != nil {
		return len(c.doc.Events)
	}
	return 0
}
func (s *Scene) Resource(hash string) (Resource, error) {
	c := s.view()
	if c == nil {
		return Resource{}, closed()
	}
	r, ok := c.doc.Resources[hash]
	if !ok || !c.used[hash] {
		return Resource{}, unavailable(hash, "missing resource")
	}
	r.Data = slices.Clone(r.Data)
	return r, nil
}

// Step returns a completed milestone. Zero always means the initial pose.
func (s *Scene) Step(n int) (Frame, error) { return s.Sample(context.Background(), n, 1, nil) }

// Sample uses normalized step progress in [0,1], not a system clock.
func (s *Scene) Sample(ctx context.Context, n int, t float64, in *Inputs) (Frame, error) {
	c := s.view()
	if c == nil {
		return Frame{}, closed()
	}
	if n < 0 || n >= len(c.end) || !unit(t) {
		return Frame{}, invalid("sample", "invalid step or progress")
	}
	if n == 0 {
		return c.frame(ctx, 0, 0, 0, in)
	}
	start := c.end[n-1]
	count := c.end[n]
	if t != 1 {
		count = start + sort.Search(count-start, func(i int) bool { return c.doc.Events[start+i].At > t })
	}
	return c.frame(ctx, n, count, t, in)
}

// Seek resolves a named event including just that event, even when several
// events within one milestone share an exact timestamp.
func (s *Scene) Seek(ctx context.Context, id string, in *Inputs) (Frame, error) {
	c := s.view()
	if c == nil {
		return Frame{}, closed()
	}
	n := c.eventByID[id]
	if n == 0 {
		return Frame{}, invalid(id, "no such event")
	}
	e := c.doc.Events[n-1]
	return c.frame(ctx, c.stopByID[e.Milestone], n, e.At, in)
}

type Profile string

const (
	// Portable preserves declared interactions and their saved fallback.
	Portable Profile = "portable"
	// Standard strips all executable handlers. Saved outputs remain visible.
	Standard Profile = "standard"
	// Interactive includes only explicitly public self-contained handlers.
	Interactive Profile = "interactive"
)

type Report struct {
	Profile   Profile  `json:"profile"`
	Requires  []string `json:"requires"`
	Resources []string `json:"resources,omitempty"`
	Losses    []string `json:"losses,omitempty"`
	Blocked   []string `json:"blocked,omitempty"`
}

func (c *compiled) report(p Profile) Report {
	r := Report{Profile: p, Requires: []string{Format}, Blocked: slices.Clone(c.doc.HostOnly), Resources: contract.Sorted(c.used)}
	if p != Portable && p != Standard && p != Interactive {
		r.Blocked = append(r.Blocked, "unknown profile")
	}
	for _, key := range r.Resources {
		if c.doc.Resources[key].NoRedistribution {
			r.Blocked = append(r.Blocked, "private asset "+key)
		}
	}
	if len(c.doc.Events) > 0 {
		r.Requires = append(r.Requires, "events.v1")
	}
	if len(c.doc.Tracks) > 0 {
		r.Requires = append(r.Requires, "tracks.v1")
	}
	if len(c.doc.Initial.Layers) > 0 {
		r.Requires = append(r.Requires, "batch.v1")
	}
	if len(c.doc.Bindings) > 0 {
		r.Requires = append(r.Requires, "expr.v1")
	}
	for _, m := range c.members {
		if m.cells != nil {
			r.Requires = append(r.Requires, "grid.v1")
			break
		}
	}
	interactive := false
	for _, h := range c.doc.Handlers {
		if p == Standard || h.Source == "" || !h.Public {
			r.Losses = append(r.Losses, h.ID+" uses its saved state")
			if p != Standard {
				r.Blocked = append(r.Blocked, h.ID+" lacks a public, self-contained playback handler")
			}
		} else {
			interactive = true
		}
	}
	if interactive {
		r.Requires = append(r.Requires, "lua.playback.v1")
	}
	return r
}
func (s *Scene) Inspect(p Profile) (Report, error) {
	if c := s.view(); c != nil {
		return c.report(p), nil
	}
	return Report{}, closed()
}

// Bake copies and independently verifies the complete playback closure.
// The returned snapshot does not retain a mount, engine or source reader.
func (s *Scene) Bake(ctx context.Context, p Profile) (Snapshot, error) {
	c := s.view()
	if c == nil {
		return Snapshot{}, closed()
	}
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	r := c.report(p)
	if len(r.Blocked) > 0 {
		e := contract.Error("not_portable", c.doc.ID, r.Blocked[0])
		e.Missing = r.Blocked
		if c.doc.Source != nil {
			e.Ref = c.doc.Source.Package.ID + "/" + c.doc.Source.Export
		}
		e.Hint = "replace unavailable resources or explicitly choose a supported playback profile"
		return Snapshot{}, e
	}
	out := c.doc
	out.Resources = make(map[string]Resource, len(c.used))
	for key := range c.used {
		out.Resources[key] = c.doc.Resources[key]
	}
	if p != Portable {
		out.Stops = slices.Clone(out.Stops)
		for i := range out.Stops {
			out.Stops[i].Note = ""
		}
	}
	if p == Standard {
		out.Handlers = slices.Clone(out.Handlers)
		for i := range out.Handlers {
			out.Handlers[i].Source = ""
			out.Handlers[i].Public = false
		}
	}
	b, err := out.Bytes()
	if err != nil {
		return Snapshot{}, err
	}
	fresh, err := Decode(ctx, b)
	if err != nil {
		return Snapshot{}, err
	}
	defer fresh.Close()
	return fresh.live.doc, nil
}
