package app

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

var example = []byte{}

func init() {
	var err error
	example, err = os.ReadFile("../../examples/traversal.deziro.json")
	if err != nil {
		panic(err)
	}
}

func legacyExample(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "旧版 演示.DEZIRO.JSON")
	if e := os.WriteFile(src, example, 0600); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if data, e := os.ReadFile(src); e != nil || !bytes.Equal(example, data) {
			t.Error("legacy input changed", e)
		}
	})
	return src, filepath.Join(dir, "旧版 演示-v2.deziro.json")
}

func checkMigration(t *testing.T, dst string) {
	t.Helper()
	data, e := os.ReadFile(dst)
	if e != nil {
		t.Fatal(e)
	}
	var doc O
	if strings.HasSuffix(dst, ".dzs") {
		project, err := store.OpenProject(dst, true)
		if err != nil {
			t.Fatal(err)
		}
		doc = project.Doc
	} else {
		doc, e = store.Parse(data)
	}
	if e != nil || doc["schemaVersion"] != store.PresentationVersion {
		t.Fatal("invalid upgraded file", e)
	}
	compiled, e := store.Compile(doc)
	if e != nil {
		t.Fatal(e)
	}
	source, e := store.Parse(example)
	if e != nil {
		t.Fatal(e)
	}
	expected, e := store.Migrate(source)
	if e != nil || !reflect.DeepEqual(compiled.Doc, expected) {
		t.Fatal("migration changed document content", e)
	}
}

func TestFirstSaveAfterMigrationUsesANewName(t *testing.T) {
	src, _ := legacyExample(t)
	dst := store.SuggestDZS(src)
	h, a := testEditor(t, store.NewPresentation(), 0)
	if e := h.load("open", src); e != nil {
		t.Fatal(e)
	}
	a.Frame()
	if h.doc.Read().Path != "" || h.suggest != dst {
		t.Fatal("editor would overwrite the old copy")
	}
	old := chooseProjectFile
	t.Cleanup(func() { chooseProjectFile = old })
	calls := 0
	chooseProjectFile = func(o mygo.SaveDialogOptions) (string, error) {
		if o.DefaultPath != dst {
			t.Fatal("wrong suggested name")
		}
		calls++
		if calls == 1 {
			return "", nil
		}
		return o.DefaultPath, nil
	}
	for range 3 {
		a.KeyPress(ui.Cmd, ui.KeyS)
		a.Frame()
		if calls == 1 {
			if _, e := os.Stat(dst); !os.IsNotExist(e) || h.doc.Read().Path != "" {
				t.Fatal("cancel wrote a file")
			}
		}
	}
	if calls != 2 || h.doc.Read().Path != dst || h.doc.Read().Dirty {
		t.Fatal("save-as did not adopt the new project", calls)
	}
	checkMigration(t, dst)
}

func TestCLIMigrateAndExportDoNotOverwrite(t *testing.T) {
	src, dst := legacyExample(t)
	if e := exportCLI([]string{"migrate", src, dst}); e != nil {
		t.Fatal(e)
	}
	checkMigration(t, dst)
	html := filepath.Join(filepath.Dir(src), "sample.html")
	if e := os.WriteFile(html, []byte("user document"), 0600); e != nil {
		t.Fatal(e)
	}
	for _, args := range [][]string{{"migrate", src, src}, {"migrate", src, dst}, {"export", src, html}} {
		if e := exportCLI(args); e == nil || !strings.Contains(e.Error(), "OUTPUT_EXISTS") {
			t.Fatal("existing destination not protected", e)
		}
	}
	b, e := os.ReadFile(html)
	if e != nil || string(b) != "user document" {
		t.Fatal("export changed an existing file", e)
	}
	if e := exportCLI([]string{"export", dst, html, "--overwrite"}); e != nil {
		t.Fatal(e)
	}
	if b, e = os.ReadFile(html); e != nil || len(b) < 100000 {
		t.Fatal("explicit overwrite failed", e)
	}
	for _, args := range [][]string{{"migrate", src, dst, "--overwrite"}, {"migrate", src, html}, {"validate", src, "typo"}} {
		if e := exportCLI(args); e == nil {
			t.Fatal("invalid arguments accepted")
		}
	}
}
