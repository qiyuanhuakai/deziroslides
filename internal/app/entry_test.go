package app

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

// Package tests run without the executable. Read the same resources from
// the checkout and limit the skill filesystem to the installer manifest.
func TestMain(m *testing.M) {
	files := os.DirFS("../..")
	list, err := fs.ReadFile(files, "packaging/skill-files.txt")
	if err != nil {
		panic(err)
	}
	skill := fstest.MapFS{}
	for line := range strings.Lines(string(list)) {
		name := strings.TrimSpace(line)
		data, err := fs.ReadFile(files, name)
		if err != nil {
			panic(err)
		}
		skill[name] = &fstest.MapFile{Data: data}
	}
	loadResources("", files, skill)
	os.Exit(m.Run())
}
