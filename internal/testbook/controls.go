// Package testbook contains self-contained synthetic acceptance documents.
// It is imported by tests only, never by the shipping binaries.
package testbook

import (
	"encoding/json"

	"github.com/qiyuanhuakai/deziroslides/internal/reactive"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/testfixture"
)

type O = store.O

func Threshold(live bool) O {
	d := store.NewPresentation()
	s := store.Find(d, "scenes", "s1")
	store.Obj(store.List(d["sections"])[0])["slideIds"] = []any{"p1", "p2"}
	store.Find(d, "slides", "p1")["note"] = "PRIVATE_PRESENTER_NOTE"
	d["slides"] = append(store.List(d["slides"]), O{"id": "p2", "sceneId": "s2", "title": "Next"})
	d["scenes"] = append(store.List(d["scenes"]), O{"id": "s2", "base": O{"elements": []any{}}, "steps": []any{}})
	s["x-authoring"] = O{"not-a-script": O{"source": "PRIVATE_AUTHOR_SYNTAX_ERROR() ("}}
	s["x-user"] = O{"generator": "PRIVATE_GENERATOR_ERROR ("}
	var elems []any
	for i, m := range []string{"a", "b", "c"} {
		x := float64(i*140 + 100)
		value := []string{"2", "5", "8"}[i]
		elems = append(elems, O{"type": "shape", "shape": "ellipse", "id": "plot/" + m, "x": x, "y": 250., "w": 80., "h": 80., "style": O{"bg": "#29B8DB"}, "opacity": []float64{.2, 1., 1.}[i]},
			O{"type": "text", "id": "v" + m, "x": x + 20, "y": 348., "w": 80., "h": 64., "content": value, "style": O{"fontSize": 32., "color": "#366FAA"}})
	}
	elems = append(elems, O{"type": "text", "id": "plot/total", "content": "2", "x": 600., "y": 230., "w": 200., "h": 100., "style": O{"fontSize": 68., "color": "#1582A0"}})
	s["base"] = O{"elements": elems}
	s["steps"] = []any{O{"id": "next", "ops": []any{}}}
	if live {
		p, err := reactive.Publish(testfixture.Threshold(), "Sample • MIT")
		if err != nil {
			panic(err)
		}
		data, err := (reactive.Catalog{"s1": {p}}).Public()
		if err != nil {
			panic(err)
		}
		s[reactive.Field] = data["s1"]
	}
	return d
}

func File(live bool) []byte {
	b, err := json.Marshal(Threshold(live))
	if err != nil {
		panic(err)
	}
	return b
}
