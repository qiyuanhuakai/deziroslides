package exporter

import (
	"bytes"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"strings"
	"testing"
)

func TestPrivate(t *testing.T) {
	d := store.Blank()
	d["steps"] = []any{store.O{"id": "s", "note": "private-Q743", "ops": []any{}}}
	store.Obj(d["meta"])["title"] = "</script><script>bad()</script>"
	p, e := store.Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	for _, strip := range []bool{true, false} {
		html, e := Export(p, strip, "en", true)
		if e != nil || bytes.Contains(html, []byte("private-Q743")) == strip || bytes.Contains(html, []byte("<script>bad()")) || bytes.Contains(html, []byte(marker)) {
			t.Fatal(e)
		}
		if !bytes.Contains(html, []byte("LicenseRef-MITNC-1.0")) || !bytes.Contains(html, []byte("github.com/qiyuanhuakai/deziro-ui/packages/ui-native v")) {
			t.Fatal("player license or dependency notices missing")
		}
	}
	if e := check(`<IMG src="https://example.org/private.png">`, "/steps/0/ops/0/set/content"); e == nil || !strings.Contains(e.Error(), "/set/content") {
		t.Fatal(e)
	}
}
