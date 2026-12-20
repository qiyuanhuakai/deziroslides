package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
)

// A process owns at most one working draft. It never saves to the project
// path. Work on immutable snapshots off the UI thread, with a bounded delay
// even when the author never stops typing.
type Drafts struct {
	dir, current                string
	mu                          sync.Mutex
	pending                     Snapshot
	last, generation, published uint64
	dirty                       bool
	timer                       *time.Timer
	closed                      bool
	alert                       func(error)
}
type Draft struct {
	ID       string `json:"id"`
	Modified int64  `json:"modified"`
	Bytes    int64  `json:"bytes"`
}

var draftName = regexp.MustCompile(`^([0-9]{1,10})-[a-f0-9-]{36}\.deziro\.json$`)

func NewDrafts(dir string, alert func(error)) *Drafts {
	return &Drafts{dir: dir, current: filepath.Join(dir, fmt.Sprintf("%d-%s.deziro.json", os.Getpid(), uuid.NewString())), alert: alert}
}
func (d *Drafts) Schedule(r Snapshot) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || r.Revision == d.last && d.dirty == r.Dirty {
		return
	}
	d.dirty = r.Dirty
	d.last = r.Revision
	d.pending = r
	if !r.Dirty {
		d.generation++
		if d.timer != nil {
			d.timer.Stop()
			d.timer = nil
		}
		d.pending = Snapshot{}
		_ = os.Remove(d.current)
		return
	}
	if d.timer == nil {
		d.timer = time.AfterFunc(1250*time.Millisecond, d.write)
	}
}
func (d *Drafts) write() {
	d.mu.Lock()
	r := d.pending
	epoch := d.generation
	d.pending = Snapshot{}
	d.timer = nil
	d.mu.Unlock()
	if !r.Dirty {
		return
	}
	data, err := json.Marshal(r.Doc)
	if err == nil {
		err = os.MkdirAll(d.dir, 0700)
	}
	// Stage large documents off the UI thread. A save or close invalidates
	// all in-flight writes. Never publish an older draft over a newer one.
	stage := d.current + "." + strconv.FormatUint(r.Revision, 10)
	if err == nil {
		err = AtomicWrite(stage, data)
	}
	defer os.Remove(stage)
	d.mu.Lock()
	if d.closed || epoch != d.generation || r.Revision <= d.published {
		d.mu.Unlock()
		return
	}
	if err == nil {
		err = os.Rename(stage, d.current)
	}
	if err == nil {
		d.published = r.Revision
	}
	if err != nil && r.Revision == d.last {
		d.last = 0
	}
	d.mu.Unlock()
	if err != nil && d.alert != nil {
		d.alert(err)
	}
}
func (d *Drafts) Close() {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	if d.timer != nil {
		d.timer.Stop()
	}
	d.pending = Snapshot{}
	_ = os.Remove(d.current)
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
func (d *Drafts) Read(id string) (*Plan, error) {
	path, err := d.path(id)
	if err != nil {
		return nil, err
	}
	buf, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	doc, err := Parse(buf)
	if err != nil {
		return nil, err
	}
	project, err := Migrate(doc)
	if err != nil {
		return nil, err
	}
	return Compile(project)
}
func (d *Drafts) Forget(id string) error {
	path, err := d.path(id)
	if err != nil {
		return err
	}
	return os.Remove(path)
}
func (s *Store) Restore(p *Plan) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current, s.saved, s.path = p, nil, ""
	s.revision = serial.Add(1)
	s.undo, s.redo = nil, nil
}
