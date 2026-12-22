package main

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Keep the directory structure used by the skill's relative links. The
// self-contained application update also carries these files.
//
//go:embed skills/deziro-assembly-animator docs/mcp.md scripts/mcp-client.mjs scripts/mcp-guide.mjs scripts/mcp-explore.mjs examples/geometry.deziro.json examples/explore.deziro.json
var bundledSkill embed.FS

func skillPath() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	root, err := filepath.Abs(filepath.Join(cache, "DeziroSlides", "resources", version))
	if err != nil {
		return "", err
	}
	return extractSkill(root)
}

func extractSkill(root string) (string, error) {
	const file = "skills/deziro-assembly-animator/SKILL.md"
	err := fs.WalkDir(bundledSkill, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		path := filepath.Join(root, filepath.FromSlash(name))
		if d.IsDir() {
			return os.MkdirAll(path, 0700)
		}
		data, err := bundledSkill.ReadFile(name)
		if err != nil {
			return err
		}
		if existing, e := os.ReadFile(path); e == nil {
			if bytes.Equal(existing, data) {
				return nil
			}
			return fmt.Errorf("modified skill resource: %s", path)
		} else if !os.IsNotExist(e) {
			return e
		}
		return store.AtomicWrite(path, data)
	})
	if err != nil {
		return "", err
	}
	return filepath.Join(root, filepath.FromSlash(file)), nil
}
