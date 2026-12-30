package player_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/player"
)

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func pose(t *testing.T, p *player.Player) *player.Frame {
	t.Helper()
	f, err := p.Evaluate()
	must(t, err)
	if len(f.Issues) > 0 {
		t.Fatal(f.Issues)
	}
	return f
}
func TestParticleClock(t *testing.T) {
	data := read(t, "../internal/engine/testdata/particle.deziro.json")
	doc, err := dzs.ReadJSON(data)
	must(t, err)
	var zip bytes.Buffer
	must(t, dzs.New(dzs.Presentation).Write(context.Background(), &zip, doc))
	for _, raw := range [][]byte{data, zip.Bytes()} {
		p, err := player.Open(raw)
		must(t, err)
		clear(raw)
		packed, err := p.PlanJSON()
		must(t, err)
		if bytes.Contains(packed, []byte("private-replay-note")) {
			t.Fatal("speaker note in audience data")
		}
		must(t, p.Next())
		must(t, p.Advance(400))
		early := pose(t, p)
		if v := early.Sample.State.Elements["mass"]["x"]; v != 80. {
			t.Fatalf("400ms: %v", v)
		}
		for _, a := range []int{2000, 1000} {
			must(t, p.Seek(1000))
			if p.SetParameter("accel", 5000) == nil {
				t.Fatal("failed to check range")
			}
			must(t, p.SetParameter("accel", a))
			must(t, p.Seek(1400))
			want := 980.
			if a == 2000 {
				want = 1060
			}
			if x := pose(t, p).Sample.State.Elements["mass"]["x"].(float64); math.Abs(x-want) > 1e-7 {
				t.Fatalf("1400, a=%d: %v", a, x)
			}
			must(t, p.Seek(400))
			if !reflect.DeepEqual(pose(t, p).Nodes, early.Nodes) {
				t.Fatal("future input changed a rendered node")
			}
			if baseline, err := p.Sample(1, 400); err != nil || !reflect.DeepEqual(early.Nodes, baseline.Nodes) {
				t.Fatal("seek changed default sampling", err)
			}
		}
		must(t, p.Previous())
		must(t, p.Advance(400))
		if p.Position().Index != 0 {
			t.Fatal("did not finish reverse", p.Position())
		}
		if p.Seek(math.NaN()) == nil || p.Jump(42) == nil || p.Advance(math.Inf(1)) == nil {
			t.Fatal("accepted invalid time or stop")
		}
	}
}

// Match a human presentation: stop at 400, 1000 and 1400 ms, then use
// Previous twice. Each step has a local clock but the input uses scene time.
func TestInputAcrossStops(t *testing.T) {
	doc, err := dzs.ReadJSON(read(t, "../internal/engine/testdata/particle.deziro.json"))
	must(t, err)
	scene := doc["scenes"].([]any)[0].(player.Object)
	scene["steps"] = []any{
		player.Object{"id": "early", "ops": []any{}, "minDurationMs": 400},
		player.Object{"id": "adjust", "ops": []any{}, "minDurationMs": 600},
		player.Object{"id": "compare", "ops": []any{}, "minDurationMs": 400},
	}
	src, err := json.Marshal(doc)
	must(t, err)
	p, err := player.Open(src)
	must(t, err)
	run := func(next bool) *player.Frame {
		if next {
			must(t, p.Next())
		} else {
			must(t, p.Previous())
		}
		must(t, p.Advance(p.Position().Duration))
		return pose(t, p)
	}
	early := run(true)
	run(true)
	must(t, p.SetParameter("acceleration", 2000))
	late := run(true)
	if x := late.Sample.State.Elements["mass"]["x"].(float64); math.Abs(x-1060) > 1e-7 {
		t.Fatalf("wrong force interval %g", x)
	}
	run(false)
	rewound := run(false)
	if p.Position().Index != 1 || !reflect.DeepEqual(early.Nodes, rewound.Nodes) || !reflect.DeepEqual(early.Variables, rewound.Variables) || rewound.Variables["accel"] != 1000. {
		t.Fatalf("reverse across stops changed the first pose at %+v: %v", p.Position(), rewound.Variables)
	}
	run(true)
	if replay := run(true); !reflect.DeepEqual(replay.Nodes, late.Nodes) || !reflect.DeepEqual(replay.Variables, late.Variables) {
		t.Fatal("playing forward again lost the original input")
	}
}

func TestExamples(t *testing.T) {
	for _, pattern := range []string{"../examples/dzs/*.dzs*", "../examples/*.deziro.json"} {
		names, err := filepath.Glob(pattern)
		must(t, err)
		if len(names) == 0 {
			t.Fatalf("no examples: %s", pattern)
		}
		for _, name := range names {
			t.Run(filepath.Base(name), func(t *testing.T) {
				p, err := player.Open(read(t, name))
				must(t, err)
				for i := 0; i <= p.Steps(); i++ {
					must(t, p.Jump(i))
					f := pose(t, p)
					if f.Width <= 0 || f.Height <= 0 {
						t.Fatal("invalid viewport")
					}
					_, err = json.Marshal(f)
					must(t, err)
				}
				_, err = p.PlanJSON()
				must(t, err)
			})
		}
	}
}
func TestUntrustedFiles(t *testing.T) {
	data := read(t, "../examples/dzs/geometry.dzs")
	for _, v := range [][]byte{nil, []byte("PK"), data[:len(data)/2], []byte(`{"sourceFormat":"git"}`), []byte(`{"document":{"meta":{}},"base":{},"steps":[]}`), []byte(`{"schemaVersion":"1.0.0","schemaVersion":"1.0.0","meta":{},"base":{"elements":[]},"steps":[]}`)} {
		if p, err := player.Open(v); p != nil || err == nil {
			t.Fatal("accepted invalid input")
		}
	}
}

func TestLazyAssetAfterInputReuse(t *testing.T) {
	raw := read(t, "../internal/engine/testdata/particle.deziro.json")
	doc, err := dzs.ReadJSON(raw)
	must(t, err)
	image := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><path d="M0 0L4 4" stroke="blue"/></svg>`)
	doc["assets"] = []any{player.Object{"id": "logo", "digest": fmt.Sprintf("%x", sha256.Sum256(image)), "mediaType": "image/svg+xml", "filename": "sample.svg", "data": base64.StdEncoding.EncodeToString(image)}}
	scene := doc["scenes"].([]any)[0].(player.Object)
	base := scene["base"].(player.Object)
	base["elements"] = append(base["elements"].([]any), player.Object{"id": "figure", "type": "svg", "assetId": "logo", "x": 2., "y": 3., "w": 24., "h": 24.})
	var buf bytes.Buffer
	must(t, dzs.New(dzs.Presentation).Write(context.Background(), &buf, doc))
	p, err := player.Open(buf.Bytes())
	must(t, err)
	clear(buf.Bytes())
	public, err := p.PlanJSON()
	must(t, err)
	var plan struct {
		Document struct {
			Meta struct {
				Assets map[string]struct{ Data string } `json:"x-assets"`
			}
		}
	}
	must(t, json.Unmarshal(public, &plan))
	if len(plan.Document.Meta.Assets) != 1 {
		t.Fatal("missing asset")
	}
	for _, a := range plan.Document.Meta.Assets {
		contents, err := base64.StdEncoding.DecodeString(a.Data)
		must(t, err)
		if !bytes.Contains(contents, []byte("M0 0L4 4")) {
			t.Fatal("lost embedded image", string(contents))
		}
	}
}

func TestGlyphHost(t *testing.T) {
	p, err := player.Open(read(t, "../internal/engine/testdata/glyphs.deziro.json"))
	must(t, err)
	must(t, p.Next())
	must(t, p.Advance(400))
	frame := pose(t, p)
	var key string
	for _, n := range frame.Nodes {
		if n.ID == "token" && n.Origin != nil && n.Origin.ID == "label" {
			key, _ = n.Spawn["key"].(string)
		}
	}
	if key == "" {
		t.Fatal("missing range origin")
	}
	if _, err := p.EvaluateWithText(map[string]player.Point{key: {math.NaN(), 0}}); err == nil {
		t.Fatal("accepted invalid coordinates")
	}
	resolved, err := p.EvaluateWithText(map[string]player.Point{key: {100, 90}})
	must(t, err)
	for _, n := range resolved.Nodes {
		if n.ID == "token" {
			if n.Spawn != nil || n.Projected.At(.5, .5) != (player.Point{400, 270}) {
				t.Fatal("incorrect resolved origin", n.Box)
			}
			return
		}
	}
	t.Fatal("missing token")
}

func TestSVGHost(t *testing.T) {
	a := []byte(`<svg viewBox="0 0 20 20"><rect width="15" height="20" fill="red"/></svg>`)
	b := []byte(`<svg viewBox="0 0 20 20"><circle cx="10" cy="10" r="10" fill="blue"/></svg>`)
	p := player.CompileSVG(a, b, nil)
	if len(p) != 1 || len(p[0].Loops) != 1 || p[0].Fade {
		t.Fatal("missing morph")
	}
	ink := p[0].At(.5).Fill
	if ink.R != 128 || ink.B != 128 || ink.A != 255 {
		t.Fatal(ink)
	}
	l := p[0].Loops[0]
	if !l.Closed || len(l.Left) != len(l.Right) || len(l.Left) == 0 {
		t.Fatal("incompatible vertices")
	}
	for i, q := range l.Left {
		if x := l.At(i, .5); math.Abs(x.X-(q.X+l.Right[i].X)/2) > 1e-9 || math.Abs(x.Y-(q.Y+l.Right[i].Y)/2) > 1e-9 {
			t.Fatal("midpoint", i, x)
		}
	}
	if p := player.CompileSVG(a, nil, nil); len(p) != 1 || len(p[0].Loops[0].Left) != 4 {
		t.Fatal("missing trace")
	}
	if p := player.CompileSVG(a, []byte(`<svg><text>A</text></svg>`), nil); p != nil {
		t.Fatal("expected original SVG fallback")
	}
}
