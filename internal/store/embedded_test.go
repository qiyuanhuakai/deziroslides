package store

import (
	"bytes"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"testing"
)

func TestEmbeddedProjectTypesAndPlacement(t *testing.T) {
	doc := NewPresentation()
	Obj(Find(doc, "scenes", "s1")["base"])["elements"] = []any{O{"id": "title", "type": "text", "content": "hello", "x": 18, "y": 18, "w": 150, "h": 50}}
	plan, err := Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"page", "child", "component", "template", "presentation"} {
		t.Run(kind, func(t *testing.T) {
			var bundle *Bundle
			var err error
			switch kind {
			case "presentation":
				bundle = &Bundle{Doc: doc, File: dzs.New(dzs.Presentation)}
			case "template":
				bundle, err = MakeTemplate(plan, true, "en")
			default:
				q := Selection{SlideID: "p1"}
				if kind == "component" {
					q.IDs = []string{"title"}
				}
				bundle, err = Extract(plan, q)
			}
			if err != nil {
				t.Fatal(err)
			}
			if err = bundle.Ready(); err != nil {
				t.Fatal(err)
			}
			var raw bytes.Buffer
			if err = bundle.File.Write(t.Context(), &raw, bundle.Doc); err != nil {
				t.Fatal(err)
			}
			if _, err = EmbeddedProject(raw.Bytes(), "wrong-kind"); err == nil {
				t.Fatal("accepted mismatched payload")
			}
			a, err := EmbeddedProject(raw.Bytes(), bundle.File.Kind)
			if err != nil {
				t.Fatal(err)
			}
			if a.Origin.Path() != "" || a.Origin.ID() == bundle.File.ID || a.Book == nil || a.Origin.Container.Archive != nil {
				t.Fatal("not independent")
			}
			if bundle.File.Kind != dzs.Scene {
				if a.Origin.Kind() != dzs.Presentation {
					t.Fatal("not presentation")
				}
				return
			}
			if a.InlineComponent() != (kind == "component") {
				t.Fatal("wrong inline eligibility", kind, a.Origin.Container.Entry)
			}
			s, err := New(NewPresentation(), "")
			if err != nil {
				t.Fatal(err)
			}
			for _, preview := range []bool{true, false} {
				if _, err = s.InsertPackage(s.Read().Revision, preview, a, InsertOptions{Mode: kind, SlideID: "p1", Label: "demo"}); err != nil {
					t.Fatal(err)
				}
				if s.Read().Undo == preview {
					t.Fatal("wrong commit behavior")
				}
			}
			if !s.History(false) || s.Read().Undo {
				t.Fatal("insertion should be one edit")
			}
		})
	}
}
