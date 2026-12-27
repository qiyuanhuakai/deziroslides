package stage

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestNativeSelectionAndComparison(t *testing.T) {
	for _, kind := range store.Examples {
		plan := sample(t, kind)
		for _, pref := range []string{"", "stageAuto", "stageNative", "stageWeb"} {
			selection, r := Select(plan, pref)
			if selection.Backend != "mygo" || r == nil {
				t.Fatalf("%s %s: %+v", kind, pref, selection)
			}
		}
	}
	plan := sample(t, "matrix")
	e, err := NewEvaluator(plan)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		mode  string
		views []string
		want  int
	}{
		{"", nil, 5}, {"single", []string{"paneC"}, 1}, {"pair", []string{"paneA", "paneB"}, 2}, {"overview", nil, 5},
	} {
		opts := store.O{}
		if item.mode != "" {
			opts = store.O{"mode": item.mode, "view_ids": item.views}
		}
		f, err := e.Sample(0, 0, opts)
		if err != nil {
			t.Fatal(err)
		}
		if len(f.Panes) != item.want {
			t.Fatalf("%s got %d panes instead of %d", item.mode, len(f.Panes), item.want)
		}
		for _, v := range f.Panes {
			if v.Frame == nil || v.Frame.ByID("bar") == nil {
				t.Fatalf("%s empty %s", item.mode, v.ID)
			}
			bar := v.Frame.ByID("bar")
			x, y := bar.Point(bar.Width*.5, bar.Height*.5)
			hit := f.Hit(v.Pose[0]+x*v.Pose[2], v.Pose[1]+y*v.Pose[2], 0, nil)
			if hit.View() != v.ID || hit.ID() != "bar" {
				t.Fatalf("%s hit %s/%s, expected %s/bar", item.mode, hit.View(), hit.ID(), v.ID)
			}
			if !f.Hit(v.Box[0]+10, v.Box[1]+v.Head/2, 0, nil).Head {
				t.Fatal("no focus header")
			}
		}
		_, r := Select(plan, "stageAuto")
		outputFrame(t, r, f, "matrix-"+item.mode)
	}
}

func outputFrame(t *testing.T, r *Renderer, f *Frame, name string) {
	t.Helper()
	if reason := r.Check(f); reason != nil {
		t.Fatalf("rejected %+v", reason)
	}
	img := r.Render(&Delta{Frame: *f}, 1280, 720)
	var ink int
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] < 190 || img.Pix[i+1] < 190 || img.Pix[i+2] < 190 {
			ink++
		}
	}
	if ink < 1000 {
		t.Fatalf("%s blank (%d)", name, ink)
	}
	if dir := os.Getenv("SLIDES_RENDER_DIR"); dir != "" {
		out, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer out.Close()
		if err = png.Encode(out, img); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNativeRichAndMath(t *testing.T) {
	const title = `<p>编辑 <span style="font-size:48px;color:rgb(196, 43, 65)"><b>RGB</b></span> 与 <i>中文</i></p>`
	parsed := ParseText(title, 30)
	if parsed.String() != "编辑 RGB 与 中文" || parsed.AttributesAt(3).Size != 48 || parsed.AttributesAt(4).Color.R != 196 || parsed.AttributesAt(4).Weight != 700 {
		t.Fatalf("parsed %q %+v", parsed.String(), parsed.AttributesAt(4))
	}
	again := ParseText(EncodeText(parsed), 30)
	if !parsed.Equal(again) {
		t.Fatalf("round trip %s", EncodeText(parsed))
	}
	ast, err := parseMath(`\frac{\alpha_1+\beta}{\sqrt{x^2+y^2}}`, true)
	if err != nil {
		t.Fatal(err)
	}
	if m := ast.layout(38, 0); m.width <= 35 || m.above < 35 || m.below < 20 {
		t.Fatalf("fraction %+v", m)
	}
	plan := sample(t, "flow")
	plan.Base.Elements["title"]["content"] = title
	e, err := NewEvaluator(plan)
	if err != nil {
		t.Fatal(err)
	}
	f, err := e.Sample(0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	head := f.ByID("title")
	_, r := Select(plan, "stageNative")
	if plain, metrics, _ := r.MeasuredText(head); plain != parsed.String() || metrics.Height < 46 || strings.Contains(plain, "<") {
		t.Fatal("markup not shaped", plain, metrics.Height)
	}
	f.Nodes = []*Node{head}
	add := func(kind string, x, y, w, h float32, source string) *Node {
		n := &Node{ID: kind, Kind: kind, Style: store.O{"fontSize": 30.0}, Alpha: 1, Width: w, Height: h, Box: [4]float32{x, y, w, h}, Transform: [8]float32{1, 0, 0, 1, x, y}, SourceText: source}
		f.Nodes = append(f.Nodes, n)
		return n
	}
	add("equation", 80, 140, 465, 220, `\frac{\alpha_1+\beta}{\sqrt{x^2+y^2}}=\sum_{i=1}^n i`)
	add("markdown", 80, 370, 500, 280, "## Native text\n\n- **MyGo** 绘制\n- *Rich* text")
	add("code", 605, 160, 605, 165, "func area(r float64) float64 {\n    return math.Pi * r*r\n}").Language = "go"
	data := store.O{"columns": []any{store.O{"id": "a", "title": "项目"}, store.O{"id": "b", "title": "数量"}}, "rows": []any{store.O{"id": "r", "values": store.O{"a": "测试", "b": 8.0}}, store.O{"id": "q", "values": store.O{"a": "验证", "b": 11.0}}}}
	add("table", 605, 370, 540, 225, "").Dataset = data
	outputFrame(t, r, f, "rich")
	item := plan.Base.Elements["title"]
	item["x-kind"] = "chart"
	item["x-dataset"] = data
	item["w"] = 900
	item["h"] = 485
	item["y"] = 110
	e, err = NewEvaluator(plan)
	if err != nil {
		t.Fatal(err)
	}
	f, err = e.Sample(0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	titleNode := f.ByID("title")
	if titleNode.Chart == "" {
		t.Fatal("no chart")
	}
	f.Nodes = []*Node{titleNode}
	outputFrame(t, r, f, "chart")
	if chart, ok := r.charts.Get(titleNode.Chart); !ok || chart == nil {
		t.Fatal("invalid chart geometry")
	}
}

func TestOffscreenTextProbe(t *testing.T) {
	if !canRenderText() {
		t.Fatal("MyGo failed to paint the reference glyphs")
	}
	if drawsText("   ") {
		t.Fatal("advances without ink must not pass the renderer probe")
	}
}
