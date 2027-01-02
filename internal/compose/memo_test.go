package compose

import (
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestPureColumnReuse(t *testing.T) {
	const code = `local d=dzs.dataset("table")
local s=dzs.scene("overview")
local graph=s:batch("circle",{id="points",data=d,key="row_id",x="x",y="y",fill="#666666"})`
	table := func(n float64) *batch.Table {
		v, e := batch.Rows(t.Context(), "table", "row_id", []O{{"row_id": "p", "x": n, "y": 20.}})
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	opt := Options{Memo: &Memo{}, Tables: map[string]*batch.Table{"table": table(15)}}
	a := run(t, code, opt)
	if len(a.Reports[0].Nodes) != 1 {
		t.Fatal(a.Reports)
	}
	next := strings.ReplaceAll(code, "#666666", "#3377aa")
	b := run(t, next, opt)
	if len(b.Reports[0].ReusedNodes) != 1 || len(b.Reports[0].Nodes) > 0 {
		t.Fatal(b.Reports)
	}
	ref := opt
	ref.Memo = nil
	c := run(t, next, ref)
	if store.Digest(b.Commands) != store.Digest(c.Commands) {
		t.Fatal("incremental diverged")
	}
	opt.Tables["table"] = table(85)
	d := run(t, next, opt)
	if len(d.Reports[0].ReusedNodes) > 0 || store.Digest(d.Commands) == store.Digest(b.Commands) {
		t.Fatal("stale result")
	}
}
