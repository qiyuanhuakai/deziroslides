package updates

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSignedFallback(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	m := Manifest{Target: "windows-amd64", Version: "0.0.2", Size: 72, SHA256: strings.Repeat("a", 64), URL: "https://example.com/latest.tar.gz", Signature: "archive"}
	m.Proof = base64.StdEncoding.EncodeToString(ed25519.Sign(key, m.Message()))
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/offline/update-windows-amd64.json":
			w.WriteHeader(429)
		case "/modified/update-windows-amd64.json":
			bad := m
			bad.Version = "9.0.0"
			json.NewEncoder(w).Encode(bad)
		case "/valid/update-windows-amd64.json":
			json.NewEncoder(w).Encode(m)
		default:
			t.Error(r.URL)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	s := Source{m.Target, pub, server.Client(), []string{server.URL + "/offline", server.URL + "/modified", server.URL + "/valid"}, ""}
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
	s.bases = s.bases[:2]
	if _, e = s.Manifest(t.Context(), false); e == nil {
		t.Fatal("tampered manifest")
	}
}
