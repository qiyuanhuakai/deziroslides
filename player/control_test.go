package player_test

import (
	"bytes"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core/reaction"
	"github.com/qiyuanhuakai/deziroslides/internal/testbook"
	"github.com/qiyuanhuakai/deziroslides/luahost"
	"github.com/qiyuanhuakai/deziroslides/luaplay"
	"github.com/qiyuanhuakai/deziroslides/player"
)

func TestViewerControl(t *testing.T) {
	p, err := player.Open(testbook.File(true))
	must(t, err)
	defer p.Close()
	data, e := p.PlanJSON()
	must(t, e)
	if bytes.Contains(data, []byte("PRIVATE_")) {
		t.Fatal("private data shipped")
	}
	v := p.Control(player.ControlCommand{Action: "status"})
	if len(v.Controls) != 1 || v.Controls[0].Enabled {
		t.Fatalf("%+v", v)
	}
	k := v.Controls[0].Key
	p.Control(player.ControlCommand{Key: k, Action: "enable"})
	set := func(value float64) {
		t.Helper()
		q := p.Control(player.ControlCommand{Key: k, Action: "event", Event: &reaction.Event{Name: "threshold.changed", Value: value}})
		if q.Job == nil {
			t.Fatalf("no task: %v", q)
		}
		a, _ := luaplay.Run(t.Context(), *q.Job, luahost.Run)
		r := p.Control(player.ControlCommand{Key: k, Action: "finish", Answer: &a})
		if !r.Changed || r.Problem != "" {
			t.Fatal(r)
		}
	}
	check := func(f *player.Frame, total string, alpha float64) {
		t.Helper()
		seen := 0
		for _, n := range f.Nodes {
			switch n.ID {
			case "plot/total":
				if n.Text != total {
					t.Errorf("label %s wanted %s", n.Text, total)
				}
				seen++
			case "plot/b":
				if n.Alpha != alpha {
					t.Errorf("opacity %f wanted %f", n.Alpha, alpha)
				}
				seen++
			}
		}
		if seen != 2 {
			t.Fatalf("missing members %v", f.Sample.State.Order)
		}
	}
	set(6)
	f, err := p.Evaluate()
	must(t, err)
	check(f, "1", .2)
	f, err = p.Sample(0, 0)
	must(t, err)
	check(f, "2", 1)
	f, err = p.SampleCommitted(0, 0)
	must(t, err)
	check(f, "1", .2)
	must(t, p.Jump(1))
	set(0)
	f, err = p.EvaluateWithText(nil)
	must(t, err)
	check(f, "3", 1)
	must(t, p.Jump(0))
	f, err = p.Evaluate()
	must(t, err)
	check(f, "1", .2)
	p.Control(player.ControlCommand{Action: "revoke"})
	f, err = p.Evaluate()
	must(t, err)
	check(f, "2", 1)
}
