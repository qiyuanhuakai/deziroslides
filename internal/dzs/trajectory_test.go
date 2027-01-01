package dzs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

func TestSceneDecoderPacksOnlyMotion(t *testing.T) {
	rows := make([]any, 48)
	for i := range rows {
		rows[i] = Object{"x": float64(i * i), "y": float64(-i) - .123456789, "z": float64(i - 20), "w": float64(i + 65536), "h": float64(i % 2), "t": float64(i) / 47}
	}
	a := Object{"path": rows, "controlPoints": rows, "lookPath": rows, "x-ext": Object{"path": rows}, "preset": Object{"path": rows}}
	raw := Object{"steps": []any{Object{"motion": []any{a}, "path": rows}}, "path": rows, "x-meta": Object{"steps": []any{Object{"motion": []any{a}}}}}
	b, err := Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, err := unmarshal(b, 64, sceneField)
	if err != nil {
		t.Fatal(err)
	}
	doc := obj(got)
	step := obj(array(doc["steps"])[0])
	act := obj(array(step["motion"])[0])
	for _, key := range []string{"path", "controlPoints", "lookPath"} {
		p, ok := act[key].(*trajectory.Path)
		if !ok || !p.Equal(trajectory.Pack(rows)) {
			t.Fatalf("not packed: %s", key)
		}
	}
	for _, v := range []any{doc["path"], step["path"], obj(act["x-ext"])["path"], obj(act["preset"])["path"], obj(array(obj(array(obj(doc["x-meta"])["steps"])[0])["motion"])[0])["path"]} {
		if len(array(v)) != len(rows) {
			t.Fatal("unrelated path compacted")
		}
	}
	packed, err := Marshal(got)
	if err != nil || !bytes.Equal(packed, b) {
		t.Fatal("binary round trip", err)
	}
	plain, err := Unmarshal(b, 64)
	if err != nil {
		t.Fatal(err)
	}
	if len(array(obj(array(obj(array(obj(plain)["steps"])[0])["motion"])[0])["path"])) != len(rows) {
		t.Fatal("ordinary decoder returned a compact path")
	}
	src, _ := json.Marshal(plain)
	out, _ := json.Marshal(got)
	if !bytes.Equal(out, src) {
		t.Fatal("JSON conversion changed coordinates")
	}
}

func TestCurveDecoderSharesLimitsAndFallback(t *testing.T) {
	points := make([]any, 19)
	for i := range points {
		points[i] = Object{"x": float64(i), "y": -float64(i)}
	}
	raw, err := Marshal(points)
	if err != nil {
		t.Fatal(err)
	}
	check := func(b []byte, depth, nodes int) {
		t.Helper()
		a := decoder{b: b, depth: depth, nodes: nodes}
		c := a
		v, e := a.value(0, ordinary)
		p, f := c.value(0, pointList)
		if fmt.Sprint(e) != fmt.Sprint(f) || c.nodes != a.nodes || !bytes.Equal(c.b, a.b) {
			t.Fatalf("fallback changed limits/errors (len %d, depth %d, nodes %d): %v %v %d %d", len(b), depth, nodes, e, f, c.nodes, a.nodes)
		}
		if e == nil {
			encoded, err := Marshal(p)
			want, _ := Marshal(v)
			if err != nil || !bytes.Equal(encoded, want) {
				t.Fatal("representation changed", err)
			}
		}
	}
	for i := 0; i <= len(raw); i++ {
		check(raw[:i], 5, 1024)
	}
	for n := 0; n < 100; n++ {
		check(raw, 2, n)
	}
	check(raw, 1, 1024)
	for _, seq := range [][]byte{{0xa1, 'x'}, {0xa1, 'k'}, {0xa1, 'y', 0xcb, 0x7f, 0xf8, 0, 0, 0, 0, 0, 0}, {0xa1, 'y', 0xc0}, {0xa1, 'y', 0xca, 0x40, 0, 0, 0}, {0xa1, 'y', 0xc1}} {
		p := bytes.LastIndex(raw, []byte{0xa1, 'y'})
		check(append(bytes.Clone(raw[:p]), seq...), 2, 1024)
	}
	for _, other := range []any{Object{"x": 1., "y": 2., "z": 3.}, Object{"x": 1., "y": 1e8}, Object{"x": math.SmallestNonzeroFloat64, "y": 1.}} {
		points[16] = other
		b, err := Marshal(points)
		if err != nil {
			t.Fatal(err)
		}
		check(b, 5, 1024)
	}
}

func TestVertexDecoderHasIdenticalLimitsAndFallback(t *testing.T) {
	xy := []any{Object{"x": 0., "y": 1.}, Object{"x": .1234567891234, "y": .5}, Object{"x": 1., "y": 0.}}
	body, err := Marshal(Object{"steps": []any{Object{"motion": []any{Object{"shapeKeys": []any{Object{"points": xy}}}}}}, "points": xy})
	if err != nil {
		t.Fatal(err)
	}
	v, err := unmarshal(body, 64, sceneField)
	if err != nil {
		t.Fatal(err)
	}
	doc := obj(v)
	act := obj(array(obj(array(doc["steps"])[0])["motion"])[0])
	p, ok := obj(array(act["shapeKeys"])[0])["points"].(*trajectory.Path)
	if !ok || !p.EqualRows(xy) || len(array(doc["points"])) != 3 {
		t.Fatal("wrong compact fields")
	}
	if got, err := Marshal(v); err != nil || !bytes.Equal(got, body) {
		t.Fatal("changed scene bytes", err)
	}
	raw, _ := Marshal(xy)
	check := func(data []byte, depth, nodes int) {
		t.Helper()
		old := decoder{b: data, depth: depth, nodes: nodes}
		cur := old
		a, ae := old.value(0, ordinary)
		b, be := cur.value(0, vertices)
		if fmt.Sprint(ae) != fmt.Sprint(be) || old.nodes != cur.nodes || !bytes.Equal(old.b, cur.b) {
			t.Fatalf("diagnostic/limits diverged on %x: %v %v", data, ae, be)
		}
		if ae == nil {
			x, _ := Marshal(a)
			y, err := Marshal(b)
			if err != nil || !bytes.Equal(x, y) {
				t.Fatal("vertex fallback changed data", err)
			}
		}
	}
	for n := 0; n <= len(raw); n++ {
		check(raw[:n], 4, 100)
	}
	for n := 0; n <= 20; n++ {
		check(raw, 2, n)
	}
	check(raw, 1, 100)
	for _, bad := range []Object{{"x": .3, "y": .5, "move": true}, {"x": .1, "y": .2, "outX": .4}, {"x": -1., "y": .2}, {"x": .2, "t": 1.}, {"x": .2, "y": "4"}} {
		mixed, _ := Marshal([]any{xy[0], bad})
		check(mixed, 3, 100)
		w, err := unmarshal(mixed, 3, vertices)
		if _, packed := w.(*trajectory.Path); err != nil || packed {
			t.Fatalf("mixed path packed: %+v", bad)
		}
	}
}
