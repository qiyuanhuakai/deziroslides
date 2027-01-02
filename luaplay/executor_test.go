//go:build !js && !wasip1

package luaplay_test

import (
	"os"
	"testing"
	"time"

	"github.com/qiyuanhuakai/deziroslides/core/reaction"
	"github.com/qiyuanhuakai/deziroslides/internal/testfixture"
	"github.com/qiyuanhuakai/deziroslides/luahost"
	"github.com/qiyuanhuakai/deziroslides/luaplay"
)

func TestMain(m *testing.M) {
	if luahost.ServeWorker() {
		return
	}
	os.Exit(m.Run())
}

func TestIsolatedIndependentEvents(t *testing.T) {
	type result struct {
		key string
		a   reaction.Answer
	}
	mailbox := make(chan result, 64)
	pool := luaplay.NewExecutor(func(k string, a reaction.Answer) { mailbox <- result{k, a} })
	defer func() { pool.Close(); pool.Wait() }()
	s := open(t, testfixture.Threshold())
	last := push(t, s, 2, 0, 1)
	if !pool.Submit("x", last) {
		t.Fatal("submit")
	}
	other := open(t, testfixture.Threshold())
	y := push(t, other, 6, 0, 0)
	if !pool.Submit("y", y) {
		t.Fatal("second instance")
	}
	for i := range 20 {
		last = push(t, s, float64(i%10), 0, float64(i+2))
		if !pool.Submit("x", last) {
			t.Fatal("absolute change")
		}
	}
	completed := map[string]bool{}
	for len(completed) < 2 {
		select {
		case r := <-mailbox:
			if r.key == "x" && r.a.Ticket.Request != last.Ticket.Request {
				continue
			}
			if r.a.Result == nil || r.a.Failure != "" || completed[r.key] {
				t.Fatal(r)
			}
			completed[r.key] = true
			if r.key == "x" {
				if _, err := s.Finish(r.a); err != nil || r.a.Result.Patch["summary.count"] != 0. {
					t.Fatal(err, r.a)
				}
			} else {
				if _, err := other.Finish(r.a); err != nil || r.a.Result.Patch["summary.count"] != 1. {
					t.Fatal(err, r.a)
				}
			}
		case <-time.After(10 * time.Second):
			t.Fatal("worker stalled", completed)
		}
	}
	last = push(t, s, 0, 0, 50)
	if !pool.Submit("x", last) {
		t.Fatal()
	}
	pool.Cancel("x")
	s.Reset()
	last = push(t, s, 2, 0, 52)
	if !pool.Submit("x", last) {
		t.Fatal()
	}
	for {
		select {
		case r := <-mailbox:
			if r.a.Ticket != last.Ticket {
				continue
			}
			if _, err := s.Finish(r.a); err != nil || r.a.Result == nil || r.a.Result.Patch["summary.count"] != 3. {
				t.Fatalf("restart %v %v", r, err)
			}
			pool.Close()
			pool.Wait()
			if pool.Submit("x", last) {
				t.Fatal("closed executor admitted job")
			}
			return
		case <-time.After(10 * time.Second):
			t.Fatal("reuse after cancellation")
		}
	}
}
