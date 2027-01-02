package core

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

// Each registry publishes whole packages under one lock. Code belonging to a
// provider is never called with the registry lock held.
type Engine struct {
	mu           sync.Mutex
	ctx          context.Context
	stop         context.CancelFunc
	closed       bool
	done         chan struct{}
	jobs         sync.WaitGroup
	packages     map[string]*registration
	exports      map[string]*entry
	scenes       map[*Scene]bool
	capabilities []string
}
type entry struct {
	impl  Provider
	desc  Descriptor
	owner *registration
}
type registration struct {
	pkg                Identity
	entries            []*entry
	policy             string
	fingerprint        string
	handles, borrowers int
	drained            chan struct{}
}

// Group is a single atomic registration. Policy identifies the authority
// of the provider (including source and scope), separate from its content.
type Group struct {
	Package      Identity
	Providers    []Provider
	Policy       string
	Capabilities []string
}

func New(capabilities ...string) *Engine {
	ctx, cancel := context.WithCancel(context.Background())
	all := append(Capabilities(), capabilities...)
	slices.Sort(all)
	return &Engine{ctx: ctx, stop: cancel, done: make(chan struct{}), exports: map[string]*entry{}, packages: map[string]*registration{}, scenes: map[*Scene]bool{}, capabilities: slices.Compact(all)}
}
func (e *Engine) Capabilities() []string { return slices.Clone(e.capabilities) }

func conflict(ref, msg string) error {
	d := contract.Error("export_conflict", "exports", msg)
	d.Ref = ref
	d.Hint = "keep the current registration or use a separate engine"
	return d
}

func (e *Engine) Register(p Provider) (*Mount, error) {
	if p == nil {
		return nil, invalid("provider", "missing provider")
	}
	return e.Attach(context.Background(), Group{Package: p.Describe().Package, Providers: []Provider{p}})
}

func (e *Engine) prepare(ctx context.Context, g Group) (*registration, error) {
	if !g.Package.Valid() || len(g.Providers) == 0 || len(g.Providers) > 4096 || !contract.Label(g.Policy, 2048) {
		return nil, invalid(g.Package.ID, "invalid registration")
	}
	available := append(e.Capabilities(), g.Capabilities...)
	r := &registration{pkg: g.Package, policy: g.Policy, drained: make(chan struct{})}
	ids := map[string]Descriptor{}
	for _, p := range g.Providers {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if p == nil {
			return nil, invalid(g.Package.ID, "nil provider")
		}
		d := p.Describe()
		if err := d.Check(); err != nil {
			return nil, diag(err, d.Ref())
		}
		if d.Package != g.Package {
			return nil, conflict(d.Ref(), "provider belongs to another package")
		}
		if _, ok := ids[d.ID]; ok {
			return nil, conflict(d.Ref(), "duplicate export")
		}
		d, err := contract.Copy(d)
		if err != nil {
			return nil, err
		}
		if miss := Missing(d.Requires, available); len(miss) > 0 && d.Unavailable == nil {
			d.Unavailable = NotSupported(d.Ref(), miss)
		}
		if _, ok := p.(Converter); ok && d.OutputSchema == nil {
			return nil, invalid(d.Ref(), "conversion result schema required")
		}
		ids[d.ID] = d
		r.entries = append(r.entries, &entry{impl: p, desc: d, owner: r})
	}
	var err error
	r.fingerprint, err = contract.Hash(ids)
	return r, err
}

// Attach publishes validated groups together. Reattaching the exact same
// group takes another reference without replacing the previous authority.
func (e *Engine) Attach(ctx context.Context, groups ...Group) (*Mount, error) {
	if len(groups) == 0 || len(groups) > 256 {
		return nil, invalid("packages", "invalid package count")
	}
	regs := map[string]*registration{}
	for _, g := range groups {
		if regs[g.Package.ID] != nil {
			return nil, conflict(g.Package.ID, "package supplied twice")
		}
		r, err := e.prepare(ctx, g)
		if err != nil {
			return nil, err
		}
		regs[r.pkg.ID] = r
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return nil, closed()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ids := contract.Sorted(regs)
	for _, id := range ids {
		r := regs[id]
		if old := e.packages[id]; old != nil {
			if old.pkg != r.pkg || old.policy != r.policy || old.fingerprint != r.fingerprint {
				return nil, conflict(id, "different package, exports, or authorization")
			}
			regs[id] = old
		}
	}
	h := &Mount{engine: e}
	for _, id := range ids {
		r := regs[id]
		if r.handles == 0 {
			e.packages[id] = r
			for _, x := range r.entries {
				e.exports[x.desc.Ref()] = x
			}
		}
		r.handles++
		h.refs = append(h.refs, r)
		h.drain = append(h.drain, r.drained)
	}
	return h, nil
}

// Mount represents one lease. Wait also observes jobs or scenes holding
// the same registration after the last mount has disappeared.
type Mount struct {
	engine *Engine
	refs   []*registration
	drain  []chan struct{}
	once   sync.Once
}

func (r *registration) detached() {
	if r.handles == 0 && r.borrowers == 0 {
		r.entries = nil
		close(r.drained)
	}
}
func (e *Engine) remove(r *registration) {
	delete(e.packages, r.pkg.ID)
	for _, ent := range r.entries {
		delete(e.exports, ent.desc.Ref())
	}
	r.handles = 0
	r.detached()
}
func (h *Mount) Close() error {
	h.once.Do(func() {
		e := h.engine
		e.mu.Lock()
		defer e.mu.Unlock()
		for _, r := range h.refs {
			if r.handles > 0 {
				r.handles--
				if r.handles == 0 {
					e.remove(r)
				}
			}
		}
		h.refs = nil
		h.engine = nil
	})
	return nil
}
func (h *Mount) Wait(ctx context.Context) error {
	for _, done := range h.drain {
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (e *Engine) Close() error {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		<-e.done
		return nil
	}
	e.closed = true
	for _, r := range e.packages {
		e.remove(r)
	}
	e.mu.Unlock()
	e.stop()
	e.jobs.Wait()
	e.mu.Lock()
	scenes := make([]*Scene, 0, len(e.scenes))
	for s := range e.scenes {
		scenes = append(scenes, s)
	}
	e.mu.Unlock()
	for _, s := range scenes {
		_ = s.Close()
	}
	close(e.done)
	return nil
}

func (e *Engine) lookup(ref string) (*entry, error) {
	if e.closed {
		return nil, closed()
	}
	if x := e.exports[ref]; x != nil {
		return x, nil
	}
	var found *entry
	short := !strings.Contains(ref, "/")
	for _, x := range e.exports {
		if short && x.desc.ID == ref || x.desc.Locked() == ref {
			if found != nil {
				return nil, conflict(ref, "short name is ambiguous")
			}
			found = x
		}
	}
	if found == nil {
		d := contract.Error("missing_dependency", "export", "export is not mounted")
		d.Ref = ref
		d.Hint = "mount the exact package containing this export"
		return nil, d
	}
	return found, nil
}
func (e *Engine) List() []Descriptor {
	e.mu.Lock()
	a := make([]Descriptor, 0, len(e.exports))
	for _, id := range contract.Sorted(e.exports) {
		a = append(a, e.exports[id].desc)
	}
	e.mu.Unlock()
	out, _ := contract.Copy(a)
	return out
}
func (e *Engine) Describe(ref string) (Descriptor, error) {
	e.mu.Lock()
	x, err := e.lookup(ref)
	e.mu.Unlock()
	if err != nil {
		return Descriptor{}, err
	}
	return contract.Copy(x.desc)
}

type task struct {
	entry  *entry
	cancel func()
	ctx    context.Context
	engine *Engine
}

func (e *Engine) begin(ctx context.Context, ref string) (*task, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	x, err := e.lookup(ref)
	if err != nil {
		return nil, err
	}
	if x.desc.Unavailable != nil {
		return nil, contract.Explain(x.desc.Unavailable)
	}
	e.jobs.Add(1)
	x.owner.borrowers++
	next, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(e.ctx, cancel)
	return &task{x, func() { stop(); cancel() }, next, e}, nil
}
func (t *task) release(s *Scene) {
	e := t.engine
	e.mu.Lock()
	defer e.mu.Unlock()
	if s != nil {
		delete(e.scenes, s)
	}
	r := t.entry.owner
	r.borrowers--
	r.detached()
}
func (t *task) end(kept bool) {
	t.cancel()
	if !kept {
		t.release(nil)
	}
	t.engine.jobs.Done()
}

func (e *Engine) Build(ctx context.Context, ref string, input Object) (*Scene, error) {
	t, err := e.begin(ctx, ref)
	if err != nil {
		return nil, err
	}
	kept := false
	defer func() { t.end(kept) }()
	x := t.entry
	b, ok := x.impl.(Builder)
	if !ok {
		return nil, invalid(ref, "use the data or conversion interface for this export")
	}
	v, err := x.desc.Input.Resolve(input)
	if err != nil {
		return nil, diag(err, ref)
	}
	hash, err := contract.Hash(v)
	if err != nil {
		return nil, err
	}
	if err := t.ctx.Err(); err != nil {
		return nil, err
	}
	doc, err := b.Build(t.ctx, v)
	if err != nil {
		return nil, diag(err, ref)
	}
	if err = t.ctx.Err(); err != nil {
		return nil, err
	}
	doc.Source = &Origin{Package: x.desc.Package, Export: x.desc.ID, Definition: x.desc.Definition, InputHash: hash, Dependencies: x.desc.Dependencies}
	if x.desc.Portability == "host" {
		doc.HostOnly = append(slices.Clone(doc.HostOnly), ref)
	}
	result, err := Open(t.ctx, doc)
	if err != nil {
		d := diag(err, ref)
		if d.Code == "invalid_input" {
			d.Code = "invalid_output"
		}
		return nil, d
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || t.ctx.Err() != nil {
		_ = result.Close()
		return nil, context.Canceled
	}
	e.scenes[result] = true
	result.release = func() { t.release(result) }
	kept = true
	return result, nil
}
func (e *Engine) Read(ctx context.Context, ref string) ([]byte, error) {
	t, err := e.begin(ctx, ref)
	if err != nil {
		return nil, err
	}
	defer t.end(false)
	r, ok := t.entry.impl.(Reader)
	if !ok {
		return nil, invalid(ref, "no readable payload")
	}
	b, err := r.Read(t.ctx)
	if err != nil {
		return nil, diag(err, ref)
	}
	if err = t.ctx.Err(); err != nil {
		return nil, err
	}
	if len(b) > MaxBytes {
		return nil, contract.Error("budget_exceeded", ref, "payload too large")
	}
	return slices.Clone(b), nil
}
func (e *Engine) Convert(ctx context.Context, ref string, input Object) (any, error) {
	t, err := e.begin(ctx, ref)
	if err != nil {
		return nil, err
	}
	defer t.end(false)
	p, ok := t.entry.impl.(Converter)
	if !ok {
		return nil, invalid(ref, "no converter")
	}
	d := t.entry.desc
	v, err := d.Input.Resolve(input)
	if err != nil {
		return nil, diag(err, ref)
	}
	out, err := p.Convert(t.ctx, v)
	if err != nil {
		return nil, diag(err, ref)
	}
	if err = t.ctx.Err(); err != nil {
		return nil, err
	}
	out, err = contract.Copy(out)
	if err != nil {
		return nil, err
	}
	if err = d.OutputSchema.Validate(out); err != nil {
		return nil, contract.Error("invalid_output", ref, err.Error())
	}
	return out, nil
}
