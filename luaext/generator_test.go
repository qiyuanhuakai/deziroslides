package luaext_test

import (
	"bytes"
	"os"
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/luaext"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

func TestMain(m *testing.M) {
	if luahost.ServeWorker() {
		return
	}
	os.Exit(m.Run())
}
func example(t *testing.T) (*dzsp.Package, core.Object) {
	t.Helper()
	raw, err := dzsp.PackFS(t.Context(), os.DirFS("../examples/extensions/leaf"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := dzsp.Open(bytes.NewReader(raw), int64(len(raw)), dzsp.AllowExtensions())
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("../examples/extensions/leaf-input.json")
	if err != nil {
		t.Fatal(err)
	}
	var in core.Object
	if err = contract.Decode(src, &in, 1024); err != nil {
		t.Fatal(err)
	}
	return p, in
}
func TestGroupAndReplay(t *testing.T) {
	p, input := example(t)
	ctx := t.Context()
	grant, err := p.GrantFor("leaf-reveal", "lesson", input)
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range []luahost.Runner{luahost.Run, luahost.Process} {
		s := luaext.New(ctx, run, luahost.Limits{})
		engine := core.New()
		m, err := dzsp.Mount(ctx, engine, p, dzsp.Options{Scope: "lesson", Grants: []dzsp.Grant{grant}, Executor: s})
		if err != nil {
			t.Fatal(err)
		}
		if len(engine.List()) != 2 || s.Usage().Runs != 0 {
			t.Fatal("unexpected execution")
		}
		generated, err := engine.Build(ctx, "leaf-reveal", input)
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err := generated.Bake(ctx, core.Portable)
		if err != nil {
			t.Fatal(err)
		}
		if snapshot.Source.Package != p.Identity() || snapshot.Source.InputHash != grant.InputHash {
			t.Fatal("lost source")
		}
		m.Close()
		engine.Close()
		s.Close()
		if s.Usage().Runs != 1 {
			t.Fatal(s.Usage())
		}
		raw, _ := snapshot.Bytes()
		if bytes.Contains(raw, []byte("function generate")) {
			t.Fatal("source leakage")
		}
		alone, err := core.Decode(ctx, raw)
		if err != nil {
			t.Fatal(err)
		}
		if alone.Steps() != 2 || alone.Events() != 3 {
			t.Fatal(alone.Timeline())
		}
		for _, step := range []int{0, 1, 2, 1, 0, 2} {
			frame, err := alone.Step(step)
			if err != nil {
				t.Fatal(err)
			}
			if ids := frame.IDs(); !slices.Equal(ids, []string{"leaf/A", "leaf/B", "leaf/C"}) {
				t.Fatal(ids)
			}
			for i, id := range frame.IDs() {
				v, ok := frame.Pose(id)
				if !ok || v.Visible != (i < step*2) || v.Y != float64(i*32) {
					t.Fatalf("%d %v", step, v)
				}
			}
		}
		alone.Close()
	}
	p.Close()
}
func TestNoExecutionWithoutExactGrant(t *testing.T) {
	p, input := example(t)
	defer p.Close()
	ctx := t.Context()
	grant, err := p.GrantFor("leaf-reveal", "task", input)
	if err != nil {
		t.Fatal(err)
	}
	s := luaext.New(ctx, luahost.Run, luahost.Limits{})
	defer s.Close()
	for _, mode := range []string{"noGrant", "wrongScope", "source_changed", "wrongInput", "invalid_input", "execution_disabled"} {
		engine := core.New()
		g := grant
		o := dzsp.Options{Executor: s, Scope: "task"}
		v, _ := contract.Copy(input)
		want := "permission_denied"
		switch mode {
		case "wrongScope":
			g.Scope = "other"
		case "source_changed":
			g.Script.Digest = contract.Digest(nil)
			want = mode
		case "wrongInput":
			v["gap"] = 77
		case "invalid_input":
			v["leaves"].([]any)[2].(core.Object)["id"] = "A"
			want = mode
		case "execution_disabled":
			o.Executor = nil
			want = mode
		}
		if mode != "noGrant" {
			o.Grants = []dzsp.Grant{g}
		}
		mount, err := dzsp.Mount(ctx, engine, p, o)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := engine.Build(ctx, "leaf-reveal", v); contract.Code(err) != want {
			t.Fatal(mode, err)
		}
		if s.Usage().Runs != 0 {
			t.Fatal("unauthorized execution")
		}
		mount.Close()
		engine.Close()
	}
}
