package extract

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"regexp"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Only the exact reviewed project license is enabled for automatic
// repackaging. A local manifest's self-asserted publisher is not evidence.
const projectLicense = "58269f1b5cc377bb1ec605e2e2261645ad62f04bb5a3c5dfca9a71b51a7b7006"

var private = regexp.MustCompile(`(?i)(?:[a-z]:[\\/]|\\\\[^\\]+\\|/(?:home|users|tmp|var|private|root)/|file://|https?://[^/ ]+:[^/ ]+@|-----BEGIN .*PRIVATE KEY-----|(?:api[_-]?key|secret|auth[_-]?token|password)\s*["']?\s*[:=]|(?:ghp_|github_pat_|sk-)[a-z0-9_-]{16,})`)

func portableFiles(p *dzsp.Package, m dzsp.Manifest, x dzsp.Export, sample core.Object) (map[string][]byte, dzsp.Export, error) {
	files := map[string][]byte{}
	fail := func(s string) (map[string][]byte, dzsp.Export, error) {
		return nil, dzsp.Export{}, blocked("redistribution", s)
	}
	license, err := p.Read(m.LicenseFile)
	if err != nil || contract.Digest(bytes.ReplaceAll(license, []byte("\r\n"), []byte("\n"))) != projectLicense {
		return fail("unrecognized package license")
	}
	files["LICENSE"] = license
	// Keep only the selected entry and its explicit input format. The
	// original guide, arbitrary data files and other exports are not copied.
	code, err := p.Read(x.Path)
	if err != nil || private.Match(code) {
		return fail("review source for private paths or credentials")
	}
	if x.Kind == "generator" {
		x.Path = "generator.lua"
	} else {
		x.Path = "component.json"
	}
	files[x.Path] = code
	schema, err := p.Read(x.Schema)
	if err != nil || private.Match(schema) {
		return fail("review input schema")
	}
	x.Schema = "input.json"
	files[x.Schema] = schema
	b, err := json.MarshalIndent(sample, "", "  ")
	if err != nil || private.Match(b) {
		return fail("an independent example is required")
	}
	files["example.json"] = b
	x.Sample = "example.json"
	x.Guide = "agent.md"
	x.Description = ""
	x.Keywords = nil
	x.OutputSchema = ""
	x.Preview = ""
	var uses []dzsp.File
	for _, f := range x.Uses {
		if f.Kind == "test" || f.Kind == "guide" {
			continue
		}
		if f.Kind != "asset" || f.NoRedistribution || f.License != "LicenseRef-MITNC-1.0" || private.MatchString(f.Credit) {
			return fail("unlicensed or non-asset dependencies require manual review")
		}
		src, err := p.Read(f.Path)
		if err != nil {
			return fail("missing asset")
		}
		f.Path = "assets/" + contract.Digest(src) + path.Ext(f.Path)
		if _, ok := files[f.Path]; ok {
			continue
		}
		files[f.Path] = src
		uses = append(uses, f)
	}
	x.Uses = uses
	if meta, err := json.Marshal(x); err != nil || private.Match(meta) {
		return fail("review component metadata")
	}
	return files, x, nil
}

var color = regexp.MustCompile(`^#[a-fA-F0-9]{6}$`)

func pick(v any, def string) string {
	if c := store.Str(v); color.MatchString(c) {
		return c
	}
	return def
}
func coord(o store.O, field string, def, lo, hi float64) float64 {
	return min(hi, max(lo, math.Round(store.Num(o[field], def))))
}

// A layout draft is deliberately lossy. Build from a short allowlist, never
// sanitize a deep clone in place. Geometry is rounded and no path samples,
// styles containing text, IDs, table entries or original image bytes escape.
func draft(ctx context.Context, s selection, q Request, r Report) ([]byte, Report, error) {
	r.Mode = "static_draft"
	r.License = "local-review"
	r.Export = "layout"
	r.Warnings = []string{"Layout only. Text, pictures, paths and data are placeholders. Review rights before sharing."}
	r.Excluded = append(r.Excluded, "actions", "interaction", "image_bytes", "source_geometry", "bindings")
	m := core.Snapshot{Format: core.Format, Title: "Layout", Background: pick(s.sc["background"], "#f8fafc")}
	seen := 0
	for _, raw := range store.List(store.Obj(s.sc["base"])["elements"]) {
		el := store.Obj(raw)
		if !s.match(el) {
			continue
		}
		seen++
		if seen > 1000 {
			return nil, r, blocked("layout", "select a smaller layout")
		}
		st := store.Obj(el["style"])
		e := core.Entity{ID: fmt.Sprintf("item%d", seen), Kind: "rect", X: coord(el, "x", 100, 0, 1200), Y: coord(el, "y", 80, 0, 680),
			Width: coord(el, "w", 240, 8, 1280), Height: coord(el, "h", 60, 8, 720), Fill: pick(st["bg"], "#b0c7dc")}
		e.Width = min(e.Width, 1280-e.X)
		e.Height = min(e.Height, 720-e.Y)
		switch el["type"] {
		case "text":
			e.Kind = "text"
			e.Text = fmt.Sprintf("Label %d", seen)
			e.FontSize = coord(st, "fontSize", 24, 10, 80)
			e.Fill = pick(st["color"], "#3c7db4")
		case "shape":
			if el["shape"] == "freeform" {
				// A generic curve conveys the slot's size without including the author's samples.
				e.Kind = "path"
				e.Fill = ""
				e.Stroke = pick(st["border"], "#3688cc")
				e.StrokeWidth = coord(st, "borderWidth", 3, 1, 10)
				for i := 0; i <= 64; i++ {
					t := float64(i) / 64
					e.Points = append(e.Points, core.Point{X: t * e.Width, Y: e.Height * (.5 - .45*math.Sin(t*2*math.Pi))})
				}
				e.Width = 0
				e.Height = 0
			} else if el["shape"] == "ellipse" || el["shapeType"] == "ellipse" {
				e.Kind = "ellipse"
			}
		default:
			e.Stroke = "#486480"
			e.StrokeWidth = 1
			e.Fill = "#bed3e7"
		}
		m.Initial.Entities = append(m.Initial.Entities, e)
	}
	if seen == 0 {
		return nil, r, blocked("layout", "no independent base objects in this component")
	}
	meta := dzsp.Export{Kind: "component", ID: r.Export, Name: map[string]string{"en": "Layout draft", "zh": "布局草稿"}, Path: "layout.json", Schema: "input.json", Output: core.Format, Sample: "example.json", Guide: "agent.md", Portability: "static"}
	root := manifest(meta, dzsp.Requirement{})
	data, err := json.Marshal(m)
	if err != nil {
		return nil, r, err
	}
	files := map[string][]byte{"layout.json": data, "input.json": []byte(`{"type":"object"}`), "example.json": []byte("{}"), "LICENSE": []byte(strings.Join(r.Warnings, "\n") + "\nPermission to redistribute is not granted by this draft.\n")}
	raw, err := pack(ctx, root, files)
	if err != nil {
		return nil, r, err
	}
	session, err := open(ctx, raw)
	if err != nil {
		return nil, r, err
	}
	defer session.Close()
	model, err := session.Build(ctx, meta.ID, core.Object{}, "layout", nil)
	if err != nil {
		return nil, r, err
	}
	return finish(ctx, q, r, root, files, core.Object{}, model, nil)
}
