package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
	"github.com/qiyuanhuakai/deziroslides/schema"
)

func denseDoc(n int) (O, O) {
	d := sampleBook()
	first := Find(d, "scenes", "s1")
	action := cue("go", "path", "A")
	points := make([]any, n)
	for i := range points {
		points[i] = O{"x": float64(i), "y": float64(i) * .5, "z": 2., "t": float64(i) / float64(n-1)}
	}
	action["path"] = points
	action["x-raw"] = O{"x-private": true, "token": "PRIVATE"}
	first["steps"] = []any{O{"id": "move", "motion": []any{action}, "ops": []any{}}}
	return d, action
}
func denseCue(sc O) O { return Obj(List(Obj(List(sc["steps"])[0])["motion"])[0]) }

func TestPackedEditorMotionAndHistory(t *testing.T) {
	d, _ := denseDoc(128)
	original, err := dzs.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	compactPaths(d, "")
	s, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	r := s.Read()
	local := r.Book.Scenes["s1"]
	path := denseCue(r.Book.Get("scenes", "s1"))["path"].(*trajectory.Path)
	if local.Steps[0].Motion[0].Spec["path"] != path {
		t.Fatal("projection copied path")
	}
	public, err := r.Plan.Playback(false)
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(public)
	if err != nil || bytes.Contains(out, []byte("PRIVATE")) {
		t.Fatal("motion extension leaked into playback", err)
	}
	if !Has(denseCue(r.Book.Get("scenes", "s1")), "x-raw") {
		t.Fatal("playback changed author data")
	}
	rev, err := s.ChangeScene(r.Revision, "s1", func(d O, _ *Plan) error {
		points, ok := denseCue(d)["path"].([]any)
		if !ok {
			t.Fatal("expected mutable array in editor")
		}
		Obj(points[37])["y"] = 77.
		return nil
	})
	if err != nil || rev == r.Revision {
		t.Fatal(rev, err)
	}
	current := s.Read()
	if !sameMap(current.Book.Get("scenes", "s2"), r.Book.Get("scenes", "s2")) || current.Book.Scenes["s2"] != r.Book.Scenes["s2"] {
		t.Fatal("unchanged scene duplicated")
	}
	if !s.History(false) {
		t.Fatal("undo")
	}
	got, err := dzs.Marshal(s.Read().Doc)
	if err != nil || !bytes.Equal(original, got) {
		t.Fatal("undo changed original", err)
	}
	if !s.History(true) {
		t.Fatal("redo")
	}
	if Obj(List(denseCue(s.Read().Book.Get("scenes", "s1"))["path"])[37])["y"] != 77. {
		t.Fatal("redo lost edit")
	}
	if after, err := dzs.Marshal(r.Doc); err != nil || !bytes.Equal(original, after) {
		t.Fatal("old snapshot changed", err)
	}
	if _, err := s.ChangeScene(r.Revision, "s1", func(O, *Plan) error { return nil }); err == nil {
		t.Fatal("stale edit accepted")
	}
}

func TestValidationViewPreservesDiagnostics(t *testing.T) {
	for _, n := range []int{16, 256, 257, 2049} {
		for _, bad := range []string{"", "x", "t", "extra", "time", "partial"} {
			d, a := denseDoc(n)
			point := Obj(List(a["path"])[n-1])
			switch bad {
			case "x":
				point["x"] = 1e7 + 1
			case "t":
				point["t"] = 1.01
			case "time":
				point["t"] = .86
			case "extra":
				point["notAnExtension"] = true
			case "partial":
				delete(point, "x")
			}
			_, want := Compile(d)
			compactPaths(d, "")
			_, got := Compile(d)
			if !reflect.DeepEqual(want, got) {
				t.Fatalf("length %d, %s: %v vs %v", n, bad, want, got)
			}
		}
	}
	d, _ := denseDoc(128)
	compactPaths(d, "")
	s, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	r := s.Read()
	_, err = s.ChangeScene(r.Revision, "s2", func(local O, _ *Plan) error {
		Obj(local["meta"])["title"] = "should roll back"
		Obj(List(local["steps"])[1])["ops"] = 123.
		return nil
	})
	var p *Problem
	if !errors.As(err, &p) || p.Path != "/scenes/1/steps/1/ops" || s.Read().Plan != r.Plan || Obj(r.Doc["meta"])["title"] == "should roll back" {
		t.Fatalf("failed edit escaped or wrong path: %#v", err)
	}
}

// Changes to the embedded schema must also update the checked numeric subset.
func TestPackedPointSchema(t *testing.T) {
	var m O
	if err := json.Unmarshal(schema.Motion, &m); err != nil {
		t.Fatal(err)
	}
	defs := Obj(m["$defs"])
	point := Obj(defs["point"])
	props := Obj(point["properties"])
	for _, k := range []string{"x", "y", "z", "t", "w", "h"} {
		lo, hi := -1e7, 1e7
		if k == "w" || k == "h" || k == "t" {
			lo = 0
		}
		if k == "t" {
			hi = 1
		}
		if !reflect.DeepEqual(props[k], O{"type": "number", "minimum": lo, "maximum": hi}) {
			t.Errorf("check %s bounds against motion.schema.json", k)
		}
	}
	if !reflect.DeepEqual(point["required"], []any{"x", "y"}) || len(point) != 5 {
		t.Fatalf("check point constraints: %v", point)
	}
	for _, k := range coordinateFields {
		hi := 256.
		if k == "controlPoints" {
			hi = 2048
		}
		if !reflect.DeepEqual(Obj(Obj(defs["action"])["properties"])[k], O{"type": "array", "items": O{"$ref": "#/$defs/point"}, "maxItems": hi}) {
			t.Fatalf("check %s array contract", k)
		}
	}
}

func TestPackedMotionDoesNotCreateEdits(t *testing.T) {
	d, _ := denseDoc(48)
	s, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	r := s.Read()
	rev, err := s.ChangeScene(r.Revision, "s1", func(d O, _ *Plan) error { return nil })
	if err != nil || rev != r.Revision || s.Read().Dirty {
		t.Fatal("representation change recorded an edit", rev, err)
	}
	packed := Copy(d)
	compactPaths(packed, "")
	if len(Differences(packed, d)) != 0 || len(Differences(d, packed)) != 0 {
		t.Fatal("different origins for same coordinates")
	}
}

func TestPlaybackUsesImmutablePathsAndChecksOriginalInput(t *testing.T) {
	for _, bad := range []bool{false, true} {
		d, a := denseDoc(128)
		if bad {
			Obj(List(a["path"])[45])["t"] = 0.1
		}
		public, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		var archive bytes.Buffer
		if err := dzs.New(dzs.Presentation).Write(context.Background(), &archive, d); err != nil {
			t.Fatal(err)
		}
		var first []byte
		for _, input := range [][]byte{archive.Bytes(), public} {
			p, err := LoadPlayback(input, dzs.Desktop(), "")
			if bad {
				if err == nil {
					t.Fatal("non-monotone trajectory accepted")
				}
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			ok := false
			for _, step := range p.Steps {
				if step.P.Elements != nil || step.S.Elements != nil {
					t.Fatal("player retained private editor history")
				}
				for _, m := range step.Motion {
					if v, packed := m.Spec["path"].(*trajectory.Path); packed && v.Equal(trajectory.Pack(List(a["path"]))) {
						ok = true
					}
				}
			}
			if !ok {
				t.Fatal("lost packed trajectory")
			}
			b, err := json.Marshal(p)
			if err != nil || bytes.Contains(b, []byte("PRIVATE")) || first != nil && !bytes.Equal(b, first) {
				t.Fatal("public plan changed between archive and JSON", err)
			}
			first = b
		}
	}
}

func vertexDocument() (O, O) {
	d, _ := denseDoc(3)
	sc := Find(d, "scenes", "s1")
	el := Obj(List(Obj(sc["base"])["elements"])[0])
	el["shape"] = "freeform"
	a := cue("stretch", "shapePath", "A")
	rows := func(y float64) []any { return []any{O{"x": 0., "y": 0.}, O{"x": 1., "y": y}, O{"x": .25, "y": 1.}} }
	a["shapeKeys"] = []any{O{"t": 0., "closed": true, "points": rows(0)}, O{"t": 1., "closed": true, "keepStart": true, "points": rows(.8)}}
	Obj(List(sc["steps"])[0])["motion"] = []any{a}
	return d, a
}

func TestPackedVertexEditingAndHistory(t *testing.T) {
	d, a := vertexDocument()
	original, err := dzs.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	compactPaths(d, "")
	key := func(sc O) O { return Obj(List(denseCue(sc)["shapeKeys"])[1]) }
	before := Obj(List(a["shapeKeys"])[1])["points"].(*trajectory.Path)
	s, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	prior := s.Read()
	if key(prior.Book.Get("scenes", "s1"))["points"] != before {
		t.Fatal("lost sharing on open")
	}
	rev, err := s.ChangeProperties(prior.Revision, "s1", func(sc O, _ *Plan) error {
		Obj(List(Obj(sc["base"])["elements"])[0])["x"] = 45.
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if key(s.Read().Book.Get("scenes", "s1"))["points"] != before {
		t.Fatal("unrelated property duplicated vertices")
	}
	rev, err = s.ChangeScene(rev, "s1", func(sc O, _ *Plan) error {
		pts, ok := key(sc)["points"].([]any)
		if !ok {
			t.Fatal("mutable edit requires ordinary points")
		}
		Obj(pts[1])["y"] = .75
		return nil
	})
	if err != nil || rev == prior.Revision {
		t.Fatal(rev, err)
	}
	if before.At(1, 1) != .8 || !s.History(false) || !s.History(false) {
		t.Fatal("mutated earlier snapshot or lost undo")
	}
	got, err := dzs.Marshal(s.Read().Doc)
	if err != nil || !bytes.Equal(original, got) {
		t.Fatal("undo changed encoded scene", err)
	}
	if !s.History(true) || !s.History(true) {
		t.Fatal("redo failed")
	}
	if Obj(List(key(s.Read().Book.Get("scenes", "s1"))["points"])[1])["y"] != .75 {
		t.Fatal("redo lost coordinate")
	}
}

func TestPackedVertexValidation(t *testing.T) {
	var m O
	if err := json.Unmarshal(schema.Motion, &m); err != nil {
		t.Fatal(err)
	}
	defs := Obj(m["$defs"])
	rule := Obj(Obj(Obj(defs["shapeKey"])["properties"])["points"])
	v := Obj(defs["pathVertex"])
	if !reflect.DeepEqual(rule, O{"type": "array", "minItems": 2., "maxItems": 512., "items": O{"$ref": "#/$defs/pathVertex"}}) || !reflect.DeepEqual(v["required"], []any{"x", "y"}) {
		t.Fatal("update vertex fast path to match schema")
	}
	for _, k := range []string{"x", "y"} {
		if !reflect.DeepEqual(Obj(v["properties"])[k], O{"type": "number", "minimum": 0., "maximum": 1.}) {
			t.Fatal(k, "bounds")
		}
	}
	for _, bad := range []string{"order", "time", "outside", "extra", "handle", "total"} {
		t.Run(bad, func(t *testing.T) {
			run := func(pack bool) error {
				d, a := vertexDocument()
				key := Obj(List(a["shapeKeys"])[1])
				pt := Obj(List(key["points"])[0])
				switch bad {
				case "order":
					key["order"] = []any{1.}
				case "time":
					key["t"] = 0.
				case "outside":
					pt["x"] = 1.0001
				case "extra":
					pt["other"] = 1.
				case "handle":
					pt["inX"] = .5
				case "total":
					keys := make([]any, 17)
					for i := range keys {
						pts := make([]any, 512)
						for j := range pts {
							pts[j] = O{"x": float64(j) / 512, "y": .5}
						}
						keys[i] = O{"t": float64(i) / 16, "points": pts}
					}
					a["shapeKeys"] = keys
				}
				if pack {
					compactPaths(d, "")
				}
				_, err := New(d, "")
				return err
			}
			old, cur := run(false), run(true)
			if old == nil || cur == nil || cur.Error() != old.Error() {
				t.Fatalf("invalid coordinates must have identical diagnostics: %v vs %v", old, cur)
			}
		})
	}
}
