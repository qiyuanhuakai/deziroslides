package luaauthor

import (
	"context"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/luahost"
	"os"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if luahost.ServeWorker() {
		return
	}
	os.Exit(m.Run())
}

func TestFigure(t *testing.T) {
	src, err := os.ReadFile("../examples/lua/figure.lua")
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range []luahost.Runner{luahost.Run, luahost.Process} {
		p, err := Evaluate(t.Context(), run, Request{Source: string(src)})
		if err != nil {
			t.Fatal(err)
		}
		items := p.Scenes[0].Items
		if len(items) != 3 || items[1].Kind != "curve" || items[2].Target != "orbit" || items[2].Fields["kind"] != "trace" {
			t.Fatal("unexpected figure")
		}
		x := items[1].Fields["points"].([]any)
		if len(x) != 1024 || x[0] != 1.3 || x[1022] == x[0] {
			t.Fatalf("%d %v %v", len(x), x[0], x[len(x)-2])
		}
	}
}

func TestLimited(t *testing.T) {
	head := "local s=dzs.scene('a')\ns:text{id='text',text='ABC'}\n"
	for _, tt := range []struct{ body, code string }{
		{"dzs.compute('x',{},function() s:shape{id='oops'} end)", "runtime_error"},
		{"dzs.compute('x',{depends={'x'}},function()return 1 end)", "dependency_cycle"},
		{"s:shape{id='bad',value=function()end}", "invalid_output"},
		{"dzs.scene('b'):text{id='second'} return {patch={}}", "runtime_error"},
		{"while true do end", "budget_exceeded"},
		{"return os.execute('false')", "runtime_error"},
		{"~", "syntax_error"},
	} {
		_, err := Evaluate(t.Context(), luahost.Run, Request{Source: head + tt.body, Limits: luahost.Limits{Instructions: 10000}})
		if contract.Code(err) != tt.code {
			t.Errorf("%s: %v", tt.body, err)
		}
	}
	if _, err := Evaluate(t.Context(), func(ctx context.Context, q luahost.Request) (luahost.Result, error) {
		return luahost.Result{Value: Object{"scenes": []any{Object{"id": "bad", "items": []any{Object{"kind": "delete_slide", "fields": Object{}}}}}}}, nil
	}, Request{Source: strings.Repeat(" ", 8)}); contract.Code(err) != "invalid_output" {
		t.Fatal(err)
	}
}
