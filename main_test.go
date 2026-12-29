package main

import (
	"io/fs"
	"os"
	"strings"
	"testing"
)

func TestInstalledSkillMatchesEmbeddedFiles(t *testing.T) {
	list, err := os.ReadFile("packaging/skill-files.txt")
	if err != nil {
		t.Fatal(err)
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
