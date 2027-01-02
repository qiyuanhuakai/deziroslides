package luahost_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"

	host "github.com/qiyuanhuakai/deziroslides/luahost"
)

func TestModule(t *testing.T) {
	seed := uint32(7)
	in := map[string]any{"名字": "地球", "numbers": []any{1, 4, 9, 16}}
	q := host.Request{Source: "local f=function(x)return math.sqrt(x)end\nreturn {run=function(a) local b={} for i,x in ipairs(a.numbers)do b[i]=f(x)end a.numbers[1]=15 return { b, keys(a),utf8.len(a['名字']), random(), _VERSION } end}", Args: []any{in}, Entry: "run", Seed: &seed}
	for range 4 {
		r, e := host.Run(t.Context(), q)
		if e != nil {
			t.Fatal(e)
		}
		if want := []any{[]any{1., 2., 3., 4.}, []any{"numbers", "名字"}, 2., float64(1025555898) / 4294967296, "Lua 5.5"}; !reflect.DeepEqual(r.Value, want) {
			t.Fatalf("got %+v want %v", r, want)
		}
		if r.Metrics.Instructions == 0 || r.Metrics.Calls == 0 || r.Metrics.Memory <= 0 {
			t.Fatalf("counters %+v", r.Metrics)
		}
	}
	if in["numbers"].([]any)[0] != 1 {
		t.Fatal("input mutated")
	}
}
func TestClosedEnvironment(t *testing.T) {
	const src = "assert(io==nil and os==nil and debug==nil and package==nil and require==nil and load==nil and loadfile==nil and dofile==nil and _G==nil); assert(coroutine==nil and pairs==nil and next==nil and getmetatable==nil and setmetatable==nil); assert(math.random==nil and string.dump==nil and ('x').dump==nil and ('x').rep==nil and print==nil and random==nil);assert(dzs==nil and secret==nil);secret='only mine';return 1"
	for range 5 {
		r, e := host.Run(t.Context(), host.Request{Source: src})
		if e != nil || r.Value != 1. {
			t.Fatal(r, e)
		}
	}
}
func TestBadInputs(t *testing.T) {
	for i, c := range []struct {
		q    host.Request
		code string
	}{
		{host.Request{Source: "\x1bLua"}, "unsupported_script_language"},
		{host.Request{Source: "return function() end"}, "invalid_output"},
		{host.Request{Source: "return 0/0"}, "invalid_output"},
		{host.Request{Source: "return { [1000000000]=1 }"}, "invalid_output"},
		{host.Request{Source: "local t={}; t.self=t;return t"}, "invalid_output"},
		{host.Request{Source: "return {x=1,3}"}, "invalid_output"},
		{host.Request{Source: "return {} ", Entry: "make"}, "missing_generator"},
		{host.Request{Source: "return math.sqrt(1)", Args: []any{math.NaN()}}, "invalid_input"},
		{host.Request{Source: "local x=0\nreturn )"}, "syntax_error"},
		{host.Request{Source: "local x=0\nerror('oops')"}, "runtime_error"},
		{host.Request{Source: "return 'long'", Limits: host.Limits{Output: 2}}, "budget_exceeded"},
		{host.Request{Source: "local b={};for i=1,12000 do b[i]=i end; return b", Limits: host.Limits{Memory: 100000}}, "budget_exceeded"},
		{host.Request{Source: "local function f() return 1+f() end; return f()"}, "budget_exceeded"},
		{host.Request{Source: "while true do end", Limits: host.Limits{Instructions: 2000}}, "budget_exceeded"},
		{host.Request{Source: "return {foo=function() pcall(function()while true do end end)end}", Entry: "foo", Limits: host.Limits{Instructions: 2000}}, "budget_exceeded"},
	} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			r, err := host.Run(t.Context(), c.q)
			if r.Value != nil || host.Code(err) != c.code {
				t.Fatalf("expected %s got %v %v", c.code, r, err)
			}
			if i == 8 || i == 9 {
				var f *host.Fault
				if !errors.As(err, &f) || f.Line != 2 {
					t.Errorf("location: %+v", err)
				}
			}
		})
	}
}
func TestCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cancel()
	if _, e := host.Run(ctx, host.Request{Source: "return 1"}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	ctx2, cancel2 := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel2()
	_, e := host.Run(ctx2, host.Request{Source: "while true do end"})
	if !errors.Is(e, context.DeadlineExceeded) && host.Code(e) != "budget_exceeded" {
		t.Fatal(e)
	}
}
func TestCollector(t *testing.T) {
	q := host.Request{Source: "add(5)", Prelude: "local n=...;function add(x)n=n+x end;return function()return n end", Args: []any{7}}
	r, e := host.Run(t.Context(), q)
	if e != nil || r.Value != 12. {
		t.Fatal(r, e)
	}
}
