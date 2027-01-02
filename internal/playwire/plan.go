// Package playwire projects a public playback plan for web transport. The
// authoritative sampler still receives a normal store.Plan. Bindings in a
// browser use action indices and never inspect numerical interpolation keys.
package playwire

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"maps"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/series"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

const MaxBytes = 256 << 20
const minBlock = 32 << 10

var ErrInvalid = errors.New("INVALID_PACKED_PLAN")
var fields = [...]struct {
	name string
	kind series.Kind
}{
	{"shapeKeys", series.Contours}, {"keys", series.Keys}, {"path", series.Points}, {"lookPath", series.Points},
}

// Plan is also used when a local file hands off a public copy to its
// presenter window. Its original file, private data and history stay local.
type Plan struct {
	*store.Plan
	Series []byte `json:"series,omitempty"`
}

// Project never edits live tracks or per-scene maps. The transport replaces
// dense fields with their negated block lengths, not arbitrary references.
// A decoder therefore cannot fan one small input out to unbounded copies.
func Project(p *store.Plan) Plan {
	var data transfer
	cp := project(p, &data, true)
	if data.overflow || data.Len() < minBlock {
		return Plan{p, nil}
	}
	return Plan{cp, data.Bytes()}
}

// Append each block once, with geometric growth even for millions of
// vertices. The per-field workspace is reused for the next property.
type transfer struct {
	bytes.Buffer
	series.Scratch
	overflow bool
}

func project(p *store.Plan, data *transfer, root bool) *store.Plan {
	clone := *p
	clone.Steps = steps(p.Steps, data)
	if root {
		meta := store.Obj(p.Doc["meta"])
		subs := store.Obj(meta["x-subplans"])
		if len(subs) > 0 {
			clone.Doc = maps.Clone(p.Doc)
			m := maps.Clone(meta)
			clone.Doc["meta"] = m
			next := maps.Clone(subs)
			m["x-subplans"] = next
			for _, k := range slices.Sorted(maps.Keys(subs)) {
				if q, ok := subs[k].(*store.Plan); ok && q != nil {
					next[k] = project(q, data, false)
				}
			}
		}
	}
	return &clone
}
func steps(src []store.Step, data *transfer) []store.Step {
	if data.overflow {
		return src
	}
	list := slices.Clone(src)
	for i := range list {
		s := &list[i]
		s.Motion = slices.Clone(s.Motion)
		for j := range s.Motion {
			spec := s.Motion[j].Spec
			var copy store.O
			for _, f := range fields {
				v := spec[f.name]
				if v == nil {
					continue
				}
				raw := data.Pack(f.kind, v)
				if len(raw) == 0 {
					continue
				}
				if copy == nil {
					copy = maps.Clone(spec)
					s.Motion[j].Spec = copy
				}
				copy[f.name] = -len(raw)
				if data.Len() > MaxBytes-len(raw) {
					data.overflow = true
					return src
				}
				data.Write(raw)
			}
		}
		s.Span = steps(s.Span, data)
	}
	return list
}

// Split accepts only the versioned, exact-length format. No part of this
// transport is used to open arbitrary user files.
func Split(b []byte) ([]byte, []byte, error) {
	if len(b) < 8 || len(b) > MaxBytes || string(b[:4]) != "DZP1" {
		return nil, nil, ErrInvalid
	}
	n := int(binary.LittleEndian.Uint32(b[4:]))
	if n <= 0 || n > len(b)-8 {
		return nil, nil, ErrInvalid
	}
	return b[8 : 8+n], b[8+n:], nil
}
func header(doc []byte) [8]byte {
	var h [8]byte
	copy(h[:], "DZP1")
	binary.LittleEndian.PutUint32(h[4:], uint32(len(doc)))
	return h
}
func Join(doc, series []byte) []byte {
	h := header(doc)
	return slices.Concat(h[:], doc, series)
}

// Write streams the same bytes to an encoder without joining the entire
// JSON document and the numeric columns in an intermediate allocation.
func Write(w io.Writer, doc, series []byte) error {
	h := header(doc)
	for _, part := range [][]byte{h[:], doc, series} {
		if len(part) == 0 {
			continue
		}
		if n, err := w.Write(part); err != nil {
			return err
		} else if n != len(part) {
			return io.ErrShortWrite
		}
	}
	return nil
}

// Restore is called after parsing the typed subplans and before building
// any motions. All fields are consumed in exactly the order of Project.
func Restore(p *store.Plan, b []byte) error {
	if len(b) > MaxBytes {
		return ErrInvalid
	}
	var work series.Scratch
	budget := 128 << 20
	var walk func([]store.Step, int) error
	walk = func(list []store.Step, depth int) error {
		if depth > 8 {
			return ErrInvalid
		}
		for i := range list {
			for _, m := range list[i].Motion {
				for _, f := range fields {
					length, ok := m.Spec[f.name].(float64)
					if !ok {
						continue
					}
					if length >= 0 || length < -float64(len(b)) || length != float64(int(length)) {
						return ErrInvalid
					}
					n := -int(length)
					value, ok := work.Decode(f.kind, b[:n], true, 6, &budget)
					if !ok {
						return ErrInvalid
					}
					m.Spec[f.name] = value
					b = b[n:]
				}
			}
			if len(list[i].Span) > 0 {
				if err := walk(list[i].Span, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if e := walk(p.Steps, 0); e != nil {
		return e
	}
	subs := store.Obj(store.Obj(p.Doc["meta"])["x-subplans"])
	for _, k := range slices.Sorted(maps.Keys(subs)) {
		q, ok := subs[k].(*store.Plan)
		if !ok || q == nil {
			return ErrInvalid
		}
		if e := walk(q.Steps, 0); e != nil {
			return e
		}
	}
	if len(b) != 0 {
		return ErrInvalid
	}
	return nil
}
