package app

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Exact byte digests from prior official skill manifests. No executable
// or legacy script is included. The installer can only target its sibling
// resource tree. A manually edited example is never retired automatically.
//
//go:embed retired-skill.json
var retiredSkill []byte

func init() {
	cli = append(cli, func(a []string) bool {
		if !consoleEntry || len(a) != 1 || a[0] != "--reconcile-installed-resources" {
			return false
		}
		exe, err := os.Executable()
		if err != nil {
			return true
		}
		dir := filepath.Dir(exe)
		if filepath.Base(dir) != "bin" {
			return true
		}
		root := filepath.Join(dir, "resources")
		if _, err := checkSkill(root, false); err == nil {
			retireResources(root, retiredSkill)
		}
		return true
	})
}

func retireResources(root string, manifest []byte) {
	var files map[string][]string
	if json.Unmarshal(manifest, &files) != nil {
		return
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() {
		return
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return
	}
	defer dir.Close()
	for key, hashes := range files {
		if !fs.ValidPath(key) || !filepath.IsLocal(key) {
			continue
		}
		parent, name := path.Split(key)
		parent = strings.TrimSuffix(parent, "/")
		allowed := false
		switch parent {
		case "scripts":
			allowed = path.Ext(name) == ".mjs"
		case "examples":
			allowed = path.Ext(name) == ".json"
		case "examples/dzs":
			allowed = slices.Contains([]string{".dzs", ".dzss", ".dzst"}, path.Ext(name))
		case "examples/lua":
			allowed = path.Ext(name) == ".lua" || path.Ext(name) == ".json"
		}
		if !allowed || filepath.Base(name) != name || !filepath.IsLocal(name) {
			continue
		}
		retireOne(dir, parent, name, hashes)
	}
}

// Check every parent before opening the next one. A user-supplied
// symlink inside the old resource directory must not redirect cleanup.
func retireOne(root *os.Root, parent, name string, hashes []string) {
	for _, next := range strings.Split(parent, "/") {
		info, err := root.Lstat(next)
		if err != nil || !info.IsDir() {
			return
		}
		child, err := root.OpenRoot(next)
		if err != nil {
			return
		}
		defer child.Close()
		if actual, err := child.Stat("."); err != nil || !os.SameFile(info, actual) {
			return
		}
		root = child
	}
	before, err := root.Lstat(name)
	if err != nil || !before.Mode().IsRegular() || before.Size() > 1<<20 {
		return
	}
	f, err := root.Open(name)
	if err != nil {
		return
	}
	opened, e := f.Stat()
	hash := sha256.New()
	n, copyErr := io.Copy(hash, io.LimitReader(f, 1<<20+1))
	f.Close()
	if e != nil || copyErr != nil || !os.SameFile(opened, before) || n != before.Size() || !slices.Contains(hashes, fmt.Sprintf("%x", hash.Sum(nil))) {
		return
	}
	if after, e := root.Lstat(name); e == nil && os.SameFile(opened, after) && after.Size() == n && before.ModTime().Equal(after.ModTime()) {
		_ = root.Remove(name)
	}
}
