package app

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"golang.org/x/image/webp"
)

func TestFileCLI(t *testing.T) {
	dir := t.TempDir()
	file := func(n string) string { return filepath.Join(dir, n) }
	cmd := func(args ...string) {
		t.Helper()
		if e := filesCLI(args, false); e != nil {
			t.Fatal(args[0], e)
		}
	}
	reject := func(code string, args ...string) {
		t.Helper()
		e := filesCLI(args, false)
		if e == nil || store.FileError(e).Code != code {
			t.Fatal(code, args[0], e)
		}
	}
	source := filepath.Join("../../examples", "geometry.deziro.json")
	dst := file("数字 稿.dzs")
	cmd("convert", source, dst)
	cmd("validate", dst, "--full")
	reject("CONFLICT", "convert", source, dst)
	reject("KIND_MISMATCH", "convert", source, file("template.dzst"))
	cmd("convert", dst, file("compatible.deziro.json"))
	cmd("template", dst, file("theme.dzst"), "--no-previews")
	cmd("new", "--template", file("theme.dzst"), file("talk.dzs"))
	cmd("extract", file("talk.dzs"), "--scene", "s1", file("part.dzss"))
	cmd("validate", file("part.dzss"), "--full")
	reject("KIND_MISMATCH", "new", "--template", dst, file("talk2.dzs"))
	cmd("convert", file("part.dzss"), file("part.deziro.json"))
	cmd("convert", file("part.deziro.json"), file("restored.dzss"))
	reject("KIND_MISMATCH", "convert", file("part.deziro.json"), file("wrong.dzs"))
	if err := os.Rename(file("part.dzss"), file("wrong.dzs")); err != nil {
		t.Fatal(err)
	}
	reject("KIND_MISMATCH", "validate", file("wrong.dzs"))
	a, e := dzs.Open(file("wrong.dzs"))
	if e != nil {
		t.Fatal(e)
	}
	if info := a.Info("wrong.dzs"); info.Reason != "KIND_MISMATCH" || info.Suggested != "wrong.dzss" || !info.ReadOnly || info.Scope != "manifest" || a.Index != nil {
		t.Fatal(info)
	}
	if e = exportCLI([]string{"export", dst, file("player.html")}); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(file("player.html"))
	if e != nil || len(raw) < 100000 || bytes.Contains(raw, []byte("manifest.msgpack")) {
		t.Fatal("invalid offline presentation", e)
	}
	cmd("unpack", dst, file("dir"))
	reject("CONFLICT", "unpack", dst, file("dir"))
	cmd("pack", file("dir"), file("roundtrip.dzs"))
	one, e := store.OpenProject(dst, true)
	if e != nil {
		t.Fatal(e)
	}
	check := func(name string, wantChanges bool) {
		t.Helper()
		two, e := store.OpenProject(file(name), true)
		if e != nil {
			t.Fatal(e)
		}
		if one.Origin.ID() != two.Origin.ID() {
			t.Fatal("identity changed")
		}
		fields := store.Obj(one.Origin.Container.Meta["entries"])
		other := store.Obj(two.Origin.Container.Meta["entries"])
		for k, v := range fields {
			if k == dzs.Cover {
				continue
			}
			changed := store.Obj(v)["sha256"] != store.Obj(other[k])["sha256"]
			if changed != (wantChanges && k == "slides/00000001.msgpack") {
				t.Fatal("unexpected changed digest", k, changed)
			}
		}
	}
	check("roundtrip.dzs", false)
	slide := file("dir/slides/00000001.json")
	row, e := os.ReadFile(slide)
	if e != nil {
		t.Fatal(e)
	}
	var x O
	if e = json.Unmarshal(row, &x); e != nil {
		t.Fatal(e)
	}
	x["title"] = "changed"
	row, _ = json.Marshal(x)
	if e = os.WriteFile(slide, row, 0600); e != nil {
		t.Fatal(e)
	}
	cmd("pack", file("dir"), file("edited.dzs"))
	check("edited.dzs", true)
}
func TestCoverSelectionAndPrivacy(t *testing.T) {
	p, err := store.OpenProject(filepath.Join("../../examples", "geometry.deziro.json"), true)
	if err != nil {
		t.Fatal(err)
	}
	d := store.Copy(p.Doc)
	pages := store.List(d["slides"])
	store.Obj(pages[0])["hidden"] = true
	store.Obj(pages[1])["private"] = true
	for _, raw := range pages {
		store.Obj(raw)["note"] = "SENTINELNOTE"
	}
	pr, err := store.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	pkg := dzs.New(dzs.Presentation)
	render := func(ctx context.Context, del *exporter.Delivery, write func(int, []byte) error) ([]any, error) {
		raw, _ := json.Marshal(del)
		if bytes.Contains(raw, []byte("SENTINELNOTE")) {
			t.Fatal("notes in preview")
		}
		var got []int
		for i, st := range del.States {
			got = append(got, st.Page)
			if st.Step != 0 {
				t.Fatal("non-base preview")
			}
			img := image.NewRGBA(image.Rect(0, 0, 1280, 720))
			img.Set(1, 1, color.RGBA{R: uint8(st.Page), A: 255})
			var buf bytes.Buffer
			png.Encode(&buf, img)
			if err := write(i, buf.Bytes()); err != nil {
				t.Fatal(err)
			}
		}
		if !slices.Equal(got, []int{3, 4, 5}) {
			t.Fatal(got)
		}
		return nil, nil
	}
	for _, cover := range []int{3, 5} {
		var id string
		if cover == 5 {
			id = pr.Book.Pages[4].ID()
		}
		out, err := makePreviews(t.Context(), pr, pkg, id, render)
		if err != nil || len(out) != 4 {
			t.Fatal(err, len(out))
		}
		for name, b := range out {
			img, err := webp.Decode(bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			if name == dzs.Cover {
				r, _, _, _ := img.At(1, 1).RGBA()
				if int(r>>8) != cover || img.Bounds().Dx() != 1280 {
					t.Fatal(name, r)
				}
			} else if img.Bounds().Dx() != 384 {
				t.Fatal(name)
			}
		}
	}
	for _, v := range pages {
		store.Obj(v)["hidden"] = true
	}
	hidden, err := store.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	imgs, _ := makePreviews(t.Context(), hidden, pkg, "", render)
	if len(imgs) != 1 || !bytes.Equal(imgs[dzs.Cover], genericCover()) {
		t.Fatal("unsafe cover")
	}
}

func TestFirstSpeakerFrameCover(t *testing.T) {
	d := store.NewPresentation()
	sc := store.Find(d, "scenes", "s1")
	sc["steps"] = []any{O{"id": "arrive", "ops": []any{}, "enter": true, "minDurationMs": 270.}}
	p, err := store.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	job, _, err := previewDelivery(p, "")
	if err != nil || len(job.States) != 1 || job.States[0].Step != 1 || job.States[0].Index != 1 {
		t.Fatal("unstable cover", err, job)
	}
	base, e := exporter.PlanDelivery(p, "png", exporter.Options{States: "base"})
	if e != nil || base.States[0].Index != 0 {
		t.Fatal("base is no longer addressable", e, base)
	}
}

func TestAlgorithmCLI(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "sort.dzs")
	dst := filepath.Join(dir, "candidate.dzs")
	req := filepath.Join(dir, "request.json")
	run := func(args ...string) {
		t.Helper()
		if err := filesCLI(args, false); err != nil {
			t.Fatal(args, err)
		}
	}
	run("new", "--example", "sort", src)
	run("inspect", src, "--algorithms")
	before, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(O{"route": "brief"})
	if err := os.WriteFile(req, payload, 0600); err != nil {
		t.Fatal(err)
	}
	run("algorithm", src, "--request", req, "--dry-run")
	run("algorithm", src, dst, "--request", req)
	if err := filesCLI([]string{"algorithm", src, src, "--request", req}, false); err == nil || store.FileError(err).Code != "CONFLICT" {
		t.Fatal("overwrote source", err)
	}
	after, err := os.ReadFile(src)
	if err != nil || !bytes.Equal(after, before) {
		t.Fatal("changed input", err)
	}
	project, err := store.OpenProject(dst, true)
	if err != nil {
		t.Fatal(err)
	}
	if a := project.Origin.Container.Archive; a != nil {
		defer a.Close()
	}
	scene := store.Obj(store.List(project.Doc["scenes"])[0])
	if len(store.List(scene["steps"])) != 4 || store.Obj(scene["algorithm"])["route"] != "brief" {
		t.Fatal("wrong route")
	}
}

func TestGeneratorCLI(t *testing.T) {
	dir := t.TempDir()
	src, dst, req := filepath.Join(dir, "table.dzs"), filepath.Join(dir, "editable.dzs"), filepath.Join(dir, "request.json")
	run := func(args ...string) {
		t.Helper()
		if err := filesCLI(args, false); err != nil {
			t.Fatal(args, err)
		}
	}
	run("new", "--example", "gridRule", src)
	run("inspect", src, "--generators")
	before, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(O{"generator_id": "samples", "freeze": true})
	if err = os.WriteFile(req, payload, 0600); err != nil {
		t.Fatal(err)
	}
	run("generate", src, "--request", req, "--dry-run")
	run("generate", src, dst, "--request", req)
	if err = filesCLI([]string{"generate", src, src, "--request", req}, false); err == nil || store.FileError(err).Code != "CONFLICT" {
		t.Fatal("overwrote input", err)
	}
	after, err := os.ReadFile(src)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("input changed")
	}
	p, err := store.OpenProject(dst, true)
	if err != nil {
		t.Fatal(err)
	}
	if a := p.Origin.Container.Archive; a != nil {
		defer a.Close()
	}
	sc := store.Obj(store.List(p.Doc["scenes"])[0])
	if len(store.GeneratorSummaries(p.Doc)) != 0 || len(store.List(sc["steps"])) != 1 || len(store.List(store.Obj(sc["base"])["elements"])) < 12 {
		t.Fatal("objects or steps lost on freeze")
	}
}
