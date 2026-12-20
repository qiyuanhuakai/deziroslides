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
		log.Fatal("expected stable version")
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv("SLIDES_UPDATE_KEY")))
	must(err)
	if len(key) != ed25519.PrivateKeySize || !bytes.Equal(key[32:], updates.PublicKey()) {
		log.Fatal("release key does not match public key")
	}
	must(os.MkdirAll("dist", 0755))
	now := time.Now().UTC().Truncate(time.Second)
	for _, target := range os.Args[2:] {
		windows := strings.HasPrefix(target, "windows-")
		file := "DeziroSlides"
		if windows {
			file += ".exe"
		}
		raw := read(filepath.Join("build", target, file))
		files := []struct {
			path string
			mode int64
			b    []byte
		}{{file, 0755, raw}, {"DeziroSlides-LICENSE.txt", 0644, read("LICENSE")}, {"DeziroSlides-NOTICES.txt", 0644, read("THIRD_PARTY_NOTICES.txt")}}
		// MyGo consumes a gzip-compressed tar stream, including on v0.0.1.
		// Never include setup programs or uninstallers in its managed files.
		var archive bytes.Buffer
		gz := gzip.NewWriter(&archive)
		t := tar.NewWriter(gz)
		for _, entry := range files {
			must(t.WriteHeader(&tar.Header{Name: entry.path, Mode: entry.mode, Size: int64(len(entry.b)), ModTime: now}))
			_, err = t.Write(entry.b)
			must(err)
		}
		must(t.Close())
		must(gz.Close())
		archiveName := payload(ver, target)
		save(archiveName, archive.Bytes())
		digest := sha256.Sum256(archive.Bytes())
		sign := func(b []byte) string { return base64.StdEncoding.EncodeToString(ed25519.Sign(key, b)) }
		m := updates.Manifest{Target: target, Version: ver, Date: now.Format(time.RFC3339), Notes: "DeziroSlides v" + ver, URL: updates.Releases + "/download/v" + ver + "/" + archiveName, Size: int64(archive.Len()), SHA256: fmt.Sprintf("%x", digest), Signature: sign(digest[:])}
		m.Proof = sign(m.Message())
		must(m.Verify(target, updates.PublicKey()))
		data, e := json.MarshalIndent(m, "", "  ")
		must(e)
		save("update-"+target+".json", append(data, '\n'))
	}
}

func payload(version, target string) string {
	return "DeziroSlides-" + version + "-" + target + ".update"
}
