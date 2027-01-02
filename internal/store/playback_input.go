package store

import (
	"bytes"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

// LoadPlayback reads only the supplied bytes. In particular a dropped JSON
// file cannot name a source tree or ask the host to resolve an external path.
// The archive route shares the desktop decoder and checksums. Its byte slice
// must remain immutable for the lifetime of lazy asset references.
func LoadPlayback(data []byte, l dzs.Limits, route string) (*Plan, error) {
	var p *Plan
	var err error
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		if int64(len(data)) > l.Structure*4 {
			return nil, dzs.Fail("LIMIT_EXCEEDED", "/json")
		}
		doc, e := dzs.ReadJSON(data)
		if e != nil {
			return nil, issue("INVALID_JSON", "/file")
		}
		if Has(doc, "sourceFormat") {
			return nil, dzs.Fail("UNSUPPORTED_FORMAT", "/sourceFormat")
		}
		if _, e = dzs.SplitJSON(doc); e != nil {
			return nil, e
		}
		if doc, e = Migrate(doc); e != nil {
			return nil, e
		}
		compactPaths(doc, "")
		if p, err = Compile(doc); err == nil {
			err = ValidateReferences(p)
		}
		if err == nil {
			err = ValidateMedia(doc)
		}
	} else {
		a, e := dzs.OpenSnapshot(data, l)
		if e != nil {
			return nil, e
		}
		// The snapshot holds no file handle. Close discards decompressed entries,
		// which are read again on demand from the immutable bytes.
		defer a.Close()
		return LoadPlaybackArchive(a, route)
	}
	return publicPlayback(p, route, err)
}

// LoadPlaybackArchive checks the entire author file before projecting
// public playback. The caller owns the archive and its backing storage.
func LoadPlaybackArchive(a *dzs.Archive, route string) (*Plan, error) {
	p, err := compileRecords(a, true, nil, true)
	return publicPlayback(p, route, err)
}

func publicPlayback(p *Plan, route string, err error) (*Plan, error) {
	if err != nil {
		return nil, err
	}
	if route != "" {
		if p, err = p.Route(route, false); err != nil {
			return nil, err
		}
	}
	p, err = p.InteractivePlayback(true)
	if err != nil {
		return nil, err
	}
	// The player reconstructs its own rows from the public tracks. Keeping
	// the editor's persistent and visible snapshots would retain a second
	// state history (including unexported author metadata). Playback owns
	// independent step slices for the root, spans and public child plans.
	discardEditorRows(p.Steps)
	for _, v := range Obj(Obj(p.Doc["meta"])["x-subplans"]) {
		if child, ok := v.(*Plan); ok {
			discardEditorRows(child.Steps)
		}
	}
	return p, nil
}

func discardEditorRows(steps []Step) {
	for i := range steps {
		steps[i].P, steps[i].S = State{}, State{}
		discardEditorRows(steps[i].Span)
	}
}
