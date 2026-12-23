package dzs

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestGitSources(t *testing.T) {
	d := sample()
	const markup = `<p style="color:#123456;font-size:20px">A &amp; B</p>`
	const spaced = `<span style="font-family: &quot;Microsoft YaHei&quot;; font-size: 20px">编辑</span>`
	for _, v := range array(d["scenes"]) {
		obj(v)["steps"] = []any{Object{"id": "step_01", "ops": []any{Object{"op_id": "p01_001", "set": Object{"content": markup}}}}}
		obj(v)["base"] = Object{"elements": []any{Object{"id": "el2", "content": spaced}}}
	}
	digest := Sum([]byte("test"))
	d["assets"] = []any{Object{"id": "shared", "digest": digest, "data": "dGVzdA=="}, Object{"id": "other", "digest": digest, "data": "dGVzdA=="}}
	p := New(Presentation)
	p.Meta = Object{"optionalFeatures": []any{"lab"}}
	p.Extensions = map[string][]byte{"extensions/lab/raw.bin": {1, 2, 3}}
	a := openZip(t, makeZIP(t, p, d))
	dir := t.TempDir()
	entry := filepath.Join(dir, "demo.deziro.json")
	if e := a.ExportGit(t.Context(), entry); e != nil {
		t.Fatal(e)
	}
	if e := a.ExportGit(t.Context(), entry); !Is(e, "CONFLICT") {
		t.Fatal("overwrote existing source", e)
	}
	load := func(name string) Object {
		b, e := os.ReadFile(name)
		if e != nil {
			t.Fatal(e)
		}
		o, e := ReadJSON(b)
		if e != nil {
			t.Fatal(e)
		}
		return o
	}
	source := load(entry)
	got, q, e := ReadGit(entry, source)
	if e != nil || !reflect.DeepEqual(got, d) || p.ID != q.ID || !reflect.DeepEqual(p.Extensions, q.Extensions) {
		t.Fatal("source drift", e)
	}
	if !bytes.Equal(makeZIP(t, p, d), makeZIP(t, q, got)) {
		t.Fatal("roundtrip")
	}
	// Independent records with the same operation and step IDs stay separate.
	first := filepath.Join(dir, "demo.files", GitStep("s一", "step_01"))
	second := filepath.Join(dir, "demo.files", GitStep("s二", "step_01"))
	before, e := os.ReadFile(second)
	if e != nil {
		t.Fatal(e)
	}
	step := load(first)
	content := obj(obj(obj(array(step["ops"])[0])["set"])["content"])
	tag := obj(array(content["$richText"])[0])
	obj(array(tag["style"])[1])["font-size"] = "30px"
	b, _ := json.Marshal(step)
	if e = os.WriteFile(first, b, 0600); e != nil {
		t.Fatal(e)
	}
	source = load(entry)
	slices.Reverse(array(obj(source["document"])["scenes"]))
	got, _, e = ReadGit(entry, source)
	if e != nil {
		t.Fatal(e)
	}
	serialized, _ := json.Marshal(got)
	if bytes.Count(serialized, []byte("font-size:30px")) != 1 || obj(array(got["scenes"])[0])["id"] != "s二" {
		t.Fatal("wrong scene")
	}
	if after, e := os.ReadFile(second); e != nil || !bytes.Equal(before, after) {
		t.Fatal("cross-scene edit")
	}
	source = load(entry)
	obj(array(obj(source["document"])["slides"])[0])["path"] = "../private.json"
	if _, _, e = ReadGit(entry, source); !Is(e, "UNSAFE_PATH") {
		t.Fatal("escape", e)
	}
	if e = os.Remove(first); e != nil {
		t.Fatal(e)
	}
	if _, _, e = ReadGit(entry, load(entry)); !Is(e, "MISSING_DEPENDENCY") {
		t.Fatal("missing step", e)
	}
	if os.Link(second, first) == nil {
		if _, _, e = ReadGit(entry, load(entry)); !Is(e, "UNSAFE_PATH") {
			t.Fatal("hardlink", e)
		}
	}
}

func TestGitKeysAndRichText(t *testing.T) {
	seen := map[string]bool{}
	for _, id := range []string{"main", "Main", "MAIN", "s01", "a/甲", "../x", "con", "aux.txt", "foo.", "a:b", "🏁"} {
		file := GitStep(id, "step_01")
		if !treeName(file, true) || seen[file] {
			t.Fatal(id, file)
		}
		seen[file] = true
	}
	if GitStep("main", "step_01") != "scenes/main/steps/step_01.json" {
		t.Fatal("unstable path")
	}
	for _, raw := range []string{`<span style="color:red;color:blue;">x</span>`, `<p style="font-family: &quot;X&quot;; color: #ddd">A &amp; B</p>`, `<span style="font-size: 11px">a</span><br>z`} {
		tokens := obj(richTokens(raw))
		s, err := joinRich(array(tokens["$richText"]))
		if err != nil || s != raw {
			t.Fatal(raw, err)
		}
	}
}

func TestGitRollback(t *testing.T) {
	dir := t.TempDir()
	entry := filepath.Join(dir, "demo.deziro.json")
	a := openZip(t, makeZIP(t, New(Presentation), sample()))
	if err := a.ExportGit(t.Context(), entry); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(entry)
	if err != nil {
		t.Fatal(err)
	}
	source, err := ReadJSON(b)
	if err != nil {
		t.Fatal(err)
	}
	_, p, err := ReadGit(entry, source)
	if err != nil {
		t.Fatal(err)
	}
	stamp, err := Baseline(entry)
	if err != nil {
		t.Fatal(err)
	}
	files := filepath.Join(dir, "demo.files")
	// Simulate losing a staged file after preparation. The first write must
	// roll back even though the second rename cannot succeed.
	transaction := Transaction{Path: entry, Expected: &stamp, Commit: func(swap func() (Fingerprint, error)) error {
		staged, _ := filepath.Glob(filepath.Join(dir, ".dzs-save-*", "1.new"))
		if len(staged) != 1 {
			t.Fatal(staged)
		}
		if err := os.Remove(staged[0]); err != nil {
			t.Fatal(err)
		}
		_, err := swap()
		return err
	}}
	name := GitRecord("scenes", "s一")
	before, err := os.ReadFile(filepath.Join(files, name))
	if err != nil {
		t.Fatal(err)
	}
	changes := map[string][]byte{name: []byte("new scene"), "": []byte("new entry")}
	if err = p.git.commit(t.Context(), transaction, files, changes); err == nil {
		t.Fatal("missing staged file")
	}
	if after, err := os.ReadFile(filepath.Join(files, name)); err != nil || !bytes.Equal(before, after) {
		t.Fatal("rollback", err)
	}
	if _, _, err = ReadGit(entry, source); err != nil {
		t.Fatal("partial save", err)
	}
}
