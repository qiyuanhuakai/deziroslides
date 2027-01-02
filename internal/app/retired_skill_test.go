package app

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestRetireOnlyUnmodifiedResources(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "scripts")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"official.mjs": "v1", "hand.mjs": "edited", "new.mjs": "v1", "notes.txt": "v1"}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte("v1")))
	manifest := []byte(fmt.Sprintf(`{"scripts/official.mjs":["%[1]s"],"scripts/hand.mjs":["%[1]s"],"scripts/notes.txt":["%[1]s"],"scripts/../scripts/new.mjs":["%[1]s"]}`, digest))
	for range 2 {
		retireResources(root, manifest)
	}
	for name, text := range files {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if name == "official.mjs" {
			if !os.IsNotExist(err) {
				t.Fatal("stale official resource")
			}
		} else if err != nil || string(raw) != text {
			t.Fatal("damaged user resource", name, err)
		}
	}
}
