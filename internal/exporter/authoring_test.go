package exporter

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/authorinput"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestPendingAuthorBuildVisibleOnlyToExporter(t *testing.T) {
	doc := store.NewPresentation()
	sc := store.Find(doc, "scenes", "s1")
	const code = "-- private author script, access only after approval"
	digest := contract.Digest([]byte("earlier version"))
	pending := contract.Digest([]byte(code))
	sc[authorinput.Bindings] = []any{store.O{"id": "myBuild", "kind": "lua", "source": code, "source_digest": digest, "pending_digest": pending}}
	p, err := store.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	d, err := PlanDelivery(p, ".html", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Warnings) == 0 || d.Warnings[0].Code != authorinput.Pending || d.Warnings[0].IDs[2] != digest {
		t.Fatal(d.Warnings)
	}
	raw, err := json.Marshal(d.Plan.Doc)
	if err != nil || strings.Contains(string(raw), code) || strings.Contains(string(raw), pending) || strings.Contains(string(raw), authorinput.Bindings) {
		t.Fatal("private source escaped", err)
	}
}
