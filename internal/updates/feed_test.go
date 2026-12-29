package updates

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestSignedFallback(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	m := Manifest{Target: "windows-amd64", Version: "0.3.7", Size: 72, URL: "https://example.com/latest.update"}
	m.Sign(key, sha256.Sum256([]byte("test archive")))
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/offline/update-windows-amd64.json":
			w.WriteHeader(429)
		case "/modified/update-windows-amd64.json":
			bad := m
			bad.Version = "9.0.0"
			json.NewEncoder(w).Encode(bad)
		case "/stripped/update-windows-amd64.json":
			bad := m
			bad.Signature2 = ""
			json.NewEncoder(w).Encode(bad)
		case "/valid/update-windows-amd64.json":
			json.NewEncoder(w).Encode(m)
		default:
			t.Error(r.URL)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	s := Source{target: m.Target, key: pub, client: server.Client(), bases: []string{server.URL + "/offline", server.URL + "/modified", server.URL + "/stripped", server.URL + "/valid"}}
	r, e := s.Manifest(context.Background(), false)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	b, _ := io.ReadAll(r)
	var got Manifest
	if e = json.Unmarshal(b, &got); e != nil || got != m {
		t.Fatal(got, e)
	}
	if m.Verify("linux-amd64", pub) == nil {
		t.Fatal("cross-platform update")
	}
	if _, e := s.Open(t.Context(), "http://example.org/"); e == nil {
		t.Fatal("plaintext update")
	}
	s.bases = s.bases[:3]
	if _, e = s.Manifest(t.Context(), false); e == nil {
		t.Fatal("tampered manifest")
	}
}

func TestCandidateChannel(t *testing.T) {
	for _, v := range []string{"0.5.0", "0.5.0-rc.1", "12.15.0-rc.9999"} {
		if !ValidVersion(v) {
			t.Errorf("valid version rejected: %s", v)
		}
	}
	for _, v := range []string{"0.5.0-rc", "0.5.0-rc.0", "0.5.0-rc.01", "0.5.0-rc.10000", "0.5.0-rc.1+build", "0.5.0-alpha", "00.5.0"} {
		if ValidVersion(v) {
			t.Errorf("invalid version: %s", v)
		}
	}
	pub, key, _ := ed25519.GenerateKey(nil)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ver := "0.4.22"
		if strings.HasPrefix(r.URL.Path, "/rc/") {
			ver = "0.5.0-rc.1"
		}
		m := Manifest{Target: "linux-amd64", Version: ver, Size: 72, URL: "https://example.com/update"}
		m.Sign(key, sha256.Sum256([]byte(ver)))
		json.NewEncoder(w).Encode(m)
	}))
	defer server.Close()
	s := Source{target: "linux-amd64", key: pub, client: server.Client(), bases: []string{server.URL + "/rc", server.URL + "/stable"}, preview: []string{server.URL + "/rc"}}
	for allow, want := range map[bool]string{false: "0.4.22", true: "0.5.0-rc.1"} {
		reader, err := s.Manifest(t.Context(), allow)
		if err != nil {
			t.Fatal(err)
		}
		var m Manifest
		err = json.NewDecoder(reader).Decode(&m)
		reader.Close()
		if err != nil || m.Version != want {
			t.Fatal(allow, err, m.Version)
		}
	}
}

func TestBoundArchiveSignature(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := Manifest{Target: "windows-amd64", Version: "0.3.7", Size: 3, URL: "https://example.com/x.update"}
	digest := sha256.Sum256([]byte("abc"))
	m.Sign(key, digest)
	if err := m.Verify(m.Target, pub); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(m.Message()), "signature2") {
		t.Fatal("legacy client discards signature2 before verifying proof")
	}
	// Re-sign the metadata so each case tests the independent file checks.
	for name, change := range map[string]func(*Manifest){
		"stripped":      func(b *Manifest) { b.Signature2 = "" },
		"future":        func(b *Manifest) { b.Version = "1.0.0"; b.Signature2 = "" },
		"target":        func(b *Manifest) { b.Target = "linux-arm64" },
		"version":       func(b *Manifest) { b.Version = "0.4.0" },
		"v1 as v2":      func(b *Manifest) { b.Signature2 = b.Signature },
		"v2 as v1":      func(b *Manifest) { b.Signature = b.Signature2 },
		"invalid hash":  func(b *Manifest) { b.SHA256 = strings.Repeat("q", 64) },
		"other archive": func(b *Manifest) { b.Sign(key, sha256.Sum256([]byte("def"))); b.Signature2 = m.Signature2 },
		"bad legacy":    func(b *Manifest) { b.Version = "0.3.6"; b.Signature2 = "bad" },
	} {
		t.Run(name, func(t *testing.T) {
			b := m
			change(&b)
			b.Proof = base64.StdEncoding.EncodeToString(ed25519.Sign(key, b.Message()))
			if b.Verify(b.Target, pub) == nil {
				t.Fatal("accepted invalid signature")
			}
		})
	}
	for _, v := range []string{"0.0.1", "0.1.1", "0.2.8", "0.3.6"} {
		b := m
		b.Version = v
		b.Signature2 = ""
		b.Proof = base64.StdEncoding.EncodeToString(ed25519.Sign(key, b.Message()))
		if e := b.Verify(b.Target, pub); e != nil {
			t.Fatal(v, e)
		}
	}
}

func TestAppIDMatchesPackagedBinary(t *testing.T) {
	b, e := os.ReadFile("../../scripts/build.mjs")
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(b), `packageIdentifier: "`+AppID+`"`) {
		t.Fatal("signer and packaged updater app IDs differ")
	}
}
