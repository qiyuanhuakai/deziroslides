// Package resource bounds the memory owned by resident presentation caches.
// The budget concerns retained application data. It is not a process RSS limit.
package resource

import (
	"container/list"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

const MiB = int64(1 << 20)

type Kind string

const (
	Pixels     Kind = "pixels"
	Traces     Kind = "traceMasks"
	Encoded    Kind = "encoded"
	Thumbnails Kind = "thumbnails"
	Previews   Kind = "previews"
	SVG        Kind = "svg"
	Charts     Kind = "charts"
	Layouts    Kind = "layouts"
	Surfaces   Kind = "surfaces"
	Textures   Kind = "gpuEstimate"
	Scenes     Kind = "scenes"
	Codec      Kind = "codec"
)

var shares = map[Kind]int64{Pixels: 64, Traces: 72, Encoded: 24, Thumbnails: 13, Previews: 5, SVG: 12, Charts: 4, Layouts: 7, Surfaces: 14, Textures: 12, Scenes: 9, Codec: 4}

// Scope 0 is only for immutable content-addressed values. View-specific data
// (in particular MyGo bitmaps with mutable mip levels) stays in its own scope.
type Scope uint64

var next atomic.Uint64

func NewScope() Scope { return Scope(next.Add(1)) }

type Key struct {
	Kind  Kind
	Owner Scope
	ID    any
}
type entry struct {
	key    Key
	value  any
	n      int64
	pins   int
	reused bool
	used   time.Time
	pos    *list.Element
}
type flight struct {
	waiters int
	result  *entry
	done    chan struct{}
	err     error
}
type Usage struct {
	Active    int64  `json:"activeBytes"`
	Cold      int64  `json:"evictableBytes"`
	Pending   int64  `json:"inFlightBytes"`
	Limit     int64  `json:"softLimitBytes"`
	Hits      uint64 `json:"hits"`
	Misses    uint64 `json:"misses"`
	Evictions uint64 `json:"evictions"`
}

func (u *Usage) total() int64 { return u.Active + u.Cold + u.Pending }

type Stats struct {
	Limit    int64             `json:"budgetBytes"`
	Total    int64             `json:"totalBytes"`
	Peak     int64             `json:"peakBytes"`
	Pressure bool              `json:"pressure"`
	ByKind   map[Kind]Usage    `json:"categories"`
	Reasons  map[string]uint64 `json:"evictionCount"`
}

type visibleSet struct {
	kind  Kind
	since time.Time
}

type Pool struct {
	visible            map[Scope]visibleSet
	mu                 sync.Mutex
	entries            map[Key]*entry
	work               map[Key]*flight
	lru                list.List
	scoped             map[Scope]int64
	stats              map[Kind]*Usage
	reasons            map[string]uint64
	total, peak, limit int64
	pressure           bool
}

func NewPool(limit int64) *Pool {
	p := &Pool{entries: map[Key]*entry{}, work: map[Key]*flight{}, stats: map[Kind]*Usage{}, scoped: map[Scope]int64{}, reasons: map[string]uint64{}}
	p.Resize(limit)
	return p
}

var Shared = NewPool(128 * MiB)

func (p *Pool) usage(k Kind) *Usage {
	u := p.stats[k]
	if u == nil {
		u = &Usage{Limit: max(1, p.limit*max(1, shares[k])/100)}
		p.stats[k] = u
	}
	return u
}
func (p *Pool) Resize(n int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.limit = max(1, n)
	for k, v := range shares {
		p.usage(k).Limit = max(1, p.limit*v/100)
		p.trimKind(k)
	}
	p.trimLocked()
}
func (p *Pool) Limit() int64 { p.mu.Lock(); defer p.mu.Unlock(); return p.limit }

// Resident returns a cheap aggregate for the runtime pacer.
func (p *Pool) Resident() int64 { p.mu.Lock(); defer p.mu.Unlock(); return p.total }
func (p *Pool) Snapshot() Stats {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := Stats{Limit: p.limit, Total: p.total, Peak: p.peak, Pressure: p.pressure, ByKind: map[Kind]Usage{}, Reasons: map[string]uint64{}}
	for k, v := range p.stats {
		out.ByKind[k] = *v
	}
	for k, v := range p.reasons {
		out.Reasons[k] = v
	}
	return out
}

// CanRetain estimates whether an optional cache entry can grow by extra
// bytes without displacing the inputs that make the next frame fast.
// It is an admission hint. Reserve and Put still enforce the shared budget.
func (p *Pool) CanRetain(k Kind, extra int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	u := p.usage(k)
	return !p.pressure && extra >= 0 && extra <= u.Limit-u.total() && extra <= p.limit-p.total
}

func (p *Pool) PrefetchOK() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.pressure && p.total < p.limit*9/10
}
func (p *Pool) unlink(e *entry, reason string) {
	if p.entries[e.key] == e {
		delete(p.entries, e.key)
		p.scoped[e.key.Owner] -= e.n
		if p.scoped[e.key.Owner] == 0 {
			delete(p.scoped, e.key.Owner)
		}
	}
	if e.pos != nil {
		p.lru.Remove(e.pos)
		e.pos = nil
	}
	if e.pins > 0 {
		return
	}
	u := p.usage(e.key.Kind)
	p.total -= e.n
	u.Cold -= e.n
	e.value = nil
	u.Evictions++
	p.reasons[reason]++
}

// A large pool must not become an archive of decoded pages. Trim the
// over-limit category first, ignoring transient decode scratch here. Scratch
// still counts against the process-wide limit in trimLocked.
func (p *Pool) trimKind(k Kind) {
	u := p.usage(k)
	if u.Cold == 0 || u.Cold+u.Active <= u.Limit {
		return
	}
	target := u.Limit * 4 / 5
	for pos := p.lru.Back(); pos != nil && u.Cold+u.Active > target; {
		e := pos.Value.(*entry)
		pos = pos.Prev()
		if e.pins == 0 && e.key.Kind == k {
			p.unlink(e, "category")
		}
	}
}
func (p *Pool) trimLocked() {
	if p.total > p.limit {
		p.pressure = true
	}
	if !p.pressure {
		return
	}
	low := p.limit * 4 / 5
	// Prefer entries from over-budget classes, then evict in true LRU order.
	for pass := 0; pass < 2 && p.total > low; pass++ {
		for prev := p.lru.Back(); prev != nil && p.total > low; {
			e := prev.Value.(*entry)
			prev = prev.Prev()
			u := p.usage(e.key.Kind)
			if e.pins == 0 && (pass != 0 || u.total() > u.Limit) {
				p.unlink(e, "pressure")
			}
		}
	}
	if p.total <= low {
		p.pressure = false
	}
}

// BeginVisible protects assets of the active presentation step from
// idle sweeping while the speaker pauses. They remain fully charged and
// eligible for eviction by the normal byte limits. Begin the next step
// before looking up its resources, so old inputs can expire independently.
func (p *Pool) BeginVisible(scope Scope, kind Kind) {
	if scope == 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.visible == nil {
		p.visible = make(map[Scope]visibleSet)
	}
	p.visible[scope] = visibleSet{kind, time.Now()}
}

// Forget detaches entries immediately. A live frame keeps its pinned values
// until its last lease is released, even if the same key has since been reused.
func (p *Pool) Forget(scope Scope) {
	if scope == 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.visible, scope)
	for k := range p.work {
		if k.Owner == scope {
			delete(p.work, k)
		}
	}
	for k, e := range p.entries {
		if k.Owner == scope {
			p.unlink(e, "close")
		}
	}
	p.trimLocked()
}

// TrimScope preserves lower limits on a specific owner, e.g. an archive
// opened in constrained mode, in addition to the shared process budget.
func (p *Pool) TrimScope(scope Scope, limit int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	total := p.scoped[scope]
	if total <= limit {
		return
	}
	for pos := p.lru.Back(); pos != nil && total > limit; {
		e := pos.Value.(*entry)
		pos = pos.Prev()
		if e.pins == 0 && e.key.Owner == scope {
			total -= e.n
			p.unlink(e, "scope")
		}
	}
}
func (p *Pool) Drop(key Key) {
	p.mu.Lock()
	delete(p.work, key)
	defer p.mu.Unlock()
	if e := p.entries[key]; e != nil {
		p.unlink(e, "replaced")
	}
	p.trimLocked()
}
func (p *Pool) TrimIdle(before time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for l := p.lru.Back(); l != nil; {
		e := l.Value.(*entry)
		l = l.Prev()
		if e.pins == 0 && e.used.Before(before) {
			p.unlink(e, "idle")
		}
	}
	p.trimLocked()
}

// Scans through a deck benefit from keeping recent decoded pixels until
// the burst ends. Prefer dropping one-pass pages, then reusable page content.
// The sweep never invalidates a leased buffer or a recorded draw command.
func (p *Pool) Sweep(now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var latest time.Time
	if first := p.lru.Front(); first != nil {
		latest = first.Value.(*entry).used
	}
	for pos := p.lru.Back(); pos != nil; {
		e := pos.Value.(*entry)
		pos = pos.Prev()
		if e.pins > 0 {
			continue
		}
		if v, ok := p.visible[e.key.Owner]; ok && e.key.Kind == v.kind && !e.used.Before(v.since) {
			continue
		}
		age := now.Sub(e.used)
		ttl := 15 * time.Second
		if e.reused {
			ttl = 36 * time.Second
		}
		if now.Sub(latest) > 3*time.Second {
			ttl = 3 * time.Second
			if e.reused {
				ttl = 9 * time.Second
			}
		}
		if e.key.Kind == Surfaces {
			ttl = min(ttl, 4*time.Second)
		}
		if age > ttl {
			p.unlink(e, "idle")
		}
	}
	p.trimLocked()
}

// Contains probes without promoting entries or reporting a hit.
func (p *Pool) Contains(key Key) bool { p.mu.Lock(); defer p.mu.Unlock(); return p.entries[key] != nil }
func (p *Pool) TryLease(key Key) *Lease {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.entries[key] == nil {
		return nil
	}
	return p.pin(p.find(key))
}

func (p *Pool) remember(key Key, value any, cost int64) *entry {
	if old := p.entries[key]; old != nil {
		p.unlink(old, "replaced")
	}
	cost = max(cost, 1)
	e := &entry{key: key, n: cost, value: value, used: time.Now()}
	e.pos = p.lru.PushFront(e)
	p.entries[key] = e
	p.scoped[key.Owner] += cost
	p.total += cost
	p.peak = max(p.peak, p.total)
	p.usage(key.Kind).Cold += cost
	return e
}

func (p *Pool) find(key Key) *entry {
	u := p.usage(key.Kind)
	e := p.entries[key]
	if e == nil {
		u.Misses++
		return nil
	}
	u.Hits++
	e.reused = true
	e.used = time.Now()
	p.lru.MoveToFront(e.pos)
	return e
}
func (p *Pool) Lookup(key Key) (any, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e := p.find(key); e != nil {
		return e.value, true
	}
	return nil, false
}
func (p *Pool) Put(key Key, value any, cost int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.work, key)
	p.remember(key, value, cost)
	p.trimKind(key.Kind)
	p.trimLocked()
}
func (p *Pool) pending(k Kind, n int64) {
	p.usage(k).Pending += n
	p.total += n
	p.peak = max(p.peak, p.total)
	p.trimLocked()
}

// Reserve accounts for a bounded scratch or encoder allocation. The return
// value may also be called on cancellation and error paths.
func (p *Pool) Reserve(k Kind, n int64) func() {
	if n <= 0 {
		return func() {}
	}
	p.mu.Lock()
	p.pending(k, n)
	p.mu.Unlock()
	return sync.OnceFunc(func() { p.mu.Lock(); p.pending(k, -n); p.mu.Unlock() })
}

type Lease struct {
	p      *Pool
	e      *entry
	closed atomic.Bool
}

func (p *Pool) pin(e *entry) *Lease {
	if e.pins == 0 {
		u := p.usage(e.key.Kind)
		u.Cold -= e.n
		u.Active += e.n
	}
	e.pins++
	return &Lease{p: p, e: e}
}
func (l *Lease) Value() any { return l.e.value }
func (l *Lease) Release() {
	if l == nil || l.closed.Swap(true) {
		return
	}
	p, e := l.p, l.e
	p.mu.Lock()
	defer p.mu.Unlock()
	e.pins--
	if e.pins == 0 {
		u := p.usage(e.key.Kind)
		u.Active -= e.n
		u.Cold += e.n
		if e.pos == nil {
			p.unlink(e, "released")
		} else {
			e.used = time.Now()
			p.lru.MoveToFront(e.pos)
		}
		p.trimKind(e.key.Kind)
		p.trimLocked()
	}
}

// Acquire coalesces decodes of one source. Work happens without the lock.
// Each waiter gets its own lease. Failed loads are never cached.
func (p *Pool) Acquire(key Key, scratch int64, load func() (any, int64, error)) (*Lease, error) {
	p.mu.Lock()
	if p.entries[key] != nil {
		l := p.pin(p.find(key))
		p.mu.Unlock()
		return l, nil
	}
	if f := p.work[key]; f != nil {
		f.waiters++
		p.mu.Unlock()
		<-f.done
		if f.err != nil {
			return nil, f.err
		}
		// Charge a pin before waking the waiters. Even an oversized decode can
		// be shared if the first consumer releases it before the next wakes.
		return &Lease{p: p, e: f.result}, nil
	}
	p.usage(key.Kind).Misses++
	f := &flight{done: make(chan struct{})}
	p.work[key] = f
	scratch = max(0, scratch)
	p.pending(key.Kind, scratch)
	p.mu.Unlock()

	var v any
	var size int64
	var err error
	var failed any
	func() {
		defer func() { failed = recover() }()
		v, size, err = load()
	}()
	if failed != nil {
		err = errors.New("resource load interrupted")
	}
	p.mu.Lock()
	p.pending(key.Kind, -scratch)
	var l *Lease
	current := p.work[key] == f
	if err == nil {
		if current {
			f.result = p.remember(key, v, size)
		} else {
			// Forget, Drop or Put superseded this load. Honor the original
			// request without reviving the old entry or replacing a newer one.
			size = max(1, size)
			f.result = &entry{key: key, value: v, n: size}
			p.total += size
			p.peak = max(p.peak, p.total)
			p.usage(key.Kind).Cold += size
		}
		l = p.pin(f.result)
		if f.waiters > 0 {
			f.result.pins += f.waiters
			f.result.reused = true
			p.usage(key.Kind).Hits += uint64(f.waiters)
		}

		p.trimKind(key.Kind)
		p.trimLocked()
	}
	if current {
		delete(p.work, key)
	}
	f.err = err
	close(f.done)
	p.mu.Unlock()
	if failed != nil {
		panic(failed)
	}
	return l, err
}

// Table gives each renderer a private namespace within the shared byte budget.
// Values become eligible for eviction as soon as the current call releases them.
type Table[K comparable, V any] struct {
	Owner Scope
	Kind  Kind
}

func (t Table[K, V]) Get(id K) (V, bool) {
	v, ok := Shared.Lookup(Key{t.Kind, t.Owner, id})
	if !ok {
		var zero V
		return zero, false
	}
	return v.(V), true
}
func (t Table[K, V]) Put(id K, v V, n int64) { Shared.Put(Key{t.Kind, t.Owner, id}, v, n) }
func (t Table[K, V]) Drop(id K)              { Shared.Drop(Key{t.Kind, t.Owner, id}) }

// Flight and surface estimates are reported separately from driver memory.
func (p *Pool) Measure(scope Scope, k Kind) (entries int64, n int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for key, e := range p.entries {
		if key.Owner == scope && key.Kind == k {
			entries++
			n += e.n
		}
	}
	return
}

// Pick the retained-data budget from a conservative fraction of available
// memory and physical render area. A user cap or a low-memory machine wins.
func Recommend(available, screenPixels int64, windows int, capMB int) int64 {
	target := min(256*MiB, 112*MiB+min(max(0, screenPixels), 12<<20)*int64(6+3*min(windows, 3)))
	if available > 0 {
		target = min(target, max(32*MiB, available/12))
	}
	if capMB > 0 {
		target = min(target, int64(capMB)*MiB)
	}
	return max(24*MiB, target)
}
