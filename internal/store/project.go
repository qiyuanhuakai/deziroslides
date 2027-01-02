package store

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

// Origin stays with the workspace, not in the editable model. A copy carries
// all unknown extension records, but never acquires the template's save path.
type Origin struct {
	sessionID      string
	pending        *pendingOpen
	Container      dzs.Package
	Source         string
	Fingerprint    dzs.Fingerprint
	SourceMode     bool
	ReadOnly       bool
	Legacy         bool
	GitSource      bool
	V1             bool
	Protected      []string
	RecoverySource string
}
type Project struct {
	*Plan
	Origin Origin
}

func (o Origin) Kind() string {
	if o.Container.Kind == "" {
		return dzs.Presentation
	}
	return o.Container.Kind
}
func (o Origin) ID() string { return o.Container.ID }
func (o Origin) Path() string {
	if o.Legacy || o.ReadOnly || o.Kind() != dzs.Presentation && !o.SourceMode {
		return ""
	}
	return o.Source
}
func (o Origin) Suggest(title string) string {
	if o.Legacy && o.Source != "" {
		return SuggestDZS(o.Source)
	}
	if o.Kind() != dzs.Presentation && o.SourceMode {
		return o.Source
	}
	if o.Source != "" && !o.ReadOnly {
		return o.Source
	}
	if clean := SafeFilename(title); clean != "" {
		return clean + ".dzs"
	}
	return "Slides.dzs"
}
func SafeFilename(title string) string {
	s := strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune("\\/:*?\"<>|", r) {
			return '-'
		}
		return r
	}, title))
	s = strings.Trim(s, ". ")
	rr := []rune(s)
	if len(rr) > 96 {
		s = string(rr[:96])
	}
	if !filepath.IsLocal(s) {
		return ""
	}
	return s
}
func SuggestDZS(path string) string {
	name := strings.TrimSuffix(path, filepath.Ext(path))
	if strings.HasSuffix(strings.ToLower(name), ".deziro") {
		name = name[:len(name)-len(".deziro")]
	}
	suggested := name + ".dzs"
	for i := 2; i <= 10000; i++ {
		if _, err := os.Lstat(suggested); err != nil {
			return suggested
		}
		suggested = fmt.Sprintf("%s (%d).dzs", name, i)
	}
	return name + "-" + uuid.NewString() + ".dzs"
}

func IsJSONFile(f *os.File) bool {
	r := bufio.NewReader(io.NewSectionReader(f, 0, 4096))
	for {
		b, e := r.ReadByte()
		if e != nil {
			return false
		}
		switch b {
		case ' ', '\t', '\n', '\r':
			continue
		case '{':
			return true
		default:
			return false
		}
	}
}

// OpenForExport performs full validation while retaining the same compact,
// immutable trajectory representation used by the editor and local player.
func OpenForExport(path string) (*Project, error) { return openProject(path, true, false, true) }

func OpenProject(path string, full bool) (*Project, error) { return OpenProjectMode(path, full, false) }
func OpenProjectMode(path string, full, inspectMismatch bool) (*Project, error) {
	return openProject(path, full, inspectMismatch, false)
}
func openProject(path string, full, inspectMismatch, compact bool) (*Project, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, issue("OPEN_FAILED", "/file")
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, issue("OPEN_FAILED", "/file")
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, issue("UNSAFE_PATH", "/file")
	}
	if IsJSONFile(f) {
		defer f.Close()
		if dzs.Kind(abs) != "" {
			return nil, dzs.Fail("KIND_MISMATCH", "/file", "JSON", ".deziro.json")
		}
		if info.Size() > dzs.Desktop().Structure*4 {
			return nil, dzs.Fail("LIMIT_EXCEEDED", "/json")
		}
		raw, e := io.ReadAll(io.LimitReader(f, info.Size()+1))
		if e != nil || int64(len(raw)) != info.Size() {
			return nil, issue("OPEN_FAILED", "/file")
		}
		doc, e := dzs.ReadJSON(raw)
		if e != nil {
			return nil, issue("INVALID_JSON", "/file")
		}
		if v := Str(doc["schemaVersion"]); v != "" && v != "1.0.0" && v != PresentationVersion {
			return nil, dzs.Fail("UNSUPPORTED_VERSION", "/schemaVersion")
		}
		var container dzs.Package
		gitSource := Has(doc, "sourceFormat")
		if gitSource {
			doc, container, e = dzs.ReadGit(abs, doc)
		} else {
			container, e = dzs.SplitJSON(doc)
		}
		if e != nil {
			return nil, e
		}
		wasV1 := doc["schemaVersion"] == "1.0.0"
		doc, e = Migrate(doc)
		if e != nil {
			return nil, e
		}
		p, e := Compile(doc)
		if e != nil {
			return nil, e
		}
		if full {
			if e = ValidateReferences(p); e != nil {
				return nil, e
			}
			if e = ValidateMedia(doc); e != nil {
				return nil, e
			}
		}
		stamp, e := dzs.Stamp(f)
		if e != nil {
			return nil, e
		}
		if stamp.Digest != dzs.Sum(raw) {
			return nil, issue("CONFLICT", "/file")
		}
		return &Project{p, Origin{Legacy: !gitSource, GitSource: gitSource, Container: container, V1: wasV1, Source: path, Fingerprint: stamp, Protected: []string{path}}}, nil
	}
	f.Close()
	a, e := dzs.Open(abs)
	if e != nil {
		return nil, e
	}
	success := false
	defer func() {
		if !success {
			a.Close()
		}
	}()
	mismatch := a.CheckKind(path)
	if mismatch != nil && (!inspectMismatch || !dzs.Is(mismatch, "KIND_MISMATCH")) {
		return nil, mismatch
	}
	p, e := compileRecords(a, full, nil, compact)
	if e != nil {
		return nil, e
	}
	stamp, e := dzs.Stamp(a.Source)
	if e != nil {
		return nil, e
	}
	success = true
	origin := Origin{Source: path, Container: a.Package(), Fingerprint: stamp, ReadOnly: mismatch != nil}
	if origin.ReadOnly {
		origin.Protected = []string{path}
	}
	return &Project{p, origin}, nil
}

// SingleCanvas returns the original v1 playback shape from the already
// checked snapshot. Never reopen a mutable path after format detection.
func (p *Project) SingleCanvas() (*Plan, error) {
	if !p.Origin.V1 {
		return p.Plan, nil
	}
	d := maps.Clone(p.Doc)
	scene := Obj(List(d["scenes"])[0])
	d["base"], d["steps"], d["schemaVersion"] = scene["base"], scene["steps"], "1.0.0"
	for _, key := range []string{"slides", "scenes", "sections"} {
		delete(d, key)
	}
	return Compile(d)
}

// A write must pass exactly the same decoder, media, dependency and schema
// checks as a reopen. Only previously compiled records that compare equal
// after decoding can reuse validation, even when the file was just written.
func compileReadback(a *dzs.Archive, full bool, prior *Plan) (*Plan, error) {
	return compileRecords(a, full, prior, prior != nil && prior.Book != nil)
}

// Playback and editor snapshots own immutable paths. Conversion and general
// archive callers still receive ordinary JSON arrays. Both paths perform the
// same archive, media, schema and reference checks.
func compileRecords(a *dzs.Archive, full bool, prior *Plan, compact bool) (*Plan, error) {
	var d O
	var e error
	if compact {
		d, e = a.MaterializeEditor(context.Background())
	} else {
		d, e = a.Materialize()
	}
	if e != nil {
		return nil, e
	}
	if full {
		if e = a.Verify(); e != nil {
			return nil, e
		}
		if e = ValidateMedia(d); e != nil {
			return nil, e
		}
	}
	if compact {
		compactPaths(d, "")
	}
	if prior != nil && prior.Book != nil && d["schemaVersion"] == PresentationVersion {
		if records, ok := d["scenes"].([]any); ok {
			d["scenes"], _ = shareTree(prior.Doc["scenes"], records)
		}
	}
	p, e := recompile(d, prior)
	if e != nil {
		return nil, e
	}
	if e = ValidateReferences(p); e != nil {
		return nil, e
	}
	return p, nil
}
func ValidateReferences(p *Plan) error {
	if p.Book == nil {
		return nil
	}
	for _, w := range p.Book.Warnings {
		if w.Code == "MISSING_ASSET" {
			return issue("MISSING_DEPENDENCY", w.Path, w.IDs...)
		}
	}
	return nil
}
func (p *Project) Instance() (*Project, error) {
	if p.Origin.Kind() != dzs.Template || p.Origin.ReadOnly {
		return nil, issue("KIND_MISMATCH", "/kind")
	}
	c := p.Origin.Container
	c.ID = uuid.NewString()
	c.Kind = dzs.Presentation
	c.Created = dzs.Writer
	c.Entry = O{"slideId": c.Entry["slideId"]}
	d := Copy(WithoutRecordings(p.Doc))
	d["origins"] = O{"/": "template"}
	plan, e := Compile(d)
	if e != nil {
		return nil, e
	}
	return &Project{plan, Origin{Container: c, Protected: []string{p.Origin.Source}}}, nil
}

func verifyContainer(prior *Plan) func(*os.File) error {
	return func(f *os.File) error {
		st, e := f.Stat()
		if e != nil {
			return dzs.Fail("WRITE_FAILED", "/file")
		}
		a, e := dzs.OpenReader(f, st.Size(), dzs.Desktop())
		if e != nil {
			return e
		}
		defer a.Close()
		_, e = compileReadback(a, true, prior)
		return e
	}
}
func ValidateTarget(path string, kind string, overwrite bool) error {
	if dzs.Kind(path) != kind {
		return dzs.Fail("KIND_MISMATCH", "/destination", kind, dzs.Ext(kind))
	}
	if overwrite {
		if st, e := os.Lstat(path); e == nil {
			if !st.Mode().IsRegular() {
				return dzs.Fail("UNSAFE_PATH", "/destination")
			}
			existing, e := dzs.Open(path)
			if e != nil {
				return e
			}
			defer existing.Close()
			if e = existing.CheckKind(path); e != nil {
				return e
			}
			if e = existing.Verify(); e != nil {
				return e
			}
		}
	}
	return nil
}
func WriteProject(ctx context.Context, t dzs.Transaction, d O, p dzs.Package) error {
	return writeProject(ctx, t, d, p, nil)
}

// A captured editor snapshot is already compiled. Raw imports and conversions
// have no such plan. In both cases verifyContainer reads back the new archive,
// checks every entry and compiles the on-disk data before the atomic swap.
func writeProject(ctx context.Context, t dzs.Transaction, d O, p dzs.Package, plan *Plan) error {
	if err := ValidateTarget(t.Path, p.Kind, t.Overwrite); err != nil {
		return err
	}
	if t.Expected == nil {
		b, e := dzs.Baseline(t.Path)
		if e != nil {
			return e
		}
		t.Expected = &b
	}
	if plan == nil {
		var e error
		plan, e = Compile(d)
		if e != nil {
			return e
		}
	}
	if e := ValidateReferences(plan); e != nil {
		return e
	}
	t.Write = func(w io.Writer) error { return p.Write(ctx, w, d) }
	t.Validate = verifyContainer(plan)
	return t.Run(ctx)
}
func ExportJSON(ctx context.Context, t dzs.Transaction, d O, p dzs.Package) error {
	if !strings.HasSuffix(strings.ToLower(t.Path), ".deziro.json") {
		return dzs.Fail("KIND_MISMATCH", "/destination", "JSON", ".deziro.json")
	}
	out, err := p.JSONDocument(ctx, d)
	if err != nil {
		return err
	}
	t.Write = func(w io.Writer) error {
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	}
	t.Validate = func(f *os.File) error {
		st, err := f.Stat()
		if err != nil {
			return err
		}
		if st.Size() > dzs.Desktop().Structure*4 {
			return dzs.Fail("LIMIT_EXCEEDED", "/json")
		}
		raw, err := io.ReadAll(f)
		if err != nil {
			return err
		}
		next, err := dzs.ReadJSON(raw)
		if err != nil {
			return err
		}
		if _, err = dzs.SplitJSON(next); err != nil {
			return err
		}
		logical, err := Migrate(next)
		if err != nil {
			return err
		}
		// A single-canvas source can only be emitted if its v2 migration
		// reproduces the entire presentation, including extension fields.
		if next["schemaVersion"] == "1.0.0" {
			a, e := json.Marshal(d)
			if e != nil {
				return e
			}
			b, e := json.Marshal(logical)
			if e != nil {
				return e
			}
			if !bytes.Equal(a, b) {
				return dzs.Fail("WRITE_FAILED", "/json")
			}
		}
		_, err = Compile(logical)
		return err
	}
	return t.Run(ctx)
}

func (s *Store) Adopt(p *Project) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.origin.Indexing() {
		s.origin.pending.cancel()
	}
	s.current, s.saved = p.Plan, p.Plan
	s.path = p.Origin.Path()
	o := p.Origin
	if o.ID() == "" {
		o.sessionID = uuid.NewString()
	}
	s.origin = &o
	s.revision = serial.Add(1)
	s.undo = nil
	s.redo = nil
}

// CheckSource binds a file-based batch to the snapshot that was validated.
// Interactive Save As deliberately remains able to rescue an old copy.
func (o Origin) CheckSource(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	stamp, err := dzs.Baseline(o.Source)
	if err != nil || !stamp.Exists() || !stamp.Equal(o.Fingerprint) {
		return issue("CONFLICT", "/source")
	}
	if o.GitSource {
		return o.Container.CheckGitSource(ctx, o.Source)
	}
	return nil
}

type SaveOptions struct {
	VerifySource    bool
	Revision        uint64
	Overwrite, Copy bool
	Previews        map[string][]byte
	BeforeCommit    func()
	CoverSlide      *string
	Expected        *dzs.Fingerprint
	Directory       os.FileInfo
}

func (s *Store) SaveProject(ctx context.Context, path string, opt SaveOptions) error {
	r := s.Read()
	if opt.Revision == 0 {
		opt.Revision = r.Revision
	}
	return s.SaveSnapshot(ctx, path, r, opt)
}

// SaveSnapshot writes the immutable editor state captured before preview
// rendering. Local edits and undo preserve Origin. Opening a new document or
// committing another save replaces Origin, even when the path is unchanged.
// Callers that specify Revision additionally require an exact live revision.
func (s *Store) SaveSnapshot(ctx context.Context, path string, r Snapshot, opt SaveOptions) error {
	if r.Plan == nil || r.Origin == nil || r.Origin.Indexing() || opt.Revision != 0 && r.Revision != opt.Revision {
		return issue("CONFLICT", "/expected_revision")
	}
	if r.Origin.ReadOnly {
		return issue("READ_ONLY", "/file")
	}
	if r.Origin.RecoverySource != "" && pathDigest(path) == r.Origin.RecoverySource {
		return issue("CONFLICT", "/source")
	}
	same := dzs.SamePath(path, r.Path)
	if opt.Copy && same {
		return issue("CONFLICT", "/destination")
	}
	c := r.Origin.Container
	if c.Kind == "" {
		c = dzs.New(dzs.Presentation)
	}
	if c.Kind != dzs.Presentation && !r.Origin.SourceMode {
		return issue("READ_ONLY", "/kind")
	}
	if r.Origin.ID() == "" && r.Origin.sessionID != "" {
		c.ID = r.Origin.sessionID
	} else if !same && (opt.Copy || r.Path != "") {
		c.ID = uuid.NewString()
		c.Created = dzs.Writer
	}
	c.Previews = opt.Previews
	if opt.CoverSlide != nil {
		c.Meta = Copy(c.Meta)
		if *opt.CoverSlide == "" {
			delete(c.Meta, "x-coverSlideId")
		} else {
			c.Meta["x-coverSlideId"] = *opt.CoverSlide
		}
	}
	t := dzs.Transaction{Path: path, Directory: opt.Directory, Expected: opt.Expected, Overwrite: opt.Overwrite || same, Protect: r.Origin.Protected}
	if same {
		t.Expected = &r.Origin.Fingerprint
		path = r.Path
		t.Path = r.Path
	}
	gitSave := same && r.Origin.GitSource
	t.Commit = func(swap func() (dzs.Fingerprint, error)) error {
		if opt.BeforeCommit != nil {
			opt.BeforeCommit()
		}
		if opt.VerifySource {
			if err := r.Origin.CheckSource(ctx); err != nil {
				return err
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.origin != r.Origin || s.path != r.Path || opt.Revision != 0 && (s.revision != r.Revision || s.current != r.Plan) {
			return issue("CONFLICT", "/expected_revision")
		}
		stamp, e := swap()
		if e != nil {
			return e
		}
		// Keep old snapshots on their original read handles. Future saves can
		// raw-copy even previously edited entries from the newly installed archive.
		if !gitSave {
			next, err := dzs.Open(path)
			if err == nil {
				if err = next.ReadIndex(); err == nil {
					c = next.Package()
				} else {
					next.Close()
				}
			}
		}
		s.path = path
		s.saved = r.Plan
		if r.DocumentID() != c.ID {
			copies := map[*Plan]*Plan{}
			rebind := func(plan *Plan) *Plan {
				if plan == nil || len(List(plan.Doc["recordings"])) == 0 {
					return plan
				}
				if rebound := copies[plan]; rebound != nil {
					return rebound
				}
				doc := recordingDomain(plan.Doc, c.ID)
				next := *plan
				next.Doc = doc
				if plan.Book != nil {
					book := *plan.Book
					book.Collections = maps.Clone(book.Collections)
					book.Collections["recordings"], _ = indexCollection(List(doc["recordings"]), "/recordings")
					next.Book = &book
				}
				copies[plan] = &next
				return &next
			}
			s.current = rebind(s.current)
			s.saved = rebind(s.saved)
			for _, stack := range [][]historyEntry{s.undo, s.redo} {
				for i := range stack {
					stack[i].rebind(c.ID, rebind)
				}
			}
		}
		s.origin = &Origin{GitSource: gitSave, Container: c, Source: path, Fingerprint: stamp, SourceMode: r.Origin.SourceMode, Protected: r.Origin.Protected, RecoverySource: r.Origin.RecoverySource}
		return nil
	}
	if gitSave {
		if err := ValidateReferences(r.Plan); err != nil {
			return err
		}
		return c.SaveGit(ctx, t, r.Doc)
	}
	// A Save As forks the package identity. Reassociate private recordings
	// in the destination without mutating a snapshot still used by a reader.
	if len(List(r.Doc["recordings"])) > 0 {
		return WriteProject(ctx, t, recordingDomain(r.Doc, c.ID), c)
	}
	return writeProject(ctx, t, r.Doc, c, r.Plan)
}

// Kind-aware codes cross IPC without carrying user text or absolute paths.
func FileError(err error) *Problem {
	var p *Problem
	var z *dzs.Error
	switch {
	case errors.As(err, &z):
		return issue(z.Code, z.Path, z.IDs...)
	case errors.As(err, &p):
		return issue(p.Code, p.Path, p.IDs...)
	case errors.Is(err, context.Canceled):
		return issue("CANCELLED", "/file")
	default:
		return issue("WRITE_FAILED", "/file")
	}
}

// CommitExport prevents publishing a background derivation of a stale
// revision. The operation cannot change the editor's saved baseline.
func (s *Store) CommitExport(r Snapshot, swap func() (dzs.Fingerprint, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != r.Plan || s.revision != r.Revision || s.origin != r.Origin {
		return issue("CONFLICT", "/expected_revision")
	}
	_, e := swap()
	return e
}
