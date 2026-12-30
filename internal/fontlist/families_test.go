//go:build !wasm

package fontlist

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/adrg/sysfont"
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
	got := families([]*sysfont.Font{
		{Filename: bad}, {Filename: a}, {Filename: b},
		{Filename: a, Family: "Alias"}, {Filename: b, Family: "alias "},
		{Filename: b, Family: "@Vertical"}, {Filename: filepath.Join(dir, "missing.ttf")},
	})
	if !slices.Equal(got, []string{"Alias", "Go"}) {
		t.Fatalf("families = %q", got)
	}
}
