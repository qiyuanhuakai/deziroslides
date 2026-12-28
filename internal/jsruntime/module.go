// Package jsruntime runs the application's bundled evaluators. Documents are
// always passed as data. There is no module loader, I/O, timer or eval bridge.
package jsruntime

import (
	"fmt"
	"sync"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/engine"
)

// Module caches compilation, including any error. Only immutable bytecode is
// shared. A function and all its JS values belong to a single runtime.
type Module struct {
	name     string
	compiled func() (*moejs.Module, error)
}

func Bundle(name, source string) *Module {
	return &Module{name: name, compiled: sync.OnceValues(func() (*moejs.Module, error) {
		return moejs.Compile(name, source)
	})}
}

// Instance is owned by one session or evaluator. Do not share it between
// concurrent requests.
type Instance struct {
	vm *moejs.Runtime
	fn moejs.Value
}

func (m *Module) Bind(spec []byte) (*Instance, error) { return m.BindNumbers(spec, nil) }

// NumberList is copied into the new realm at bind time. The VM only sees
// ordinary arrays of numbers. No host functions or Go references are bound.
type NumberList interface {
	NumberCount() int
	NumberAt(int) float64
}

// BindNumbers passes dense numeric series alongside the ordinary JSON plan.
// This avoids decimal formatting, parsing and a JS object per vertex.
func (m *Module) BindNumbers(spec []byte, series []NumberList) (*Instance, error) {
	program, err := m.compiled()
	if err != nil {
		return nil, fmt.Errorf("compile %s: %w", m.name, err)
	}
	vm := moejs.NewRuntime(moejs.Options{DisableDynamicCode: true})
	if err = vm.Load(program); err != nil {
		return nil, fmt.Errorf("load %s: %w", m.name, err)
	}
	bind, ok := vm.Export("bind")
	if !ok || !engine.IsCallable(bind) {
		return nil, fmt.Errorf("%s: missing bind function", m.name)
	}
	args := []moejs.Value{moejs.String(string(spec))}
	if len(series) > 0 {
		bank := make([]engine.Value, len(series))

		for i, path := range series {
			// The realm takes ownership of each slice. Never reuse it for another series.
			row := make([]engine.Value, path.NumberCount())
			for j := range row {
				row[j] = engine.NumberValue(path.NumberAt(j))
			}
			bank[i] = engine.ObjectValue(vm.Realm().NewArrayFromSlice(row))
		}
		args = append(args, engine.ObjectValue(vm.Realm().NewArrayFromSlice(bank)))
	}
	fn, err := vm.CallFunction(bind, moejs.Undefined(), args...)
	if err != nil {
		return nil, fmt.Errorf("bind %s: %w", m.name, err)
	}
	if !engine.IsCallable(fn) {
		return nil, fmt.Errorf("%s: bind returned a non-callable value", m.name)
	}
	vm.ReleaseCallData()
	return &Instance{vm: vm, fn: fn}, nil
}

func (i *Instance) Call(args ...moejs.Value) ([]byte, error) {
	defer i.vm.ReleaseCallData()
	out, err := i.vm.CallFunction(i.fn, moejs.Undefined(), args...)
	if err != nil {
		return nil, err
	}
	if !out.IsString() {
		return nil, fmt.Errorf("expected JSON string from bundled evaluator")
	}
	return []byte(out.AsString().GoString()), nil
}
