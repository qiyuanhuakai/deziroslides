package dzsp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/expr"
)

// rules.v1 builds a data tree. The only substitutions are typed scalar
// references, scalar operators and bounded array expansion. There is no
// recursion, indirect operator lookup, call to another package or I/O.
type rule struct {
	Format string `json:"format"`
	Result any    `json:"result"`
}
type scope map[string]core.Schema

func (env scope) resolve(id string) (core.Schema, bool) {
	if !contract.Key(id) {
		return core.Schema{}, false
	}
	parts := strings.Split(id, ".")
	s, ok := env[parts[0]]
	if !ok {
		return s, false
	}
	for _, k := range parts[1:] {
		s, ok = s.Properties[k]
		if !ok {
			return s, false
		}
	}
	return s, true
}

func parseRule(src []byte, d core.Descriptor) (*rule, error) {
	var r rule
	if err := contract.Decode(src, &r, 2<<20); err != nil {
		return nil, bad(d.ID, err.Error())
	}
	if r.Format != "rules.v1" || r.Result == nil {
		return nil, bad(d.ID, "missing result template")
	}
	if d.Kind != "mapping" {
		root, _ := r.Result.(core.Object)
		if root["initial"] == nil {
			return nil, bad(d.ID, "scene rule needs initial state")
		}
	}
	n := 50000
	if _, err := checkNode(r.Result, scope{"input": d.Input}, "result", 0, &n, false); err != nil {
		return nil, err
	}
	return &r, nil
}
func checkNode(v any, env scope, p string, depth int, left *int, inList bool) (string, error) {
	*left--
	if depth > 32 || *left < 0 {
		return "", budget(p, "rule node limit")
	}
	switch x := v.(type) {
	case nil:
		return "null", nil
	case string:
		return "string", nil
	case bool:
		return "boolean", nil
	case float64:
		return "number", nil
	case []any:
		for i, a := range x {
			if _, err := checkNode(a, env, p+"["+strconv.Itoa(i)+"]", depth+1, left, true); err != nil {
				return "", err
			}
		}
		return "array", nil
	case core.Object:
		if id, ok := x["$field"].(string); ok {
			s, valid := env.resolve(id)
			if !valid || len(x) != 1 || s.Type == "array" || s.Type == "object" {
				return "", bad(p, "expected declared scalar path "+id)
			}
			return s.Type, nil
		}
		if id, ok := x["$each"].(string); ok {
			s, valid := env.resolve(id)
			as, _ := x["as"].(string)
			_, used := env[as]
			_, have := x["template"]
			if !inList || !valid || len(x) != 3 || !have || s.Type != "array" || s.Items == nil || !contract.Key(as) || strings.Contains(as, ".") || used || as == "index" {
				return "", bad(p, "invalid $each")
			}
			inner := maps.Clone(env)
			inner[as] = *s.Items
			inner["index"] = core.Schema{Type: "integer"}
			return checkNode(x["template"], inner, p+".template", depth+1, left, false)
		}
		if op, ok := x["$op"].(string); ok {
			args, _ := x["args"].([]any)
			if len(x) != 2 || len(args) == 0 || len(args) > 64 {
				return "", bad(p, "invalid operator arguments")
			}
			types := make([]string, len(args))
			for i, arg := range args {
				k, err := checkNode(arg, env, fmt.Sprintf("%s.args[%d]", p, i), depth+1, left, false)
				if err != nil {
					return "", err
				}
				if k == "object" || k == "array" || k == "null" {
					return "", bad(p, "expected scalar operand")
				}
				types[i] = k
			}
			t := expr.ResultType(op, types)
			if t == "" {
				return "", bad(p, "unknown or ill-typed operator "+op)
			}
			return t, nil
		}
		for _, key := range contract.Sorted(x) {
			if strings.HasPrefix(key, "$") || !contract.Key(key) {
				return "", bad(p, "invalid key or unknown directive")
			}
			if _, err := checkNode(x[key], env, p+"."+key, depth+1, left, false); err != nil {
				return "", err
			}
		}
		return "object", nil
	}
	return "", bad(p, "unsupported rule value")
}

type evaluator struct {
	ctx         context.Context
	left, bytes int
	env         core.Object
}

func (r *rule) eval(ctx context.Context, input core.Object) (any, error) {
	e := &evaluator{ctx: ctx, left: 500000, bytes: 16 << 20, env: core.Object{"input": input}}
	return e.node(r.Result)
}
func (e *evaluator) take(n int) error {
	e.left--
	e.bytes -= n
	if e.left < 0 || e.bytes < 0 {
		return budget("rules", "rule work or output limit")
	}
	return e.ctx.Err()
}
func (e *evaluator) node(v any) (any, error) {
	if err := e.take(8); err != nil {
		return nil, err
	}
	switch x := v.(type) {
	case string:
		return x, e.take(len(x))
	case []any:
		a := make([]any, 0, len(x))
		for _, item := range x {
			rec, _ := item.(core.Object)
			if field, ok := rec["$each"].(string); ok {
				seq, err := contract.Index(e.env, field)
				if err != nil {
					return nil, err
				}
				arr := seq.([]any)
				as := rec["as"].(string)
				old, has := e.env["index"]
				for i, el := range arr {
					e.env[as] = el
					e.env["index"] = float64(i)
					val, err := e.node(rec["template"])
					if err != nil {
						return nil, err
					}
					a = append(a, val)
				}
				delete(e.env, as)
				if has {
					e.env["index"] = old
				} else {
					delete(e.env, "index")
				}
			} else {
				val, err := e.node(item)
				if err != nil {
					return nil, err
				}
				a = append(a, val)
			}
		}
		return a, nil
	case core.Object:
		if field, ok := x["$field"].(string); ok {
			value, err := contract.Index(e.env, field)
			if err != nil {
				return nil, err
			}
			if s, ok := value.(string); ok {
				return s, e.take(len(s))
			}
			return value, nil
		}
		if op, ok := x["$op"].(string); ok {
			list := x["args"].([]any)
			if op == "if" {
				cond, err := e.node(list[0])
				if err != nil {
					return nil, err
				}
				if cond == true {
					return e.node(list[1])
				}
				return e.node(list[2])
			}
			args := make([]any, len(list))
			for i, raw := range list {
				arg, err := e.node(raw)
				if err != nil {
					return nil, err
				}
				args[i] = arg
			}
			value, err := expr.Evaluate(core.Object{"op": op, "args": args}, expr.Context{Budget: &e.left})
			if err != nil {
				return nil, contract.Error("invalid_input", op, err.Error())
			}
			if s, ok := value.(string); ok {
				return s, e.take(len(s))
			}
			return value, nil
		}
		o := core.Object{}
		for _, k := range contract.Sorted(x) {
			if err := e.take(len(k)); err != nil {
				return nil, err
			}
			val, err := e.node(x[k])
			if err != nil {
				return nil, err
			}
			o[k] = val
		}
		return o, nil
	}
	return v, nil
}

func (it item) decode(ctx context.Context, raw []byte) (core.Snapshot, error) {
	var d core.Snapshot
	if err := contract.Decode(raw, &d, 16<<20); err != nil {
		return core.Snapshot{}, contract.Error("invalid_output", it.desc.ID, err.Error())
	}
	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) || len(d.Handlers) > 0 || d.Source != nil || len(d.HostOnly) > 0 || len(d.Resources) > 0 {
		return core.Snapshot{}, contract.Error("invalid_output", it.desc.ID, "expected local scene with only declared assets and no code, source or host reference")
	}
	// Only reachable declarations are copied. The compiler rejects a missing
	// resource even if its first use is an event far beyond the initial frame.
	for _, e := range d.Initial.Entities {
		if e.Resource != "" {
			d.Resources = it.include(d.Resources, e.Resource)
		}
	}
	for _, e := range d.Events {
		if e.New != nil && e.New.Resource != "" {
			d.Resources = it.include(d.Resources, e.New.Resource)
		}
	}
	if err := ctx.Err(); err != nil {
		return core.Snapshot{}, err
	}
	return d, nil
}
func (it item) include(m map[string]core.Resource, key string) map[string]core.Resource {
	if r, ok := it.assets[key]; ok {
		if m == nil {
			m = map[string]core.Resource{}
		}
		m[key] = r
	}
	return m
}
func (it item) output(ctx context.Context, value any) (core.Snapshot, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return core.Snapshot{}, contract.Error("invalid_output", it.desc.ID, err.Error())
	}
	return it.decode(ctx, raw)
}
