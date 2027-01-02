package batch

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

// Join always names both sides and the cardinality. Without an explicit
// expansion rule the left key and row order are preserved. No Cartesian
// product is supported.
func (t *Table) join(ctx context.Context, op Op, r *Table, stats *Stats) (*Table, error) {
	if r == nil {
		return nil, contract.Error("missing_dependency", op.Right, "authorized right table required")
	}
	if t.cols[op.LeftOn] == nil || r.cols[op.RightOn] == nil || !equivalent(t.Type(op.LeftOn), r.Type(op.RightOn)) {
		return nil, invalid("join", "missing or incompatible join columns")
	}
	if op.Cardinality != "1:1" && op.Cardinality != "m:1" && op.Cardinality != "1:m" {
		return nil, invalid("cardinality", "declare 1:1, m:1 or 1:m")
	}
	if op.Unmatched != "error" && op.Unmatched != "drop" && op.Unmatched != "null" {
		return nil, invalid("unmatched", "declare error, drop or null")
	}
	if err := r.pick(op.Columns, false); err != nil {
		return nil, err
	}
	fanout := op.Cardinality == "1:m"
	if err := checkSize(0, len(t.cols)+len(op.Columns)+map[bool]int{true: 1}[fanout]); err != nil {
		return nil, err
	}
	d := Data{ID: t.id, Key: t.key, Types: map[string]string{}, Columns: map[string][]any{}}
	for k, c := range t.cols {
		d.Types[k] = c.kind
		d.Columns[k] = []any{}
	}
	for _, k := range op.Columns {
		if t.cols[k] != nil {
			return nil, invalid(k, "join would replace a column")
		}
		d.Types[k] = r.Type(k)
		d.Columns[k] = []any{}
	}
	if fanout {
		if !contract.Key(op.Name) || d.Types[op.Name] != "" {
			return nil, invalid("name", "new key column required for 1:m")
		}
		d.Key = op.Name
		d.Types[d.Key] = "string"
		d.Columns[d.Key] = []any{}
	}
	groups := make(map[any][]int)
	for i, p := range r.positions {
		if err := require(ctx, i); err != nil {
			return nil, err
		}
		v := r.cols[op.RightOn].get(p)
		if v == nil {
			stats.Missing++
			if op.Missing == "error" {
				return nil, invalid(rowPath(op.RightOn, r.keys[p]), "missing join key")
			}
			continue
		}
		if !fanout && groups[v] != nil {
			return nil, invalid(rowPath(op.RightOn, r.keys[p]), "cardinality mismatch")
		}
		groups[v] = append(groups[v], p)
	}
	left := map[any]bool{}
	count, bytesLeft := 0, MaxBytes
	put := func(name string, v any) {
		d.Columns[name] = append(d.Columns[name], v)
		bytesLeft -= 8
		if x, ok := v.(string); ok {
			bytesLeft -= len(x)
		}
	}
	for i, p := range t.positions {
		if err := require(ctx, i); err != nil {
			return nil, err
		}
		v := t.cols[op.LeftOn].get(p)
		if v == nil {
			stats.Missing++
			if op.Missing == "error" {
				return nil, invalid(rowPath(op.LeftOn, t.keys[p]), "missing join key")
			}
			if op.Missing == "ignore" {
				continue
			}
		} else if op.Cardinality != "m:1" {
			if left[v] {
				return nil, invalid(rowPath(op.LeftOn, t.keys[p]), "cardinality mismatch")
			}
			left[v] = true
		}
		hits := groups[v]
		if len(hits) == 0 {
			stats.Unmatched++
			switch op.Unmatched {
			case "drop":
				continue
			case "error":
				return nil, invalid(rowPath(op.LeftOn, t.keys[p]), "no matching row")
			}
			hits = []int{-1}
		}
		count += len(hits)
		if err := checkSize(count, len(d.Columns)); err != nil {
			return nil, err
		}
		for j, q := range hits {
			if err := require(ctx, j); err != nil {
				return nil, err
			}
			for name, c := range t.cols {
				put(name, c.get(p))
			}
			for _, name := range op.Columns {
				var value any
				if q >= 0 {
					value = r.cols[name].get(q)
				}
				put(name, value)
			}
			if fanout {
				other := ""
				if q >= 0 {
					other = r.keys[q]
				}
				data, _ := json.Marshal([]string{t.keys[p], other})
				put(op.Name, "pair_"+contract.Digest(data))
			}
			if bytesLeft < 0 {
				return nil, budget("join", "result exceeds byte limit")
			}
		}
	}
	return New(ctx, d)
}

type acc struct {
	n                       int
	sum, correction, lo, hi float64
}

func (a *acc) add(v float64) {
	if a.n == 0 {
		a.lo = v
		a.hi = v
	}
	a.lo = min(a.lo, v)
	a.hi = max(a.hi, v)
	x := v - a.correction
	next := a.sum + x
	a.correction = (next - a.sum) - x
	a.sum = next
	a.n++
}
func (a acc) get(op string) any {
	if op == "count" {
		return float64(a.n)
	}
	if a.n == 0 {
		return nil
	}
	switch op {
	case "min":
		return a.lo
	case "max":
		return a.hi
	case "sum":
		return a.sum
	case "mean":
		return a.sum / float64(a.n)
	}
	return math.NaN()
}
func (t *Table) aggregate(ctx context.Context, op Op, stats *Stats) (*Table, error) {
	if err := t.pick(op.Columns, true); err != nil {
		return nil, err
	}
	if len(op.Measures) == 0 || len(op.Measures) > 64 {
		return nil, invalid("aggregate", "expected 1 to 64 measures")
	}
	id := op.Name
	if id == "" {
		id = "_group"
	}
	if !contract.Key(id) {
		return nil, invalid(id, "invalid group key")
	}
	d := Data{ID: t.id, Key: id, Types: map[string]string{id: "string"}, Columns: map[string][]any{id: {}}}
	for _, k := range op.Columns {
		if k == id {
			return nil, invalid(k, "name collides with group column")
		}
		d.Types[k] = t.Type(k)
		d.Columns[k] = []any{}
	}
	for _, m := range op.Measures {
		if !contract.Key(m.Name) || d.Types[m.Name] != "" {
			return nil, invalid(m.Name, "missing or duplicate output name")
		}
		switch m.Op {
		case "count":
			if m.Column != "" && t.cols[m.Column] == nil {
				return nil, invalid(m.Column, "unknown count column")
			}
		case "min", "max", "mean", "sum":
			if !numeric(t.Type(m.Column)) {
				return nil, invalid(m.Column, "numeric column required")
			}
		default:
			return nil, invalid(m.Op, "unsupported aggregate")
		}
		d.Types[m.Name] = "number"
		d.Columns[m.Name] = []any{}
	}
	groups := map[string]int{}
	aggregates := [][]acc{}
	bytesLeft := MaxBytes
	for i, p := range t.positions {
		if err := require(ctx, i); err != nil {
			return nil, err
		}
		fields := make([]any, len(op.Columns))
		missing := false
		for j, k := range op.Columns {
			fields[j] = t.cols[k].get(p)
			if fields[j] == nil {
				stats.Missing++
				missing = true
				if op.Missing == "error" {
					return nil, invalid(rowPath(k, t.keys[p]), "missing grouping key")
				}
			}
		}
		if missing && op.Missing == "ignore" {
			continue
		}
		key, _ := json.Marshal(fields)
		g, ok := groups[string(key)]
		if !ok {
			bytesLeft -= len(key) + 70
			if bytesLeft < 0 {
				return nil, budget("aggregate", "result exceeds byte limit")
			}
			g = len(groups)
			if err := checkSize(g+1, len(d.Columns)); err != nil {
				return nil, err
			}
			groups[string(key)] = g
			d.Columns[id] = append(d.Columns[id], "group_"+contract.Digest(key))
			for j, k := range op.Columns {
				d.Columns[k] = append(d.Columns[k], fields[j])
			}
			aggregates = append(aggregates, make([]acc, len(op.Measures)))
		}
		for j, m := range op.Measures {
			v := t.cols[m.Column].get(p)
			if v == nil && m.Column != "" {
				stats.Missing++
				if op.Missing == "error" {
					return nil, invalid(rowPath(m.Column, t.keys[p]), "missing measurement")
				}
				continue
			}
			x, _ := contract.Number(v)
			aggregates[g][j].add(x)
		}
	}
	for i, row := range aggregates {
		for j, a := range row {
			m := op.Measures[j]
			v := a.get(m.Op)
			if v != nil {
				if _, ok := contract.Number(v); !ok {
					return nil, invalid(fmt.Sprintf("%s[%d]", m.Name, i), "aggregate overflow")
				}
			}
			d.Columns[m.Name] = append(d.Columns[m.Name], v)
		}
	}
	return New(ctx, d)
}
