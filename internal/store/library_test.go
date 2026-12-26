package store

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

func saveBundle(t *testing.T, b *Bundle) *Project {
	t.Helper()
	if e := b.Ready(); e != nil {
		t.Fatal(e, b.Review.Issues)
	}
	dst := filepath.Join(t.TempDir(), "pkg"+dzs.Ext(b.File.Kind))
	if e := WriteProject(t.Context(), dzs.Transaction{Path: dst}, b.Doc, b.File); e != nil {
		t.Fatal(e)
	}
	pr, e := OpenProject(dst, true)
	if e != nil {
		t.Fatal(e)
	}
	return pr
}
func TestTemplateInstance(t *testing.T) {
	d := NewPresentation()
	original := Find(d, "slides", "p1")
	original["note"] = "SECRET NOTE"
	original["title"] = "sample title"
	original["layoutId"] = "cover"
	original["x-filepath"] = "file:///PRIVATE"
	if e := DuplicatePage(d, "p1", "p2", "s2", false, O{}); e != nil {
		t.Fatal(e)
	}
	hidden := Find(d, "slides", "p2")
	hidden["hidden"] = true
	hidden["title"] = "HIDDEN"
	asset, e := Resource("icon.svg", "image/svg+xml", "", []byte("<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"1\" height=\"1\"><rect width=\"1\" height=\"1\"/></svg>"))
	if e != nil {
		t.Fatal(e)
	}
	d["assets"] = []any{asset}
	Obj(Find(d, "scenes", "s1")["base"])["elements"] = []any{O{"id": "img", "type": "image", "assetId": asset["id"], "x": 1, "y": 1, "w": 200, "h": 160}}
	p, e := Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	for _, keep := range []bool{false, true} {
		b, e := MakeTemplate(p, keep, "en")
		if e != nil {
			t.Fatal(e)
		}
		pr := saveBundle(t, b)
		raw := asJSON(t, pr.Doc)
		if bytes.Contains(raw, []byte("SECRET")) || bytes.Contains(raw, []byte("HIDDEN")) || bytes.Contains(raw, []byte("PRIVATE")) || bytes.Contains(raw, []byte("sample title")) != keep || keep != (len(List(pr.Doc["assets"])) == 1) || len(pr.Book.Scenes["s1"].Base.Order) == 0 {
			t.Fatal("template not isolated", b.Review)
		}
		src := pr.Origin.Source
		orig := readDisk(t, src)
		a, e := pr.Instance()
		if e != nil {
			t.Fatal(e)
		}
		other, e := pr.Instance()
		if e != nil {
			t.Fatal(e)
		}
		if a.Origin.Path() != "" || a.Origin.ID() == other.Origin.ID() || pr.Origin.ID() == a.Origin.ID() {
			t.Fatal("bad identity")
		}
		Find(a.Doc, "themes", "academic")["title"] = "changed"
		instance := Copy(other.Doc)
		if SourceOf(instance, "/themes/@academic/title") != "template" || !reflect.DeepEqual(instance["origins"], O{"/": "template"}) {
			t.Fatal("missing template provenance")
		}
		delete(instance, "origins")
		if !bytes.Equal(raw, asJSON(t, instance)) || !bytes.Equal(raw, asJSON(t, pr.Doc)) || !bytes.Equal(readDisk(t, src), orig) {
			t.Fatal("aliased templates")
		}
		if e = os.Remove(src); e != nil {
			t.Fatal(e)
		}
		for _, project := range []*Project{a, other} {
			s := &Store{}
			s.Adopt(project)
			path := filepath.Join(t.TempDir(), "copy.dzs")
			if e = s.Save(path); e != nil {
				t.Fatal(e)
			}
			if _, e = OpenProject(path, true); e != nil {
				t.Fatal(e)
			}
		}
	}
}
func TestSceneLibrary(t *testing.T) {
	for _, name := range []string{"explore", "route", "geometry", "traversal"} {
		p, e := OpenProject(filepath.Join("..", "..", "examples", name+".deziro.json"), true)
		if e != nil {
			t.Fatal(e)
		}
		for _, page := range p.Book.Pages {
			t.Run(name+"-"+page.SceneID(), func(t *testing.T) {
				b, e := Extract(p.Plan, Selection{SlideID: page.ID(), Resolve: "detach"})
				if e != nil {
					t.Fatal(e)
				}
				pkg := saveBundle(t, b)
				for _, mode := range []string{"page", "child"} {
					s, _ := New(NewPresentation(), "")
					start := s.Read()
					opt := InsertOptions{Mode: mode}
					if _, e := s.InsertPackage(start.Revision, true, pkg, opt); e != nil {
						t.Fatal(mode, e)
					}
					if s.Read() != start {
						t.Fatal("mutated during review")
					}
					a, e := s.InsertPackage(start.Revision, false, pkg, opt)
					if e != nil {
						t.Fatal(mode, e)
					}
					first := s.Read()
					if _, e = s.InsertPackage(start.Revision, false, pkg, opt); e == nil || s.Read() != first {
						t.Fatal("stale insert")
					}
					c, e := s.InsertPackage(first.Revision, false, pkg, opt)
					if e != nil {
						t.Fatal(mode, e)
					}
					if mode == "page" && (a.SceneID == c.SceneID || a.SlideID == c.SlideID) {
						t.Fatal("alias")
					}
					n := s.Read()
					for _, key := range []string{"assets", "datasets", "scenes", "links", "variables"} {
						if len(List(n.Doc[key])) != 2*len(List(pkg.Doc[key]))+len(List(start.Doc[key])) {
							t.Fatal("missing distinct record", key)
						}
					}
					if !s.History(false) || !reflect.DeepEqual(first.Doc, s.Read().Doc) {
						t.Fatal("undo isn't atomic")
					}
				}
			})
		}
	}
}
func TestComponentLibrary(t *testing.T) {
	d := NewPresentation()
	root := Find(d, "scenes", "s1")
	a, b := tile("a"), tile("b")
	b["x"] = 180.
	a["parentId"] = "g"
	b["parentId"] = "g"
	g := O{"type": "group", "id": "g", "x": 300., "y": 200.}
	link := O{"id": "edge", "type": "edge", "from": "a", "to": "b"}
	Obj(root["base"])["elements"] = []any{g, a, b, link, tile("unused")}
	p, e := Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	test := func(o Selection) *Bundle {
		t.Helper()
		o.SceneID = "s1"
		r, e := Extract(p, o)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	if test(Selection{IDs: []string{"edge"}}).Ready() == nil {
		t.Fatal("external dependencies missing")
	}
	expanded := test(Selection{IDs: []string{"edge"}, Resolve: "expand"})
	pkg := saveBundle(t, expanded)
	if w, h := Viewport(pkg.Doc); w != 250 || h != 64 {
		t.Fatalf("bad viewport %v,%v", w, h)
	}
	if len(pkg.Book.Scenes["s1"].Base.Order) != 4 || expanded.Review.RequiresTimeline {
		t.Fatal(expanded.Review)
	}
	s, _ := New(NewPresentation(), "")
	for range 2 {
		if _, e := s.InsertPackage(s.Read().Revision, false, pkg, InsertOptions{}); e != nil {
			t.Fatal(e)
		}
	}
	if n := s.Read(); len(n.Book.Pages) != 1 || len(n.Book.Scenes["s1"].Base.Order) != 8 {
		t.Fatal("unexpected wrapping page")
	}
	only := test(Selection{IDs: []string{"a"}})
	if len(allObjects(Find(only.Doc, "scenes", "s1"))) != 2 {
		t.Fatal("sibling leaked")
	}
	root["steps"] = []any{O{"id": "move", "ops": []any{O{"op_id": "move", "action": "update", "targetId": "g", "set": O{"x": 350.}}}}}
	p, e = Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	animated := saveBundle(t, test(Selection{IDs: []string{"g"}}))
	n := s.Read()
	if _, e = s.InsertPackage(n.Revision, false, animated, InsertOptions{Mode: "component"}); e == nil || n != s.Read() {
		t.Fatal("animated timeline merged")
	}
	if _, e = s.InsertPackage(n.Revision, false, animated, InsertOptions{Mode: "page"}); e != nil {
		t.Fatal(e)
	}
}

func TestMotionPackagePreservesPathsAndStyle(t *testing.T) {
	d, sc := motionFixture()
	Obj(d["meta"])["motionStyle"] = O{"style": "Technical", "speed": 2.}
	sc["x-path"] = "file:///PRIVATE"
	sc["x-traces"] = []any{O{"path": []any{"file:///PRIVATE"}}, O{"x-absolutePath": "file:///PRIVATE"}}
	points := []any{O{"x": 100., "y": 200., "t": 0.}, O{"x": 260., "y": 400., "t": 1.}}
	sc["namedViews"] = []any{O{"id": "spot", "title": "Detail", "camera": O{"x": 260., "y": 400., "zoom": 2.}, "path": clone(points)}}
	sc["steps"] = []any{O{"id": "approach", "ops": []any{}, "motion": []any{
		O{"version": 1., "id": "push", "kind": "camera.move", "targets": []any{}, "path": points, "durationMs": 600.},
		O{"version": 1., "id": "mark", "kind": "path", "targets": []any{"a"}, "path": clone(points), "durationMs": 600.},
	}}}
	Find(d, "slides", "p1")["advanceMs"] = 1500.
	p, e := Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"scene", "template"} {
		var b *Bundle
		if kind == "template" {
			b, e = MakeTemplate(p, true, "en")
		} else {
			b, e = Extract(p, Selection{SlideID: "p1"})
		}
		if e != nil {
			t.Fatal(kind, e)
		}
		pr := saveBundle(t, b)
		if bytes.Contains(asJSON(t, pr.Doc), []byte("PRIVATE")) {
			t.Fatal("private path in package", kind)
		}
		if kind == "template" {
			pr, e = pr.Instance()
			if e != nil {
				t.Fatal(e)
			}
		}
		pg := pr.Book.Pages[len(pr.Book.Pages)-1]
		steps := pr.Book.Scenes[pg.SceneID()].Steps
		if len(steps) != 1 || len(steps[0].Motion) != 2 || Num(pg.Slide["advanceMs"], 0) != 1500 {
			t.Fatal(kind, "timing lost")
		}
		for _, track := range steps[0].Motion {
			if len(List(track.Spec["path"])) != 2 || track.End-track.Start != 300 || track.Spec["style"] != "Technical" {
				t.Fatal(kind, track)
			}
		}
		if len(List(Find(Find(pr.Doc, "scenes", pg.SceneID()), "namedViews", "spot")["path"])) != 2 {
			t.Fatal("lost camera track", kind)
		}
	}
}

func TestResizeMotionInWorldAndLocalSpace(t *testing.T) {
	d, sc := motionFixture()
	Obj(d["meta"])["viewport"] = O{"width": 1280., "height": 720.}
	path := []any{O{"x": 230., "y": 150.}, O{"x": 480., "y": 240.}}
	rect := O{"x": 10., "y": 15., "w": 100., "h": 55.}
	camera := O{"x": 500., "y": 300., "zoom": 1.5}
	sc["namedViews"] = []any{O{"id": "zoom", "title": "Focus", "camera": camera}}
	sc["steps"] = []any{O{"id": "look", "ops": []any{}, "motion": []any{
		O{"kind": "path", "id": "move", "version": 1., "targets": []any{"a"}, "path": path},
		O{"kind": "mask", "id": "crop", "version": 1., "targets": []any{"b"}, "rect": rect},
	}}}
	if e := Resize(d, 1920, 1200, "fit"); e != nil {
		t.Fatal(e)
	}
	if camera["x"] != 750. || camera["y"] != 510. || camera["zoom"] != 1.5 || Obj(path[1])["y"] != 420. || rect["y"] != 22.5 || rect["w"] != 150. {
		t.Fatal(camera, path, rect)
	}
	if _, err := Compile(d); err != nil {
		t.Fatal(err)
	}
}
