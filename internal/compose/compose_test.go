package compose

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

func TestMain(m *testing.M) {
	if luahost.ServeWorker() {
		return
	}
	os.Exit(m.Run())
}

func run(t *testing.T, src string, opt Options) *Candidate {
	t.Helper()
	if opt.Runner == nil {
		opt.Runner = luahost.Run
	}
	c, err := Run(t.Context(), store.Snapshot{}, Request{Source: src}, opt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Preview(store.Task{}); err != nil {
		t.Fatal(err)
	}
	return c
}
func figure(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../../examples/lua/figure.lua")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func TestAuthoringTrajectory(t *testing.T) {
	src := figure(t)
	c := run(t, src, Local())
	p, err := c.Preview(store.Task{})
	if err != nil {
		t.Fatal(err)
	}
	sc := store.Find(p.Doc, "scenes", "harmonics")
	if len(store.List(store.Obj(sc["base"])["elements"])) != 1 || len(store.List(sc["steps"])) != 1 {
		t.Fatal("wrong object count")
	}
	plan := p.Book.Scenes["harmonics"]
	if len(plan.Steps) != 1 || plan.Steps[0].Duration != 2400 || !plan.Steps[0].Enter {
		t.Fatalf("incorrect timing %#v", plan.Steps[0].Duration)
	}
	play, err := p.Playback(false)
	if err != nil {
		t.Fatal(err)
	}
	bytes, err := json.Marshal(play)
	if err != nil || strings.Contains(string(bytes), "math.cos") || strings.Contains(string(bytes), "amplitude") {
		t.Fatal("source leaked", err)
	}
}
func TestSelections(t *testing.T) {
	d, err := batch.Rows(t.Context(), "results", "row_id", []O{
		{"row_id": "p", "x": 23., "y": 28., "group": "treatment", "selected": true},
		{"row_id": "q", "x": 52., "y": 65., "group": "control", "selected": false},
	})
	if err != nil {
		t.Fatal(err)
	}
	c := run(t, `local d=dzs.dataset("results")
 local s=dzs.scene("overview")
 local p=s:batch("circle",{id="points",data=d,key="row_id",role="data-point",group_by="group",x="x",y="y",radius=3})
 p:bind{opacity="selected ? 1 : 0.2"}
 s:select{role="data-point",group="control",min=1,max=1}:style{fill="#999999"}
 s:step("details")
 s:text{id="note",role="label",text="Description",y=72}
 s:select{role="label",step_id="details"}:translate(0,-12)`, Options{Tables: map[string]*batch.Table{"results": d}})
	if len(c.Reports[0].Matches) != 2 {
		t.Fatal("missing selection metrics")
	}
	p, _ := c.Preview(store.Task{})
	sc := store.Find(p.Doc, "scenes", "overview")
	if store.Definition(sc, "note")["y"] != 60. {
		t.Fatal("wrong selection")
	}
	var l batch.Layer
	if err := decode(store.Obj(store.Definition(sc, "points")["data"])["marks"], &l); err != nil {
		t.Fatal(err)
	}
	idx, err := l.Index()
	if err != nil {
		t.Fatal(err)
	}
	if m, _ := idx.Lookup("q"); m.Fill != "#999999" || m.Opacity != .2 {
		t.Fatal(m)
	}
}
func TestScope(t *testing.T) {
	h, err := NewDocument("test")
	if err != nil {
		t.Fatal(err)
	}
	r, err := Run(t.Context(), h, Request{Source: figure(t), Scene: "test"}, Local())
	if r != nil || contract.Code(err) != "out_of_scope" {
		t.Fatal(err)
	}
}
