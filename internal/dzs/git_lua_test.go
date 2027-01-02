package dzs

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLuaSidecars(t *testing.T) {
	d := sample()
	const src = "-- 描述\r\nlocal fig = dzs.scene('diagram')\r\n"
	b := Object{"id": "figure", "kind": "lua", "source": src, "source_digest": Sum([]byte(src))}
	sc := obj(array(d["scenes"])[0])
	sc["x-authoring"] = []any{b, Object{"kind": "package", "id": "data-only"}}
	p := New(Presentation)
	data := makeZIP(t, p, d)
	a := openZip(t, data)
	dir := t.TempDir()
	path := filepath.Join(dir, "local.deziro.json")
	if err := a.ExportGit(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(dir, "local.files")
	script := filepath.Join(root, GitLua(str(sc["id"]), "figure"))
	info := filepath.Join(root, GitRecord("scenes", str(sc["id"])))
	raw, err := os.ReadFile(script)
	if err != nil || string(raw) != src {
		t.Fatal("text lost", err)
	}
	scene, err := os.ReadFile(info)
	if err != nil || bytes.Contains(scene, []byte("dzs.scene")) {
		t.Fatal("inline script leaked", err)
	}
	load := func() (Object, Package, error) {
		raw, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		o, e := ReadJSON(raw)
		if e != nil {
			t.Fatal(e)
		}
		return ReadGit(path, o)
	}
	doc, q, err := load()
	if err != nil || !reflect.DeepEqual(doc, d) || !bytes.Equal(makeZIP(t, q, doc), data) {
		t.Fatal("roundtrip", err)
	}
	const changed = "error('an edit must not run')"
	if err := os.WriteFile(script, []byte(changed), 0600); err != nil {
		t.Fatal(err)
	}
	if e := q.CheckGitSource(t.Context(), path); !Is(e, "CONFLICT") {
		t.Fatal("sidecar edit missed", e)
	}
	doc, _, err = load()
	if err != nil {
		t.Fatal(err)
	}
	rec := obj(array(obj(array(doc["scenes"])[0])["x-authoring"])[0])
	if rec["pending_digest"] != Sum([]byte(changed)) || rec["source"] != changed || rec["source_digest"] != b["source_digest"] {
		t.Fatal(rec)
	}
	for _, content := range [][]byte{nil, {0xff, 0}, bytes.Repeat([]byte("x"), maxAuthorBytes+1)} {
		if err := os.WriteFile(script, content, 0600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := load(); err == nil {
			t.Fatal("invalid text accepted")
		}
	}
	if err := os.WriteFile(script, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(info, bytes.ReplaceAll(scene, []byte("figure.lua"), []byte("../secret.lua")), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := load(); err == nil {
		t.Fatal("invalid source path accepted")
	}
}
