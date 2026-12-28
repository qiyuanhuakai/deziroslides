package main

import (
	"bytes"
	"crypto/sha256"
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
//go:embed skills/deziro-assembly-animator
//go:embed docs/cli.md docs/formulas.md docs/mcp.md docs/playhead.md
//go:embed examples/dzs/geometry.dzs examples/dzs/minimal.dzss examples/dzs/minimal.dzst
//go:embed examples/explore.deziro.json examples/geometry.deziro.json examples/motion-plan.json examples/route.deziro.json examples/typst.deziro.json
//go:embed scripts/mcp-client.mjs scripts/mcp-explore.mjs scripts/mcp-guide.mjs scripts/mcp-motion.mjs scripts/mcp-workflows.mjs
var bundledSkill embed.FS

const skillFile = "skills/deziro-assembly-animator/SKILL.md"

func skillPath() (string, error) {
	// The installer and the signed update both provide a stable skill path.
	// A standalone binary (including development builds) still works offline.
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if !consoleEntry {
			dir = filepath.Join(dir, "bin")
		}
		root := filepath.Join(dir, "resources")
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(skillFile))); err == nil {
			return checkSkill(root, false)
		}
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	// Development builds and the installed CLI may carry different guides at
	// the same version. Never overwrite or reuse an incompatible cached copy.
	hash := sha256.New()
	err = fs.WalkDir(bundledSkill, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := bundledSkill.ReadFile(name)
		if err != nil {
			return err
		}
		fmt.Fprintf(hash, "%s:%x\n", name, sha256.Sum256(data))
		return nil
	})
	if err != nil {
		return "", err
	}
	root, err := filepath.Abs(filepath.Join(cache, "DeziroSlides", "resources", version, fmt.Sprintf("%x", hash.Sum(nil)[:8])))
	if err != nil {
		return "", err
	}
	return extractSkill(root)
}

func extractSkill(root string) (string, error) {
	return checkSkill(root, true)
}

func checkSkill(root string, extract bool) (string, error) {
	err := fs.WalkDir(bundledSkill, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		path := filepath.Join(root, filepath.FromSlash(name))
		if d.IsDir() {
			if !extract {
				return nil
			}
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
		} else if !extract || !os.IsNotExist(e) {
			return e
		}
		return store.AtomicWrite(path, data)
	})
	if err != nil {
		return "", err
	}
	return filepath.Join(root, filepath.FromSlash(skillFile)), nil
}
