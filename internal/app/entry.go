package app

import (
	"encoding/json"
	"io/fs"
)

var (
	version            string
	assets             fs.FS
	bundledSkill       fs.ReadFileFS
	icon               []byte
	example            []byte
	reportExample      []byte
	explorationExample []byte
)

// Run starts the selected executable with the resources embedded by the
// module root. Only the separately packaged skill may be extracted to disk.
func Run(args []string, buildVersion string, files fs.FS, skill fs.ReadFileFS) {
	loadResources(buildVersion, files, skill)
	run(args)
}

func loadResources(buildVersion string, files fs.FS, skill fs.ReadFileFS) {
	assets, bundledSkill = files, skill
	read := func(path string) []byte {
		data, err := fs.ReadFile(files, path)
		if err != nil {
			panic(err)
		}
		return data
	}
	version = buildVersion
	if version == "" {
		var info struct{ Version string }
		if err := json.Unmarshal(read("frontend/package.json"), &info); err != nil {
			panic(err)
		}
		version = info.Version
	}
	icon = read("docs/icon.png")
	example = read("examples/traversal.deziro.json")
	reportExample = read("examples/geometry.deziro.json")
	explorationExample = read("examples/explore.deziro.json")
}
