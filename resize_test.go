package main

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestResizeUndoAndReopen(t *testing.T) {
	d := store.NewPresentation()
	media, e := store.Resource("square.svg", "image/svg+xml", "square", []byte("<svg xmlns='http://www.w3.org/2000/svg'><rect width='10' height='10'/></svg>"))
	if e != nil {
		t.Fatal(e)
	}
	d["assets"] = []any{media}
	sc := store.Obj(store.List(d["scenes"])[0])
	store.Obj(sc["base"])["elements"] = []any{
		O{"type": "text", "id": "label", "content": "Text", "x": 24, "y": 50, "w": 154, "h": 81},
		O{"type": "image", "id": "pic", "assetId": media["id"], "x": 230, "y": 102, "w": 154, "h": 81},
	}
	h, a := testEditor(t, d, 0)
	for _, id := range []string{"label", "pic"} {
		h.selection = []string{id}
		if e = h.act("patch", fmt.Sprintf(`{"revision":%d,"patches":{"%s":{"w":285.125,"h":167.5}},"lock":true}`, h.doc.Read().Revision, id)); e != nil {
			t.Fatal(e)
		}
		a.Frame()
		if !h.doc.History(false) || store.Num(h.doc.Read().Base.Elements[id]["w"], 0) != 154 || !h.doc.History(true) {
			t.Fatal("one grip must be one undo")
		}
	}
	path := filepath.Join(t.TempDir(), "缩放.dzs")
	if e = h.doc.Save(path); e != nil {
		t.Fatal(e)
	}
	p, e := store.OpenProject(path, true)
	if e != nil {
		t.Fatal(e)
	}
	for _, id := range []string{"label", "pic"} {
		o := p.Base.Elements[id]
		if o["w"] != 285.125 || o["h"] != 167.5 {
			t.Fatalf("%v", o)
		}
	}
}
