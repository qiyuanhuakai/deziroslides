package compose

import (
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

const movingObject = `local s=dzs.scene("overview")
local p=s:shape{id="dot",shape="ellipse",x=20,y=20,w=20,h=20,fill="#112233"}
s:text{id="hidden",text="masked",x=120,y=20,w=20,h=20,opacity=0}
s:step("travel")
p:animate{id="shift",kind="keyframes",property="x",duration_ms=1000,keys={{t=0,value=20},{t=1,value=220}}}
`

func TestTemporalSelectionUsesPlaybackPose(t *testing.T) {
	c := run(t, movingObject+`
 s:select{when="visible",step_id="travel",region={space="local",ms=500,x=125,y=25,w=10,h=10},min=1,max=1}:style{fill="#333333"}
 s:select{when="visible",step_id="travel",at_ms=0,min=1,max=1}:translate(0,2)
 s:select{when="visible",step_id="travel",region={space="local",ms=1000,x=20,y=20,w=20,h=20},min=0,max=0}:translate(0,10)
 s:shape{id="caption",x=85,y=30,w=20,h=20}
 s:select{step_id="travel",min=1,max=1}:translate(10,0)
 s:select{when="visible",step_id="travel",min=2,max=2}:translate(0,1)`, Local())
	for i, want := range [][]string{{"dot"}, {"dot"}, {}, {"caption"}, {"dot", "caption"}} {
		if got := c.Reports[0].Matches[i].Keys; !slices.Equal(got, want) {
			t.Errorf("match %d = %v want %v", i, got, want)
		}
	}
	p, _ := c.Preview(store.Task{})
	sc := store.Find(p.Doc, "scenes", "overview")
	if v := store.Definition(sc, "dot"); v["y"] != 23. || store.Obj(v["style"])["bg"] != "#333333" {
		t.Fatalf("wrong selected object %#v", v)
	}
	if v := store.Definition(sc, "hidden"); v["y"] != 20. {
		t.Fatal("selected hidden")
	}
}

func TestTemporalSelectionProjectsEditedMarks(t *testing.T) {
	d, err := batch.Rows(t.Context(), "results", "row_id", []O{
		{"row_id": "a", "x": 20., "y": 20., "visible": true},
		{"row_id": "b", "x": 23., "y": 20., "visible": false},
		{"row_id": "c", "x": 120., "y": 20., "visible": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	c := run(t, `local s=dzs.scene("overview")
 local p=s:batch("circle",{id="points",data=dzs.dataset("results"),key="row_id",x="x",y="y",radius=3})
 p:bind{opacity="visible ? 1 : 0"}
 s:step("travel")
 p:animate{id="shift",kind="keyframes",property="x",duration_ms=1000,keys={{t=0,value=0},{t=1,value=200}}}
 s:select{when="visible",step_id="travel",region={space="local",ms=500,x=115,y=15,w=10,h=10},min=1,max=1}:translate(10,0)
 s:select{when="visible",step_id="travel",region={space="local",ms=500,x=128,y=15,w=4,h=10},min=1,max=1}:style{fill="#333333"}`, Options{Tables: map[string]*batch.Table{"results": d}})
	for _, m := range c.Reports[0].Matches {
		if !slices.Equal(m.Keys, []string{"points/a"}) {
			t.Fatal(m)
		}
	}
}

func TestTemporalSelectionRejectsAmbiguity(t *testing.T) {
	for _, q := range []string{
		`step_id="travel",when="visible",at_ms=1001`,
		`step_id="travel",when="visible",at_ms=-1`,
		`step_id="missing",when="visible"`,
		`when="visible"`,
		`at_ms=0`,
		`region={space="local",ms=5,w=10,h=10}`,
		`step_id="travel",when="visible",at_ms=200,region={space="local",ms=500,w=10,h=10}`,
	} {
		if c, e := Run(t.Context(), store.Snapshot{}, Request{Source: movingObject + "s:select{" + q + "}:translate(1,1)"}, Local()); c != nil || contract.Code(e) != "invalid_output" {
			t.Errorf("%s accepted or unclear: %v", q, e)
		}
	}
	if c, e := Run(t.Context(), store.Snapshot{}, Request{Source: movingObject + `for i=1,25 do s:select{when="visible",step_id="travel",at_ms=i}:translate(1,1) end`}, Local()); c != nil || contract.Code(e) != "budget_exceeded" {
		t.Errorf("unbounded: %v", e)
	}
}
