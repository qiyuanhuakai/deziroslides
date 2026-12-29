package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestSizePolicy(t *testing.T) {
	for raw, want := range map[string]float64{"": 0, "16": 16, "16px": 16, "12pt": 16, "13.5 PT": 18} {
		if size, err := minSize(raw); err != nil || size != want {
			t.Fatal(raw, size, err)
		}
	}
	for _, bad := range []string{"0", "-1", "NaN", "+Inf", "8pxpt", "abc", "15em"} {
		if _, err := minSize(bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestCommandStream(t *testing.T) {
	cmd := `{"type":"update_slide","slide_id":"start","patch":{"title":"Changed"}}`
	for _, raw := range []string{cmd + "\n" + cmd, "[" + cmd + "," + cmd + "]", `{"commands":[` + cmd + "," + cmd + "]}"} {
		if list, err := readBatch(strings.NewReader(raw)); err != nil || len(list) != 2 {
			t.Fatal(raw, err)
		}
	}
	for _, invalid := range []string{"", "null", "[]", "[1]", "[{}]", "[" + cmd + "]\n" + cmd, cmd + "\n{", cmd + "\n[]", `{"commands":[], "extra":false}`} {
		if _, err := readBatch(strings.NewReader(invalid)); err == nil {
			t.Fatal(invalid)
		}
	}
}

func TestApplyWithoutBrowser(t *testing.T) {
	t.Setenv("DZS_BROWSER", filepath.Join(t.TempDir(), "not-installed"))
	src := "../../examples/dzs/geometry.dzs"
	dir := t.TempDir()
	batch := filepath.Join(dir, "batch.json")
	dest := filepath.Join(dir, "copy.dzs")
	if err := os.WriteFile(batch, []byte(`[{"type":"update_slide","slide_id":"start","patch":{"title":"New title"}}]`), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) error {
		return filesCLI(append([]string{"apply", src, "--commands", batch}, args...), false)
	}
	if err := run(dest, "--dry-run"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("dry run wrote output")
	}
	if err := run(dest); err != nil {
		t.Fatal(err)
	}
	p, err := store.OpenProject(dest, true)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Origin.Container.Archive.Close()
	if store.Find(p.Doc, "slides", "start")["title"] != "New title" {
		t.Fatal("missing edit")
	}
	for _, protected := range []string{src, dest, batch} {
		if err := run(protected); err == nil {
			t.Fatal("replaced", protected)
		}
	}
	if err := checkLayout(context.Background(), p.Plan, fileFlags{"pages": "1"}, O{}); err == nil {
		t.Fatal("selector ignored")
	}
}
