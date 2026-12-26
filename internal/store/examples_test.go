package store

import (
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

func TestEditableExamples(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		for _, name := range Examples {
			t.Run(name+"/"+lang, func(t *testing.T) {
				d, e := NewExample(name, lang, "sample_")
				if e != nil {
					t.Fatal(e)
				}
				p, e := Compile(d)
				if e != nil {
					t.Fatal(e)
				}
				if len(p.Book.Pages) != 1 || len(List(d["components"])) == 0 {
					t.Fatal("missing component")
				}
				if _, e = p.Playback(false); e != nil {
					t.Fatal(e)
				}
				if req, _ := dzs.Features(d); len(req) == 0 {
					t.Fatal("missing feature metadata")
				}
				var commands []any
				for _, kind := range []string{"entities", "components", "datasets", "scenes"} {
					for i, r := range List(d[kind]) {
						if kind == "scenes" && i == 0 {
							continue
						}
						commands = append(commands, O{"type": "upsert_record", "collection": kind, "record": r})
					}
				}
				commands = append(commands, O{"type": "insert_slide", "scene": List(d["scenes"])[0], "slide": List(d["slides"])[0], "after_slide_id": "p1"})
				src, _ := Compile(NewPresentation())
				if _, e := PreviewCommands(src, "sample_scene", commands); e != nil {
					t.Fatal(e)
				}
			})
		}
	}
}
