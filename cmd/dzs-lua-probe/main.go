// Command dzs-lua-probe checks a real, bounded Lua call in native and
// js/wasm builds. It accepts no document or external script.
package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/qiyuanhuakai/deziroslides/luahost"
)

func main() {
	cases := []struct{ name, src, code string }{
		{"module", "local k=2;return {run=function(t) local v={}; for i,n in ipairs(t.x)do v[i]=k*n end return {v,keys(t),utf8.len(t.s),math.cos(0)} end}", ""},
		{"sandbox", "return {run=function()assert(io==nil and require==nil and package==nil and debug==nil and load==nil and dofile==nil and os==nil and string.dump==nil and dzs==nil);return true end}", ""},
		{"top", "while true do end", "budget_exceeded"},
		{"body", "return {run=function()while true do end end}", "budget_exceeded"},
		{"syntax", "return )", "syntax_error"},
		{"error", "return {run=function()error('stopped')end}", "runtime_error"},
		{"recovered", "return {run=function()return 42 end}", ""},
	}
	report := map[string]any{"runtime": luahost.Runtime, "language": luahost.Language, "backend": "interpreter"}
	ctx := context.Background()
	for _, c := range cases {
		result, e := luahost.Run(ctx, luahost.Request{Source: c.src, Entry: "run", Args: []any{map[string]any{"x": []any{1, 2, 3}, "s": "中文"}}, Limits: luahost.Limits{Instructions: 20000}})
		if code := luahost.Code(e); code != c.code {
			panic(fmt.Errorf("%s: %v", c.name, e))
		}
		if e != nil {
			report[c.name] = c.code
		} else {
			report[c.name] = result.Value
		}
		if c.name == "module" {
			report["calls"] = result.Metrics.Calls
			report["instructions"] = result.Metrics.Instructions
		}
	}
	raw, _ := json.Marshal(report)
	publish(string(raw))
}
