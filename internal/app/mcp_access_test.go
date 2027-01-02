package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestAuthoringGrants(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "curve.lua")
	if err := os.WriteFile(file, []byte("return 1"), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"one.dzs", "--allow-lua", "--read-lua", "a/b", "--package", "a.dzss", "--lua-source", "figure=" + file, "--allow-package", "org.pack/title", "--output-dir", dir, "--allow-generator", "org.pack@1.0.0/curve"}
	rest, grants, err := parseLuaAccess(args)
	if err != nil || !slices.Equal(rest, []string{"one.dzs", "--package", "a.dzss", "--output-dir", dir}) || !grants.Enabled || !grants.Read["a/b"] || grants.Sources["figure"] != "return 1" || len(grants.Exports) != 2 || grants.Exports["org.pack/title"] || !grants.Exports["org.pack@1.0.0/curve"] {
		t.Fatal(grants, rest, err)
	}
	for _, bad := range [][]string{{"--read-lua", "a/../b"}, {"--allow-lua", "--allow-lua"}, {"--allow-generator", "a/*"}, {"--allow-package", "../a"}, {"--lua-source", "a=test.mjs"}, {"--output-dir", "--allow-lua"}} {
		if _, _, err := parseLuaAccess(bad); err == nil {
			t.Fatal(bad)
		}
	}
}
