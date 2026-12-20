package exporter

import (
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"os"
	"testing"
)

func TestMovieDelivery(t *testing.T) {
	raw, e := os.ReadFile("../../frontend/tests/fixtures/fade.mp4")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = store.Resource("broken", "video/mp4", "", raw[:len(raw)-32]); e == nil {
		t.Fatal("truncated MP4")
	}
	clip, e := store.Resource("synthetic.mp4", "video/mp4", "", raw)
	if e != nil {
		t.Fatal(e)
	}
	poster, e := store.Resource("poster.svg", "image/svg+xml", "", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"><rect width="8" height="8"/></svg>`))
	if e != nil {
		t.Fatal(e)
	}
	doc := store.NewPresentation()
	doc["assets"] = []any{clip, poster}
	key := store.Str(clip["id"])
	store.Obj(store.Find(doc, "scenes", "s1")["base"])["elements"] = []any{store.O{"id": "box", "type": "image", "x": 12, "y": 24, "w": 50, "h": 50, "assetId": poster["id"], "data": store.O{"videoAssetId": key}}}
	p, e := store.Compile(doc)
	if e != nil {
		t.Fatal(e)
	}
	assets := func(p *store.Plan) store.O { return store.Obj(store.Obj(p.Doc["meta"])["x-assets"]) }
	if store.Obj(assets(p.Book.Scenes["s1"])[key])["data"] != nil {
		t.Fatal("movie decoded in editor")
	}
	for _, format := range []string{"png", "html", "pdf"} {
		out, e := PlanDelivery(p, format, Options{})
		if e != nil {
			t.Fatal(e)
		}
		if has := store.Obj(assets(out.Plan)[key])["data"] == clip["data"]; has != (format == "html") {
			t.Fatalf("movie in %s = %v", format, has)
		}
		if format != "html" {
			continue
		}
		l := presenter.New(store.Snapshot{Plan: out.Plan}, 0, false)
		l.Dispatch(presenter.Input{ID: "start", Type: "clip", ClipID: key}, 100)
		l.Dispatch(presenter.Input{ID: "pause", Type: "clip", ClipID: key}, 280)
		if s := l.Snapshot(830); s.ClipMS != 180 || s.ClipPlaying {
			t.Fatalf("pause at %v", s.ClipMS)
		}
		l.Dispatch(presenter.Input{ID: "again", Type: "clip", ClipID: key, Value: 1}, 880)
		if s := l.Snapshot(900); s.ClipMS != 20 || !s.ClipPlaying {
			t.Fatalf("restart at %v", s.ClipMS)
		}
		l.Dispatch(presenter.Input{ID: "end", Type: "next"}, 1250)
		if s := l.Snapshot(1260); s.ClipID != "" || s.ClipPlaying {
			t.Fatal("did not stop movie")
		}
	}
	clip["private"] = true
	p, e = store.Compile(doc)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = PlanDelivery(p, "html", Options{}); e == nil {
		t.Fatal("private movie exported")
	}
}
