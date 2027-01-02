package extract

import (
	"bytes"
	"context"

	"image"
	"image/png"
	"os"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

func preview(ctx context.Context, p *store.Plan) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 16, 9))); err != nil {
		return nil, err
	}
	return buf.Bytes(), ctx.Err()
}
func head(t *testing.T, c *compose.Candidate) store.Snapshot {
	t.Helper()
	plan, err := c.Preview(store.Task{})
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.New(plan.Doc, "")
	if err != nil {
		t.Fatal(err)
	}
	return st.Read()
}
func inspect(t *testing.T, b []byte, disallow ...string) {
	t.Helper()
	pkg, err := open(t.Context(), b)
	if err != nil {
		t.Fatal(err)
	}
	defer pkg.Close()
	sums, err := pkg.Package.Read("checksums.json")
	if err != nil {
		t.Fatal(err)
	}
	hashes := map[string]string{}
	if err = contract.Decode(sums, &hashes, 1<<20); err != nil {
		t.Fatal(err)
	}
	for name := range hashes {
		payload, err := pkg.Package.Read(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, token := range disallow {
			if bytes.Contains(payload, []byte(token)) {
				t.Fatalf("private field in %s", name)
			}
		}
	}
}

func TestOnlyApprovedEntryAndIndependentFixture(t *testing.T) {
	ctx := t.Context()
	m := pkgmanager.Manager{Dir: t.TempDir(), Capabilities: pkgmanager.HostCapabilities()}
	opt := compose.Options{Manager: m, Runner: luahost.Run}
	payload, err := dzsp.PackFS(ctx, os.DirFS("../../examples/extensions/leaf"))
	if err != nil {
		t.Fatal(err)
	}
	rec, err := m.Install(ctx, payload)
	if err != nil {
		t.Fatal(err)
	}
	input := store.O{"leaves": []any{store.O{"id": "UniquePrivateKey", "label": "private-title"}}, "gap": 35., "group_size": 1.}
	c, err := compose.PackageDocument(ctx, rec.Package.ID+"/leaf-reveal", input, opt, true)
	if err != nil {
		t.Fatal(err)
	}
	h := head(t, c)
	before, _ := contract.Hash(h.Doc)
	index, _ := m.List()
	q := Request{Scene: "lesson", Component: "unit", Options: opt, Preview: preview}
	if _, _, err = Build(ctx, h, q); contract.Code(err) != "permission_denied" {
		t.Fatal(err)
	}
	q.Dry = true
	if b, report, err := Build(ctx, h, q); err != nil || len(b) != 0 || !report.Approval || report.SampleChecked {
		t.Fatal(err, report)
	}
	q.Dry = false
	q.Generators = true
	raw, r, err := Build(ctx, h, q)
	if err != nil || !r.SourceChecked || !r.SampleChecked || r.Events != 3 {
		t.Fatal(err, r)
	}
	inspect(t, raw, "UniquePrivateKey", "private-title", "components/list.json", "x-authoring", "speakerNotes")
	after, _ := contract.Hash(h.Doc)
	other, _ := m.List()
	if before != after || index.Revision() != other.Revision() {
		t.Fatal("extract changed document or library")
	}
	if _, err = m.Remove(ctx, rec.Package.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err = Build(ctx, h, q); contract.Code(err) != "not_extractable" {
		t.Fatal(err)
	}
	clean := pkgmanager.Manager{Dir: t.TempDir(), Capabilities: m.Capabilities}
	fresh, err := clean.Install(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	opt.Manager = clean
	again, err := compose.PackageDocument(ctx, fresh.Package.ID+"/"+r.Export, input, opt, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = clean.Remove(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	a, err := head(t, again).Playback(false)
	if err != nil {
		t.Fatal(err)
	}
	z, err := h.Playback(false)
	if err != nil {
		t.Fatal(err)
	}
	left, _ := contract.Hash(a)
	right, _ := contract.Hash(z)
	if left != right {
		t.Fatal("clean install changed the playback plan")
	}
}
func TestAuthorProgramNeverBecomesAHandler(t *testing.T) {
	q := Request{Component: "script", Options: compose.Options{Runner: luahost.Run}, Preview: preview}
	c, err := compose.Run(t.Context(), store.Snapshot{}, compose.Request{Source: `local s=dzs.scene("hiddenProject")
 s:text{id="hiddenID",x=120,y=320,text="private words"}
 s:curve{id="privateSamples",samples=30,range={0, 3},point=function(u)return u,u*u end}`}, q.Options)
	if err != nil {
		t.Fatal(err)
	}
	h := head(t, c)
	t.Setenv("DZS_DISABLE_LUA", "1")
	if _, _, err = Build(t.Context(), h, q); contract.Code(err) != "not_extractable" {
		t.Fatal(err)
	}
	q.Static = true
	data, r, err := Build(t.Context(), h, q)
	if err != nil || r.Approval || r.Mode != "static_draft" || r.SourceChecked {
		t.Fatal(err, r)
	}
	inspect(t, data, "private words", "hiddenProject", "hiddenID", "privateSamples", "dzs.scene", "x-authoring", "script.lua")
}
