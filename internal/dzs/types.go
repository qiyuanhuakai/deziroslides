// Package dzs implements the bounded DZS 1.0 file format. It does not depend
// on the editor, presentation compiler, or any platform UI.
package dzs

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

type Object = map[string]any

func obj(x any) Object  { o, _ := x.(Object); return o }
func array(x any) []any { a, _ := x.([]any); return a }
func str(x any) string  { v, _ := x.(string); return v }
func number(x any) float64 {
	switch v := x.(type) {
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case float64:
		return v
	}
	return -1
}
func has(o Object, k string) bool { _, ok := o[k]; return ok }
func skip(o Object, fields ...string) Object {
	r := Object{}
loop:
	for k, v := range o {
		for _, f := range fields {
			if k == f {
				continue loop
			}
		}
		r[k] = v
	}
	return r
}

const (
	Presentation = "presentation"
	Template     = "template"
	Scene        = "scene"
	Format       = "DeziroSlides"
	Version      = "1.0"
	Model        = "2.0.0"
	Writer       = "0.5.0-rc.5"
	Manifest     = "manifest.msgpack"
	Document     = "document.msgpack"
	Cover        = "previews/cover.webp"
)

func Kind(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".dzs":
		return Presentation
	case ".dzst":
		return Template
	case ".dzss":
		return Scene
	}
	return ""
}
func Ext(kind string) string {
	switch kind {
	case Presentation:
		return ".dzs"
	case Template:
		return ".dzst"
	case Scene:
		return ".dzss"
	}
	return ""
}

type Error struct {
	Code string   `json:"code"`
	Path string   `json:"path,omitempty"`
	IDs  []string `json:"ids,omitempty"`
}

func (e *Error) Error() string {
	return strings.TrimSpace(fmt.Sprintf("%s %s %s", e.Code, e.Path, strings.Join(e.IDs, ", ")))
}
func Fail(code, path string, ids ...string) error { return &Error{code, path, ids} }
func Is(err error, code string) bool              { var p *Error; return errors.As(err, &p) && p.Code == code }
func invalid(path string) error                   { return Fail("INVALID_CONTAINER", path) }
func limit(path string) error                     { return Fail("LIMIT_EXCEEDED", path) }
func unsafePath() error                           { return Fail("UNSAFE_PATH", "/entries") }
func badDigest(path string) error                 { return Fail("BAD_DIGEST", path) }
func writeFailed(err error) error {
	if noSpace(err) {
		return Fail("WRITE_FAILED", "/output/space")
	}
	if inUse(err) {
		return Fail("CONFLICT", "/file/busy")
	}
	return Fail("WRITE_FAILED", "/output")
}

// Limits are a host policy. No field in an opened file can raise a limit.
type Limits struct {
	Entries, Depth                                                                        int
	Manifest, Structure, Resource, Total, RatioThreshold, Ratio, Pixels, Cache, Directory int64
}

func Desktop() Limits {
	return Limits{Entries: 100000, Depth: 128, Manifest: 32 << 20, Structure: 128 << 20, Resource: 2 << 30, Total: 8 << 30, RatioThreshold: 16 << 20, Ratio: 500, Pixels: 64 << 20, Cache: 64 << 20, Directory: 64 << 20}
}
func (l Limits) size(name string) int64 {
	switch {
	case name == Manifest:
		return l.Manifest
	case strings.HasPrefix(name, "assets/"):
		return l.Resource
	case preview(name):
		return min(l.Structure, 16<<20)
	default:
		return l.Structure
	}
}
func preview(name string) bool { return strings.HasPrefix(name, "previews/") }
