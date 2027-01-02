// Package contract defines the bounded JSON data shared by portable scenes,
// batch operations and optional extension hosts. It has no filesystem,
// display, script or archive dependencies.
package contract

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
)

type Object = map[string]any

// Diagnostic is safe to render without stack traces or source data.
type Diagnostic struct {
	Code    string   `json:"code"`
	Path    string   `json:"path,omitempty"`
	Message string   `json:"message"`
	Ref     string   `json:"ref,omitempty"`
	Missing []string `json:"missing,omitempty"`
	Chain   []string `json:"chain,omitempty"`
	Hint    string   `json:"hint,omitempty"`
}

func (e *Diagnostic) Error() string {
	return strings.Join(slices.DeleteFunc([]string{e.Code, e.Ref, e.Path, e.Message}, func(s string) bool { return s == "" }), ": ")
}
func (e *Diagnostic) Is(err error) bool {
	return e.Code == "cancelled" && err == context.Canceled || e.Code == "timeout" && err == context.DeadlineExceeded
}
func Error(code, path, msg string) *Diagnostic {
	return &Diagnostic{Code: code, Path: path, Message: msg}
}
func Explain(err error) *Diagnostic {
	if err == nil {
		return nil
	}
	var d *Diagnostic
	if errors.As(err, &d) {
		v := *d
		v.Missing = slices.Clone(d.Missing)
		v.Chain = slices.Clone(d.Chain)
		return &v
	}
	code := "invalid_input"
	switch {
	case errors.Is(err, context.Canceled):
		code = "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		code = "timeout"
	case errors.As(err, new(Coded)):
		var c Coded
		if errors.As(err, &c) {
			code = c.ErrorCode()
		}
	}
	return Error(code, "", err.Error())
}

type Coded interface{ ErrorCode() string }

func (e *Diagnostic) ErrorCode() string { return e.Code }
func Code(err error) string {
	if err == nil {
		return ""
	}
	return Explain(err).Code
}

var id = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,126}$`)

func Key(s string) bool {
	return id.MatchString(s) && !strings.HasSuffix(s, ".") && !strings.Contains(s, "..")
}
func Label(s string, limit int) bool {
	return len(s) <= limit && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}
func Digest(raw []byte) string { return fmt.Sprintf("%x", sha256.Sum256(raw)) }
func Hash(data any) (string, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	return Digest(raw), nil
}

func Number(v any) (float64, bool) {
	var n float64
	switch x := v.(type) {
	case int:
		n = float64(x)
	case int64:
		n = float64(x)
	case int32:
		n = float64(x)
	case uint:
		n = float64(x)
	case uint64:
		n = float64(x)
	case uint32:
		n = float64(x)
	case float32:
		n = float64(x)
	case float64:
		n = x
	case json.Number:
		var err error
		n, err = x.Float64()
		if err != nil {
			return 0, false
		}
	default:
		return 0, false
	}
	return n, Finite(n)
}
func Finite(n float64) bool { return n >= -9007199254740991 && n <= 9007199254740991 && !math.IsNaN(n) }

// Decode rejects ambiguous duplicate keys before decoding into Go structs.
// A single document may contain at most 64 levels and 2 million values.
func Decode(raw []byte, out any, limit int) error {
	if len(raw) > limit {
		return Error("budget_exceeded", "", "JSON byte limit")
	}
	if !utf8.Valid(raw) {
		return Error("invalid_input", "", "invalid UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	left := 2_000_000
	if err := check(d, 0, &left, reflect.TypeOf(out)); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return Error("invalid_input", "", "one complete JSON value required")
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return Error("invalid_input", "", err.Error())
	}
	return nil
}

// Go's JSON decoder also accepts case-insensitive keys in structs. Check
// exact wire names first, so differently-cased duplicates cannot override
// a checked capability or permission. User-keyed maps keep their case.
var wireTypes sync.Map

func fieldsFor(t reflect.Type) map[string]reflect.Type {
	if v, ok := wireTypes.Load(t); ok {
		return v.(map[string]reflect.Type)
	}
	m := map[string]reflect.Type{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		key, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if key == "-" {
			continue
		}
		if key == "" {
			if f.Anonymous && f.Type.Kind() == reflect.Struct {
				for k, v := range fieldsFor(f.Type) {
					m[k] = v
				}
				continue
			}
			key = f.Name
		}
		m[key] = f.Type
	}
	wireTypes.Store(t, m)
	return m
}
func check(d *json.Decoder, depth int, left *int, wire reflect.Type) error {
	*left--
	if depth > 64 || *left < 0 {
		return Error("budget_exceeded", "", "JSON depth or value limit")
	}
	t, err := d.Token()
	if err != nil {
		return Error("invalid_input", "", err.Error())
	}
	if t == nil && wire != nil {
		switch wire.Kind() {
		case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Interface:
		default:
			return Error("invalid_input", "", "null cannot represent a required value")
		}
	}
	switch t {
	case json.Delim('{'), json.Delim('['):
		var seen map[string]bool
		for wire != nil && wire.Kind() == reflect.Pointer {
			wire = wire.Elem()
		}
		var fields map[string]reflect.Type
		var child reflect.Type
		if wire != nil {
			switch wire.Kind() {
			case reflect.Map, reflect.Slice, reflect.Array:
				child = wire.Elem()
			case reflect.Struct:
				fields = fieldsFor(wire)
			}
		}
		if t == json.Delim('{') {
			seen = map[string]bool{}
		}
		for d.More() {
			if seen != nil {
				k, err := d.Token()
				name, ok := k.(string)
				if err != nil || !ok || len(name) > 1024 || seen[name] || strings.ContainsRune(name, 0) {
					return Error("invalid_input", "", "long, invalid or duplicate field")
				}
				seen[name] = true
				if fields != nil {
					child = fields[name]
					if child == nil {
						return Error("invalid_input", name, "unexpected or non-canonical field")
					}
				}
			}
			if err := check(d, depth+1, left, child); err != nil {
				return err
			}
		}
		if _, err := d.Token(); err != nil {
			return Error("invalid_input", "", err.Error())
		}
	default:
		if n, ok := t.(float64); ok && !Finite(n) {
			return Error("invalid_input", "", "number outside portable range")
		}
	}
	return nil
}

// Copy snapshots a validated wire type. Use Decode at untrusted boundaries.
func Copy[T any](v T) (w T, err error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return w, err
	}
	err = json.Unmarshal(raw, &w)
	return
}

func Sorted[T any](m map[string]T) []string {
	s := make([]string, 0, len(m))
	for k := range m {
		s = append(s, k)
	}
	slices.Sort(s)
	return s
}
