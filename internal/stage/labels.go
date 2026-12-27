package stage

import (
	"html"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type LabelPart struct {
	Key, Raw string
	Box      ui.Rect
	Style    store.O
	Fit      bool
}

func (l LabelPart) Node() Node {
	return Node{Kind: "text", Type: "text", Width: l.Box.W, Height: l.Box.H, Style: l.Style, Text: l.Raw, SourceText: l.Raw, AutoFit: l.Fit, Alpha: 1}
}
func (r *Renderer) partLabel(p *ui.Painter, n *Node, part LabelPart, alpha float32) {
	b := part.Box
	if b.W <= 0 || b.H <= 0 {
		return
	}
	node := part.Node()
	t := &node
	if n.EditKey == part.Key && n.EditText != nil {
		t = n.EditText
	}
	l := r.layout(t, b)
	p.Clip(b, 0, func() { l.draw(p, b.X, b.Y, colorOf(t.Style["color"], "#17223b", alpha)) })
}
func CaptionPart(key string, b ui.Rect, name string, st store.O, panel bool) LabelPart {
	scale := float32(.89)
	if panel {
		scale = .9
	}
	look := store.O{"fontSize": float64(value(st, "captionSize", value(st, "fontSize", 26)*scale)), "fontWeight": float64(value(st, "captionWeight", 400)), "color": st["color"], "textAlign": "center"}
	for _, k := range strings.Fields("color fontFamily letterSpacing lineHeight italic underline verticalAlign") {
		key := "caption" + strings.ToUpper(k[:1]) + k[1:]
		if store.Has(st, key) {
			look[k] = st[key]
		}
	}
	if st["captionAlign"] != nil {
		look["textAlign"] = st["captionAlign"]
	}
	raw := html.EscapeString(name)
	if st["captionText"] == name && store.Str(st["captionRich"]) != "" {
		raw = store.Str(st["captionRich"])
	}
	return LabelPart{key, raw, b, look, true}
}

type PicturePanel struct {
	Key                  string
	Index                int
	Item, Style          store.O
	Cell, Photo, Caption ui.Rect
}

func PicturePanels(n *Node) []PicturePanel {
	items := store.List(n.Data["items"])
	if len(items) == 0 {
		return nil
	}
	b, _ := ImageBounds(n)
	cols := max(1, min(12, int(value(n.Data, "columns", 2))))
	rows := (len(items) + cols - 1) / cols
	gap := max(0, value(n.Data, "gap", 14))
	w, h := (b.W-float32(cols-1)*gap)/float32(cols), (b.H-float32(rows-1)*gap)/float32(rows)
	if w <= 0 || h <= 0 {
		return nil
	}
	out := make([]PicturePanel, 0, len(items))
	for i, raw := range items {
		o := store.Obj(raw)
		cell := ui.Rect{X: b.X + float32(i%cols)*(w+gap), Y: b.Y + float32(i/cols)*(h+gap), W: w, H: h}
		st := n.Style
		if s := store.Obj(o["style"]); len(s) > 0 {
			st = store.With(st, s)
		}
		photo, cap := SplitCaption(cell, store.Str(o["caption"]), st, true)
		key := store.Str(o["id"])
		if key == "" {
			key = strconv.Itoa(i)
		}
		out = append(out, PicturePanel{key, i, o, st, cell, photo, cap})
	}
	return out
}
func (p PicturePanel) Label() LabelPart {
	return CaptionPart("panel:"+p.Key, p.Caption, store.Str(p.Item["caption"]), p.Style, true)
}
func (p PicturePanel) Node() Node {
	return Node{Kind: "image", Type: "image", Asset: store.Str(p.Item["assetId"]), Alt: store.Str(p.Item["alt"]), Fit: store.Str(p.Item["fit"]), CropRect: store.Obj(p.Item["crop"]), Alpha: 1, Style: p.Style, Mask: store.Str(p.Item["mask"])}
}
func (r *Renderer) figure(p *ui.Painter, n *Node, b ui.Rect) {
	panels := PicturePanels(n)
	for _, panel := range panels {
		i := panel.Index
		a := n.Alpha * itemAlpha(n, i, len(panels), store.Str(panel.Item["id"]))
		if a <= 0 || n.EditKey == "hidePanel:"+panel.Key {
			continue
		}
		if panel.Caption.H > 0 {
			r.partLabel(p, n, panel.Label(), a)
		}
		node := panel.Node()
		node.Alpha = a
		r.picture(p, &node, panel.Photo)
		if n.Data["numbering"] == "none" {
			continue
		}
		v := string(rune('A' + i%26))
		if n.Data["numbering"] == "number" {
			v = strconv.Itoa(i + 1)
		}
		size := value(n.Style, "fontSize", 26)
		cell := panel.Photo
		label := ui.Rect{X: cell.X, Y: cell.Y, W: min(cell.W*.26, size*1.45), H: min(cell.H*.3, size*1.35)}
		p.Fill(label, s.RGBA(255, 255, 255, a*.94), 3)
		r.Label(p, label, v, size, 700, s.RGBA(28, 39, 58, a), "center")
	}
}
