// Package luahost runs one bounded text-only Lua program in a fresh MoeLua
// interpreter. It has no knowledge of presentations, installed packages or UI.
// The owner chooses what to supply. No State, closure or VM value can escape.
package luahost

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	lua "github.com/yuchanns/moelua"
)

const (
	Runtime   = "github.com/yuchanns/moelua@v0.1.6"
	Language  = "Lua 5.5.1"
	MaxSource = 256 << 10
	MaxWire   = 16 << 20
)

// Zero means the host default. Callers may tighten, never raise, these bounds.
type Limits struct {
	Instructions int64 `json:"instructions,omitempty"`
	Memory       int64 `json:"memory,omitempty"`
	TimeoutMS    int   `json:"timeout_ms,omitempty"`
	Input        int   `json:"input_bytes,omitempty"`
	Output       int   `json:"output_bytes,omitempty"`
	Values       int   `json:"values,omitempty"`
	Depth        int   `json:"depth,omitempty"`
	Calls        int   `json:"calls,omitempty"`
}

func bound[T ~int | ~int64](n, max T) T {
	if n <= 0 || n > max {
		return max
	}
	return n
}
func (l Limits) Effective() Limits {
	return Limits{bound(l.Instructions, 8_000_000), bound(l.Memory, 48<<20), bound(l.TimeoutMS, 2500), bound(l.Input, 6<<20), bound(l.Output, 6<<20), bound(l.Values, 350000), bound(l.Depth, 48), bound(l.Calls, 500000)}
}

// A task is either a module with one named entry, or an authoring script.
// Prelude is private host code supplied by the authoring adapter only. It
// receives Args and returns a collector. Neither layer sees a Go handle.
type Request struct {
	Source  string  `json:"source"`
	Entry   string  `json:"entry,omitempty"`
	Prelude string  `json:"prelude,omitempty"`
	Args    []any   `json:"args,omitempty"`
	Limits  Limits  `json:"limits,omitempty"`
	Seed    *uint32 `json:"seed,omitempty"`
}
type Metrics struct {
	Instructions int64 `json:"instructions"`
	Memory       int64 `json:"vm_bytes"`
	Calls        int   `json:"calls"`
	CompileUS    int64 `json:"compile_us"`
	EvalUS       int64 `json:"eval_us"`
}
type Result struct {
	Value   any     `json:"value"`
	Metrics Metrics `json:"metrics"`
}
type Runner func(context.Context, Request) (Result, error)

type Fault struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Line    int    `json:"line,omitempty"`
}

func (e *Fault) Error() string { return e.Code + ": " + e.Message }
func (e *Fault) Is(target error) bool {
	return e.Code == "cancelled" && target == context.Canceled || e.Code == "timeout" && target == context.DeadlineExceeded
}
func fault(code, msg string) *Fault { return &Fault{Code: code, Message: msg} }
func Code(err error) string {
	var e *Fault
	if errors.As(err, &e) {
		return e.Code
	}
	if errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if err == nil {
		return ""
	}
	return "runtime_error"
}

var lineNumber = regexp.MustCompile(`:(\d+):`)
var entryName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9]{0,63}$`)

func classify(err error, phase string) *Fault {
	var f *Fault
	if errors.As(err, &f) {
		return f
	}
	msg := err.Error()
	if len(msg) > 512 {
		msg = strings.ToValidUTF8(msg[:512], "") + "…"
	}
	switch {
	case errors.Is(err, context.Canceled):
		phase = "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		phase = "timeout"
	case errors.Is(err, lua.ErrInstructionLimit) || strings.Contains(msg, "not enough memory") || strings.Contains(msg, "stack overflow") || strings.Contains(msg, "budget_exceeded"):
		phase = "budget_exceeded"
	case strings.Contains(msg, "permission_denied"):
		phase = "permission_denied"
	}
	f = fault(phase, strings.ToValidUTF8(msg, "?"))
	if m := lineNumber.FindStringSubmatch(msg); m != nil {
		f.Line, _ = strconv.Atoi(m[1])
	}
	return f
}
func Text(s string) error {
	if len(s) > MaxSource {
		return fault("budget_exceeded", "Lua source exceeds 256 KiB")
	}
	if s == "" || !utf8.ValidString(s) || strings.ContainsAny(s, "\x00\x1b") {
		return fault("unsupported_script_language", "expected nonempty UTF-8 Lua source")
	}
	return nil
}
func (q Request) validate() error {
	if err := Text(q.Source); err != nil {
		return err
	}
	if q.Prelude != "" {
		if err := Text(q.Prelude); err != nil {
			return err
		}
		if q.Entry != "" {
			return fault("invalid_input", "unexpected module entry")
		}
	}
	if q.Entry != "" && !entryName.MatchString(q.Entry) {
		return fault("invalid_input", "invalid entry name")
	}
	if len(q.Args) > 8 {
		return fault("budget_exceeded", "too many arguments")
	}
	return nil
}

// Run is synchronous. It never returns while another goroutine is still
// executing the script. Standalone applications can use Process for a hard
// deadline in addition to cooperative cancellation and VM limits.
func Run(ctx context.Context, q Request) (out Result, err error) {
	if err = q.validate(); err != nil {
		return
	}
	if err = ctx.Err(); err != nil {
		return Result{}, classify(err, "cancelled")
	}
	l := q.Limits.Effective()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(l.TimeoutMS)*time.Millisecond)
	defer cancel()
	phase := "runtime_error"
	defer func() {
		if recover() != nil {
			err = fault("runtime_error", "interpreter stopped unexpectedly")
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		if err != nil {
			out.Value = nil
			err = classify(err, phase)
		}
	}()
	s := lua.New(lua.WithLibs(lua.LibBase|lua.LibString|lua.LibMath|lua.LibTable|lua.LibUTF8), lua.WithNoEnv(), lua.WithOutput(io.Discard), lua.WithErrorOutput(io.Discard), lua.WithContext(ctx), lua.WithMemoryLimit(l.Memory), lua.WithInstructionLimit(l.Instructions))
	defer s.Close()
	if s.JITEnabled() {
		return out, fault("execution_disabled", "interpreter required")
	}
	if s.MemoryUsage() > l.Memory {
		return out, fault("budget_exceeded", "VM memory limit")
	}
	if err = restrict(s, q.Seed); err != nil {
		return
	}
	depth := 0
	var stopped error
	s.SetHostHook(func(st *lua.State, ev lua.HookEvent, line int) error {
		if ev == lua.HookReturn {
			if depth > 0 {
				depth--
			}
			return nil
		}
		if ev == lua.HookCall {
			depth++
		}
		out.Metrics.Calls++
		if depth > 128 || out.Metrics.Calls > l.Calls {
			stopped = fault("budget_exceeded", "call depth or call count exceeded")
			return stopped
		}
		return ctx.Err()
	}, lua.HookMaskCall|lua.HookMaskRet, 0)
	defer func() {
		out.Metrics.Instructions = s.InstructionsExecuted()
		out.Metrics.Memory = s.MemoryUsage()
		if stopped != nil {
			err = stopped
		}
	}()
	pins := make([]*lua.Handle, 0, 16)
	pin := func(v lua.Value) lua.Value { pins = append(pins, s.Pin(v)); return v }
	defer func() {
		for _, p := range pins {
			p.Release()
		}
	}()
	input := bridge{ctx: ctx, s: s, remaining: l.Input, count: l.Values, depth: l.Depth}
	args := make([]lua.Value, len(q.Args))
	for i, a := range q.Args {
		var v lua.Value
		if v, err = input.push(a, 0); err != nil {
			return
		}
		args[i] = pin(v)
	}
	call := func(fn lua.Value, vals ...lua.Value) (lua.Value, error) {
		if e := ctx.Err(); e != nil {
			return lua.Nil(), e
		}
		start := time.Now()
		v, e := s.Call1(fn, vals...)
		out.Metrics.EvalUS += time.Since(start).Microseconds()
		if e != nil {
			return lua.Nil(), e
		}
		return pin(v), nil
	}
	compile := func(name, src string) (lua.Value, error) {
		start := time.Now()
		chunk, e := s.Compile("="+name, src)
		out.Metrics.CompileUS += time.Since(start).Microseconds()
		if e != nil {
			return lua.Nil(), classify(e, "syntax_error")
		}
		v, e := s.Load(chunk)
		if e != nil {
			return lua.Nil(), e
		}
		return pin(v), nil
	}
	var collector lua.Value
	if q.Prelude != "" {
		fn, e := compile("api", q.Prelude)
		if e != nil {
			return out, e
		}
		collector, e = call(fn, args...)
		if e != nil {
			return out, e
		}
		if !collector.IsClosure() {
			return out, fault("invalid_input", "invalid authoring adapter")
		}
		args = nil
	}
	fn, e := compile("script", q.Source)
	if e != nil {
		return out, e
	}
	var result lua.Value
	if q.Entry != "" {
		mod, e := call(fn)
		if e != nil {
			return out, e
		}
		t := s.TableOf(mod)
		if t == nil || t.Metatable() != nil {
			return out, fault("invalid_output", "expected a module table")
		}
		fn = t.GetString(q.Entry)
		if !fn.IsClosure() {
			return out, fault("missing_generator", fmt.Sprintf("missing function %q", q.Entry))
		}
	}
	if result, err = call(fn, args...); err != nil {
		return
	}
	if q.Prelude != "" {
		if result, err = call(collector, result); err != nil {
			return
		}
	}
	phase = "invalid_output"
	output := bridge{ctx: ctx, s: s, remaining: l.Output, count: l.Values, depth: l.Depth, parents: map[lua.Value]bool{}}
	out.Value, err = output.pull(result, 0)
	return
}
