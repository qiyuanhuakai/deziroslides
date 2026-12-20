package fontlist

import (
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"slices"
	"strings"
	"testing"
)

func TestFontInspection(t *testing.T) {
	var c Inspector
	for _, v := range []struct {
		data   []byte
		weight int
	}{{goregular.TTF, 400}, {gobold.TTF, 600}} {
		m, e := Inspect(v.data)
		if e != nil || m.Family != "Go" || !m.Embeddable || m.Weight != v.weight {
			t.Fatal(e, m)
		}
		c.Add(m)
	}
	if absent, chars := c.Missing("Go", "A\n你你好", 400, false); absent || chars != "你好" {
		t.Fatal(absent, chars)
	}
	if _, e := Inspect([]byte("missing")); e == nil {
		t.Fatal("invalid file")
	}
}
func TestSystemInventory(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	names := Installed()
	if !slices.IsSortedFunc(names, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) }) {
		t.Fatal("font order")
	}
	t.Log("Family count", len(names))
	var c Inspector
	for _, name := range names {
		if strings.Contains(strings.ToLower(name), "maple mono nf cn") {
			absent, chars := c.Missing(name, "Hello 你好 →", 400, false)
			t.Log(name, "missing family", absent, "missing glyphs", chars)
			if absent {
				t.Fatal("catalog alias has no matching font")
			}
		}
	}
}
