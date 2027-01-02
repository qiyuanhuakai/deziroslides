package dzs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

func storageScene() Object {
	a := make([]any, 63)
	for i := range a {
		pts := make([]any, 82)
		for j := range pts {
			pts[j] = Object{"x": float64(j) / 100, "y": float64((i*j)%50) / 150}
		}
		a[i] = Object{"t": float64(i) / 62, "points": pts, "closed": true}
	}
	elems := make([]any, 560)
	for i := range elems {
		row := Object{"id": fmt.Sprint("x", i), "type": "shape", "x": float64(i) / 100, "w": 15.5, "opacity": 1., "shape": "polyline", "style": Object{"border": "#224455"}}
		if i > 550 {
			row["appearance"] = Object{"geometry": Object{"points": obj(a[1])["points"]}}
		}
		elems[i] = row
	}
	return Object{"id": "s一", "steps": []any{Object{"motion": []any{Object{"shapeKeys": a, "x-alternate": Object{"shapeKeys": a[:2]}}}}}, "base": Object{"elements": elems}}
}

func TestDenseSceneStorageIsReversible(t *testing.T) {
	d := sample()
	array(d["scenes"])[0] = storageScene()
	p := New(Presentation)
	before, _ := json.Marshal(d)
	compact := makeZIP(t, p, d)
	if !bytes.Equal(compact, makeZIP(t, p, d)) {
		t.Fatal("nondeterministic record")
	}
	z := openZip(t, compact)
	if !slices.Contains(array(z.Meta["requiredFeatures"]), Storage) {
		t.Fatal("undeclared extension")
	}
	restored, err := z.Materialize()
	if err != nil || !reflect.DeepEqual(d, restored) {
		t.Fatal("unpacked scene", err)
	}
	els := array(obj(obj(array(restored["scenes"])[0])["base"])["elements"])
	obj(obj(els[0])["style"])["border"] = "red"
	if obj(obj(els[1])["style"])["border"] == "red" {
		t.Fatal("style alias")
	}
	edit, err := z.MaterializeEditor(t.Context())
	after, _ := json.Marshal(edit)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("edited content changed", err)
	}
	checkOutline := func(edit Object) {
		scene := obj(array(edit["scenes"])[0])
		el := obj(array(obj(scene["base"])["elements"])[551])
		if v, ok := obj(obj(el["appearance"])["geometry"])["points"].(*trajectory.Path); !ok || v.Len() != 82 {
			t.Fatal("expanded base geometry")
		}
	}
	checkOutline(edit)
	p.LegacyStorage = true
	legacy := makeZIP(t, p, edit)
	if len(compact) >= len(legacy) {
		t.Fatalf("compact %d, ordinary %d", len(compact), len(legacy))
	}
	z = openZip(t, legacy)
	if slices.Contains(array(z.Meta["requiredFeatures"]), Storage) {
		t.Fatal("flag leaked into compatibility copy")
	}
	fromLegacy, err := z.MaterializeEditor(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	checkOutline(fromLegacy)
	got, err := z.Materialize()
	if err != nil || !reflect.DeepEqual(got, d) {
		t.Fatal("ordinary record", err)
	}
	tiny := openZip(t, makeZIP(t, New(Presentation), sample()))
	if slices.Contains(array(tiny.Meta["requiredFeatures"]), Storage) {
		t.Fatal("tiny files should not require a new reader")
	}
}

func TestSceneExtensionsRequireContext(t *testing.T) {
	raw, changed, e := marshalScene(storageScene())
	if e != nil || !changed {
		t.Fatal(e)
	}
	if _, e = Unmarshal(raw, 128); e == nil {
		t.Fatal("extension accepted outside of scene")
	}
	for _, f := range []recordField{ordinary, baseField, actionField} {
		if _, e = decodeRecord(raw, 128, f, true, true); e == nil {
			t.Fatal("incorrectly scoped extension")
		}
	}
	if _, e = decodeRecord(raw, 4, sceneField, true, true); e == nil {
		t.Fatal("depth not checked")
	}
	d := decoder{b: raw, columns: true, depth: 128, nodes: 1024}
	if _, e = d.value(0, sceneField); e == nil {
		t.Fatal("node budget not checked")
	}
	for _, bad := range [][]byte{{0xc7, 1, seriesType, 0}, {0xc7, 0, objectsType}, {0xc8, 2, 3, seriesType, 1}, {0xc9, 0xff, 0xff, 0xff, 0xff, objectsType}, {0xc7, 1, 19, 3}} {
		for _, field := range []recordField{pointList, keyframes, shapeKeys, elementList} {
			if _, err := decodeRecord(bad, 128, field, true, false); err == nil {
				t.Fatal("invalid header", bad)
			}
		}
	}
}

func FuzzSceneField(f *testing.F) {
	encoded, _, _ := marshalScene(storageScene())
	f.Add(encoded)
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<20 {
			return
		}
		d := decoder{b: b, depth: 20, columns: true, nodes: 1 << 16}
		_, _ = d.value(0, sceneField)
		if d.nodes < -1 {
			t.Fatal("node accounting")
		}
	})
}
