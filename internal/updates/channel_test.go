package updates

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSavedUpdateChannel(t *testing.T) {
	for _, tc := range []struct{ saved, build, want string }{
		{"", "0.4.22", Stable}, {"", "0.5.0-rc.2", Preview}, {"", "v0.5.0-rc.3", Preview},
		{"", "0.5.0-beta.3", Stable}, {"garbage", "0.5.0-rc.4", Stable},
		{Stable, "0.5.0-rc.3", Stable}, {Preview, "0.5.0", Preview},
	} {
		if got := Channel(tc.saved, tc.build); got != tc.want {
			t.Errorf("Channel(%q,%q) = %q, want %q", tc.saved, tc.build, got, tc.want)
		}
	}
}

func TestChannelLocations(t *testing.T) {
	t.Setenv("DEZIROSLIDES_UPDATE_BASE", "https://example.org/slides/")
	s := New()
	if s.bases[0] != "https://example.org/slides" || s.preview[0] != s.bases[0]+"/preview" || len(s.preview) != 3 {
		t.Fatal(s.bases, s.preview)
	}
	for _, base := range s.preview {
		if !strings.HasSuffix(base, "/preview") || !slices.Contains(s.bases, strings.TrimSuffix(base, "/preview")) || strings.Contains(base, "api.github.com") {
			t.Fatal(base)
		}
	}
	t.Setenv("DEZIROSLIDES_UPDATE_BASE", "http://example.org")
	if src := New(); src.mirror != "" || len(src.preview) != 2 || len(src.bases) != 3 {
		t.Fatal(src)
	}
}

func TestPreviewChoosesNewestVerifiedRelease(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	const target = "linux-amd64"
	var previewHits atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/update-"+target+".json") {
			http.NotFound(w, r)
			return
		}
		ver := strings.Split(r.URL.Path, "/")[1]
		if strings.HasPrefix(ver, "p-") {
			previewHits.Add(1)
			ver = strings.TrimPrefix(ver, "p-")
		}
		m := Manifest{Target: target, Version: ver, Size: 11, URL: "https://example.org/app.update"}
		switch ver {
		case "down":
			http.Error(w, "offline", 503)
			return
		case "wrong":
			m.Version, m.Target = "1.0.0-rc.1", "linux-arm64"
		case "invalid", "stripped":
			m.Version = "9.0.0-rc.7"
		}
		m.Sign(key, sha256.Sum256([]byte(ver)))
		switch ver {
		case "invalid":
			m.Version = "9.0.0-rc.8"
		case "stripped":
			m.Signature2 = ""
		}
		json.NewEncoder(w).Encode(m)
	}))
	defer server.Close()
	for _, tc := range []struct{ stable, a, b, want string }{
		{"0.4.22", "0.5.0-rc.2", "0.5.0-rc.10", "0.5.0-rc.10"},
		{"0.5.0", "0.5.0-rc.10", "0.5.0-rc.2", "0.5.0"},
		{"0.5.0", "0.5.1-rc.1", "0.5.0-rc.99", "0.5.1-rc.1"},
		{"0.5.0", "invalid", "wrong", "0.5.0"},
		{"0.4.22", "stripped", "0.5.0-rc.3", "0.5.0-rc.3"},
		{"down", "0.5.0-rc.3", "down", "0.5.0-rc.3"},
		{"0.5.0", "down", "down", "0.5.0"},
		{"down", "invalid", "stripped", ""},
		{"down", "0.5.0", "wrong", ""},
	} {
		s := Source{target: target, key: pub, client: server.Client(), bases: []string{server.URL + "/" + tc.stable}, preview: []string{server.URL + "/p-" + tc.a, server.URL + "/p-" + tc.b}}
		if tc.stable == "0.5.0" && tc.a == "down" && tc.b == "down" {
			s.RunningVersion = "0.5.0-rc.3" // newer final release remains useful
			if r, err := s.Manifest(t.Context(), true); err != nil {
				t.Fatal(err)
			} else {
				r.Close()
			}
			s.RunningVersion = "0.6.0-rc.1"
			if _, err := s.Manifest(t.Context(), true); !errors.Is(err, ErrPreviewUnavailable) {
				t.Fatal("misleading latest status", err)
			}
			s.RunningVersion = ""
		}
		for _, allow := range []bool{false, true} {
			previewHits.Store(0)
			r, err := s.Manifest(t.Context(), allow)
			want := tc.want
			if !allow {
				if previewHits.Load() != 0 {
					t.Fatal("stable client contacted preview path")
				}
				want = tc.stable
				if want == "down" {
					want = ""
				}
			}
			if want == "" {
				if err == nil {
					r.Close()
					t.Fatalf("accepted invalid source %+v", tc)
				}
				continue
			}
			if err != nil {
				t.Fatal(tc, err)
			}
			var m Manifest
			err = json.NewDecoder(r).Decode(&m)
			r.Close()
			if err != nil || m.Version != want || m.Verify(target, pub) != nil {
				t.Fatalf("%+v preview=%v got %s %v", tc, allow, m.Version, err)
			}
		}
	}
}

func TestMirrorPreviewArchivesAndCancellation(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/preview/DeziroSlides-0.5.0-rc.3-linux-amd64.update":
			io.WriteString(w, "preview archive")
		case "/DeziroSlides-0.5.0-linux-amd64.update":
			io.WriteString(w, "stable archive")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s := Source{target: "linux-amd64", client: srv.Client(), mirror: srv.URL, bases: []string{srv.URL}, preview: []string{srv.URL + "/preview"}}
	for ver, want := range map[string]string{"0.5.0-rc.3": "preview archive", "0.5.0": "stable archive"} {
		r, err := s.Open(t.Context(), srv.URL+"/release/DeziroSlides-"+ver+"-linux-amd64.update")
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil || string(data) != want {
			t.Fatal(ver, string(data), err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Manifest(ctx, true); err == nil {
		t.Fatal("ignored cancellation")
	}
}
