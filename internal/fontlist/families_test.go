//go:build !wasm

package fontlist

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

func TestFamiliesByMetadata(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	a := write("random-1.ttf", goregular.TTF)
	b := write("random-2.ttf", gobold.TTF)
	bad := write("corrupt.otf", []byte("not a font"))
	got, index := catalog([]string{bad, a, b, a, b, filepath.Join(dir, "missing.ttf")})
	if !slices.Equal(got, []string{"Go"}) || len(index["go"]) != 2 {
		t.Fatalf("families = %q faces=%v", got, index)
	}
}

func TestFontFilesFilterDirectoriesAndExtensions(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "more.TTF")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(sub, "a.OtC")
	for _, path := range []string{p, filepath.Join(root, "font.txt")} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if got := fontFiles([]string{filepath.Join(root, "missing"), root}); !slices.Equal(got, []string{p}) {
		t.Fatal(got)
	}
}

func TestLegacyNamesResolveWithoutListingEveryWeight(t *testing.T) {
	idx := newFontIndex()
	regular, bold, actual := &face{index: 1}, &face{index: 2}, &face{index: 3}
	idx.add(" Family ", "Family", regular)
	idx.add("family", "Family Bold", bold)
	idx.add("Arial", "Arial Black", bold)
	idx.add("Copperplate Gothic Light", "", regular)
	idx.add("Copperplate Gothic Bold", "", bold)
	idx.add("STXihei", "@Vertical", regular)
	idx.add("STHeiti", "", actual)
	idx.add("@Invalid", "Wrong", actual)
	idx.add("Broken\x00", "", actual)
	idx.add("Family", "\n", actual)
	got, refs := idx.finish()
	want := []string{"Arial", "Arial Black", "Copperplate Gothic", "Copperplate Gothic Bold", "Copperplate Gothic Light", "Family", "STHeiti", "STXihei"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
	for k, w := range map[string][]*face{
		"family":             {regular, bold, actual},
		"family bold":        {bold},
		"stheiti":            {actual},
		"arial black":        {bold},
		"copperplate gothic": {regular, bold},
		"@vertical":          nil, "": nil, "wrong": nil,
	} {
		if !slices.Equal(refs[k], w) {
			t.Fatalf("%q got %v", k, refs[k])
		}
	}
}
