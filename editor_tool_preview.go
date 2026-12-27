package main

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	rt "github.com/egoist/mygo/ui/richtext"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Only copy visible nodes being previewed. Neither the authored plan nor a
// pending rich text selection is changed before Apply.
type toolPreview struct {
	owner       *contextTarget
	base, frame *stage.Delta
}

func (t *contextTarget) endPreview() {
	if c := t.context; c != nil && c.preview != nil && c.preview.owner == t {
		c.preview = nil
		t.repaint()
	}
}
func (t *contextTarget) previewNodes(change func(*stage.Node)) {
	if !t.valid() || t.context == nil || t.blocked {
		return
	}
	base := t.contentFrame()
	if base == nil {
		return
	}
	shown := *base
	shown.Nodes = slices.Clone(shown.Nodes)
	for i, src := range shown.Nodes {
		if src.Master || !slices.Contains(t.ids, src.ID) {
			continue
		}
		node := *src
		node.DraftText()
		node.Style = maps.Clone(src.Style)
		if node.Style == nil {
			node.Style = O{}
		}
		change(&node)
		shown.Nodes[i] = &node
	}
	t.context.preview = &toolPreview{t, t.frame, &shown}
	t.repaint()
}
func (t *contextTarget) previewColor(key, v string) {
	if key == "stroke" {
		key = "color"
	}
	c, err := s.ParseHex(v)
	if err != nil {
		return
	}
	if n := t.frame.ByID(t.id); n != nil && n.Kind == "chart" && t.x == nil {
		if part := t.chartPart(n); part != nil {
			_ = t.previewChart(n, chartPartStyle(n.Data, part.Key, O{key: v}), n.Dataset)
			return
		}
	}
	t.previewNodes(func(node *stage.Node) {
		if node.Kind == "table" && t.activeCell() != nil && t.x == nil {
			g := stage.TableGrid(node)
			if a, ok := t.activeCell().area(g); ok && a.Count() < 5000 {
				node.Data = cellStyles(g, t.activeCell(), O{key: v}, true)
			}
			return
		}
		if (key == "highlight" || key == "color") && (node.Type == "text" || node.Type == "shape") && node.Kind != "code" {
			text := stage.ParseText(cmp.Or(node.SourceText, node.Text), float32(store.Num(node.Style["fontSize"], 26)))
			a, b := 0, text.Len()
			if t.x != nil {
				text = t.x.doc.Text()
				a, b = t.x.span()
			}
			if a == b {
				return
			}
			text = text.Format(a, b, func(attr *rt.Attributes) {
				if key == "highlight" {
					attr.Background = c
				} else {
					attr.Color = c
				}
			})
			node.SourceText = stage.EncodeText(text)
			node.Text = node.SourceText
			return
		}
		node.Style[key] = v
		if key == "border" && store.Num(node.Style["borderWidth"], 2) == 0 {
			node.Style["borderWidth"] = 2.
		}
	})
}
func (t *contextTarget) textStatus() {
	if (t.kind != "text" && t.kind != "run" && t.kind != "dateTime" && t.kind != "shape") || t.renderer == nil {
		return
	}
	n := t.frame.ByID(t.id)
	if t.x != nil {
		n = t.x.node()
	}
	if n == nil || n.Text == "" && n.SourceText == "" {
		return
	}
	if t.mode() == "shrink" {
		ratio := t.renderer.Metrics(n).Scale
		if ratio > 0 && ratio < 1 {
			size := float64(ratio) * store.Num(n.Style["fontSize"], 26)
			t.label += " · " + t.T("boxEffective") + " " + t.displaySize(math.Round(size*10)/10) + t.SizeUnit()
		}
	}
	if t.renderer.Overflow(n) {
		t.label = "! " + t.T("boxOver") + " · " + t.label
	}
}

const roleResetKeys = "fontFamily fontWeight fontSize color lineHeight italic underline letterSpacing"

func (t *contextTarget) roleLook(id string) O {
	return t.boxStyle(O{"role": id})
}
func (t *contextTarget) rolePicker(label string, w float32) {
	open := ui.NewSignal(false)
	name := label
	if role := store.Str(t.item["x-role"]); slices.Contains(roleNames, role) {
		name = t.T("role." + role)
	}
	button := t.ToolKey(name, false, func() { open.Set(true) }).Label(label).Tooltip(label).Style(s.Width(w), s.Overflow(s.Clip))
	ui.Popover(button, open, func(panel ui.Element) {
		panel.Style(s.Width(226), s.Gap(3), s.Align(s.Stretch), s.Padding(8))
		ui.OnCleanup(t.endPreview)
		for _, choice := range t.childTools("textStyles") {
			_, id, _ := strings.Cut(choice.ID, "=")
			style := t.roleLook(id)
			title := choice.Label
			if choice.Selected {
				title = "✓ " + title
			}
			size := max(12., min(22., store.Num(style["fontSize"], 26)*.5))
			t.ToolKey(title, choice.Selected, func() { t.endPreview(); open.Set(false); t.runTool(choice.ID) }).OnHover(func(on bool) {
				if on {
					t.previewNodes(func(n *stage.Node) {
						for _, k := range strings.Fields(roleResetKeys) {
							delete(n.Style, k)
						}
						maps.Copy(n.Style, styleOnly(style, roleResetKeys))
					})
				} else {
					t.endPreview()
				}
			}).Style(s.Justify(s.Start), s.Height(33), s.FontSize(float32(size)), s.Italic(style["italic"] == true), s.FontWeight(s.Weight(stage.FontWeight(style))))
		}
	})
}
