//go:build windows || linux

package updates

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

const bundledSkill = "bin/resources/skills/deziro-assembly-animator/SKILL.md"

// Exercise the same native updater as a packaged app. It replaces its own
// executable, so only a disposable child in a fresh installation may run it.
func TestNativeUpdateCycle(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a disposable MyGo client")
	}
	root := t.TempDir()
	app := filepath.Join(root, "app")
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	exe := "DeziroSlides" + ext
	cli := "bin/dzs" + ext
	target := runtime.GOOS + "-" + runtime.GOARCH
	filename := "update-" + target + ".json"
	put := func(path string, b []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	get := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var m Manifest
	var archive []byte
	pub := PublicKey()
	if dist := os.Getenv("SLIDES_VERIFY_RELEASE"); dist != "" {
		if err := json.Unmarshal(get(filepath.Join(dist, filename)), &m); err != nil {
			t.Fatal(err)
		}
		if err := m.Verify(target, pub); err != nil {
			t.Fatal(err)
		}
		archive = get(filepath.Join(dist, filepath.Base(m.URL)))
	} else {
		pk, key, err := ed25519.GenerateKey(nil)
		if err != nil {
			t.Fatal(err)
		}
		pub = pk
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		for _, path := range []string{exe, cli, bundledSkill} {
			b := []byte("new " + path)
			if err := tw.WriteHeader(&tar.Header{Name: path, Size: int64(len(b)), Mode: 0755}); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write(b); err != nil {
				t.Fatal(err)
			}
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := gz.Close(); err != nil {
			t.Fatal(err)
		}
		archive = buf.Bytes()
		m = Manifest{Target: target, Version: "0.5.0-rc.10", Date: "2026-01-01T00:00:00Z", Size: int64(len(archive)), URL: "https://example.invalid/test.update"}
		m.Sign(key, sha256.Sum256(archive))
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	put(filepath.Join(root, filename), b)
	put(filepath.Join(root, "payload.update"), archive)
	put(filepath.Join(app, cli), []byte("old"))
	put(filepath.Join(app, bundledSkill), []byte("old"))
	keyText := base64.StdEncoding.EncodeToString(pub)
	current := "0.4.22"
	if base, n, rc := strings.Cut(m.Version, "-rc."); rc {
		if i, err := strconv.Atoi(n); err == nil && i > 1 {
			current = base + "-rc." + strconv.Itoa(i-1)
		}
	}
	flags := "-s -w"
	for _, v := range []string{"production=1", "packageVersion=" + current, "packageName=DeziroSlides", "packageIdentifier=" + AppID, "packageUpdateKey=" + keyText, "packageUpdateFeed=https://example.invalid/"} {
		flags += " -X github.com/egoist/mygo." + v
	}
	path := filepath.Join(app, exe)
	build := exec.CommandContext(t.Context(), "go", "test", "-c", "-tags", "mygo_nowebview,mygo_noinspector,mygo_updates", "-ldflags", flags, "-o", path, ".")
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, b)
	}
	child := exec.CommandContext(t.Context(), path, "-test.run=^TestDisposableClient$", "-test.v")
	child.Dir = root
	child.Env = append(os.Environ(), "APPIMAGE=", "APPDIR=", "HOME="+root, "USERPROFILE="+root, "APPDATA="+root, "LOCALAPPDATA="+root, "XDG_CONFIG_HOME="+root, "XDG_DATA_HOME="+root, "XDG_STATE_HOME="+root, "XDG_CACHE_HOME="+root, "SLIDES_TEST_UPDATER="+keyText)
	if b, err := child.CombinedOutput(); err != nil || !strings.Contains(string(b), "--- PASS: TestDisposableClient") {
		t.Fatalf("install: %v\n%s", err, b)
	}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	seen := map[string]bool{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if !filepath.IsLocal(h.Name) {
			t.Fatal(h.Name)
		}
		want, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(get(filepath.Join(app, h.Name)), want) {
			t.Fatal("not installed:", h.Name)
		}
		seen[h.Name] = true
	}
	if !seen[exe] || !seen[cli] || !seen[bundledSkill] {
		t.Fatalf("incomplete update for %s", m.Version)
	}
	t.Logf("MyGo installed %s %s -> %s (%d files)", target, current, m.Version, len(seen))
}
