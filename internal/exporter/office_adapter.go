package exporter

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/jpeg"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func NativeOffice(f *stage.Frame, r *stage.Renderer, layout bool) *OfficePage {
	out := &OfficePage{Version: OfficeVersion, Width: float64(f.Width), Height: float64(f.Height), Background: f.Background}
	for _, n := range f.Nodes {
		obj := &OfficeObject{Node: *n}
		out.Objects = append(out.Objects, obj)
		if n.Text == "" || n.Kind == "image" {
			continue
		}
		text, m, ins := r.MeasuredText(n)
		style := n.Style
		if m.Missing {
			obj.Hints = append(obj.Hints, "GLYPH_MISSING")
		}
		if m.Fallback {
			obj.Hints = append(obj.Hints, "FONT_SUBSTITUTED")
		}
		if n.Kind != "edge" && (m.Truncated || m.Width > n.Width+1 || m.Height > n.Height+1) {
			obj.Hints = append(obj.Hints, "CONTENT_OVERFLOW")
		}
		family := cmp.Or(m.Family, store.Str(style["fontFamily"]), "Segoe UI")
		size := 26.
		if n.Kind == "edge" {
			size = 19
			ins = [4]float64{}
		}
		align := store.Str(style["textAlign"])
		if align == "" && n.Kind != "text" {
			align = "center"
		}
		run := OfficeRun{Color: cmp.Or(store.Str(style["color"]), "#17223b"), Family: family, Size: store.Num(style["fontSize"], size), Spacing: store.Num(style["letterSpacing"], 0), Bold: store.Num(style["fontWeight"], 400) >= 600, Italic: style["italic"] == true, Underline: style["underline"] == true}
		block := &OfficeText{Insets: ins, Vertical: store.Str(style["verticalAlign"]), NoWrap: layout}
		rows := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
		if layout && len(m.Lines) > len(rows) {
			raw := []rune(text)
			wrapped := []string{}
			for _, line := range m.Lines {
				a, b := max(0, line.Start), min(line.End, len(raw))
				if b >= a {
					wrapped = append(wrapped, strings.TrimRight(string(raw[a:b]), "\n\r"))
				}
			}
			if len(wrapped) > 0 {
				rows = wrapped
				obj.Hints = append(obj.Hints, "PPTX_MEASURED_LINES")
			}
		}
		for _, s := range rows {
			next := run
			next.Text = s
			block.Paragraphs = append(block.Paragraphs, OfficeParagraph{Runs: []OfficeRun{next}, LineHeight: store.Num(style["lineHeight"], 1.2), Align: align})
		}
		obj.Text = block
	}
	return out
}
func (d *Delivery) originalImage(n *OfficeObject) bool {
	node := n.Node
	if node.Asset == "" || node.Fit == "cover" || n.Crop || n.Mask != "" && n.Mask != "none" || node.Style["bg"] != nil || node.Style["border"] != nil || node.Style["padding"] != nil {
		return false
	}
	asset := store.Obj(store.Obj(store.Obj(d.Plan.Doc["meta"])["x-assets"])[node.Asset])
	media := store.Str(asset["mediaType"])
	if media != "image/png" && media != "image/jpeg" {
		return false
	}
	encoded, err := assetPayload(asset)
	if err != nil {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return false
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 {
		return false
	}
	if node.Fit != "stretch" {
		box := n.Box
		ratio := min(box[2]/float64(cfg.Width), box[3]/float64(cfg.Height))
		w, h := ratio*float64(cfg.Width), ratio*float64(cfg.Height)
		n.Box = [4]float64{box[0] + (box[2]-w)/2, box[1] + (box[3]-h)/2, w, h}
	}
	n.Visual = raw
	n.MediaType = media
	return true
}
func (d *Delivery) preserve(i int, o *OfficeObject) bool {
	if slices.Contains(d.Options.PPTXRaster, d.officeKey(i, o.Node.ID)) {
		return true
	}
	return slices.ContainsFunc(o.Parents, func(id string) bool { return slices.Contains(d.Options.PPTXRaster, d.officeKey(i, id)) })
}
func (d *Delivery) ResolvePage(index int, page *OfficePage, layer OfficeLayer) error {
	if page == nil || page.Version != OfficeVersion || page.Width < 1 || page.Height < 1 || index < 0 || index >= len(d.States) {
		return fail("INVALID_FRAME", "pptx")
	}
	nodes := page.Objects[:0]
	for _, o := range page.Objects {
		n := &o.Node
		if n.Alpha < .0001 || n.Kind == "edge" && n.Draw <= 0 {
			continue
		}
		b := f32box(n.Box)
		if b[0] > page.Width || b[1] > page.Height || b[0]+b[2] < 0 || b[1]+b[3] < 0 {
			continue
		}
		nodes = append(nodes, o)
		o.Name = cmp.Or(n.Name, o.Name, n.ID)
		o.Alt = cmp.Or(n.Alt, o.Alt)
		if len(o.Parents) == 0 {
			o.Parents = n.Parents
		}
		o.From, o.To, o.Anchor = n.From, n.To, n.Anchor
		o.Mask, o.Crop = n.Mask, n.Crop
		o.Key = d.officeKey(index, n.ID)
		regular := o.place()
		// Partial clipping cannot embed the original, possibly sensitive source.
		clipped := b[0] < -0.25 || b[1] < -0.25 || b[0]+b[2] > page.Width+.25 || b[1]+b[3] > page.Height+.25
		if o.Reason == "" {
			switch {
			case d.preserve(index, o):
				o.Reason = "PPTX_KEEP_APPEARANCE"
			case clipped:
				o.Reason = "PPTX_CLIPPED"
			case !regular && n.Kind == "shape" && o.Text == nil && d.Options.Native("path") && slices.Contains([]string{"", "rect", "diamond"}, n.Shape):
				o.MapKind = "projected"
				o.Hints = append(o.Hints, "PPTX_PROJECTED_PATH")
			case !regular || n.Back:
				o.Reason = "PPTX_PERSPECTIVE"
			case n.Kind == "edge":
				if !d.Options.Native("connector") || n.Draw < .999 {
					o.Reason = "PPTX_STATIC_CONNECTOR"
				} else {
					o.MapKind = "connector"
				}
			case n.Kind == "image":
				if !d.Options.Native("image") || !d.originalImage(o) {
					o.Reason = "PPTX_CROPPED_IMAGE"
				} else {
					o.MapKind = "image"
				}
			case (n.Kind == "text" || n.Kind == "shape" || n.Kind == "citation" || n.Kind == "reference" || n.Kind == "markdown") && len(o.Parts) == 0:
				kind := "text"
				if n.Kind == "shape" {
					kind = "shape"
				}
				if !d.Options.Native(kind) || o.Text != nil && !d.Options.Native("text") {
					o.Reason = "PPTX_KEEP_APPEARANCE"
				} else if n.Kind == "shape" && !slices.Contains([]string{"", "rect", "ellipse", "diamond", "pill", "triangle", "arrow", "line"}, n.Shape) {
					o.Reason = "PPTX_COMPLEX_SHAPE"
				} else if n.Text != "" && o.Text == nil {
					o.Reason = "PPTX_RICH_TEXT"
				} else if o.Text != nil && math.Abs(o.Scale-o.Box[2]/float64(n.Width)) > .02*o.Scale {
					o.Reason = "PPTX_DISTORTED_TEXT"
				} else {
					o.MapKind = kind
				}
			case n.Kind == "table" && o.Table != nil && validTable(o.Table) && d.Options.Native("table") && d.Options.Native("text") && math.Abs(o.Rotation) < .01:
				o.MapKind = "table"
			case len(o.Paths) > 0 && d.Options.Native("path") && validPaths(o.Paths):
				o.MapKind = "path"
			case len(o.Parts) > 0 && !slices.ContainsFunc(o.Parts, func(p *OfficeObject) bool {
				return p == nil || p.MapKind == "path" && (!d.Options.Native("path") || !validPaths(p.Paths))
			}) && d.Options.Native("group") && d.Options.Native("shape") && d.Options.Native("text"):
				o.MapKind = "parts"
				o.Hints = append(o.Hints, "PPTX_SHAPES_NOT_CHART")
			default:
				o.Reason = "PPTX_COMPLEX_" + strings.ToUpper(n.Kind)
			}
		}
		if o.MapKind == "" {
			o.MapKind = "raster"
			if layer != nil {
				raw, box, err := layer(o)
				if err != nil {
					return err
				}
				if len(raw) == 0 {
					return fail("ISOLATION_FAILED", "pptx", o.Key)
				}
				o.Visual = raw
				if o.Reason == "PPTX_COMPLEX_SVG" && o.Node.Alpha == 1 && o.Rotation == 0 && d.Options.Native("image") && n.Asset != "" && n.Fit != "cover" && !n.Crop && n.Mask == "" {
					if vector := d.vectorImage(o, box); len(vector) > 0 {
						o.Vector = vector
						o.MapKind = "vectorImage"
						o.Hints = append(o.Hints, "PPTX_SVG_PREVIEW")
					}
				}
				o.Box = box
				o.Rotation = 0
				o.Scale = 1
				o.MediaType = "image/png"
				// Alpha and rotation are already baked into the isolated layer.
				o.Node.Alpha = 1
			}
		}
		if !d.Options.Native("group") {
			o.Parents = nil
		}
	}
	page.Objects = nodes
	if page.SourceCount == 0 {
		page.SourceCount = len(nodes)
	}
	return nil
}

var svgSize = regexp.MustCompile(`\s(?:width|height|x|y)="[^"]*"`)

func (d *Delivery) vectorImage(o *OfficeObject, box [4]float64) []byte {
	n := o.Node
	asset := store.Obj(store.Obj(store.Obj(d.Plan.Doc["meta"])["x-assets"])[n.Asset])
	if asset["mediaType"] != "image/svg+xml" || n.Style["border"] != nil || n.Style["bg"] != nil || n.Style["padding"] != nil || n.Style["shadow"] != nil {
		return nil
	}
	encoded, e := assetPayload(asset)
	if e != nil || len(encoded) > 4<<20 {
		return nil
	}
	raw, e := base64.StdEncoding.DecodeString(encoded)
	if e != nil {
		return nil
	}
	data, e := store.SafeSVG(raw)
	if e != nil || !bytes.HasPrefix(data, []byte("<svg ")) || bytes.Contains(data, []byte("<desc")) || bytes.Contains(data, []byte("<title")) {
		return nil
	}
	head, body, ok := strings.Cut(string(data), ">")
	if !ok || !strings.Contains(head, "viewBox=") {
		return nil
	}
	head = svgSize.ReplaceAllString(head, "")
	return fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %g %g">%s x="%g" y="%g" width="%g" height="%g">%s</svg>`, box[2], box[3], head, o.Box[0]-box[0], o.Box[1]-box[1], o.Box[2], o.Box[3], body)
}
