//go:build !js && !wasip1

package luahost_test

import (
	"context"
	"os"
	"testing"
	"time"

	host "github.com/qiyuanhuakai/deziroslides/luahost"
)

func TestMain(m *testing.M) {
	if host.ServeWorker() {
		return
	}
	os.Exit(m.Run())
}
func TestWorker(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Millisecond)
	defer cancel()
	if _, e := host.Process(ctx, host.Request{Source: "while true do end"}); host.Code(e) != "timeout" {
		t.Fatal(e)
	}
	for _, src := range []string{"while true do end", "return 11"} {
		x, e := host.Process(t.Context(), host.Request{Source: src, Limits: host.Limits{Instructions: 5000}})
		if src == "return 11" {
			if x.Value != 11. || e != nil {
				t.Fatal(x, e)
			}
		} else if host.Code(e) != "budget_exceeded" {
			t.Fatal(e)
		}
	}
}
