package store

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestLayoutKeepsBodyTextOutOfMediaSlots(t *testing.T) {
	d := NewPresentation()
	change := func(name string) {
		t.Helper()
		if e := ApplyLayout(d, "p1", name, "en"); e != nil {
			t.Fatal(e)
		}
		if _, e := Compile(d); e != nil {
			t.Fatal(e)
		}
	}
	bySlot := func(slot string) O {
		scene := Find(d, "scenes", "s1")
		for _, v := range List(Obj(scene["base"])["elements"]) {
			if Obj(v)["slotId"] == slot {
				return Obj(v)
			}
		}
		t.Fatal("missing expected slot", slot)
		return nil
	}
	change("content")
	body := bySlot("body1")
	body["content"] = "Edited body with a stable identity"
	id := body["id"]
	change("split")
	if b := bySlot("body1"); b["id"] != id || b["content"] != "Edited body with a stable identity" || Num(b["x"], 0) < 700 {
		t.Fatal("body paragraph rebound to a graphic", b)
	}
	figure := bySlot("figure1")
	if figure["content"] != "Insert image" || figure["id"] == id {
		t.Fatal("lost graphic slot")
	}
	change("chartConclusion")
	if bySlot("chart1")["id"] == figure["id"] || bySlot("body1")["id"] != id {
		t.Fatal("chart and picture slots interchanged")
	}
	unplaced := List(Find(d, "slides", "p1")["unplaced"])
	if len(unplaced) != 1 || unplaced[0] != figure["id"] {
		t.Fatal("lost the unplaced graphic", unplaced)
	}
	change("split")
	if bySlot("figure1")["id"] != figure["id"] || bySlot("body1")["id"] != id {
		t.Fatal("round trip changed existing objects")
	}
}

// Each gallery entry has its own geometry. Keep the miniatures and resolved
// bilingual placeholders inside the reference canvas and free of overlaps.
func TestBuiltinLayoutGeometry(t *testing.T) {
	known := map[string]string{}
	for _, name := range Layouts {
		slots := BuiltinSlots(name, "zh")
		en := BuiltinSlots(name, "en")
		if len(en) != len(slots) {
			t.Fatal(name)
		}
		seen := map[string]bool{}
		var boxes [][4]float64
		for i, v := range slots {
			o := Obj(v)
			id := Str(o["id"])
			if id == "" || id != Obj(en[i])["id"] || seen[id] {
				t.Fatal(name, id)
			}
			seen[id] = true
			x, y, w, h := Num(o["x"], 0), Num(o["y"], 0), Num(o["w"], 0), Num(o["h"], 0)
			if x < 0 || y < 0 || w <= 0 || h <= 0 || x+w > 1280 || y+h > 720 {
				t.Fatal(name, id, "outside paper")
			}
			for j, b := range boxes {
				if max(x, b[0]) < min(x+w, b[2]) && max(y, b[1]) < min(y+h, b[3]) {
					t.Fatal(name, id, "overlaps", Obj(slots[j])["id"])
				}
			}
			boxes = append(boxes, [4]float64{x, y, x + w, y + h})
		}
		roles := []any{}
		for _, v := range slots {
			roles = append(roles, SlotKind(Str(Obj(v)["id"])))
		}
		key, _ := json.Marshal([]any{boxes, roles})
		if prev := known[string(key)]; prev != "" {
			t.Fatal(fmt.Sprintf("%s has the same graphic structure as %s", name, prev))
		}
		known[string(key)] = name
	}
}
