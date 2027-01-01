package store

import (
	"context"
	"maps"
	"os"
	"slices"
	"sync"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

// An editing frame only needs the selected page and its closure. All global
// operations go through Store.Read, a barrier for the full reverse index.
type pendingOpen struct {
	done   chan struct{}
	cancel context.CancelFunc
	full   *Project
	err    error
}

func (o *Origin) Indexing() bool { return o != nil && o.pending != nil }

func (s *Store) FinishOpening() error {
	s.mu.RLock()
	o := s.origin
	s.mu.RUnlock()
	if !o.Indexing() {
		return nil
	}
	job := o.pending
	<-job.done
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.origin != o {
		return job.err
	}
	if job.err != nil {
		next := *o
		next.pending = nil
		next.ReadOnly = true
		s.origin = &next
		s.path = ""
		return job.err
	}
	p := job.full
	next := p.Origin
	s.current, s.saved, s.origin, s.path = p.Plan, p.Plan, &next, next.Path()
	return nil
}
func (s *Store) Read() Snapshot {
	for {
		r := s.Visible()
		if !r.Origin.Indexing() {
			return r
		}
		_ = s.FinishOpening()
	}
}

// OpenInitial decodes just the first screen, including variable bindings,
// child scenes, tables and fonts, before scanning the remaining records.
// No filesystem extraction or per-page Base64 conversion is involved.
func OpenInitial(path string) (*Project, error) {
	if dzs.Kind(path) != dzs.Presentation {
		return OpenProject(path, false)
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, issue("OPEN_FAILED", "/file")
	}
	legacy := IsJSONFile(f)
	f.Close()
	if legacy {
		return OpenProject(path, false)
	}
	a, e := dzs.Open(path)
	if e != nil {
		return nil, e
	}
	if e = a.CheckKind(path); e != nil {
		a.Close()
		return nil, e
	}
	if e = a.ReadIndex(); e != nil {
		a.Close()
		return nil, e
	}
	if len(List(a.Index["slides"])) < 5 {
		a.Close()
		return openProject(path, false, false, true)
	}
	before, e := a.Source.Stat()
	if e != nil {
		a.Close()
		return nil, issue("OPEN_FAILED", "/file")
	}
	first, e := loadPage(a, Str(Obj(a.Index["entryPoint"])["slideId"]))
	if e != nil {
		// Some legacy authoring records need global numbering or custom layout
		// references. In that case perform a single complete structural pass.
		a.Close()
		return openProject(path, false, false, true)
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &pendingOpen{done: make(chan struct{}), cancel: cancel}
	origin := Origin{Container: a.Package(), Source: path}
	go func() {
		defer close(job.done)
		defer cancel()
		stamp, err := dzs.Stamp(a.Source)
		if err == nil && (before.Size() != stamp.Size || before.ModTime().UnixNano() != stamp.Time) {
			err = issue("CONFLICT", "/file")
		}
		var doc O
		if err == nil && ctx.Err() == nil {
			doc, err = a.MaterializeEditor(ctx)
		}
		var plan *Plan
		if err == nil && ctx.Err() == nil {
			compactPaths(doc, "")
			plan, err = recompile(doc, first)
		}
		if err == nil {
			err = ctx.Err()
		}
		if err == nil {
			err = ValidateReferences(plan)
		}
		if err != nil {
			job.err = err
			return
		}
		full := origin
		full.Fingerprint = stamp
		job.full = &Project{plan, full}
	}()
	opening := origin
	opening.pending = job
	return &Project{first, opening}, nil
}

func loadPage(a *dzs.Archive, id string) (*Plan, error) {
	d := Copy(Obj(a.Index["header"]))
	indexed := map[dependency]O{}
	for _, kind := range []string{"slides", "scenes", "datasets"} {
		for _, v := range List(a.Index[kind]) {
			row := Obj(v)
			indexed[dependency{kind, Str(row["id"])}] = row
		}
	}
	if Has(a.Index, "assets") {
		d["assets"] = a.Assets()
	}
	loaded := map[dependency]O{}
	queue := []dependency{{"slides", id}}
	for _, kind := range []string{"themes", "masters", "layouts", "variables", "references"} {
		for _, raw := range List(d[kind]) {
			dependencies(d, kind, Obj(raw), func(ref dependency) {
				if indexed[ref] != nil {
					queue = append(queue, ref)
				}
			})
		}
	}
	for len(queue) > 0 {
		key := queue[0]
		queue = queue[1:]
		if loaded[key] != nil {
			continue
		}
		row := indexed[key]
		if row == nil {
			return nil, issue("MISSING_DEPENDENCY", "/"+key.collection, key.id)
		}
		read := a.Record
		if key.collection == "scenes" {
			read = a.EditorScene
		}
		item, e := read(row)
		if e != nil {
			return nil, e
		}
		if key.collection == "scenes" {
			compactScene(item)
		}
		loaded[key] = item
		dependencies(d, key.collection, item, func(ref dependency) {
			if indexed[ref] != nil && loaded[ref] == nil {
				queue = append(queue, ref)
			}
		})
	}
	for _, kind := range []string{"slides", "scenes", "datasets"} {
		if !Has(a.Index, kind) {
			continue
		}
		rows := []any{}
		for _, row := range List(a.Index[kind]) {
			if v := loaded[dependency{kind, Str(Obj(row)["id"])}]; v != nil {
				rows = append(rows, v)
			}
		}
		d[kind] = rows
	}
	pruneMembership(d)
	result, e := Compile(d)
	if e != nil {
		return nil, e
	}
	return result, ValidateReferences(result)
}

// The cached thumbnail path never crosses the bridge. A new edit invalidates
// stored previews until that revision is successfully saved again.
func (r Snapshot) ThumbnailBytes(id string) []byte {
	if r.Dirty || r.Origin == nil {
		return nil
	}
	file := r.Origin.Container
	if file.Archive == nil {
		return nil
	}
	if row := Find(file.Index, "slides", id); row != nil {
		return file.Archive.Preview(dzs.ThumbPath(Str(row["path"])))
	}
	return nil
}

type Prefetch struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

func (p *Prefetch) Start(r Snapshot, id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	if r.Book == nil || r.Origin.Indexing() {
		return
	}
	page, ok := r.Book.Page(id)
	if !ok {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	go func() {
		defer cancel()
		for _, idx := range []int{page.Number, page.Number - 2} {
			if idx < 0 || idx >= len(r.Book.Pages) {
				continue
			}
			sc := r.Book.Scenes[r.Book.Pages[idx].SceneID()]
			for _, key := range slices.Sorted(maps.Keys(Obj(Obj(sc.Doc["meta"])["x-assets"]))) {
				if ctx.Err() != nil {
					return
				}
				record := r.Book.Get("assets", key)
				if b, ok := record["data"].(*dzs.Blob); ok && b.Size() <= 8<<20 {
					if _, done, e := b.Acquire(); e == nil {
						done()
					}
				}
			}
		}
	}()
}
