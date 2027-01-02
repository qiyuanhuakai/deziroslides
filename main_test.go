package main

import (
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"
)

func TestInstalledSkillMatchesEmbeddedFiles(t *testing.T) {
	list, err := os.ReadFile("packaging/skill-files.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range []fs.FS{bundledSkill, assets} {
		if err := fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if strings.HasPrefix(name, "examples/") || strings.Contains(name, "/examples/") {
				t.Errorf("domain material bundled: %s", name)
			}
			switch strings.ToLower(path.Ext(name)) {
			case ".dzs", ".dzss", ".dzst", ".dzsp", ".lua", ".mjs", ".cjs":
				t.Errorf("authoring payload bundled: %s", name)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	var embedded []string
	err = fs.WalkDir(bundledSkill, ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			embedded = append(embedded, name)
		}
		return err
	})
	if err != nil || strings.Join(embedded, "\n")+"\n" != string(list) {
		t.Fatalf("update/installer resources differ from embedded skill: %v %v", embedded, err)
	}
}
