package main

import (
	"crypto/ed25519"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCatalogMatchesOptionalFiles(t *testing.T) {
	t.Chdir("../..")
	out := t.TempDir()
	raw, err := os.ReadFile("packaging/packages.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		parts := strings.Fields(line)
		source := os.DirFS(filepath.Join("examples", "extensions", parts[0]))
		b, err := dzsp.PackFS(t.Context(), source)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(out, parts[1]+".dzsp"), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	const version = "0.5.0"
	data, err := signCatalog(version, out, key, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(out, "packages.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err = verifyCatalog(version, out, pub); err != nil {
		t.Fatal(err)
	}
	if verifyCatalog("0.5.1", out, pub) == nil {
		t.Fatal("wrong release accepted")
	}
	if err = os.WriteFile(filepath.Join(out, "academic.dzsp"), []byte("altered"), 0600); err != nil {
		t.Fatal(err)
	}
	if verifyCatalog(version, out, pub) == nil {
		t.Fatal("bad archive accepted")
	}
}
