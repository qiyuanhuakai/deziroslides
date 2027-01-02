package reaction

import (
	"maps"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

// Only used on frozen JSON (read through contract.Copy or json.Unmarshal).
// Strings and scalar values are immutable. Containers must be private to the
// job or snapshot: callers can mutate their copies while a newer job runs.
func copyValue(x any) any {
	switch v := x.(type) {
	case Object:
		return copyRecord(v)
	case []any:
		a := slices.Clone(v)
		for i, item := range a {
			a[i] = copyValue(item)
		}
		return a
	default:
		return v
	}
}
func copyRecord(o Object) Object {
	c := maps.Clone(o)
	for k, v := range c {
		c[k] = copyValue(v)
	}
	return c
}
func (v Result) copy() Result {
	return Result{State: copyRecord(v.State), Patch: copyRecord(v.Patch)}
}
func (c Checkpoint) copy() Checkpoint {
	c.Result = c.Result.copy()
	c.Values = maps.Clone(c.Values) // event values are scalars
	return c
}

func (d Definition) forJob() (Definition, error) {
	// Schema defaults, ranges and signed event options also contain mutable
	// data. Keep the general wire copy there but never round-trip the table,
	// fallback values or potentially thousands of member IDs on each drag.
	shell := d
	shell.Input, shell.Outputs, shell.Initial = nil, nil, Result{}
	out, err := contract.Copy(shell)
	if err != nil {
		return Definition{}, err
	}
	out.Input = copyRecord(d.Input)
	out.Initial = d.Initial.copy()
	out.Outputs = maps.Clone(d.Outputs)
	for k, v := range out.Outputs {
		v.Members = slices.Clone(v.Members)
		out.Outputs[k] = v
	}
	return out, nil
}
