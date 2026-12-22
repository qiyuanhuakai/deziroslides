package exporter

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func testBook(t *testing.T) store.O {
	t.Helper()
	raw, err := os.ReadFile("../../examples/route.deziro.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := store.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
func TestDeliverySelection(t *testing.T) {
	d := testBook(t)
	p, e := store.Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	for _, test := range []struct {
		opt  Options
		want string
	}{
		{Options{}, "1.0 2.2 3.0"},
		{Options{States: "all"}, "1.0 2.0 2.1 2.2 3.0"},
		{Options{Pages: "2-3", States: "base"}, "2.0 3.0"},
		{Options{States: "2.1,3.0"}, "2.1 3.0"},
		{Options{Route: "short"}, "1.0 3.0"},
	} {
		got, err := PlanDelivery(p, ".png", test.opt)
		if err != nil {
			t.Fatal(err)
		}
		keys := []string{}
		for _, v := range got.States {
			keys = append(keys, fmt.Sprintf("%d.%d", v.Page, v.Step))
		}
		if text := strings.Join(keys, " "); text != test.want {
			t.Errorf("got %q, want %q", text, test.want)
		}
	}
	store.Find(d, "slides", "B")["hidden"] = true
	p, e = store.Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	for _, include := range []bool{false, true} {
		export, e := PlanDelivery(p, "pdf", Options{IncludeHidden: include})
		if e != nil || (len(export.States) == 3) != include {
			t.Fatal(e, export)
		}
	}
	for _, bad := range []Options{{Pages: "2"}, {States: "2.1"}, {States: "4"}, {Pages: "-2"}, {Pages: "1-4"}, {Scale: 100}, {Width: -10}, {Route: "missing"}} {
		if _, e := PlanDelivery(p, "png", bad); e == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}
func TestDeliveryPrivacy(t *testing.T) {
	d := testBook(t)
	store.Find(d, "slides", "B")["hidden"] = true
	store.Find(d, "slides", "B")["title"] = "HIDDEN_TOKEN"
	store.Obj(d["meta"])["x-settings"] = "PRIVATE_TOKEN"
	store.Find(d, "slides", "A")["note"] = "SPEAKER_TOKEN"
	p, e := store.Compile(d)
	if e != nil {
		t.Fatal(e)
	}
	for _, f := range []string{"html", "pdf", "png"} {
		job, e := PlanDelivery(p, f, Options{})
		if e != nil {
			t.Fatal(e)
		}
		b, _ := json.Marshal(job.Plan)
		if bytes.Contains(b, []byte("_TOKEN")) {
			t.Fatal("private page/notes/metadata reached", f)
		}
	}
}
func TestNativeDelivery(t *testing.T) {
	bin := os.Getenv("SLIDES_DELIVERY_BIN")
	if bin == "" {
		t.Skip("set SLIDES_DELIVERY_BIN to exercise WebView export on the test display")
	}
	dir := t.TempDir()
	d := testBook(t)
	for _, s := range store.List(d["scenes"]) {
		base := store.Obj(store.Obj(s)["base"])
		for n, pt := range [][2]int{{0, 0}, {1250, 0}, {0, 690}, {1250, 690}} {
			base["elements"] = append(store.List(base["elements"]), store.O{"type": "shape", "id": fmt.Sprintf("corner%d", n), "shape": "rect", "x": pt[0], "y": pt[1], "w": 30, "h": 30, "style": store.O{"radius": 0, "bg": "#2366cc"}})
		}
	}
	store.Find(d, "slides", "B")["note"] = "SPEAKER_PRIVATE_001"
	b, _ := json.Marshal(d)
	source := filepath.Join(dir, "book.deziro.json")
	if err := os.WriteFile(source, b, 0600); err != nil {
		t.Fatal(err)
	}
	run := func(filename string, expectErr bool, args ...string) {
		t.Helper()
		c := exec.Command(bin, append([]string{"export", source, filepath.Join(dir, filename)}, args...)...)
		raw, e := c.CombinedOutput()
		if (e != nil) != expectErr || expectErr && !bytes.Contains(raw, []byte("OUTPUT_EXISTS")) {
			t.Fatalf("%s: %v %s", filename, e, raw)
		}
	}
	run("s.png", false, "--scale", "1.25")
	for _, name := range []string{"s-r001-p001-s000.png", "s-r002-p002-s002.png", "s-r003-p003-s000.png"} {
		f, e := os.Open(filepath.Join(dir, name))
		if e != nil {
			t.Fatal(e)
		}
		img, e := png.Decode(f)
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
		if img.Bounds().Dx() != 1600 || img.Bounds().Dy() != 900 {
			t.Fatalf("unexpected frame %v", img.Bounds())
		}
		for _, point := range [][2]int{{10, 10}, {1590, 10}, {10, 890}, {1590, 890}, {0, 0}, {1599, 0}, {0, 899}, {1599, 899}} {
			r, _, b, a := img.At(point[0], point[1]).RGBA()
			if r > 17000 || b < 39000 || a < 60000 {
				t.Fatalf("clipped %s at %v: %d,%d", name, point, r, b)
			}
		}
		if strings.Contains(name, "p002") {
			r, g, _, _ := img.At(962, 750).RGBA()
			if r >= g || g < 15000 {
				t.Fatal("expected green circle below unscaled fold")
			}
		}
	}
	run("s.png", true, "--scale", "1.25")
	run("slides.pptx", false, "--states", "all")
	run("slides.pptx", true, "--states", "all")
	z, err := zip.OpenReader(filepath.Join(dir, "slides.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	checkPPTX(t, &z.Reader, 5)
	run("slides.pdf", false, "--states", "all")
	path := filepath.Join(dir, "slides.pdf")
	raw, e := os.ReadFile(path)
	if e != nil || !bytes.HasPrefix(raw, []byte("%PDF-")) || bytes.Contains(raw, []byte("SPEAKER_PRIVATE")) {
		t.Fatal("invalid PDF", e)
	}
	if tool, e := exec.LookPath("pdftotext"); e == nil {
		text, e := exec.Command(tool, path, "-").Output()
		if e != nil || bytes.Count(text, []byte{12}) != 5 || bytes.Count(text, []byte("Motion")) != 3 || bytes.Contains(text, []byte("SPEAKER_PRIVATE")) {
			t.Errorf("wrong page count or missing vector text %q (%v)", text, e)
		}
	}
}
