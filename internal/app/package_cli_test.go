package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

func TestPackageCommandIsolation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DZS_PACKAGE_DIR", filepath.Join(dir, "installed"))
	pack := filepath.Join(dir, "leaf.dzsp")
	run := func(args ...string) error {
		t.Helper()
		var w bytes.Buffer
		err := packageCLI(t.Context(), append(args, "--json"), &w)
		if err == nil && !json.Valid(w.Bytes()) {
			t.Fatalf("invalid command output %q", w.Bytes())
		}
		if err != nil && w.Len() != 0 {
			t.Fatal("output on failure")
		}
		return err
	}
	for _, args := range [][]string{
		{"pack", "../../examples/extensions/leaf", "--out", pack},
		{"verify", pack}, {"install", pack}, {"search", "标签"}, {"list"}, {"inspect", "org.deziro.leaves/list", "--guide"},
	} {
		if err := run(args...); err != nil {
			t.Fatal(args, err)
		}
	}
	target := filepath.Join(dir, "scene.json")
	if err := run("build", "org.deziro.leaves/leaf-reveal", "--input", "../../examples/extensions/leaf-input.json", "--out", target); contract.Code(err) != "permission_denied" {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "params.json")
	if err := os.WriteFile(in, []byte(`{"leaves":[{"id":"first","label":"One"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run("build", "org.deziro.leaves/list", "--input", in, "--out", target); err != nil {
		t.Fatal(err)
	}
	if err := run("build", "org.deziro.leaves/list", "--input", in, "--out", target); err == nil {
		t.Fatal("overwrote existing file")
	}
	deck := filepath.Join(dir, "demo.dzs")
	if err := run("build", "org.deziro.leaves/list", "--input", in, "--out", deck, "--no-previews"); err != nil {
		t.Fatal(err)
	}
	if err := run("build", "org.deziro.leaves/list", "--input", in, "--out", deck, "--no-previews"); err == nil {
		t.Fatal("overwrote a deck")
	}
	if err := run("remove", "org.deziro.leaves"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(target)
	if err != nil || !bytes.Contains(raw, []byte("leaf/first")) {
		t.Fatal(err)
	}
}
