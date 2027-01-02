// Command package signs manifests and in-app update payloads. Only the
// release job has the private key. Verification needs the repository key only.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/updates"
)

func must(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
func read(name string) []byte    { b, e := os.ReadFile(name); must(e); return b }
func save(path string, b []byte) { must(os.WriteFile(filepath.Join("dist", path), b, 0644)) }
func main() {
	if len(os.Args) < 3 {
		log.Fatal("package <version> <target> ... | package verify <manifest> <archive>")
	}
	if len(os.Args) == 4 && os.Args[1] == "verify-catalog" {
		must(verifyCatalog(os.Args[2], os.Args[3], updates.PublicKey()))
		return
	}
	if os.Args[1] == "verify" {
		if len(os.Args) != 4 {
			log.Fatal("package verify <manifest> <archive>")
		}
		var m updates.Manifest
		must(json.Unmarshal(read(os.Args[2]), &m))
		target := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(os.Args[2]), "update-"), ".json")
		must(m.Verify(target, updates.PublicKey()))
		name := filepath.Base(os.Args[3])
		// v0.0.1 is still independently verifiable with its original filename.
		legacy := m.Version == "0.0.1" && name == "DeziroSlides-0.0.1-"+target+".tar.gz"
		if (!legacy && name != payload(m.Version, target)) || m.URL != updates.Releases+"/download/v"+m.Version+"/"+name {
			log.Fatal("archive name or URL mismatch")
		}
		raw := read(os.Args[3])
		digest := sha256.Sum256(raw)
		sig, err := base64.StdEncoding.DecodeString(m.Signature)
		must(err)
		if !ed25519.Verify(updates.PublicKey(), digest[:], sig) || int64(len(raw)) != m.Size || fmt.Sprintf("%x", digest) != m.SHA256 {
			log.Fatal("invalid archive")
		}
		fmt.Println(m.Target, m.Version, "verified")
		return
	}
	ver := os.Args[1]
	if !updates.ValidVersion(ver) {
		log.Fatal("expected a release or release candidate version")
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv("SLIDES_UPDATE_KEY")))
	must(err)
	if len(key) != ed25519.PrivateKeySize || !bytes.Equal(key[32:], updates.PublicKey()) {
		log.Fatal("release key does not match public key")
	}
	must(os.MkdirAll("dist", 0755))
	now := time.Now().UTC().Truncate(time.Second)
	catalog, err := signCatalog(ver, "dist", key, now)
	must(err)
	save("packages.json", catalog)
	for _, target := range os.Args[2:] {
		archive, err := makeArchive(target, now, os.ReadFile)
		must(err)
		archiveName := payload(ver, target)
		save(archiveName, archive)
		digest := sha256.Sum256(archive)
		m := updates.Manifest{Target: target, Version: ver, Date: now.Format(time.RFC3339), Notes: "DeziroSlides v" + ver, URL: updates.Releases + "/download/v" + ver + "/" + archiveName, Size: int64(len(archive))}
		m.Sign(key, digest)
		must(m.Verify(target, updates.PublicKey()))
		data, e := json.MarshalIndent(m, "", "  ")
		must(e)
		save("update-"+target+".json", append(data, '\n'))
	}
}

func payload(version, target string) string {
	return "DeziroSlides-" + version + "-" + target + ".update"
}

// makeArchive is shared by all four targets. MyGo swaps and rolls back
// top-level entries, so the console and its data travel together in bin.
// Never include the installer, uninstaller, PATH settings or user files.
func makeArchive(target string, now time.Time, load func(string) ([]byte, error)) ([]byte, error) {
	ext := ""
	switch target {
	case "windows-amd64", "windows-arm64":
		ext = ".exe"
	case "linux-amd64", "linux-arm64":
	default:
		return nil, fmt.Errorf("unsupported update target %q", target)
	}
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	t := tar.NewWriter(gz)
	add := func(name, src string, mode int64) error {
		b, err := load(src)
		if err != nil {
			return err
		}
		if len(b) == 0 {
			return fmt.Errorf("empty update file %s", src)
		}
		if err := t.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(b)), ModTime: now}); err != nil {
			return err
		}
		_, err = t.Write(b)
		return err
	}
	for _, name := range []string{"DeziroSlides" + ext, "bin/dzs" + ext} {
		if err := add(name, filepath.Join("build", target, name), 0755); err != nil {
			return nil, err
		}
	}
	files, err := load("packaging/skill-files.txt")
	if err != nil {
		return nil, err
	}
	if !strings.Contains(string(files), "skills/deziro-assembly-animator/SKILL.md") {
		return nil, fmt.Errorf("missing bundled skill")
	}
	for _, name := range strings.Fields(string(files)) {
		if !filepath.IsLocal(name) || filepath.ToSlash(filepath.Clean(name)) != name {
			return nil, fmt.Errorf("invalid skill file %q", name)
		}
		if err := add("bin/resources/"+name, name, 0644); err != nil {
			return nil, err
		}
	}
	if err := add("DeziroSlides-LICENSE.txt", "LICENSE", 0644); err != nil {
		return nil, err
	}
	if err := add("DeziroSlides-NOTICES.txt", "THIRD_PARTY_NOTICES.txt", 0644); err != nil {
		return nil, err
	}
	if err := t.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return archive.Bytes(), nil
}
