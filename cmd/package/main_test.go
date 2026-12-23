package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSignedPayloadContents(t *testing.T) {
	for _, target := range []string{"windows-amd64", "windows-arm64", "linux-amd64", "linux-arm64"} {
		t.Run(target, func(t *testing.T) {
			ext := ""
			if strings.HasPrefix(target, "windows-") {
				ext = ".exe"
			}
			// Use distinguishable fixtures for the two executable entries. All other
			// bytes are the actual resources from the release checkout.
			load := func(name string) ([]byte, error) {
				if strings.HasPrefix(filepath.ToSlash(name), "build/") {
					return []byte(filepath.ToSlash(name)), nil
				}
				return os.ReadFile(filepath.Join("../..", name))
			}
			list, err := load("packaging/skill-files.txt")
			if err != nil {
				t.Fatal(err)
			}
			expected := map[string]string{
				"DeziroSlides" + ext:       "build/" + target + "/DeziroSlides" + ext,
				"bin/dzs" + ext:            "build/" + target + "/bin/dzs" + ext,
				"DeziroSlides-LICENSE.txt": "LICENSE",
				"DeziroSlides-NOTICES.txt": "THIRD_PARTY_NOTICES.txt",
			}
			for _, rel := range strings.Fields(string(list)) {
				expected["bin/resources/"+rel] = rel
			}
			raw, err := makeArchive(target, time.Now(), load)
			if err != nil {
				t.Fatal(err)
			}
			gz, err := gzip.NewReader(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			defer gz.Close()
			r := tar.NewReader(gz)
			for {
				h, err := r.Next()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				src, ok := expected[h.Name]
				if !ok || h.Typeflag != tar.TypeReg {
					t.Fatalf("unexpected archive entry %v", h.Name)
				}
				delete(expected, h.Name)
				executable := strings.HasPrefix(src, "build/")
				if (h.Mode&0111 != 0) != executable {
					t.Fatalf("wrong permissions: %s", h.Name)
				}
				got, err := io.ReadAll(r)
				if err != nil {
					t.Fatal(err)
				}
				want, err := load(src)
				if err != nil || !bytes.Equal(got, want) {
					t.Fatalf("mismatch %s: %v", src, err)
				}
			}
			if len(expected) > 0 {
				t.Fatal("missing", expected)
			}
			for _, missing := range []string{"bin/dzs" + ext, "skills/deziro-assembly-animator/SKILL.md"} {
				_, err = makeArchive(target, time.Now(), func(name string) ([]byte, error) {
					if strings.HasSuffix(filepath.ToSlash(name), missing) {
						return nil, fs.ErrNotExist
					}
					return load(name)
				})
				if err == nil {
					t.Fatalf("packaged without %s", missing)
				}
			}
		})
	}
}
