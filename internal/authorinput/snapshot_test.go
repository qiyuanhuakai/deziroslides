package authorinput

import (
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestTableRevisionAndPermission(t *testing.T) {
	doc := store.NewPresentation()
	p, err := store.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	first := store.O{"qty": 1.0}
	ds := store.O{"id": "observations", "rows": []any{store.O{"id": "alpha", "values": first}}}
	doc["datasets"] = []any{ds}
	input, err := Table(t.Context(), doc, "observations")
	if err != nil {
		t.Fatal(err)
	}
	sc := p.Book.Get("scenes", "s1")
	sc[Bindings] = []any{store.O{"id": "chart", "source_digest": contract.Digest([]byte("source")), "datasets": store.O{"observations": input.Revision()}}}
	if got := Warnings(t.Context(), p); len(got) != 0 {
		t.Fatal(got)
	}
	first["qty"] = 2.0
	if got := Warnings(t.Context(), p); len(got) != 1 || got[0].Code != Pending {
		t.Fatal(got)
	}
	first["qty"] = 1.0
	ds["private"] = true
	if got := Warnings(t.Context(), p); len(got) != 1 {
		t.Fatal(got)
	}
	if _, err = Table(t.Context(), doc, "observations"); contract.Code(err) != "missing_dataset" {
		t.Fatal(err)
	}
}
