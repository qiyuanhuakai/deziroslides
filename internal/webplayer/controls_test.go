package webplayer

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core/reaction"
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/playwire"
	"github.com/qiyuanhuakai/deziroslides/internal/reactive"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/testbook"
	"github.com/qiyuanhuakai/deziroslides/luahost"
	"github.com/qiyuanhuakai/deziroslides/luaplay"
)

func TestInteractiveWire(t *testing.T) {
	for _, live := range []bool{false, true} {
		p, err := Open(testbook.File(live))
		if err != nil {
			t.Fatal(err)
		}
		stream := encode(t, playwire.Project(p))
		if bytes.Contains(stream, []byte("PRIVATE_")) || bytes.Contains(stream, []byte("local function update")) != live {
			t.Fatal("bad public data boundary")
		}
		q, err := Decode(stream)
		if err != nil {
			t.Fatal(err)
		}
		s := New(q)
		defer s.Close()
		if !live {
			if s.controls != nil {
				t.Fatal("unexpected worker")
			}
			continue
		}
		call := func(i int, c reactive.Command) reactive.Response {
			t.Helper()
			v, e := s.Call("controls", Request{Index: i, Control: c})
			if e != nil {
				t.Fatal(e)
			}
			return v.(reactive.Response)
		}
		r := call(0, reactive.Command{Action: "status"})
		if len(r.Controls) != 1 || r.Controls[0].Enabled {
			t.Fatal(r)
		}
		key := r.Controls[0].Key
		call(0, reactive.Command{Action: "enable", Key: key})
		submit := func(x float64) *reaction.Job {
			r := call(0, reactive.Command{Action: "event", Key: key, Event: &reaction.Event{Name: "threshold.changed", Value: x}})
			if r.Job == nil {
				t.Fatalf("event %v: %+v", x, r)
			}
			return r.Job
		}
		v := submit(6.01)
		a, _ := luaplay.Run(t.Context(), *v, luahost.Run)
		r = call(0, reactive.Command{Action: "finish", Key: key, Answer: &a})
		if !r.Changed || r.Controls[0].Readout["summary.count"] != 1. {
			t.Fatal(r)
		}
		frame := func(alpha float64, count string) {
			t.Helper()
			q, e := s.Call("frame", Request{Index: 0, Retain: true, Stream: true})
			if e != nil {
				t.Fatal(e)
			}
			f, ok := q.(*Packet)
			if !ok {
				t.Fatalf("%T", q)
			}
			if f.State.Elements["plot/total"]["content"] != count || f.State.Elements["plot/b"]["opacity"] != alpha {
				t.Fatal(f.State.Elements)
			}
		}
		frame(.2, "1")
		a, _ = luaplay.Run(t.Context(), *submit(2), luahost.Run)
		if r := call(2, reactive.Command{Action: "visit"}); len(r.Controls) != 0 || len(r.Cancel) != 1 {
			t.Fatal(r)
		}
		if r := call(0, reactive.Command{Action: "finish", Key: key, Answer: &a}); r.Problem != "stale_result" {
			t.Fatal(r)
		}
		frame(.2, "1")
		call(0, reactive.Command{Action: "disable", Key: key})
		frame(1, "2")
		s.Close()
	}
}

func TestStaticAndChangedControl(t *testing.T) {
	for _, mode := range []string{"explicit", "static", "hidden", "input", "binding", "notice", "orphan"} {
		t.Run(mode, func(t *testing.T) {
			d := testbook.Threshold(true)
			s := store.Find(d, "scenes", "s1")
			c := store.Obj(store.List(s[reactive.Field])[0])
			switch mode {
			case "hidden":
				store.Find(d, "slides", "p1")["hidden"] = true
			case "input":
				store.Obj(store.Obj(c["handler"])["input"])["values"] = []any{3., 4., 5.}
			case "notice":
				c["notice"] = "PRIVATE_NOTICE"
			case "orphan":
				store.Definition(s, "plot/b")["id"] = "different"
			case "binding":
				store.Definition(s, "plot/total")["content"] = "456"
			}
			p, e := store.Compile(d)
			if e != nil {
				t.Fatal(e)
			}
			var q *store.Plan
			if mode == "static" {
				q, e = p.Playback(false)
			} else {
				q, e = p.InteractivePlayback(mode != "explicit")
			}
			if e != nil {
				t.Fatal(e)
			}
			raw, e := json.Marshal(q)
			if e != nil {
				t.Fatal(e)
			}
			if bytes.Contains(raw, []byte("PRIVATE_")) || bytes.Contains(raw, []byte("local function update")) {
				t.Fatal("unexpected private content or code")
			}
			if engine.Meta(q)[reactive.Manifest] != nil {
				t.Fatal("runtime dependency")
			}
			if mode != "static" && mode != "hidden" && engine.Meta(q)[reactive.Disabled] == nil {
				t.Fatal("silent fallback")
			}
		})
	}
}
