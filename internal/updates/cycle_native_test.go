//go:build mygo_updates && (windows || linux)

package updates

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo"
)

func TestDisposableClient(t *testing.T) {
	k := os.Getenv("SLIDES_TEST_UPDATER")
	if k == "" {
		t.Skip("only run in TestNativeUpdateCycle")
	}
	pub, err := base64.StdEncoding.DecodeString(k)
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	here, err := os.Stat("app")
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.Stat(filepath.Dir(exe))
	if err != nil || !os.SameFile(here, dir) || strings.TrimSuffix(filepath.Base(exe), ".exe") != "DeziroSlides" || os.Getenv("APPIMAGE") != "" {
		t.Fatal("outside disposable installation")
	}
	target := runtime.GOOS + "-" + runtime.GOARCH
	name := "update-" + target + ".json"
	manifest, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := os.ReadFile("payload.update")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/"+name:
			w.Write(manifest)
		case strings.HasSuffix(r.URL.Path, ".update"):
			w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	mygo.Updater.SetSource(&Source{target, pub, srv.Client(), []string{srv.URL}, srv.URL})
	// Only this disposable child opts into the candidate feed.
	mygo.Updater.SetPrereleases(true)
	up, err := mygo.Updater.Check(t.Context())
	if err != nil || up == nil {
		t.Fatalf("check: %v, %v", up, err)
	}
	if err := up.Install(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
}
