package store

import (
	"github.com/qiyuanhuakai/deziroslides/core"
	"testing"
)

func TestOrderAdapterExactIDAndStops(t *testing.T) {
	page := Find(manualSort(t), "scenes", "scene")
	model := Obj(page["algorithm"])
	for _, route := range []string{"full", "brief"} {
		model["route"] = route
		snap, err := RecordedEvents(t.Context(), page)
		if err != nil {
			t.Fatal(err)
		}
		s, err := core.Open(t.Context(), snap)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		stops, err := narrativeEvents(model)
		if err != nil || len(stops) != s.Steps() {
			t.Fatal(err, s.Steps())
		}
		for i, q := range stops {
			if s.Timeline()[i].ID != sortStep(Str(q.fact["id"])) {
				t.Fatal(q)
			}
		}
		n := 0.
		for _, v := range List(model["events"]) {
			row := Obj(v)
			f, err := s.Seek(t.Context(), Str(row["id"]), nil)
			if err != nil {
				t.Fatal(err)
			}
			if row["kind"] == "compare" {
				n++
			}
			p, ok := f.Pose("counter")
			if !ok || p.Value != n {
				t.Fatal(p, n)
			}
			for i, key := range List(row["order"]) {
				p, ok := f.Pose(sortID(Str(key)))
				if !ok || p.X != float64(i) {
					t.Fatalf("item %s lost its identity", key)
				}
			}
		}
	}
}
