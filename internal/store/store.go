package store

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

var serial atomic.Uint64

type Snapshot struct {
	*Plan
	Revision          uint64
	Dirty, Undo, Redo bool
	Path              string
	Origin            *Origin
}
type Store struct {
	mu             sync.RWMutex
	current, saved *Plan
	undo, redo     []*Plan
	revision       uint64
	path           string
	origin         *Origin
}

func New(d O, path string) (*Store, error) {
	p, e := Compile(d)
	if e != nil {
		return nil, e
	}
	return &Store{origin: &Origin{}, current: p, saved: p, path: path, revision: serial.Add(1)}, nil
}

// PreviewBaseline returns only the immutable snapshot corresponding to the
// supplied on-disk archive. Undo, pending edits and queued saves may all hold
// different plans. A template instance or a recovery copy has no such baseline.
func (s *Store) PreviewBaseline(c dzs.Package) *Plan {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if c.Archive == nil || s.origin == nil || s.origin.Container.Archive != c.Archive ||
		s.path == "" || c.ID != s.origin.ID() || c.Archive.Meta["documentId"] != c.ID {
		return nil
	}
	return s.saved
}

func (s *Store) Visible() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return Snapshot{s.current, s.revision, s.current != s.saved, len(s.undo) > 0, len(s.redo) > 0, s.path, s.origin}
}
func (s *Store) Load(d O, path string) error {
	p, err := Compile(d)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.origin.Indexing() {
		s.origin.pending.cancel()
	}
	s.current, s.saved, s.path = p, p, path
	s.origin = &Origin{}
	s.revision = serial.Add(1)
	s.undo, s.redo = nil, nil
	return nil
}
func (s *Store) Change(rev uint64, preview bool, edit func(O, *Plan) error) (uint64, error) {
	return s.change(rev, preview, edit, nil)
}
func (s *Store) change(rev uint64, preview bool, edit func(O, *Plan) error, check func(*Plan, *Plan) error) (uint64, error) {
	r := s.Read()
	if r.Revision != rev {
		return r.Revision, issue("CONFLICT", "/expected_revision")
	}
	if r.Origin != nil && r.Origin.ReadOnly {
		return r.Revision, issue("READ_ONLY", "/file")
	}
	d := Copy(r.Doc)
	if err := edit(d, r.Plan); err != nil {
		return rev, err
	}
	if reflect.DeepEqual(d, r.Doc) {
		return rev, nil
	}
	p, err := recompile(d, r.Plan)
	if err != nil {
		return rev, err
	}
	if check != nil {
		if err = check(r.Plan, p); err != nil {
			return rev, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.revision != rev {
		return s.revision, issue("CONFLICT", "/expected_revision")
	}
	if !preview {
		s.undo = append(s.undo, r.Plan)
		if len(s.undo) > 100 {
			s.undo = append([]*Plan{}, s.undo[len(s.undo)-100:]...)
		}
		s.redo = nil
		s.current = p
		s.revision = serial.Add(1)
	}
	return s.revision, nil
}
func (s *Store) History(redo bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.history(redo)
}
func (s *Store) HistoryAt(rev uint64, redo bool) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rev != s.revision {
		return s.revision, issue("CONFLICT", "/expected_revision")
	}
	s.history(redo)
	return s.revision, nil
}
func (s *Store) history(redo bool) bool {
	from, to := &s.undo, &s.redo
	if redo {
		from, to = to, from
	}
	if len(*from) == 0 {
		return false
	}
	*to = append(*to, s.current)
	i := len(*from) - 1
	s.current = (*from)[i]
	(*from)[i] = nil
	*from = (*from)[:i]
	s.revision = serial.Add(1)
	return true
}

// AtomicWrite keeps the previous project intact if writing or syncing fails.
func AtomicWrite(path string, data []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".deziro-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(data); e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func (s *Store) Save(path string) error {
	if r := s.Visible(); dzs.Kind(path) != "" || r.Origin != nil && r.Origin.GitSource {
		return s.SaveProject(context.Background(), path, SaveOptions{})
	}
	r := s.Read()
	if r.Origin.ReadOnly || r.Origin.Legacy || r.Origin.Container.Kind != "" {
		return issue("KIND_MISMATCH", "/file")
	}
	data, e := json.MarshalIndent(r.Doc, "", "  ")
	if e != nil {
		return e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Revision != s.revision {
		return issue("CONFLICT", "/expected_revision")
	}
	if e = AtomicWrite(path, append(data, '\n')); e != nil {
		return e
	}
	s.path = path
	s.saved = r.Plan
	return nil
}
