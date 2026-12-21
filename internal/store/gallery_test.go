package store

import "testing"

func TestEditableMotionExamples(t *testing.T) {
	demo, e := MotionExamples("en", 1280, 720)
	if e != nil {
		t.Fatal(e)
	}
	if len(demo) < 8 {
		t.Fatal("missing examples")
	}
	for _, a := range demo {
		t.Run(a.Kind, func(t *testing.T) {
			db, _ := New(NewPresentation(), "")
			if _, e := db.Commands(db.Read().Revision, a.Commands, true, false); e != nil {
				t.Fatal(e)
			}
			p := db.Read().Plan
			if _, e := p.Playback(false); e != nil {
				t.Fatal(e)
			}
			pack, e := Extract(p, Selection{SlideID: a.Page, Resolve: "detach"})
			if e != nil {
				t.Fatal(e)
			}
			src := saveBundle(t, pack)
			other, _ := New(NewPresentation(), "")
			for range 2 {
				if _, e := other.InsertPackage(other.Read().Revision, false, src, InsertOptions{Mode: "page"}); e != nil {
					t.Fatal(e)
				}
			}
			n := other.Read()
			if len(n.Book.Pages) != 3 {
				t.Fatal("insert lost a slide")
			}
			first, last := n.Book.Pages[1], n.Book.Pages[2]
			if first.SceneID() == last.SceneID() {
				t.Fatal("reused scene identity")
			}
			l, r := n.Book.Scenes[first.SceneID()], n.Book.Scenes[last.SceneID()]
			if len(l.Steps) != len(a.Cover.Steps) || len(r.Steps) == 0 || len(l.Steps[0].Motion) == 0 {
				t.Fatal("lost timeline")
			}
			dataset := func(p *Plan) string {
				for _, o := range p.Base.Elements {
					if o["x-kind"] == "chart" {
						return Str(o["x-datasetId"])
					}
				}
				return ""
			}
			if a.Kind == "series" && (dataset(l) == "" || dataset(r) == "" || dataset(l) == dataset(r)) {
				t.Fatal("aliased datasets")
			}
			if _, e := n.Plan.Playback(false); e != nil {
				t.Fatal(e)
			}
		})
	}
}
