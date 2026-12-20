package presenter

import (
	"fmt"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"reflect"
	"testing"
)

func TestSeekFiftyAndReverse(t *testing.T) {
	type O = store.O
	d := store.Blank()
	store.Obj(d["base"])["elements"] = []any{
		O{"type": "group", "id": "g", "x": 80., "y": 42.},
		O{"id": "n", "type": "text", "x": 10., "y": 12., "w": 90., "h": 42., "content": "Keep", "parentId": "g"},
		O{"id": "p", "type": "text", "x": 12., "y": 30., "w": 90., "h": 42., "content": "Remove"},
	}
	steps := []any{}
	for i := 1; i <= 50; i++ {
		steps = append(steps, O{"id": fmt.Sprintf("s%d", i), "ops": []any{}})
	}
	store.Obj(steps[49])["ops"] = []any{
		O{"action": "delete", "targetId": "p", "op_id": "d", "anim": O{"type": "fade"}},
		O{"action": "reparent", "targetId": "n", "op_id": "r", "parentId": nil, "at": 0.},
		O{"action": "camera", "to": O{"zoom": 2.}, "op_id": "pan", "at": 0., "anim": O{"type": "camera3d"}},
	}
	d["steps"] = steps
	s, err := store.New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	r := s.Read()
	before := store.Copy(r.At(49).S.Elements["n"])
	l := New(r, 50, true)
	for i := 0; i < 100; i++ {
		n := float64(3000 * i)
		l.Dispatch(Input{ID: store.Unique("prev"), Type: "prev"}, n)
		l.Dispatch(Input{ID: store.Unique("next"), Type: "next"}, n+160)
		l.Dispatch(Input{ID: store.Unique("prev"), Type: "prev"}, n+200)
		got := l.Snapshot(n + 1300)
		state := l.Plan.At(l.index).S
		if got.Step == nil || *got.Step != "s49" || state.Elements["p"] == nil || !reflect.DeepEqual(state.Elements["n"], before) || state.Camera["zoom"] != 1. {
			t.Fatalf("lost state on cycle %d: %+v", i, state)
		}
		l.Dispatch(Input{ID: store.Unique("next"), Type: "next"}, n+1400)
		l.Snapshot(n + 2400)
		if l.index != 50 || l.Plan.At(l.index).S.Elements["p"] != nil || l.Plan.At(l.index).S.Camera["zoom"] != 2. {
			t.Fatal("did not restore frame 50")
		}
	}
}
