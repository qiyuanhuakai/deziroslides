// Package luaext is an optional generator adapter. There is no VM at mount
// time and no ambient file, document, scene or player access. Supply one
// Session per authorized task. All its builds share a strict outer budget.
package luaext

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

type Usage struct {
	Runs         int   `json:"runs"`
	Instructions int64 `json:"instructions"`
	VMPeak       int64 `json:"vm_peak"`
	Output       int   `json:"output_bytes"`
	Input        int   `json:"input_bytes"`
	Calls        int   `json:"calls"`
	CompileUS    int64 `json:"compile_us"`
	EvalUS       int64 `json:"eval_us"`
}
type Session struct {
	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc
	runner luahost.Runner
	limits luahost.Limits
	used   Usage
	failed bool
}

func New(parent context.Context, run luahost.Runner, limits luahost.Limits) *Session {
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	return &Session{ctx: ctx, cancel: cancel, runner: run, limits: limits.Effective()}
}
func (s *Session) Usage() Usage { s.mu.Lock(); defer s.mu.Unlock(); return s.used }
func (s *Session) Close() error {
	s.cancel()
	s.mu.Lock()
	s.runner = nil
	s.mu.Unlock()
	return nil
}
func limit(id string) error {
	return contract.Error("budget_exceeded", id, "combined task budget exceeded")
}
func (s *Session) Execute(ctx context.Context, g dzsp.Grant, src []byte, in core.Object) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := g.Script.ID
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := s.ctx.Err(); err != nil {
		return nil, err
	}
	if s.runner == nil {
		return nil, contract.Error("execution_disabled", id, "no generator runner")
	}
	if s.failed {
		return nil, contract.Error("cancelled", id, "previous request failed")
	}
	ok := false
	defer func() {
		if !ok {
			s.failed = true
		}
	}()
	if !contract.Key(g.Scope) || g.Script.Role != dzsp.GeneratorAPI || !g.Script.Package.Valid() || !contract.Key(id) || !contract.Key(g.Script.Entry) {
		return nil, contract.Error("permission_denied", id, "incorrect scope or script role")
	}
	if contract.Digest(src) != g.Script.Digest {
		return nil, contract.Error("source_changed", id, "authorized digest differs")
	}
	raw, err := json.Marshal(in)
	if err != nil || contract.Digest(raw) != g.InputHash {
		return nil, contract.Error("permission_denied", id, "unauthorized input")
	}
	u := &s.used
	u.Input += len(raw)
	remaining := int64(32_000_000) - u.Instructions
	out := 24<<20 - u.Output
	if u.Runs >= 64 || u.Input > 24<<20 || remaining <= 0 || out <= 0 || u.Calls >= 2_000_000 {
		return nil, limit(id)
	}
	l := s.limits
	l.Instructions = min(l.Instructions, remaining)
	l.Output = min(l.Output, out)
	l.Calls = min(l.Calls, 2_000_000-u.Calls)
	req := luahost.Request{Source: string(src), Entry: g.Script.Entry, Args: []any{in}, Limits: l}
	if n, ok := contract.Number(in["seed"]); ok && n >= 0 && n <= 4294967295 && float64(uint32(n)) == n {
		req.Seed = contract.Ptr(uint32(n))
	}
	c, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	u.Runs++
	result, err := s.runner(c, req)
	if err != nil {
		d := contract.Error(luahost.Code(err), id, err.Error())
		var f *luahost.Fault
		if errors.As(err, &f) {
			d.Message = f.Message
			if f.Line != 0 {
				d.Path = fmt.Sprintf("%s:%d", id, f.Line)
			}
		}
		return nil, d
	}
	if err := c.Err(); err != nil {
		return nil, err
	}
	m := result.Metrics
	u.Instructions += m.Instructions
	u.Calls += m.Calls
	u.CompileUS += m.CompileUS
	u.EvalUS += m.EvalUS
	u.VMPeak = max(u.VMPeak, m.Memory)
	data, err := json.Marshal(result.Value)
	if err != nil {
		return nil, contract.Error("invalid_output", id, err.Error())
	}
	u.Output += len(data)
	if len(data) > l.Output || m.Instructions > l.Instructions || m.Calls > l.Calls {
		return nil, limit(id)
	}
	ok = true
	return result.Value, nil
}
