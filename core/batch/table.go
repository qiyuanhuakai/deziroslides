// Package batch provides immutable typed columns, deterministic data
// transforms and editable collections of marks. Operations use stable row
// keys and scalar overrides. Views share all unchanged column storage.
package batch

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

type Record = contract.Object

const (
	MaxRows    = 250000
	MaxColumns = 128
	MaxCells   = 1600000
	MaxBytes   = 32 << 20
)

// Data is the public, column-oriented wire format. Null denotes a missing
// scalar. A missing value is never an implicit zero.
type Data struct {
	ID      string            `json:"id"`
	Key     string            `json:"key"`
	Types   map[string]string `json:"types,omitempty"`
	Columns map[string][]any  `json:"columns"`
}

type Field struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Missing int      `json:"missing"`
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
}
type Summary struct {
	ID       string   `json:"id"`
	Revision string   `json:"revision"`
	Key      string   `json:"key"`
	Rows     int      `json:"rows"`
	Fields   []Field  `json:"fields"`
	Sample   []Record `json:"sample,omitempty"`
}
type column struct {
	kind          string
	number        []float64
	text          []string
	bits, missing []uint64
}

func bit(a []uint64, i int) bool { return len(a) > 0 && a[i>>6]&(1<<(i&63)) != 0 }
func set(a []uint64, i int)      { a[i>>6] |= 1 << (i & 63) }
func kind(v any) string {
	switch v.(type) {
	case bool:
		return "boolean"
	case string:
		return "string"
	}
	if _, ok := contract.Number(v); ok {
		return "number"
	}
	return ""
}
func newColumn(s string, n int) (*column, error) {
	c := &column{kind: s}
	switch s {
	case "string":
		c.text = make([]string, n)
	case "number", "integer":
		c.number = make([]float64, n)
	case "boolean":
		c.bits = make([]uint64, (n+63)/64)
	default:
		return nil, invalid("type", "expected string, number, integer or boolean")
	}
	return c, nil
}
func (c *column) put(i, n int, v any) bool {
	if v == nil {
		if c.missing == nil {
			c.missing = make([]uint64, (n+63)/64)
		}
		set(c.missing, i)
		return true
	}
	switch c.kind {
	case "number", "integer":
		x, ok := contract.Number(v)
		if !ok || c.kind == "integer" && x != math.Trunc(x) {
			return false
		}
		c.number[i] = x
	case "string":
		s, ok := v.(string)
		if !ok || !contract.Label(s, 65536) {
			return false
		}
		c.text[i] = s
	case "boolean":
		b, ok := v.(bool)
		if !ok {
			return false
		}
		if b {
			set(c.bits, i)
		}
	default:
		return false
	}
	return true
}
func (c *column) get(i int) any {
	if c == nil || bit(c.missing, i) {
		return nil
	}
	switch c.kind {
	case "string":
		return c.text[i]
	case "boolean":
		return bit(c.bits, i)
	}
	return c.number[i]
}

type Table struct {
	id, key, revision string
	cols              map[string]*column
	// positions are physical indices into immutable columns.
	positions []int
	keys      []string
}

func invalid(path, msg string) error { return contract.Error("invalid_input", path, msg) }
func budget(path, msg string) error  { return contract.Error("budget_exceeded", path, msg) }
func require(ctx context.Context, i int) error {
	if i%256 == 0 {
		return ctx.Err()
	}
	return nil
}
func checkSize(n, m int) error {
	if n < 0 || m < 1 || m > MaxColumns || n > MaxRows || n > MaxCells/m {
		return budget("dataset", "column, row or cell count exceeds limit")
	}
	return nil
}
func rowPath(name, key string) string { return "columns." + name + "[" + key + "]" }
func rowKey(v any) (string, bool) {
	if s, ok := v.(string); ok {
		return s, s != "" && strings.TrimSpace(s) == s && contract.Label(s, 256)
	}
	if n, ok := contract.Number(v); ok && math.Trunc(n) == n {
		return fmt.Sprint(int64(n)), true
	}
	return "", false
}

// New freezes data supplied by the caller and computes a content revision.
// Explicit type declarations are required for columns with no present values.
func New(ctx context.Context, d Data) (*Table, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !contract.Key(d.ID) || !contract.Key(d.Key) {
		return nil, invalid("dataset", "invalid id or key column")
	}
	ids, ok := d.Columns[d.Key]
	if !ok {
		return nil, invalid(d.Key, "key column not present")
	}
	n := len(ids)
	if err := checkSize(n, len(d.Columns)); err != nil {
		return nil, err
	}
	t := &Table{id: d.ID, key: d.Key, keys: make([]string, n), positions: make([]int, n), cols: map[string]*column{}}
	seen := make(map[string]bool, n)
	for i, v := range ids {
		if err := require(ctx, i); err != nil {
			return nil, err
		}
		k, ok := rowKey(v)
		if !ok {
			return nil, invalid(fmt.Sprintf("columns.%s[%d]", d.Key, i), "expected a nonempty key or safe integer")
		}
		if seen[k] {
			return nil, contract.Error("duplicate_key", rowPath(d.Key, k), "duplicate row key")
		}
		t.keys[i] = k
		t.positions[i] = i
		seen[k] = true
	}
	for _, s := range contract.Sorted(d.Types) {
		if _, ok := d.Columns[s]; !ok {
			return nil, invalid(s, "type for unknown column")
		}
	}
	bytesLeft := MaxBytes
	for _, name := range contract.Sorted(d.Columns) {
		a := d.Columns[name]
		if !contract.Key(name) || len(a) != n {
			return nil, invalid(name, "invalid column name or row count")
		}
		typ := d.Types[name]
		if typ == "" {
			for _, v := range a {
				if v != nil {
					typ = kind(v)
					break
				}
			}
		}
		if typ == "" {
			return nil, invalid(name, "declare a column type")
		}
		c, e := newColumn(typ, n)
		if e != nil {
			return nil, invalid(name, "invalid type")
		}
		for i, v := range a {
			if err := require(ctx, i); err != nil {
				return nil, err
			}
			if !c.put(i, n, v) {
				return nil, invalid(rowPath(name, t.keys[i]), "expected "+typ)
			}
			bytesLeft -= 8
			if s, ok := v.(string); ok {
				bytesLeft -= len(s)
			}
			if bytesLeft < 0 {
				return nil, budget(name, "column bytes exceed limit")
			}
		}
		t.cols[name] = c
	}
	digest, err := contract.Hash(t.Data())
	if err != nil {
		return nil, err
	}
	t.revision = digest
	return t, ctx.Err()
}

// Rows accepts normalized records for small callers. Missing fields are
// represented by nulls. Unknown columns are discovered across all records.
func Rows(ctx context.Context, id, key string, rows []Record) (*Table, error) {
	if len(rows) == 0 || len(rows) > MaxRows {
		return nil, invalid(id, "use typed columns for empty tables")
	}
	d := Data{ID: id, Key: key, Columns: make(map[string][]any)}
	for i, r := range rows {
		if err := require(ctx, i); err != nil {
			return nil, err
		}
		for k, v := range r {
			if d.Columns[k] == nil {
				if err := checkSize(len(rows), len(d.Columns)+1); err != nil {
					return nil, err
				}
				d.Columns[k] = make([]any, len(rows))
			}
			d.Columns[k][i] = v
		}
	}
	return New(ctx, d)
}
func (t *Table) ID() string       { return t.id }
func (t *Table) Revision() string { return t.revision }
func (t *Table) Len() int         { return len(t.positions) }
func (t *Table) Key() string      { return t.key }
func (t *Table) RowKey(i int) string {
	if i < 0 || i >= t.Len() {
		return ""
	}
	return t.keys[t.positions[i]]
}
func (t *Table) At(i int, name string) any {
	if i < 0 || i >= t.Len() {
		return nil
	}
	return t.cols[name].get(t.positions[i])
}
func (t *Table) Names() []string { return contract.Sorted(t.cols) }
func (t *Table) Type(name string) string {
	if c := t.cols[name]; c != nil {
		return c.kind
	}
	return ""
}
func (t *Table) Row(i int) Record {
	if i < 0 || i >= t.Len() {
		return nil
	}
	out := make(Record, len(t.cols))
	for k, c := range t.cols {
		out[k] = c.get(t.positions[i])
	}
	return out
}
func (t *Table) Data() Data {
	d := Data{ID: t.id, Key: t.key, Types: map[string]string{}, Columns: map[string][]any{}}
	for k, c := range t.cols {
		a := make([]any, t.Len())
		for i, j := range t.positions {
			a[i] = c.get(j)
		}
		d.Types[k] = c.kind
		d.Columns[k] = a
	}
	return d
}

// Summary never samples unless the caller explicitly requests rows.
func (t *Table) Summary(sample int) Summary {
	out := Summary{ID: t.id, Key: t.key, Revision: t.revision, Rows: t.Len()}
	for _, k := range t.Names() {
		c := t.cols[k]
		v := Field{Name: k, Type: c.kind}
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, i := range t.positions {
			if bit(c.missing, i) {
				v.Missing++
				continue
			}
			if c.number != nil {
				lo = min(lo, c.number[i])
				hi = max(hi, c.number[i])
			}
		}
		if lo <= hi {
			v.Min = &lo
			v.Max = &hi
		}
		out.Fields = append(out.Fields, v)
	}
	left := 8192
	for i := 0; i < min(sample, 8, t.Len()); i++ {
		r := t.Row(i)
		b, _ := json.Marshal(r)
		left -= len(b)
		if left < 0 {
			break
		}
		out.Sample = append(out.Sample, r)
	}
	return out
}
