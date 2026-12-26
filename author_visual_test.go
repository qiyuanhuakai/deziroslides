package main

import (
	"context"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestVisualReviewIsDetached(t *testing.T) {
	t.Setenv("DZS_BROWSER", "missing-check-executable")
	d, e := store.NewExample("flow", "en", "")
	if e != nil {
		t.Fatal(e)
	}
	node := store.Definition(store.Find(d, "scenes", "scene"), "title")
	node["x"] = -40.
	s, e := store.New(d, "")
	if e != nil {
		t.Fatal(e)
	}
	r := s.Read()
	original := store.Digest(r.Doc)
	a := visualRequest{Options: exporter.Options{Target: "native", Elements: []string{"title"}}}
	layout, e := visualReview(context.Background(), r, a)
	if e != nil {
		t.Fatal(e)
	}
	if layout["renderer"] != "mygo.offscreen" || layout["sampled"] != true || layout["statesChecked"].(int) <= layout["stopsChecked"].(int) {
		t.Fatal("wrong renderer or coverage", layout["renderer"])
	}
	for _, v := range store.List(layout["issues"]) {
		x := store.Obj(v)
		if x["id"] != "title" && x["other"] != "title" {
			t.Fatal("selection not honored")
		}
		if x["code"] == "OUTSIDE_PAGE" && x["severity"] == "block" && a.Sample == nil {
			i := x["sample"].(int)
			a.Sample = &i
			a.Commands = store.List(x["suggested_operations"])
			if len(a.Commands) != 1 {
				t.Fatal("missing suggestion", x)
			}
		}
	}
	if a.Sample == nil {
		t.Fatal("layout blocker missing", layout)
	}
	diff, e := visualReview(context.Background(), r, a)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.HasPrefix(store.Str(diff["before"]), "data:image/png;base64,") || !strings.HasPrefix(store.Str(diff["after"]), "data:image/png;base64,") || diff["before"] == diff["after"] {
		t.Fatal("empty preview")
	}
	for _, v := range store.List(diff["remaining"]) {
		if store.Obj(v)["code"] == "OUTSIDE_PAGE" {
			t.Fatal("did not fix issue")
		}
	}
	if s.Read().Revision != r.Revision || store.Digest(s.Read().Doc) != original {
		t.Fatal("review edited the document")
	}
	a.Sample = nil
	a.Options.Target = "html"
	if _, e = visualReview(context.Background(), r, a); e == nil || !strings.Contains(e.Error(), "BROWSER_UNAVAILABLE") {
		t.Fatal("HTML silently substituted", e)
	}
}
