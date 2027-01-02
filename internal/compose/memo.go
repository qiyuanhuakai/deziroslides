package compose

import (
	"cmp"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

// Memo is exclusively owned by one serialized host task. Retain one previous
// successful generation. Never cache untrusted functions, live Lua values,
// or the result of a permission check. Immutable values are shared by slices.
type Memo struct {
	entries map[string]nodeValue
	cells   int
}
type nodeValue struct {
	table  *batch.Table
	stats  []batch.Stats
	layer  batch.Layer
	report batch.MappingReport
}

func (m *Memo) put(key string, v nodeValue, cells int) {
	if m == nil || cells > 2_000_000-m.cells || len(m.entries) >= 256 {
		return
	}
	if m.entries == nil {
		m.entries = map[string]nodeValue{}
	}
	if _, ok := m.entries[key]; !ok {
		m.cells += cells
		m.entries[key] = v
	}
}
func (x *builder) node(id string, input any, fn func() (nodeValue, error)) (nodeValue, error) {
	memo := x.options.Memo
	name := x.scene + "/" + id
	if memo == nil {
		x.report.Nodes = append(x.report.Nodes, name)
		return fn()
	}
	if err := x.ctx.Err(); err != nil {
		return nodeValue{}, err
	}
	key, err := contract.Hash([]any{"v1", name, input})
	if err != nil {
		return nodeValue{}, err
	}
	value, ok := x.options.next.entries[key]
	if !ok {
		value, ok = memo.entries[key]
	}
	if !ok {
		value, err = fn()
		if err != nil {
			return nodeValue{}, err
		}
		x.report.Nodes = append(x.report.Nodes, name)
	} else {
		x.report.ReusedNodes = append(x.report.ReusedNodes, name)
	}
	var cells int
	if value.table != nil {
		cells = value.table.Len() * len(value.table.Names())
	} else {
		cells = 10 * len(value.layer.Keys)
	}
	x.options.next.put(key, value, cells)
	return value, nil
}
func (x *builder) chain(t *batch.Table, id string, ops []batch.Op) (*batch.Table, error) {
	deps := map[string]string{t.ID(): t.Revision()}
	for _, op := range ops {
		if op.Right != "" {
			right, err := x.dataset(op.Right)
			if err != nil {
				return nil, err
			}
			deps[right.ID()] = right.Revision()
		}
	}
	v, err := x.node(id+".pipeline", []any{deps, ops}, func() (nodeValue, error) {
		out, stats, err := t.Run(x.ctx, ops, x.options.Tables)
		return nodeValue{table: out, stats: stats}, err
	})
	if err != nil {
		return nil, err
	}
	x.report.Pipeline = append(x.report.Pipeline, slices.Clone(v.stats)...)
	return v.table, nil
}
func (x *builder) mapped(t *batch.Table, m batch.Mapping) (batch.Layer, error) {
	// A uniform base color is a presentation override independent of geometry.
	// Per-row expressions and the data revision are still part of the key.
	color := cmp.Or(m.Fill, "#4488cc")
	m.Fill = ""
	v, err := x.node(m.ID+".map", []any{t.Revision(), m}, func() (nodeValue, error) {
		l, report, err := t.Map(x.ctx, m)
		return nodeValue{layer: l, report: report}, err
	})
	if err != nil {
		return batch.Layer{}, err
	}
	l := v.layer
	l.Fill = color
	x.report.Mappings = append(x.report.Mappings, v.report)
	return l, nil
}
