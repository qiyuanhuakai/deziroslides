package compose

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestDetachLeavesPlayableMotionAndControls(t *testing.T) {
	for _, src := range []string{figure(t), `local s=dzs.scene("harmonics")
 s:control{id="alpha",kind="slider",label="Opacity",default=0.7,min=0,max=1,step=0.01}
 s:shape{id="square",x=80,y=60,w=80,h=80}:bind{opacity="alpha"}
 s:event{id="show",on="click",target="square",variable="alpha",value=1}`} {
		c := run(t, src, Local())
		plan, err := c.Preview(store.Task{})
		if err != nil {
			t.Fatal(err)
		}
		st, err := store.New(plan.Doc, "")
		if err != nil {
			t.Fatal(err)
		}
		h := st.Read()
		before := fingerprint(h.Doc)
		if _, err := Detach(h, "harmonics", "script", "bad"); contract.Code(err) != "source_changed" {
			t.Fatal(err)
		}
		t.Setenv("DZS_DISABLE_LUA", "1")
		candidate, err := Detach(h, "harmonics", "script", c.Reports[0].Digest)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = candidate.Preview(store.Task{}); err != nil {
			t.Fatal(err)
		}
		if fingerprint(h.Doc) != before || st.Read().Undo {
			t.Fatal("preview mutated original")
		}
		play, err := h.Playback(false)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = st.Commands(h.Revision, candidate.Commands, true, false); err != nil {
			t.Fatal(err)
		}
		current, err := st.Read().Playback(false)
		if err != nil {
			t.Fatal(err)
		}
		after := st.Read().Doc
		b, _ := json.Marshal(after)
		if bytes.Contains(b, []byte("\"x-author\"")) || bytes.Contains(b, []byte("dzs.scene")) || len(Describe(after, "", nil)) != 0 {
			t.Fatal("retained source or ownership")
		}
		if fingerprint(play) != fingerprint(current) {
			t.Fatal("detach affected playback")
		}
		if !st.History(false) || fingerprint(st.Read().Doc) != before {
			t.Fatal("undo did not restore source")
		}
		t.Setenv("DZS_DISABLE_LUA", "0")
	}
}

func TestUpgradeUsesExactReleaseAndPreservesManualEdits(t *testing.T) {
	m := pkgmanager.Manager{Dir: t.TempDir(), Capabilities: pkgmanager.HostCapabilities()}
	opt := Options{Manager: m}
	makeVersion := func(ver, x string) pkgmanager.Record {
		base := os.DirFS("../../examples/extensions/leaf")
		set := fstest.MapFS{}
		err := fs.WalkDir(base, ".", func(name string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := fs.ReadFile(base, name)
			if err != nil {
				return err
			}
			switch name {
			case "manifest.json":
				b = bytes.Replace(b, []byte("1.0.0"), []byte(ver), 1)
			case "components/list.json":
				b = bytes.Replace(b, []byte(`"x": 0`), []byte(`"x": `+x), 1)
			}
			set[name] = &fstest.MapFile{Data: b}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := dzsp.PackFS(t.Context(), set)
		if err != nil {
			t.Fatal(err)
		}
		r, err := m.Install(t.Context(), raw)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	first := makeVersion("1.0.0", "0")
	h, err := NewDocument("demo")
	if err != nil {
		t.Fatal(err)
	}
	args := O{"type": "insert_package_item", "scene_id": "demo", "id": "labels", "ref": first.Package.ID + "/list", "input": O{"leaves": []any{O{"id": "a", "label": "A"}}}}
	c, err := Package(t.Context(), h, args, opt, false)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := c.Preview(store.Task{})
	if err != nil {
		t.Fatal(err)
	}
	el := func(doc O) O { return store.Definition(store.Find(doc, "scenes", "demo"), "labels/leaf/a") }
	d := store.Copy(plan.Doc)
	el(d)["content"] = "Edited"
	st, err := store.New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	before := fingerprint(st.Read().Doc)
	later := makeVersion("1.1.0", "25")
	args["type"] = "refresh_package_item"
	args["source_digest"] = c.Reports[0].Digest
	locked, err := Package(t.Context(), st.Read(), args, opt, false)
	if err != nil {
		t.Fatal(err)
	}
	if locked.Reports[0].Sources[0].Package != first.Package {
		t.Fatal("silently upgraded")
	}
	args["ref"] = later.Package.ID + "@1.1.0/list"
	if _, err = Package(t.Context(), st.Read(), args, opt, false); contract.Code(err) != "source_changed" {
		t.Fatal("implicit upgrade", err)
	}
	args["target_sha256"] = strings.Repeat("a", 64)
	if _, err = Package(t.Context(), st.Read(), args, opt, false); contract.Code(err) != "source_changed" {
		t.Fatal("wrong hash", err)
	}
	args["target_sha256"] = later.Package.SHA256
	next, err := Package(t.Context(), st.Read(), args, opt, false)
	if err != nil {
		t.Fatal(err)
	}
	if next.Review || next.Reports[0].Sources[0].Package != later.Package {
		t.Fatal(next.Reports[0])
	}
	if _, err = next.Preview(store.Task{}); err != nil {
		t.Fatal(err)
	}
	if before != fingerprint(st.Read().Doc) {
		t.Fatal("preview changed source")
	}
	if _, err = st.Commands(st.Read().Revision, next.Commands, true, false); err != nil {
		t.Fatal(err)
	}
	e := el(st.Read().Doc)
	if e["content"] != "Edited" || e["x"] != 25. {
		t.Fatal(e)
	}
	if !st.History(false) || fingerprint(st.Read().Doc) != before {
		t.Fatal("upgrade not undoable")
	}
}
