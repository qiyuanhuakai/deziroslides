package batch

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

type Measure struct {
	Name   string `json:"name"`
	Op     string `json:"op"`
	Column string `json:"column,omitempty"`
}
type Op struct {
	Op          string    `json:"op"`
	Name        string    `json:"name,omitempty"`
	Expr        any       `json:"expr,omitempty"`
	Columns     []string  `json:"columns,omitempty"`
	Desc        bool      `json:"descending,omitempty"`
	Right       string    `json:"right,omitempty"`
	LeftOn      string    `json:"left_on,omitempty"`
	RightOn     string    `json:"right_on,omitempty"`
	Cardinality string    `json:"cardinality,omitempty"`
	Unmatched   string    `json:"unmatched,omitempty"`
	Missing     string    `json:"missing,omitempty"`
	Measures    []Measure `json:"measures,omitempty"`
}
type Stats struct {
	Op        string `json:"op"`
	Input     int    `json:"input"`
	Output    int    `json:"output"`
	Missing   int    `json:"missing,omitempty"`
	Unmatched int    `json:"unmatched,omitempty"`
	Shared    int    `json:"shared_columns,omitempty"`
}

func cmpValue(a, b any) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return 1
	}
	if b == nil {
		return -1
	}
	switch x := a.(type) {
	case float64:
		return cmp.Compare(x, b.(float64))
	case string:
		return cmp.Compare(x, b.(string))
	case bool:
		if x != b {
			if x {
				return 1
			}
			return -1
		}
	}
	return 0
}
func (t *Table) pick(names []string, empty bool) error {
	if len(names) == 0 && !empty {
		return invalid("columns", "column names required")
	}
	seen := map[string]bool{}
	for _, s := range names {
		if seen[s] || t.cols[s] == nil {
			return invalid(s, "unknown or duplicate column")
		}
		seen[s] = true
	}
	return nil
}
func (t *Table) view(pos []int) *Table { v := *t; v.positions = pos; return &v }

// Run applies the whole pipeline or returns no result. Named right tables
// have already been authorized by the caller. No step mutates a source.
func (t *Table) Run(ctx context.Context, ops []Op, tables map[string]*Table) (*Table, []Stats, error) {
	if len(ops) > 64 {
		return nil, nil, budget("pipeline", "too many operators")
	}
	left := 24_000_000
	var reports []Stats
	var group []string
	for index, op := range ops {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if op.Missing == "" {
			op.Missing = "error"
		}
		if op.Missing != "error" && op.Missing != "ignore" && op.Missing != "mark" {
			return nil, nil, invalid("missing", "declare error, ignore or mark")
		}
		if len(group) > 0 && op.Op != "aggregate" {
			return nil, nil, invalid("group_by", "follow group_by with aggregate")
		}
		stats := Stats{Op: op.Op, Input: t.Len()}
		var next *Table
		var err error
		switch op.Op {
		case "select":
			err = t.pick(op.Columns, false)
			if err != nil {
				break
			}
			next = t.view(t.positions)
			next.cols = map[string]*column{t.key: t.cols[t.key]}
			for _, c := range op.Columns {
				next.cols[c] = t.cols[c]
			}
		case "sort":
			err = t.pick(op.Columns, false)
			if err != nil {
				break
			}
			idx := slices.Clone(t.positions)
			slices.SortStableFunc(idx, func(i, j int) int {
				for _, k := range op.Columns {
					d := cmpValue(t.cols[k].get(i), t.cols[k].get(j))
					if d != 0 {
						if op.Desc {
							return -d
						}
						return d
					}
				}
				return cmp.Compare(t.keys[i], t.keys[j])
			})
			next = t.view(idx)
		case "filter", "map", "transform":
			next, err = t.apply(ctx, op, &stats, &left)
		case "join":
			next, err = t.join(ctx, op, tables[op.Right], &stats)
		case "group_by":
			if err = t.pick(op.Columns, false); err == nil {
				group = op.Columns
				next = t.view(t.positions)
			}
		case "aggregate":
			if len(group) > 0 {
				if len(op.Columns) > 0 {
					return nil, nil, invalid("aggregate", "group columns specified twice")
				}
				op.Columns = group
				group = nil
			}
			next, err = t.aggregate(ctx, op, &stats)
		default:
			err = invalid("op", "unknown pipeline operator "+op.Op)
		}
		if err != nil {
			e := contract.Explain(err)
			e.Path = fmt.Sprintf("pipeline[%d].%s", index, e.Path)
			return nil, nil, e
		}
		stats.Output = next.Len()
		for name, c := range next.cols {
			if t.cols[name] == c {
				stats.Shared++
			}
		}
		if next.revision == t.revision {
			next.revision, err = contract.Hash([]any{t.revision, op})
			if err != nil {
				return nil, nil, err
			}
		}
		t = next
		reports = append(reports, stats)
	}
	if len(group) > 0 {
		return nil, nil, invalid("group_by", "expected aggregate")
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	return t, reports, nil
}
func (t *Table) apply(ctx context.Context, op Op, stats *Stats, remaining *int) (*Table, error) {
	f, err := t.compile(op.Expr)
	if err != nil {
		return nil, err
	}
	filtering := op.Op == "filter"
	n := len(t.keys)
	out := t.view(make([]int, 0, t.Len()))
	var column *column
	if filtering {
		if f.kind != "boolean" || op.Missing == "mark" {
			return nil, invalid("filter", "boolean filter required, use ignore to drop missing values")
		}
	} else {
		if !contract.Key(op.Name) || op.Name == t.key || (op.Op == "map") == (t.cols[op.Name] != nil) {
			return nil, invalid(op.Name, "map requires a new column, transform requires an existing non-key column")
		}
		column, err = newColumn(f.kind, n)
		if err != nil {
			return nil, err
		}
		out.cols = maps.Clone(t.cols)
		out.cols[op.Name] = column
		if err = checkSize(n, len(out.cols)); err != nil {
			return nil, err
		}
	}
	bytesLeft := MaxBytes
	for i, p := range t.positions {
		if err := require(ctx, i); err != nil {
			return nil, err
		}
		v, err := f.value(p, remaining)
		if *remaining < 0 {
			return nil, budget("expression", "operation limit")
		}
		if x, ok := contract.Number(v); v != nil && f.kind == "number" && !ok {
			err = invalid(op.Name, "invalid number")
		} else if ok {
			v = x
		}
		if err != nil {
			stats.Missing++
			switch op.Missing {
			case "error":
				path := op.Name
				if d := contract.Explain(err); d.Path != "" {
					path = d.Path
				}
				return nil, invalid(rowPath(path, t.keys[p]), err.Error())
			case "ignore":
				continue
			}
			v = nil
		}
		if filtering {
			if v != true {
				continue
			}
		} else if !column.put(p, n, v) {
			return nil, invalid(rowPath(op.Name, t.keys[p]), "invalid "+f.kind)
		}
		if x, ok := v.(string); ok {
			bytesLeft -= len(x)
			if bytesLeft < 0 {
				return nil, budget(op.Name, "column too large")
			}
		}
		out.positions = append(out.positions, p)
	}
	return out, nil
}
