package store

import (
	"os"
	"path/filepath"
	"testing"
)

// Opening a file from the shell can make its directory the current directory.
// Compile fresh schemas so sync.OnceValue cannot hide a startup failure.
func TestEmbeddedSchemasIgnoreWorkingDirectory(t *testing.T) {
	for _, folder := range []string{"演示", "with spaces", "slides#1", "50%"} {
		t.Run(folder, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), folder)
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			for _, name := range []string{"deziro.schema.json", "deziro-v2.schema.json", "motion.schema.json"} {
				if err := os.WriteFile(name, []byte("false"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range []string{"deziro.schema.json", "projected", "deziro-v2.schema.json"} {
				doc := Blank()
				if name == "deziro-v2.schema.json" {
					doc = NewPresentation()
				}
				spec := schemaFor(name)
				if err := spec.Validate(doc); err != nil {
					t.Fatalf("%s rejected valid document: %v", name, err)
				}
				if err := spec.Validate(O{}); err == nil {
					t.Fatalf("%s accepted an empty document", name)
				}
			}
		})
	}
}
