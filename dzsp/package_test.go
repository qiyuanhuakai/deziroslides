package dzsp_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
)

type files = map[string][]byte

func must(v any) []byte {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	return b
}
func mini(id, version string, dependencies ...dzsp.Dependency) files {
	m := dzsp.Manifest{ID: id, Version: version, Format: "dzsp", FormatVersion: 1, Name: map[string]string{"en": "Example"}, LicenseFile: "LICENSE", Checksums: "checksums.json", Dependencies: dependencies, Exports: []dzsp.Export{{ID: "card", Kind: "component", Path: "card.json", Schema: "schema.json", Portability: "portable", Output: "scene.v1"}}}
	return files{"manifest.json": must(m), "LICENSE": []byte("test fixture"), "schema.json": []byte(`{"type":"object"}`), "card.json": []byte(`{"initial":{"labels":[{"id":"hello","text":"Hi"}]}}`)}
}
func open(t *testing.T, f files) *dzsp.Package {
	t.Helper()
	b, err := dzsp.Pack(t.Context(), f)
	if err != nil {
		t.Fatal(err)
	}
	p, err := dzsp.Open(bytes.NewReader(b), int64(len(b)), dzsp.DataOnly())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	return p
}

type failWhenCalled struct{ t *testing.T }

func (f failWhenCalled) Execute(context.Context, dzsp.Grant, []byte, core.Object) (any, error) {
	f.t.Fatal("executed during discovery or without authority")
	return nil, nil
}

func TestDataOnlyAndFreeze(t *testing.T) {
	ctx := t.Context()
	source := os.DirFS("../examples/extensions/leaf")
	raw, err := dzsp.PackFS(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	raw2, err := dzsp.PackFS(ctx, source)
	if err != nil || !bytes.Equal(raw2, raw) {
		t.Fatal("non-deterministic pack", err)
	}
	p, err := dzsp.Open(bytes.NewReader(raw), int64(len(raw)), dzsp.DataOnly())
	if err != nil {
		t.Fatal(err)
	}
	p2, err := dzsp.OpenFS(source, dzsp.DataOnly())
	if err != nil || p2.Identity() != p.Identity() {
		t.Fatal("identity", err)
	}
	p2.Close()
	clear(raw)
	f, err := p.Read("schemas/list.json")
	if err != nil {
		t.Fatal(err)
	}
	clear(f)
	e := core.New()
	defer e.Close()
	m, err := dzsp.Mount(ctx, e, p, dzsp.Options{Executor: failWhenCalled{t}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.GrantFor("leaf-reveal", "try", nil); contract.Code(err) != "execution_disabled" {
		t.Fatal(err)
	}
	if _, err := e.Build(ctx, "leaf-reveal", nil); contract.Code(err) != "execution_disabled" {
		t.Fatal(err)
	}
	p.Close()
	if _, err := p.Manifest(); contract.Code(err) != "closed" {
		t.Fatal(err)
	}
	scene, err := e.Build(ctx, "org.deziro.leaves/list", core.Object{"leaves": []any{core.Object{"id": "a", "label": "Test A"}, core.Object{"id": "b", "label": "Test B"}}})
	if err != nil {
		t.Fatal(err)
	}
	m.Close()
	if len(e.List()) != 0 {
		t.Fatal("retained")
	}
	v, err := scene.Bake(ctx, core.Portable)
	if err != nil {
		t.Fatal(err)
	}
	scene.Close()
	if err = m.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	fresh, err := core.Open(ctx, v)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	frame, _ := fresh.Step(1)
	a, _ := frame.Pose("leaf/a")
	b, _ := frame.Pose("leaf/b")
	if !a.Visible || a.Text != "Test A" || b.Y != 36 || b.Visible {
		t.Fatal(a, b)
	}
}

func TestDiscoveryNeverRunsModules(t *testing.T) {
	f := mini("org.test.leaf", "1.0.0")
	var m dzsp.Manifest
	json.Unmarshal(f["manifest.json"], &m)
	m.Exports = append(m.Exports, dzsp.Export{ID: "error", Kind: "generator", Path: "error.lua", Schema: "schema.json", Entry: "generate", Output: "scene.v1", Portability: "portable", Requires: dzsp.Requirement{Capabilities: []string{dzsp.GeneratorAPI}}})
	f["manifest.json"] = must(m)
	f["error.lua"] = []byte(`error("unexpected top-level execution")`)
	b, err := dzsp.Pack(t.Context(), f)
	if err != nil {
		t.Fatal(err)
	}
	p, err := dzsp.Open(bytes.NewReader(b), int64(len(b)), dzsp.AllowExtensions())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	g, err := p.GrantFor("error", "demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	e := core.New()
	defer e.Close()
	mount, err := dzsp.Mount(t.Context(), e, p, dzsp.Options{Scope: "demo", Executor: failWhenCalled{t}, Grants: []dzsp.Grant{g}})
	if err != nil {
		t.Fatal(err)
	}
	defer mount.Close()
	if len(e.List()) != 2 {
		t.Fatal(e.List())
	}
	if d, err := e.Describe("error"); err != nil || d.Unavailable != nil {
		t.Fatal(d, err)
	}
	s, err := e.Build(t.Context(), "card", nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
}

func TestDependencySelectionAndRollback(t *testing.T) {
	ctx := t.Context()
	dep := func(id, r string) dzsp.Dependency { return dzsp.Dependency{ID: "org.test." + id, Range: r} }
	pkg := func(id, version string, deps ...dzsp.Dependency) *dzsp.Package {
		return open(t, mini("org.test."+id, version, deps...))
	}
	a := pkg("a", "1.0.0", dep("b", "[1.0.0,3.0.0)"), dep("c", "1.0.0"))
	b1 := pkg("b", "1.0.0", dep("d", "1.1.0"))
	b2 := pkg("b", "2.0.0", dep("d", "2.0.0"))
	b3 := pkg("b", "2.1.0-beta.1")
	c := pkg("c", "1.0.0", dep("d", "[1.0.0,2.0.0)"))
	d := pkg("d", "1.1.0")
	d2 := pkg("d", "2.0.0")
	opts := dzsp.Options{Dependencies: []*dzsp.Package{b2, b1, c, d, d2, b3}}
	lock, err := dzsp.Resolve(ctx, a, opts)
	if err != nil || !slices.Equal(lock, []core.Identity{b1.Identity(), c.Identity(), d.Identity()}) {
		t.Fatal(lock, err)
	}
	e := core.New()
	defer e.Close()
	mount, err := dzsp.Mount(ctx, e, a, opts)
	if err != nil {
		t.Fatal(err)
	}
	defer mount.Close()
	opts.Locked = lock
	if _, err = dzsp.Resolve(ctx, a, opts); err != nil {
		t.Fatal(err)
	}
	lock[0].SHA256 = contract.Digest(nil)
	if _, err = dzsp.Mount(ctx, e, a, opts); contract.Code(err) != "missing_dependency" {
		t.Fatal(err)
	}
	bad := pkg("x", "1.0.0", dep("y", "1.0.0"))
	cycle := pkg("y", "1.0.0", dep("x", "1.0.0"))
	if _, err = dzsp.Mount(ctx, e, bad, dzsp.Options{Dependencies: []*dzsp.Package{cycle}}); contract.Code(err) != "missing_dependency" || len(contract.Explain(err).Chain) < 2 {
		t.Fatal(err)
	}
	patched := mini("org.test.a", "1.0.0")
	patched["LICENSE"] = []byte("different")
	if _, err = dzsp.Mount(ctx, e, open(t, patched), dzsp.Options{}); contract.Code(err) != "export_conflict" {
		t.Fatal(err)
	}
	if len(e.List()) != 1 || e.List()[0].Package != a.Identity() {
		t.Fatal("non-atomic mount")
	}
}

func TestMissingCapabilities(t *testing.T) {
	f := mini("org.test.card", "1.0.0")
	var m dzsp.Manifest
	json.Unmarshal(f["manifest.json"], &m)
	m.Exports[0].Requires.Capabilities = []string{"other.v3"}
	f["manifest.json"] = must(m)
	e := core.New()
	defer e.Close()
	handle, err := dzsp.Mount(t.Context(), e, open(t, f), dzsp.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Build(t.Context(), "card", nil); contract.Code(err) != "unsupported_capability" {
		t.Fatal(err)
	}
	handle.Close()
	m.Requires = m.Exports[0].Requires
	f["manifest.json"] = must(m)
	if _, err = dzsp.Mount(t.Context(), e, open(t, f), dzsp.Options{}); contract.Code(err) != "unsupported_capability" || len(e.List()) != 0 {
		t.Fatal(err)
	}
}

func TestRejectInvalid(t *testing.T) {
	for _, s := range []string{"../bad", "AUX.lua", "Folder\\name", "C:/tmp.json", "LICENSE.txt", "Manifest.json", "inject.js", "install.cmd", "assets/tool.wasm", "nested/unused.json"} {
		f := mini("org.test.bad", "1.0.0")
		f[s] = []byte("x")
		if _, err := dzsp.Pack(t.Context(), f); err == nil {
			t.Error(s)
		}
	}
	for _, raw := range []string{`{"initial":{},"events":[{"kind":"unknown","id":"x","target":{"entity":"x"}}]}`, `{"format":"rules.v1","result":{"initial":{"labels":[{"$each":"input.absent","as":"a","template":[]}]}}}`, `{"format":"rules.v1","result":{"initial":{"a":{"$op":"exec","args":["never"]}}}}`, `{"initial":{},"initial":{}}`, `{"handlers":[{}]}`} {
		f := mini("org.test.bad", "1.0.0")
		f["card.json"] = []byte(raw)
		if _, err := dzsp.Pack(t.Context(), f); err == nil {
			t.Fatal(raw)
		}
	}
	if _, err := dzsp.OpenFS(fstest.MapFS{"LICENSE": &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("no")}}, dzsp.DataOnly()); err == nil {
		t.Fatal("link")
	}
	f := mini("org.test.bad", "1.0.0")
	f["checksums.json"] = []byte(`{}`)
	if _, err := dzsp.Pack(t.Context(), f); err == nil {
		t.Fatal("unverified payload")
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for range 2 {
		h, _ := w.Create("manifest.json")
		h.Write([]byte("x"))
	}
	w.Close()
	if _, err := dzsp.Open(bytes.NewReader(buf.Bytes()), int64(buf.Len()), dzsp.DataOnly()); err == nil {
		t.Fatal("duplicate name")
	}
}
func FuzzPackage(f *testing.F) {
	b, _ := dzsp.Pack(context.Background(), mini("org.test.minimal", "1.0.0"))
	f.Add(b)
	f.Add([]byte(strings.Repeat("PK", 32)))
	f.Fuzz(func(t *testing.T, v []byte) {
		if len(v) > 1<<20 {
			return
		}
		if p, err := dzsp.Open(bytes.NewReader(v), int64(len(v)), dzsp.DataOnly()); err == nil {
			p.Manifest()
			p.Close()
		}
	})
}
