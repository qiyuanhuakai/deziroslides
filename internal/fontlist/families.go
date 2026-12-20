// Package fontlist discovers installed font families for the editor.
package fontlist

import (
	"os"
	"slices"
	"strings"

	"github.com/adrg/sysfont"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
)

var extensions = []string{".ttf", ".otf", ".ttc", ".otc"}

// Installed also checks the font's name table. A filename may be completely
// unrelated to its family and one collection can contain several families.
func Installed() []string {
	files := sysfont.NewFinder(&sysfont.FinderOpts{Extensions: extensions}).List()
	return families(append(files, linkedFonts()...))
}

func families(files []*sysfont.Font) []string {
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
			for _, loader := range loaders {
				var desc font.Description
				desc, scratch = font.Describe(loader, scratch)
				add(desc.Family)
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
	return keys
}
