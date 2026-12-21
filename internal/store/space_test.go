package store

import (
	"encoding/json"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"strings"
	"testing"
)

func TestSpacePrivacyAndAncestry(t *testing.T) {
	doc := NewPresentation()
	section := Find(doc, "sections", "sec1")
	section["spaceOverviewId"] = "p1"
	section["spaceParentId"] = "sec2"
	doc["sections"] = append(List(doc["sections"]), O{"id": "sec2", "slideIds": []any{}, "title": "empty branch"})
	page := Find(doc, "slides", "p1")
	frame := O{"x": -23.5, "y": 44.1, "note": "annotation-marker", "x-origin": "private-note"}
	page["frame"] = frame
	check := func(private bool) {
		t.Helper()
		frame["private"] = private
		p, err := Compile(doc)
		if err != nil {
			t.Fatal(err)
		}
		v, err := p.Playback(false)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(v)
		if strings.Contains(string(data), "annotation-marker") || strings.Contains(string(data), "private-note") {
			t.Fatal("leaked annotation")
		}
		a := Obj(Obj(Obj(v.Doc["meta"])["x-map"])["p1"])
		if Has(a, "x") == private || Has(a, "parent") || a["overview"] != "p1" {
			t.Fatal(a)
		}
		req, _ := dzs.Features(doc)
		if len(req) != 1 || req[0] != dzs.SpaceMap {
			t.Fatal(req)
		}
	}
	check(false)
	check(true)
	Find(doc, "sections", "sec2")["spaceParentId"] = "sec1"
	if _, err := Compile(doc); err == nil || !strings.Contains(err.Error(), "SPACE_CYCLE") {
		t.Fatal(err)
	}
}
