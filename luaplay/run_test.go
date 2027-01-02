package luaplay_test

import (
	"context"
	"math"
	"reflect"
	"sync"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
	"github.com/qiyuanhuakai/deziroslides/internal/testfixture"
	"github.com/qiyuanhuakai/deziroslides/luahost"
	"github.com/qiyuanhuakai/deziroslides/luaplay"
)

func event(x float64) reaction.Event { return reaction.Event{Name: "threshold.changed", Value: x} }
func open(t *testing.T, d reaction.Definition) *reaction.Stream {
	t.Helper()
	s, err := reaction.New("session", "page", d)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if _, err = s.Submit(event(7), 1, 0); contract.Code(err) != "execution_disabled" {
		t.Fatal("default grant")
	}
	if err = s.Allow(true); err != nil {
		t.Fatal(err)
	}
	return s
}
func push(t *testing.T, s *reaction.Stream, x float64, step int, ms float64) reaction.Job {
	t.Helper()
	j, err := s.Submit(event(x), step, ms)
	if err != nil || j == nil {
		t.Fatal(x, err)
	}
	return *j
}
func result(t *testing.T, j reaction.Job) reaction.Answer {
	t.Helper()
	r, m := luaplay.Run(t.Context(), j, luahost.Run)
	if r.Failure != "" || m.Calls == 0 || m.Instructions == 0 {
		t.Fatal(r.Failure, m)
	}
	return r
}
func TestThresholdHistory(t *testing.T) {
	d := testfixture.Threshold()
	s := open(t, d)
	if s.Snapshot().Current.Result.Patch["summary.count"] != 2. {
		t.Fatal("default")
	}
	if _, e := s.Submit(event(5), 0, 0); e != nil {
		t.Fatal(e)
	}
	if j, e := s.Submit(event(math.Inf(1)), 0, 0); j != nil || e == nil {
		t.Fatal("infinite input")
	}
	for _, v := range []struct {
		x, n float64
		step int
		ms   float64
	}{{6, 1, 0, 400}, {10, 0, 0, 900}, {0, 3, 1, 0}, {5, 2, 1, 10}} {
		j := push(t, s, v.x, v.step, v.ms)
		if s.Snapshot().Pending.Value != v.x {
			t.Fatal("pending")
		}
		a := result(t, j)
		if a.Result.Patch["summary.count"] != v.n {
			t.Fatal(a.Result)
		}
		if _, err := s.Finish(a); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Finish(a); contract.Code(err) != "stale_result" {
			t.Fatal(err)
		}
		a.Result.Patch["summary.count"] = -1
		if s.Snapshot().Current.Result.Patch["summary.count"] != v.n {
			t.Fatal("result aliased")
		}
	}
	a, _ := s.Sample(0, 400)
	if a.Result.Patch["summary.count"] != 1. {
		t.Fatal("future input changed past")
	}
	if err := s.Visit(0, -1); err != nil || s.Snapshot().Current.Result.Patch["summary.count"] != 0. {
		t.Fatal("restore", err)
	}
	if err := s.Visit(0, 400); err != nil {
		t.Fatal(err)
	}
	j := push(t, s, 2, 0, 410)
	if _, err := s.Finish(result(t, j)); err != nil {
		t.Fatal(err)
	}
	b, _ := s.Sample(2, -1)
	if b.Result.Patch["summary.count"] != 3. || len(s.Log()) != 3 {
		t.Fatal("future branch survived")
	}
	if err := s.Allow(false); err != nil || s.Snapshot().Enabled || !reflect.DeepEqual(s.Snapshot().Current.Result, d.Initial) {
		t.Fatal("revoke", err)
	}
	s.Close()
	s.Close()
	if s.Snapshot().Failure != "closed" {
		t.Fatal("close")
	}
}
func TestLatestAndOrderedEvents(t *testing.T) {
	d := testfixture.Threshold()
	s := open(t, d)
	a := push(t, s, 9, 0, 1)
	b := push(t, s, 4, 0, 3)
	if _, err := s.Finish(result(t, a)); contract.Code(err) != "stale_result" {
		t.Fatal(err)
	}
	if _, err := s.Finish(result(t, b)); err != nil {
		t.Fatal(err)
	}
	j := push(t, s, 3, 0, 6)
	s.Reset()
	if _, err := s.Finish(result(t, j)); contract.Code(err) != "stale_result" {
		t.Fatal(err)
	}
	k := event(0).Name
	trigger := d.Events[k]
	trigger.Latest = false
	trigger.Kind = "increment"
	d.Events[k] = trigger
	s = open(t, d)
	j = push(t, s, 9, 0, 0)
	for i := range 31 {
		if pending, e := s.Submit(event(float64(i%10)), 0, float64(i)); pending != nil || e != nil {
			t.Fatal(pending, e)
		}
	}
	if _, err := s.Submit(event(8), 0, 50); contract.Code(err) != "budget_exceeded" {
		t.Fatal(err)
	}
	for cursor := &j; cursor != nil; {
		next, e := s.Finish(result(t, *cursor))
		if e != nil {
			t.Fatal(e)
		}
		cursor = next
	}
	if len(s.Log()) != 33 {
		t.Fatal("lost ordered event")
	}
}
func TestPermissionsAndRecovery(t *testing.T) {
	d := testfixture.Threshold()
	if err := d.RequireMembers("plot", map[string]bool{"a": true, "b": true, "c": true}); err == nil {
		t.Fatal("outside reference")
	}
	s := open(t, d)
	j := push(t, s, 6, 0, 0)
	if a, _ := luaplay.Run(t.Context(), j, nil); a.Failure != "execution_disabled" {
		t.Fatal(a)
	}
	j.Ticket.Revision = "old"
	if a, _ := luaplay.Run(t.Context(), j, luahost.Run); a.Failure != "stale_result" {
		t.Fatal(a)
	}
	s.Reset()
	for i := 0; i < 3; i++ {
		j = push(t, s, 6, 0, 0)
		a := result(t, j)
		a.Result.Patch["points.opacity"] = []any{1., 1., 2.}
		if _, err := s.Finish(a); contract.Code(err) != "invalid_output" {
			t.Fatal(err)
		}
	}
	if _, err := s.Submit(event(4), 0, 0); contract.Code(err) != "execution_disabled" {
		t.Fatal(err)
	}
	s.Reset()
	j = push(t, s, 8, 0, 0)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if a, _ := luaplay.Run(ctx, j, luahost.Run); a.Failure != "cancelled" {
		t.Fatal(a)
	}
	if _, err := s.Finish(result(t, j)); err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{"return {update=function()return require('io')end}", "return {update=function()return dzs.scene('wrong')end}", "while true do end", "return {update=function()return {patch={extra=0},state={}}end}", "return {update=function()local v={} v.x=v return v end}"} {
		d.Source = src
		d.SHA256 = contract.Digest([]byte(src))
		bad := open(t, d)
		j = push(t, bad, 7, 0, 0)
		a, _ := luaplay.Run(t.Context(), j, luahost.Run)
		if a.Failure == "" {
			t.Fatal(src)
		}
	}
}
func TestStreamRace(t *testing.T) {
	s := open(t, testfixture.Threshold())
	var g sync.WaitGroup
	for k := range 4 {
		g.Go(func() {
			for i := range 12 {
				_, _ = s.Sample(1, 0)
				if k == 0 {
					s.Reset()
					continue
				}
				if j, _ := s.Submit(event(float64(i%10)), 1, 0); j != nil {
					a, _ := luaplay.Run(t.Context(), *j, luahost.Run)
					_, _ = s.Finish(a)
				}
			}
		})
	}
	g.Wait()
}
