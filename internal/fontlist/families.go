//go:build !wasm

// Package fontlist discovers installed font families for the editor.
package fontlist

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/adrg/xdg"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
)

var extensions = []string{".ttf", ".otf", ".ttc", ".otc"}

var systemFonts = sync.OnceValues(func() ([]string, map[string][]*face) {
	return catalog(append(fontFiles(xdg.FontDirs), linkedFonts()...))
})

// Installed reports the family names of all faces, including those in collections.
// A filename may be unrelated to the family. Avoid a fuzzy search of the entire
// font registry for each file before reading its actual metadata.
func Installed() []string { names, _ := systemFonts(); return slices.Clone(names) }

func fontFiles(roots []string) []string {
	var files []string
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !slices.Contains(extensions, strings.ToLower(filepath.Ext(d.Name()))) {
				return nil
			}
			if d.Type()&fs.ModeSymlink != 0 {
				if info, e := os.Stat(path); e != nil || !info.Mode().IsRegular() {
					return nil
				}
			} else if !d.Type().IsRegular() {
				return nil
			}
			files = append(files, path)
			return nil
		})
	}
	return files
}

type fontIndex struct {
	names          map[string]string
	faces, aliases map[string][]*face
}

func newFontIndex() fontIndex {
	return fontIndex{map[string]string{}, map[string][]*face{}, map[string][]*face{}}
}

func familyKey(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || strings.HasPrefix(name, "@") || strings.ContainsAny(name, "\r\n\x00") {
		return ""
	}
	return strings.ToLower(name)
}

func (idx fontIndex) add(name, legacy string, ref *face) {
	key := familyKey(name)
	if key == "" {
		return
	}
	if len(idx.faces[key]) == 0 {
		idx.names[key] = strings.TrimSpace(name)
	}
	idx.faces[key] = append(idx.faces[key], ref)
	// OpenType ID 1 often names a particular weight. Resolve these names for
	// existing documents without expanding every weight into a menu item.
	legacyKey := familyKey(legacy)
	if legacyKey != "" && legacyKey != key {
		idx.aliases[legacyKey] = append(idx.aliases[legacyKey], ref)
		// Some variants were offered as independent families by earlier versions.
		if (legacyKey == "arial black" || legacyKey == "arial narrow") && idx.names[legacyKey] == "" {
			idx.names[legacyKey] = strings.TrimSpace(legacy)
		}
	}
	// Family aliases in earlier menus which are absent from some name tables.
	var alias string
	switch key {
	case "copperplate gothic light", "copperplate gothic bold":
		alias = "Copperplate Gothic"
	case "stxihei":
		alias = "STHeiti"
	default:
		return
	}
	k := strings.ToLower(alias)
	if idx.names[k] == "" {
		idx.names[k] = alias
	}
	if k != legacyKey {
		idx.aliases[k] = append(idx.aliases[k], ref)
	}
}

func (idx fontIndex) finish() ([]string, map[string][]*face) {
	for k, refs := range idx.aliases {
		if len(idx.faces[k]) == 0 {
			idx.faces[k] = refs
		}
	}
	keys := make([]string, 0, len(idx.names))
	for k := range idx.names {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for i, k := range keys {
		keys[i] = idx.names[k]
	}
	return keys, idx.faces
}

func catalog(files []string) ([]string, map[string][]*face) {
	idx := newFontIndex()
	seen := make(map[string]bool, len(files))
	var scratch []byte
	for _, path := range files {
		if seen[path] {
			continue
		}
		seen[path] = true
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		loaders, err := opentype.NewLoaders(file)
		if err == nil {
			for i, loader := range loaders {
				var desc font.Description
				desc, scratch = font.Describe(loader, scratch)
				var alias string
				if data, e := loader.RawTableTo(opentype.MustNewTag("name"), scratch); e == nil {
					scratch = data
					if names, _, e := tables.ParseName(data); e == nil {
						alias = names.Name(1)
					}
				}
				idx.add(desc.Family, alias, &face{path: path, index: i, aspect: desc.Aspect})
			}
		}
		file.Close()
	}
	return idx.finish()
}
