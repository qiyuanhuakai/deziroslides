package batch

import (
	"strconv"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/expr"
)

// Formula parses column references, scalars and the authoring shorthand
// "selected ? 1 : 0.2". Complex math uses the existing typed expression tree.
// No expression is converted to Lua source or executed in a VM.
func Formula(src string) (any, error) {
	if len(src) > 1024 {
		return nil, budget("expression", "expression too large")
	}
	src = strings.TrimSpace(src)
	atom := func(s string) (any, error) {
		s = strings.TrimSpace(s)
		switch s {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
		if n, err := strconv.ParseFloat(s, 64); err == nil && contract.Finite(n) {
			return n, nil
		}
		if strings.HasPrefix(s, "\"") {
			v, err := strconv.Unquote(s)
			if err == nil && contract.Label(v, 1024) {
				return v, nil
			}
		}
		if contract.Key(s) {
			return Record{"input": s}, nil
		}
		return nil, invalid("expression", "expected column or scalar")
	}
	if k, rest, ok := strings.Cut(src, "?"); ok {
		a, b, ok := strings.Cut(rest, ":")
		if !ok {
			return nil, invalid("expression", "expected condition ? yes : no")
		}
		args := []any{}
		for _, s := range []string{k, a, b} {
			v, e := atom(s)
			if e != nil {
				return nil, e
			}
			args = append(args, v)
		}
		return Record{"op": "if", "args": args}, nil
	}
	return atom(src)
}

type formula struct {
	root  any
	kind  string
	reads map[string]*column
	row   Record
}

func numeric(k string) bool       { return k == "number" || k == "integer" }
func equivalent(k, l string) bool { return k == l || numeric(k) && numeric(l) }

func (t *Table) compile(tree any) (*formula, error) {
	var err error
	if shorthand, ok := tree.(string); ok {
		tree, err = Formula(shorthand)
		if err != nil {
			return nil, err
		}
	}
	f := &formula{root: tree, reads: map[string]*column{}, row: Record{}}
	ops := 0
	var infer func(any, int) (string, error)
	infer = func(v any, d int) (string, error) {
		ops++
		if d > 24 || ops > 256 {
			return "", budget("expression", "expression too large")
		}
		if k := kind(v); k != "" {
			return k, nil
		}
		x, ok := v.(Record)
		if !ok {
			return "", invalid("expression", "expected a scalar expression")
		}
		if len(x) == 1 {
			if id, ok := x["input"].(string); ok {
				c := t.cols[id]
				if c == nil {
					return "", invalid(id, "column not found")
				}
				f.reads[id] = c
				return c.kind, nil
			}
			if k := kind(x["literal"]); k != "" {
				return k, nil
			}
		}
		op, _ := x["op"].(string)
		a, ok := x["args"].([]any)
		if !ok || len(a) == 0 || len(x) != 2 {
			return "", invalid("expression", "only input, literal or op/args are permitted")
		}
		types := make([]string, len(a))
		for i, v := range a {
			k, e := infer(v, d+1)
			if e != nil {
				return "", e
			}
			types[i] = k
		}
		if k := expr.ResultType(op, types); k != "" {
			return k, nil
		}
		return "", invalid("expression", "unsupported operator or wrong argument types: "+op)
	}
	f.kind, err = infer(tree, 0)
	return f, err
}

func (f *formula) value(pos int, remaining *int) (any, error) {
	for k, c := range f.reads {
		v := c.get(pos)
		if v == nil {
			// Stable diagnostics even for two missing columns on the same row.
			for _, name := range contract.Sorted(f.reads) {
				if f.reads[name].get(pos) == nil {
					return nil, invalid(name, "missing column value")
				}
			}
		}
		f.row[k] = v
	}
	return expr.Evaluate(f.root, expr.Context{Input: f.row, Budget: remaining})
}
