package compose

import (
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"os"
	"testing"
)

func TestTemplateDataAndNarration(t *testing.T) {
	ctx := t.Context()
	library := pkgmanager.Manager{Dir: t.TempDir(), Capabilities: pkgmanager.HostCapabilities()}
	src, err := dzsp.PackFS(ctx, os.DirFS("../../examples/extensions/academic"))
	if err != nil {
		t.Fatal(err)
	}
	rec, err := library.Install(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	opt := Options{Manager: library}
	t.Setenv("DZS_DISABLE_LUA", "1")
	for _, name := range []string{"paper", "methods", "questions", "discussion"} {
		c, err := PackageDocument(ctx, rec.Package.ID+"/"+name, nil, opt, false)
		if err != nil {
			t.Fatal(err)
		}
		p, err := c.Preview(store.Task{})
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Book.Scenes["lesson"].Steps) != 2 {
			t.Fatal(name)
		}
	}
	for _, v := range []struct {
		ms       float64
		expected string
	}{
		{29, "合并组的中位数比逐条组低 21 ms。"},
		{50, "两组的等待时间中位数相同。"},
		{85, "合并组的中位数比逐条组高 35 ms。"},
	} {
		c, err := PackageDocument(ctx, rec.Package.ID+"/discussion", O{"ms1": v.ms, "accent": "#a045bc"}, opt, false)
		if err != nil {
			t.Fatal(err)
		}
		p, err := c.Preview(store.Task{})
		if err != nil {
			t.Fatal(err)
		}
		sc := store.Find(p.Doc, "scenes", "lesson")
		bar := store.Definition(sc, "unit/bar1")
		if store.Obj(bar["style"])["bg"] != "#a045bc" || bar["w"] != v.ms*4.15 || bar["visible"] != false {
			t.Fatal(bar)
		}
		if text := store.Definition(sc, "unit/detail0")["content"]; text != v.expected {
			t.Fatal(text, v.expected)
		}
	}
}
