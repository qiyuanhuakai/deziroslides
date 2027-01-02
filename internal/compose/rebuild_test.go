package compose

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestRebuildAndReview(t *testing.T) {
	src := figure(t)
	initial := run(t, src, Local())
	first, _ := initial.Preview(store.Task{})
	doc := store.Copy(first.Doc)
	sc := store.Find(doc, "scenes", "harmonics")
	path := store.Definition(sc, "orbit")
	oldPath := fingerprint(path["appearance"])
	store.Obj(path["style"])["border"] = "#aa00cc"
	stop := store.Obj(store.List(sc["steps"])[0])
	action := store.Find(stop, "motion", "trace")
	action["durationMs"] = 1234.
	sc["steps"] = append(store.List(sc["steps"]), O{"id": "intermission", "title": "My pause", "ops": []any{}})
	st, err := store.New(doc, "")
	if err != nil {
		t.Fatal(err)
	}
	q := Request{Source: src, Scene: "harmonics", Binding: "script", Digest: initial.Reports[0].Digest, Parameters: O{"amplitude": .8}}
	candidate, err := Run(t.Context(), st.Read(), q, Local())
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Review || len(candidate.Reports[0].Preserved) < 2 {
		t.Fatal(candidate.Reports[0])
	}
	plan, err := candidate.Preview(store.Task{})
	if err != nil {
		t.Fatal(err)
	}
	sc = store.Find(plan.Doc, "scenes", "harmonics")
	path = store.Definition(sc, "orbit")
	if fingerprint(path["appearance"]) == oldPath || store.Obj(path["style"])["border"] != "#aa00cc" || len(store.List(sc["steps"])) != 2 {
		t.Fatal("lost geometry, color or stop")
	}
	if store.Find(store.Obj(store.List(sc["steps"])[0]), "motion", "trace")["durationMs"] != 1234. {
		t.Fatal("lost track")
	}
	if st.Read().Undo {
		t.Fatal("preview changed undo history")
	}
	if _, err = st.Commands(st.Read().Revision, candidate.Commands, true, false); err != nil {
		t.Fatal(err)
	}
	if !st.History(false) || fingerprint(st.Read().Doc) != fingerprint(doc) {
		t.Fatal("rebuild wasn't a single undo")
	}
	q.Source = strings.Replace(src, "#61DAFB", "#ddaadd", 1)
	both, err := Run(t.Context(), st.Read(), q, Local())
	if err != nil {
		t.Fatal(err)
	}
	if !both.Review || both.Reports[0].Conflicts[0].Path != "style.border" {
		t.Fatal("manual color collision went undetected")
	}
	q.Digest = contract.Digest([]byte(q.Source))
	if _, err := Run(t.Context(), st.Read(), q, Local()); contract.Code(err) != "source_changed" {
		t.Fatal(err)
	}
}
func TestPackageToEditingAndPlayback(t *testing.T) {
	m := pkgmanager.Manager{Dir: t.TempDir(), Capabilities: pkgmanager.HostCapabilities()}
	cfg := Local()
	cfg.Manager = m
	raw, err := dzsp.PackFS(t.Context(), os.DirFS("../../examples/extensions/leaf"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := m.Install(t.Context(), raw)
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewDocument("orchard")
	if err != nil {
		t.Fatal(err)
	}
	args, err := os.ReadFile("../../examples/extensions/leaf-input.json")
	if err != nil {
		t.Fatal(err)
	}
	input, err := store.Parse(args)
	if err != nil {
		t.Fatal(err)
	}
	cmd := O{"type": "insert_package_item", "scene_id": "orchard", "id": "leaves", "ref": r.Package.ID + "/leaf-reveal", "input": input, "x": 125., "y": 150.}
	if _, err := Package(t.Context(), h, cmd, cfg, false); contract.Code(err) != "permission_denied" {
		t.Fatal(err)
	}
	c, err := Package(t.Context(), h, cmd, cfg, true)
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.Preview(store.Task{})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Book.Scenes["orchard"].Steps) != 2 {
		t.Fatal("wrong stop count")
	}
	got := store.Definition(store.Find(p.Doc, "scenes", "orchard"), "leaves/leaf/A")
	if got["x"] != 125. || got["content"] != "A" || got["visible"] != false {
		t.Fatal(got)
	}
	st, err := store.New(p.Doc, "")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(p.Doc)
	if bytes.Contains(b, []byte("function generate")) {
		t.Fatal("generator source in DZS")
	}
	cmd["type"] = "refresh_package_item"
	cmd["source_digest"] = c.Reports[0].Digest
	if _, err := Package(t.Context(), st.Read(), cmd, cfg, true); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Remove(t.Context(), r.Package.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := Package(t.Context(), st.Read(), cmd, cfg, true); err == nil {
		t.Fatal("rebuilt without package")
	}
	if _, err := st.Read().Playback(false); err != nil {
		t.Fatal(err)
	}
	idx, _ := m.List()
	if d := Describe(st.Read().Doc, "", &idx); len(d) != 1 || d[0].Status != "playback_only" {
		t.Fatal(d)
	}
}
func TestMultiPageAndControls(t *testing.T) {
	c := run(t, `local a=dzs.scene('intro',{title="First"})
 a:formula{id="math",text="y = sin x",syntax="typst"}
 local s=dzs.scene('second',{title="Next"})
 s:control{id="alpha",kind="slider",label="Opacity",default=0.7,min=0,max=1,step=0.01}
 s:shape{id="square",x=80,y=60,w=80,h=80}:bind{opacity="alpha"}
 s:event{id="show",on="click",target="square",variable="alpha",value=1}`, Local())
	p, _ := c.Preview(store.Task{})
	if len(p.Book.Pages) != 2 || p.Book.Pages[0].SceneID() != "intro" || p.Book.Pages[1].SceneID() != "second" {
		t.Fatal(p.Book.Pages)
	}
}
