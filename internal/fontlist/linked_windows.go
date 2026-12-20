package fontlist

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/adrg/sysfont"
	"golang.org/x/sys/windows/registry"
)

// Windows also supports registering fonts outside the normal font folders.
// Bare filenames are already covered by the directory scan.
func linkedFonts() []*sysfont.Font {
	var files []*sysfont.Font
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		k, err := registry.OpenKey(root, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Fonts`, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		names, _ := k.ReadValueNames(-1)
		for _, name := range names {
			path, typ, err := k.GetStringValue(name)
			if err != nil {
				continue
			}
			if typ == registry.EXPAND_SZ {
				path, _ = registry.ExpandString(path)
			}
			if filepath.IsAbs(path) && len(filepath.VolumeName(path)) == 2 && slices.Contains(extensions, strings.ToLower(filepath.Ext(path))) {
				files = append(files, &sysfont.Font{Filename: filepath.Clean(path)})
			}
		}
		k.Close()
	}
	return files
}
