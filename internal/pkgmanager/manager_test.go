package pkgmanager

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func fixture(t *testing.T, edit func(*dzsp.Manifest)) []byte {
	t.Helper()
	f := os.DirFS("../../examples/extensions/leaf")
	b, err := dzsp.PackFS(t.Context(), f)
	if err != nil {
		t.Fatal(err)
	}
	if edit == nil {
		return b
	}
	p, err := dzsp.Open(bytes.NewReader(b), int64(len(b)), dzsp.DataOnly())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	m, err := p.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := p.Read("checksums.json")
	sums := map[string]string{}
	if err = json.Unmarshal(raw, &sums); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for k := range sums {
		files[k], _ = p.Read(k)
	}
	edit(&m)
	files[dzsp.ManifestFile], _ = json.Marshal(m)
	b, err = dzsp.Pack(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func manager(t *testing.T) Manager {
	return Manager{Dir: filepath.Join(t.TempDir(), "packages"), Capabilities: append(core.Capabilities(), dzsp.GeneratorAPI)}
}

const leaf = "org.deziro.leaves"

func TestInstallFreezeAndRemove(t *testing.T) {
	m := manager(t)
	ctx := t.Context()
	if idx, err := m.List(); err != nil || len(idx.Packages) != 0 {
		t.Fatal(err)
	}
	if _, err := os.Stat(m.Dir); !os.IsNotExist(err) {
		t.Fatal("query wrote data")
	}
	data := fixture(t, nil)
	if _, err := m.Install(ctx, data[:len(data)-1]); err == nil {
		t.Fatal("damaged package")
	}
	if _, err := os.Stat(m.Dir); !os.IsNotExist(err) {
		t.Fatal("invalid archive wrote data")
	}
	r, err := m.Install(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = m.Install(ctx, data); err != nil {
		t.Fatal(err)
	}
	if idx, err := m.List(); err != nil || len(idx.Packages) != 1 {
		t.Fatal(err)
	}
	if hits, err := m.Search(ctx, Filter{Query: "分组", Input: "leaves", Kind: "generator"}); err != nil || len(hits) != 1 || hits[0].State != "authorization_required" {
		t.Fatal(hits, err)
	}
	if d, err := m.Inspect(ctx, leaf+"/list", true); err != nil || d.Guide == "" {
		t.Fatal(err)
	}
	s, err := m.Open(ctx, leaf, nil, dzsp.DataOnly())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := core.New()
	defer e.Close()
	h, err := s.Mount(ctx, e, nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	changed := fixture(t, func(m *dzsp.Manifest) { m.Name["zh"] = "Changed" })
	if _, err = m.Install(ctx, changed); contract.Code(err) != "export_conflict" {
		t.Fatal(err)
	}
	v2 := fixture(t, func(m *dzsp.Manifest) { m.Version = "2.0.0" })
	if _, err = m.Install(ctx, v2); err != nil {
		t.Fatal(err)
	}
	if hits, err := m.Search(ctx, Filter{}); err != nil || len(hits) != 2 || hits[0].Package.Version != "2.0.0" {
		t.Fatal(hits, err)
	}
	if _, err = m.Remove(ctx, leaf); err != nil {
		t.Fatal(err)
	}
	if _, err = m.Remove(ctx, leaf+"@1.0.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(m.blob(r.Package)); !os.IsNotExist(err) {
		t.Fatal("retained file")
	}
	if hit, err := m.Search(ctx, Filter{}); err != nil || len(hit) != 0 {
		t.Fatal(hit, err)
	}
	scene, err := e.Build(ctx, "list", core.Object{"leaves": []any{core.Object{"id": "A", "label": "before"}}})
	if err != nil {
		t.Fatal(err)
	}
	defer scene.Close()
	doc, err := scene.Bake(ctx, core.Portable)
	if err != nil || doc.Source.Package != r.Package {
		t.Fatal(err)
	}
	if _, err := m.OpenLocked(ctx, *doc.Source, dzsp.DataOnly()); contract.Code(err) != "missing_dependency" {
		t.Fatal(err)
	}
}
func TestInstallRollbackAndLock(t *testing.T) {
	m := manager(t)
	ctx := t.Context()
	child := fixture(t, func(m *dzsp.Manifest) {
		m.ID = "org.sample.child"
		m.Dependencies = []dzsp.Dependency{{ID: leaf, Range: "[1.0.0,2.0.0)"}}
	})
	if _, err := m.Install(ctx, child); contract.Code(err) != "missing_dependency" {
		t.Fatal(err)
	}
	lock, err := m.writer()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Install(ctx, fixture(t, nil)); contract.Code(err) != "conflict" {
		t.Fatal(err)
	}
	lock.Close()
	dep, err := m.Install(ctx, fixture(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = m.Install(ctx, child); err != nil {
		t.Fatal(err)
	}
	prev, err := m.List()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = m.Remove(ctx, leaf); contract.Code(err) != "dependency_in_use" {
		t.Fatal(err)
	}
	s, err := m.Open(ctx, "org.sample.child", nil, dzsp.DataOnly())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.Options.Locked, []core.Identity{dep.Package}) {
		t.Fatal(s.Options.Locked)
	}
	s.Close()
	c, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = m.Remove(c, "org.sample.child"); err == nil {
		t.Fatal("cancelled removal")
	}
	if now, err := m.List(); err != nil || now.Revision() != prev.Revision() {
		t.Fatal(err)
	}
	if err = os.WriteFile(m.blob(dep.Package), []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = m.Open(ctx, "org.sample.child", nil, dzsp.DataOnly()); err == nil {
		t.Fatal("used invalid dependency")
	}
}
func TestSignedCatalogAndCleanup(t *testing.T) {
	m := manager(t)
	ctx := t.Context()
	key, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	data := fixture(t, nil)
	r, err := m.Verify(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	c := Signed{Catalog: Catalog{Format: "dzsp.catalog.v1", Sequence: 12, Expires: time.Now().Add(time.Hour).Unix(), Entries: []Release{{Package: r.Package, Origin: "https://example.test/1.dzsp", Bytes: len(data), Requires: r.Requires}}}}
	c.Signature = ed25519.Sign(priv, c.Catalog.Message())
	rec, err := m.InstallSigned(ctx, data, c, key, 11)
	if err != nil || rec.Source != Verified {
		t.Fatal(err)
	}
	if err = c.Verify(key, 13, time.Now()); err == nil {
		t.Fatal("downgraded")
	}
	c.Catalog.Entries[0].Origin = "https://changed.test/archive"
	if _, err = m.InstallSigned(ctx, data, c, key, 12); err == nil {
		t.Fatal("tampered")
	}
	x := fixture(t, func(m *dzsp.Manifest) { m.Version = "2.0.0" })
	orphan := m.blob(core.Identity{SHA256: contract.Digest(x)})
	if err = os.WriteFile(orphan, x, 0600); err != nil {
		t.Fatal(err)
	}
	private := filepath.Join(m.Dir, "other.dzsp")
	if err = os.WriteFile(private, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err = m.Clean(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatal("dangling object")
	}
	for _, p := range []string{private, m.blob(rec.Package)} {
		b, e := os.ReadFile(p)
		if e != nil || !bytes.Equal(b, data) {
			t.Fatal(e)
		}
	}
}
