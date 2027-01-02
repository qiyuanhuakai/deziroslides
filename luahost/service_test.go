//go:build !js && !wasip1

package luahost_test

import (
	"context"
	"testing"
	"time"

	"github.com/qiyuanhuakai/deziroslides/core/reaction"
	"github.com/qiyuanhuakai/deziroslides/internal/testfixture"
	host "github.com/qiyuanhuakai/deziroslides/luahost"
	"github.com/qiyuanhuakai/deziroslides/luaplay"
)

func TestPlaybackService(t *testing.T) {
	w := new(host.Worker)
	defer w.Close()
	h := testfixture.Threshold()
	s, e := reaction.New("s", "p", h)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	_ = s.Allow(true)
	for i, v := range []float64{6.3, 0, 10, 5.3, 3, 9, 5} {
		j, err := s.Submit(reaction.Event{Name: "threshold.changed", Value: v}, 0, float64(i))
		if err != nil || j == nil {
			t.Fatal(err)
		}
		before := time.Now()
		a, _ := luaplay.Run(t.Context(), *j, w.Run)
		t.Log(i, time.Since(before))
		same, _ := luaplay.Run(t.Context(), *j, host.Run)
		if a.Result == nil || same.Result == nil || a.Result.Patch["summary.count"] != same.Result.Patch["summary.count"] {
			t.Fatal(a.Failure)
		}
		if _, err = s.Finish(a); err != nil {
			t.Fatal(err)
		}
	}
	q := host.Request{Source: "return {run=function() return 1 end}", Entry: "run", Args: []any{map[string]any{}, map[string]any{}, map[string]any{}}, Seed: new(uint32)}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := w.Run(canceled, q); host.Code(err) != "cancelled" {
		t.Fatal(err)
	}
	timeout, stop := context.WithTimeout(t.Context(), time.Millisecond)
	defer stop()
	loop := q
	loop.Source = "return {run=function() while true do end end}"
	if _, err := w.Run(timeout, loop); host.Code(err) != "timeout" {
		t.Fatal(err)
	}
	if r, err := w.Run(t.Context(), q); err != nil || r.Value != 1. {
		t.Fatal("rebuild", r, err)
	}
	if _, err := w.Run(t.Context(), host.Request{Source: "return 1"}); host.Code(err) != "permission_denied" {
		t.Fatal("foreign role", err)
	}
	w.Close()
	if _, err := w.Run(t.Context(), q); host.Code(err) != "execution_disabled" {
		t.Fatal("late start", err)
	}
}
