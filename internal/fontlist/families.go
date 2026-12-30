//go:build !wasm

// Package fontlist discovers installed font families for the editor.
package fontlist

import (
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/adrg/sysfont"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
)

var extensions = []string{".ttf", ".otf", ".ttc", ".otc"}

// Installed also checks the font's name table. A filename may be completely
// unrelated to its family and one collection can contain several families.
var systemFonts = sync.OnceValues(func() ([]string, map[string][]*face) {
	files := sysfont.NewFinder(&sysfont.FinderOpts{Extensions: extensions}).List()
	return catalog(append(files, linkedFonts()...))
})

func Installed() []string { names, _ := systemFonts(); return slices.Clone(names) }

func families(files []*sysfont.Font) []string {
	names, _ := catalog(files)
	return names
}
func catalog(files []*sysfont.Font) ([]string, map[string][]*face) {
	byName := map[string][]*face{}
	sources := map[string][]*face{}
	seen := make(map[string]bool)
	names := make(map[string]string)
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || strings.HasPrefix(name, "@") || strings.ContainsAny(name, "\r\n\x00") {
			return
		}
		key := strings.ToLower(name)
		if _, ok := names[key]; !ok {
			names[key] = name
		}
	}
	var scratch []byte
	for _, f := range files {
		// Keep previously offered system aliases, including those sharing a file.
		add(f.Family)
		if seen[f.Filename] {
			continue
		}
		seen[f.Filename] = true
		file, err := os.Open(f.Filename)
		if err != nil {
			continue
		}
		loaders, err := opentype.NewLoaders(file)
		if err == nil {
			for i, loader := range loaders {
				var desc font.Description
				desc, scratch = font.Describe(loader, scratch)
				add(desc.Family)
				ref := &face{path: f.Filename, index: i, aspect: desc.Aspect}
				sources[f.Filename] = append(sources[f.Filename], ref)
				key := strings.ToLower(strings.TrimSpace(desc.Family))
				byName[key] = append(byName[key], ref)
			}
		}
		file.Close()
	}
	keys := make([]string, 0, len(names))
	for key := range names {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for i, key := range keys {
		keys[i] = names[key]
	}
	for _, f := range files {
		key := strings.ToLower(strings.TrimSpace(f.Family))
		if len(byName[key]) == 0 && len(sources[f.Filename]) > 0 {
			byName[key] = sources[f.Filename]
		}
	}
	return keys, byName
}
