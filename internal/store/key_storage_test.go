package store

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

func TestColumnEditingAndArchiveParity(t *testing.T) {
	for _, tc := range []struct {
		property string
		values   []any
	}{
		{"x", []any{0., 1.25, 30., 33.}},
		{"position", []any{O{"x": 0., "y": 1.}, O{"x": 3., "y": 5.}, O{"x": 1., "y": -.23}, O{"x": .25, "y": 0.}}},
		{"style.bg", []any{"#FC3", "#cfA7Ec00", "#000000", "#fc4"}},
	} {
		t.Run(tc.property, func(t *testing.T) {
			doc, shape := vertexDocument()
			sc := Find(doc, "scenes", "s1")
			a := cue("channel", "keyframes", "A")
			a["property"] = tc.property
			rows := []any{}
			for i, v := range tc.values {
				rows = append(rows, O{"t": float64(i) / 3, "value": v})
			}
			a["keys"] = rows
			Obj(List(sc["steps"])[0])["motion"] = []any{shape, a}
			plain := Copy(doc)
			want, _ := json.Marshal(doc)
			wantDZS, _ := dzs.Marshal(doc)
			compactPaths(doc, "")
			col, ok := a["keys"].(*trajectory.Linear)
			rings, rOK := shape["shapeKeys"].(*trajectory.Contours)
			if !ok || !rOK {
				t.Fatal("ordinary key maps retained")
			}
			if !sameJSON(doc, plain) || !sameJSON(plain, doc) || !reflect.DeepEqual(Copy(doc), plain) {
				t.Fatal("editable representation changed")
			}
			if len(Differences(plain, doc)) != 0 {
				t.Fatal("column packing is not an edit")
			}
			raw, err := json.Marshal(doc)
			if err != nil || !bytes.Equal(raw, want) {
				t.Fatal("noncanonical JSON", err)
			}
			saved, err := dzs.Marshal(doc)
			if err != nil || !bytes.Equal(saved, wantDZS) {
				t.Fatal("legacy bytes changed", err)
			}
			s, err := New(doc, "")
			if err != nil {
				t.Fatal(err)
			}
			rev := s.Read().Revision
			keys := func(sc O) O { return Obj(List(Obj(List(sc["steps"])[0])["motion"])[1]) }
			rev, err = s.ChangeProperties(rev, "s1", func(sc O, _ *Plan) error {
				if keys(sc)["keys"] != col || denseCue(sc)["shapeKeys"] != rings {
					t.Fatal("duplicate immutable track")
				}
				Obj(List(Obj(sc["base"])["elements"])[0])["y"] = 27.
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.ChangeScene(rev, "s1", func(sc O, _ *Plan) error {
				keys := keys(sc)["keys"].([]any)
				Obj(keys[2])["t"] = .79
				if tc.property == "position" {
					Obj(Obj(keys[1])["value"])["y"] = 23.
				}
				vertices := Obj(denseCue(sc)["shapeKeys"].([]any)[1])["points"].([]any)
				Obj(vertices[1])["x"] = .41
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if col.Time(2) != 2./3 || rings.Path(1).At(1, 0) != 1 || tc.property == "position" && col.Y(1, 0) != 5 {
				t.Fatal("earlier snapshot mutated")
			}
			if !s.History(false) || !s.History(false) {
				t.Fatal("no undo")
			}
			saved, err = dzs.Marshal(s.Read().Doc)
			if err != nil || !bytes.Equal(saved, wantDZS) {
				t.Fatal("undo mismatch", err)
			}
			if !s.History(true) || !s.History(true) || Obj(List(keys(s.Read().Book.Get("scenes", "s1"))["keys"])[2])["t"] != .79 {
				t.Fatal("redo mismatch")
			}
		})
	}
}
