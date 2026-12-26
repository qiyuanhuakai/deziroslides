package stage

import (
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestNativeParagraphEffects(t *testing.T) {
	text := "<p data-paragraph-id='intro'>Title</p><p>same</p><p><b>same</b></p><ul><li>Outer<ul><li>Inner</li></ul></li></ul>"
	pts, levels := ParagraphIDs(text, "text")
	if !slices.Equal(pts, []string{"intro.0", paragraphKey("same") + ".0", paragraphKey("same") + ".1", paragraphKey("OuterInner") + ".0", paragraphKey("Inner") + ".0"}) || !slices.Equal(levels, []string{"level0", "level1"}) {
		t.Fatal(pts, levels)
	}
	scene := store.O{"id": "scene", "steps": []any{}}
	obj := store.O{"id": "one", "type": "text", "content": text, "nativeParagraphs": pts, "nativeLevels": levels}
	spec := store.O{"doc": store.O{"scene": scene, "meta": store.O{}}, "namespace": "test", "ids": []string{"one"}, "kind": "paragraphs", "objects": []any{obj}, "lang": "en", "list": []any{}}
	result, e := AuthorMotion("new", spec)
	if e != nil {
		t.Fatal(e)
	}
	rows := store.List(result["rows"])
	if len(rows) != 5 {
		t.Fatal(rows)
	}
	for i, row := range rows {
		a := store.Obj(store.Obj(row)["action"])
		if a["partKey"] != pts[i] || a["kind"] != "paragraphs" {
			t.Fatal(a)
		}
	}
	cmd, e := AuthorMotion("write", store.O{"scene": "scene", "list": rows})
	if e != nil || len(store.List(cmd["steps"])) != len(pts) {
		t.Fatal(e, cmd)
	}
}
