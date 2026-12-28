package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

// A process owns at most one working draft. It never saves to the project
// path. Work on immutable snapshots off the UI thread, with a bounded delay
// even when the author never stops typing.
type Drafts struct {
	dir, current, session, documentID, sourceKey string
	previous                                     string
	origin                                       *Origin
	waiting                                      time.Time
	next                                         uint64
	writer                                       sync.Mutex
	mu                                           sync.Mutex
	pending                                      Snapshot
	last, generation, published                  uint64
	dirty                                        bool
	timer                                        *time.Timer
	closed                                       bool
	alert                                        func(error)
}
type Draft struct {
	ID       string `json:"id"`
	Modified int64  `json:"modified"`
	Bytes    int64  `json:"bytes"`
}

var draftName = regexp.MustCompile(`^([0-9]{1,10})-[a-f0-9-]{36}(?:\.deziro\.json|-[a-f0-9-]{36}-[a-f0-9]{16}\.dzs)$`)

const checkpointKey = "x-local-checkpoint"
const debounce = 2 * time.Second
const maxInterval = 30 * time.Second

func pathDigest(path string) string {
	if path == "" {
		return ""
	}
	abs, e := filepath.Abs(path)
	if e != nil {
		return ""
	}
	if runtime.GOOS == "windows" {
		abs = strings.ToLower(abs)
	}
	return dzs.Sum([]byte(abs))
}
func NewDrafts(dir string, alert func(error)) *Drafts {
	return &Drafts{dir: dir, session: uuid.NewString(), alert: alert}
}
func (d *Drafts) reset() {
	d.published = 0
	d.generation++
	d.next++
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	d.pending = Snapshot{}
	d.waiting = time.Time{}
}
func (d *Drafts) cancel() {
	d.reset()
	if d.previous != "" {
		_ = os.Remove(d.previous)
		d.previous = ""
	}
	if d.current != "" {
		_ = os.Remove(d.current)
	}
}
func (d *Drafts) Schedule(r Snapshot) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || r.Revision == d.last && d.dirty == r.Dirty && r.Origin == d.origin {
		return
	}
	d.dirty = r.Dirty
	d.last = r.Revision
	if r.Origin != d.origin {
		if r.Dirty && r.Path != "" {
			// A background save changed the disk baseline while the author
			// kept editing. Keep the last checkpoint until its replacement
			// is durable, including when Save As changed the draft name.
			if d.published != 0 {
				d.previous = d.current
			}
			d.reset()
		} else {
			d.cancel()
		}
		d.origin = r.Origin
		d.documentID = r.Origin.ID()
		if d.documentID == "" {
			d.documentID = uuid.NewString()
		}
		d.sourceKey = pathDigest(r.Origin.Source)
		if d.sourceKey == "" {
			d.sourceKey = r.Origin.RecoverySource
		}
		if d.sourceKey == "" {
			d.sourceKey = pathDigest(r.Path)
		}
		key := d.sourceKey
		if len(key) < 16 {
			key = dzs.Sum([]byte(d.documentID))
		}
		d.current = filepath.Join(d.dir, fmt.Sprintf("%d-%s-%s-%s.dzs", os.Getpid(), d.session, d.documentID, key[:16]))
	}
	if !r.Dirty {
		d.cancel()
		return
	}
	d.pending = r
	now := time.Now()
	if d.waiting.IsZero() {
		d.waiting = now
	}
	delay := min(debounce, maxInterval-now.Sub(d.waiting))
	if d.timer != nil {
		d.timer.Stop()
	}
	d.next++
	tick := d.next
	d.timer = time.AfterFunc(delay, func() { d.flush(tick) })
}
func (d *Drafts) write() { d.flush(0) }
func (d *Drafts) flush(tick uint64) {
	d.writer.Lock()
	defer d.writer.Unlock()
	d.mu.Lock()
	if d.closed || tick != 0 && tick != d.next {
		d.mu.Unlock()
		return
	}
	r, epoch, dest, sourceKey, id := d.pending, d.generation, d.current, d.sourceKey, d.documentID
	d.pending = Snapshot{}
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	d.waiting = time.Time{}
	d.mu.Unlock()
	if !r.Dirty {
		return
	}
	// Full immutable checkpoints include all new records and media. No local
	// baseline, path identifier or session data enters an author's document.
	c := r.Origin.Container
	c.Kind = dzs.Presentation
	c.ID = id
	c.Previews = nil
	c.Entry = O{"slideId": c.Entry["slideId"]}
	c.Meta = maps.Clone(c.Meta)
	if c.Meta == nil {
		c.Meta = O{}
	}
	fingerprint := r.Origin.Fingerprint
	c.Meta[checkpointKey] = O{"session": d.session, "sourceKey": sourceKey, "revision": strconv.FormatUint(r.Revision, 10), "digest": fingerprint.Digest, "size": fingerprint.Size, "modified": strconv.FormatInt(fingerprint.Time, 10)}
	ctx := context.Background()
	err := os.MkdirAll(d.dir, 0700)
	if err == nil {
		err = (dzs.Transaction{Path: dest, Overwrite: true, Write: func(w io.Writer) error { return c.Write(ctx, w, r.Doc) }, Validate: verifyContainer(r.Plan), Commit: func(swap func() (dzs.Fingerprint, error)) error {
			d.mu.Lock()
			defer d.mu.Unlock()
			if d.closed || epoch != d.generation || r.Revision <= d.published {
				return nil
			}
			_, e := swap()
			if e == nil {
				d.published = r.Revision
				if d.previous != "" && d.previous != dest {
					_ = os.Remove(d.previous)
				}
				d.previous = ""
			}
			return e
		}}).Run(ctx)
	}
	d.mu.Lock()
	report := err != nil && epoch == d.generation && !d.closed
	if report && r.Revision == d.last {
		d.last = 0
	}
	d.mu.Unlock()
	if report && d.alert != nil {
		d.alert(FileError(err))
	}
}
func (d *Drafts) Close() {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	d.cancel()
}
func (d *Drafts) available(id string) bool {
	m := draftName.FindStringSubmatch(id)
	if m == nil {
		return false
	}
	pid, e := strconv.Atoi(m[1])
	return e == nil && pid > 0 && pid != os.Getpid() && !processAlive(pid)
}
func (d *Drafts) List() []Draft {
	result := []Draft{}
	if d == nil {
		return result
	}
	entries, _ := os.ReadDir(d.dir)
	for _, f := range entries {
		if !f.Type().IsRegular() || !d.available(f.Name()) {
			continue
		}
		if info, err := f.Info(); err == nil {
			result = append(result, Draft{f.Name(), info.ModTime().UnixMilli(), info.Size()})
		}
	}
	slices.SortFunc(result, func(a, b Draft) int {
		if a.Modified > b.Modified {
			return -1
		}
		if a.Modified < b.Modified {
			return 1
		}
		return 0
	})
	return result
}
func (d *Drafts) path(id string) (string, error) {
	if d == nil || !d.available(id) {
		return "", errors.New("INVALID_DRAFT")
	}
	path := filepath.Join(d.dir, id)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("INVALID_DRAFT")
	}
	return path, nil
}
func (d *Drafts) Recovered(id string) (*Project, error) {
	path, err := d.path(id)
	if err != nil {
		return nil, err
	}
	p, err := OpenProjectMode(path, true, true)
	if err != nil {
		return nil, err
	}
	c := p.Origin.Container
	cp := Obj(c.Meta[checkpointKey])
	c.Meta = maps.Clone(c.Meta)
	delete(c.Meta, checkpointKey)
	c.ID = uuid.NewString()
	c.Kind = dzs.Presentation
	key := Str(cp["sourceKey"])
	if len(key) != 64 || strings.Trim(key, "0123456789abcdef") != "" {
		key = ""
	}
	return &Project{p.Plan, Origin{Container: c, Protected: []string{path}, RecoverySource: key}}, nil
}
func (d *Drafts) Read(id string) (*Plan, error) {
	p, e := d.Recovered(id)
	if e != nil {
		return nil, e
	}
	return p.Plan, nil
}
func (d *Drafts) Forget(id string) error {
	path, err := d.path(id)
	if err != nil {
		return err
	}
	return os.Remove(path)
}
func (s *Store) Restore(p *Plan) { s.RestoreProject(&Project{Plan: p}) }
func (s *Store) RestoreProject(p *Project) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.origin.Indexing() {
		s.origin.pending.cancel()
	}
	s.current, s.saved, s.path = p.Plan, nil, ""
	o := p.Origin
	s.origin = &o
	s.revision = serial.Add(1)
	s.undo, s.redo = nil, nil
}
