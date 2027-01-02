package engine

import "testing"

func TestPaintListReturnsOnlyEmptiedStorage(t *testing.T) {
	var d Deck
	f := &Surface{Nodes: make([]PaintNode, 3, 5)}
	a := f.Nodes[:cap(f.Nodes)]
	for i := range a {
		a[i].Object = Object{"id": "stale"}
	}
	d.RetirePaint(f)
	if f.Nodes != nil {
		t.Fatal("retired surface still owns list")
	}
	for i := range a {
		if a[i].Object != nil {
			t.Fatal("retained document via spare slot", i)
		}
	}
	b := d.paintList(4)
	if len(b) != 0 || cap(b) != 5 || &b[:1][0] != &a[0] {
		t.Fatal("failed to reuse")
	}
	c := d.paintList(4)
	if &c[:1][0] == &a[0] {
		t.Fatal("loaned live nodes to two surfaces")
	}
	d.RetirePaint(&Surface{Nodes: a})
	if cap(d.paintList(1)) != 1 || d.spareNodes != nil {
		t.Fatal("kept much larger list")
	}
	d.RetirePaint(&Surface{Nodes: make([]PaintNode, 2048)})
	if d.spareNodes != nil {
		t.Fatal("unexpected large list retention")
	}
}

func TestRetireDetachedGeometryDoesNotModifyPublishedProjections(t *testing.T) {
	var d Deck
	projection := &Projection{Alpha: .6}
	old := map[string]*Projection{"old": projection}
	f := &Surface{Geo: &Geometry{Objects: old}}
	d.RetirePaint(f)
	if f.Geo.Objects != nil || len(old) != 0 || projection.Alpha != .6 {
		t.Fatal("retained projection or changed its detached value")
	}
	next := d.projection.objects(1)
	next["current"] = projection
	if old["current"] == nil || len(d.projection.objects(1)) != 0 {
		t.Fatal("lookup table reused while live or never reused")
	}
	d.RetirePaint(&Surface{Geo: &Geometry{Objects: next}})
	other := d.projection.objects(50)
	other["new"] = projection
	if len(next) != 0 || d.projection.spare != nil {
		t.Fatal("kept an unrelated page's table")
	}
}

func TestDiagramScratchDropsItemsAndVertices(t *testing.T) {
	var memo diagramMemo
	a := memo.tables()
	a.items["point"] = Object{"id": "point"}
	a.cache["point"] = vertex{}
	a.visiting["point"] = true
	memo.retire(a)
	b := memo.tables()
	if len(b.items)+len(b.cache)+len(b.visiting) != 0 {
		t.Fatal("previous graph leaked")
	}
	b.items["new"] = Object{}
	if len(a.items) != 1 || len(memo.tables().items) != 0 {
		t.Fatal("unexpected table ownership")
	}
	for i := 0; i < 260; i++ {
		b.items[string(rune('a'+i))] = Object{}
	}
	memo.retire(b)
	if memo.spare.items != nil {
		t.Fatal("kept a large graph")
	}
}
