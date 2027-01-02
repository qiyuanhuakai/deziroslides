// Package luaplay is an optional adapter for a single explicitly authorized
// event. It never opens a document, grants an authorization or resolves a
// provider. Use luahost.Process in the application or a dedicated Web Worker.
package luaplay

import (
	"context"
	"encoding/json"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

const MaxInput = 1 << 20

// Run is synchronous and bounded. A nil interpreter denotes a disabled host.
func Run(ctx context.Context, j reaction.Job, run luahost.Runner) (reaction.Answer, luahost.Metrics) {
	t, d := j.Ticket, j.Definition
	reply := reaction.Answer{Ticket: t}
	var m luahost.Metrics
	fail := func(code string) (reaction.Answer, luahost.Metrics) { reply.Failure = code; return reply, m }
	if run == nil || d.Source == "" {
		return fail("execution_disabled")
	}
	if ctx.Err() != nil {
		return fail(luahost.Code(ctx.Err()))
	}
	if t.Instance != d.Instance || t.Handler != d.ID || t.Digest != d.SHA256 || t.Revision != d.Revision || !contract.Key(t.Session) || !contract.Key(t.Page) || t.Request == 0 || t.Epoch == 0 || !contract.Finite(t.MS) || t.MS < 0 || t.Step < 0 {
		return fail("stale_result")
	}
	if err := d.Check(); err != nil {
		return fail(contract.Code(err))
	}
	if err := d.StateSchema.Validate(j.State); err != nil {
		return fail("invalid_input")
	}
	if err := d.CheckEvent(j.Event); err != nil {
		return fail("invalid_input")
	}
	arg := contract.Object{"name": j.Event.Name, "value": j.Event.Value}
	seed := d.Seed
	result, err := run(ctx, luahost.Request{
		Source: d.Source, Entry: d.Entry, Seed: &seed,
		Args:   []any{d.Input, j.State, arg},
		Limits: luahost.Limits{Instructions: 1_000_000, Calls: 30000, TimeoutMS: 350, Memory: 16 << 20, Input: MaxInput, Output: reaction.MaxState, Depth: 24, Values: 90000},
	})
	m = result.Metrics
	if err != nil {
		return fail(luahost.Code(err))
	}
	if ctx.Err() != nil {
		return fail(luahost.Code(ctx.Err()))
	}
	raw, err := json.Marshal(result.Value)
	if err != nil {
		return fail("invalid_output")
	}
	var value reaction.Result
	if err = contract.Decode(raw, &value, reaction.MaxState); err != nil || d.CheckResult(value) != nil {
		return fail("invalid_output")
	}
	reply.Result = &value
	return reply, m
}
