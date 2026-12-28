package store

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/google/uuid"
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
	undo, redo     []historyEntry
	stamp          uint64
	revision       uint64
	path           string
	origin         *Origin
}

func New(d O, path string) (*Store, error) {
	p, e := Compile(d)
	if e != nil {
		return nil, e
	}
	return &Store{origin: &Origin{sessionID: uuid.NewString()}, current: p, saved: p, path: path, revision: serial.Add(1)}, nil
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
	s.origin = &Origin{sessionID: uuid.NewString()}
	s.revision = serial.Add(1)
	s.undo, s.redo = nil, nil
	s.stamp = 0
	return nil
}
func (s *Store) Change(rev uint64, preview bool, edit func(O, *Plan) error) (uint64, error) {
	return s.change(rev, preview, edit, nil)
}

// Arrange is reserved for the local automatic layout command. The actor
// comes from the operation itself, never from a field in a document.
func (s *Store) Arrange(rev uint64, scene string, edit func(O, *Plan) error) (uint64, error) {
	return s.changeAs(rev, false, "layout", func(d O, p *Plan) error {
		local, err := p.Local("", scene)
		if err != nil {
			return err
		}
		return EditLocal(d, "", scene, func(o O) error { return edit(o, local) })
	}, nil)
}
func (s *Store) change(rev uint64, preview bool, edit func(O, *Plan) error, check func(*Plan, *Plan) error) (uint64, error) {
	return s.changeAs(rev, preview, "human", edit, check)
}

// ChangeScene exposes only the fields EditLocal lends to a scene edit.
// Keep other scenes immutable and shared, including their large motion paths.
func (s *Store) ChangeScene(rev uint64, scene string, edit func(O, *Plan) error) (uint64, error) {
	return s.editScene(rev, sceneDraft{id: scene}, edit)
}

// ChangeProperties is for property/offset patches only. Mutable records are
// still private. Dense coordinate arrays remain immutable; callers that edit
// individual path points must use ChangeScene instead.
func (s *Store) ChangeProperties(rev uint64, scene string, edit func(O, *Plan) error) (uint64, error) {
	return s.editScene(rev, sceneDraft{id: scene, keepPaths: true}, edit)
}

type sceneDraft struct {
	id        string
	keepPaths bool
}

func (s *Store) editScene(rev uint64, draft sceneDraft, edit func(O, *Plan) error) (uint64, error) {
	scene := draft.id
	return s.changeDraft(rev, false, "human", draft, func(d O, p *Plan) error {
		local, err := p.Local("", scene)
		if err != nil {
			return err
		}
		return EditLocal(d, "", scene, func(doc O) error { return edit(doc, local) })
	}, nil)
}

func editableDocument(doc O, scope sceneDraft) O {
	scene := scope.id
	if scene == "" || doc["schemaVersion"] != PresentationVersion {
		return Copy(doc)
	}
	draft := maps.Clone(doc)
	scenes := slices.Clone(List(doc["scenes"]))
	draft["scenes"] = scenes
	for i, v := range scenes {
		if Obj(v)["id"] == scene {
			scenes[i] = copyObject(Obj(v), scope.keepPaths)
			break
		}
	}
	// EditLocal may expose these header records to the callback. markOrigins
	// also writes to the root journal for metadata and component changes.
	for _, k := range []string{"meta", "entities", "components", "origins"} {
		if v, ok := doc[k]; ok {
			draft[k] = clone(v)
		}
	}
	return draft
}

func (s *Store) changeAs(rev uint64, preview bool, source string, edit func(O, *Plan) error, check func(*Plan, *Plan) error) (uint64, error) {
	return s.changeDraft(rev, preview, source, sceneDraft{}, edit, check)
}
func (s *Store) changeDraft(rev uint64, preview bool, source string, scope sceneDraft, edit func(O, *Plan) error, check func(*Plan, *Plan) error) (uint64, error) {
	r := s.Read()
	if r.Revision != rev {
		return r.Revision, issue("CONFLICT", "/expected_revision")
	}
	if r.Origin != nil && r.Origin.ReadOnly {
		return r.Revision, issue("READ_ONLY", "/file")
	}
	d := editableDocument(r.Doc, scope)
	if err := edit(d, r.Plan); err != nil {
		return rev, err
	}
	compactPaths(d, scope.id)
	if source == "ai" && d["schemaVersion"] == PresentationVersion {
		retainOrigins(r.Doc, d)
	}
	if sameJSON(d, r.Doc) {
		return rev, nil
	}
	if source != "" && d["schemaVersion"] == PresentationVersion {
		markOrigins(d, Differences(r.Doc, d), source)
	}
	shareTree(r.Doc, d)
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
		s.undo = append(s.undo, s.archiveCurrent())
		s.stamp = 0
		if len(s.undo) > 100 {
			s.undo[0] = historyEntry{}
			s.undo = s.undo[1:]
		}
		s.redo = nil
		s.trimPlans()
		s.current = p
		s.revision = serial.Add(1)
	}
	return s.revision, nil
}
func (s *Store) History(redo bool) bool {
	changed, _ := s.ManualHistory(redo)
	return changed
}
func (s *Store) ManualHistory(redo bool) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.history(redo, false)
}
func (s *Store) HistoryAt(rev uint64, redo bool) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rev != s.revision {
		return s.revision, issue("CONFLICT", "/expected_revision")
	}
	_, err := s.history(redo, true)
	return s.revision, err
}
func (s *Store) history(redo, check bool) (bool, error) {
	from, to := &s.undo, &s.redo
	if redo {
		from, to = to, from
	}
	if len(*from) == 0 {
		return false, nil
	}
	i := len(*from) - 1
	next, err := (*from)[i].restore(s.current)
	if err != nil {
		return false, err
	}
	if check {
		if err = enforceFields(s.current, next, Differences(s.current.Doc, next.Doc), Task{}, nil); err != nil {
			return false, err
		}
	}
	*to = append(*to, s.archiveCurrent())
	s.stamp = (*from)[i].stamp
	s.current = next
	(*from)[i] = historyEntry{}
	*from = (*from)[:i]
	s.trimPlans()
	s.revision = serial.Add(1)
	return true, nil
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
