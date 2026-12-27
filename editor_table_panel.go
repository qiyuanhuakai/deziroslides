package main

import (
	"cmp"
	"fmt"
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type tableInspector struct {
	*contextTarget
	g    stage.TableLayout
	area stage.CellRange
	sel  *tableChoice
}

func (t *contextTarget) tablePanel(n *stage.Node, tabs *ui.Signal[string], tab string) {
	g := stage.TableGrid(n)
	sel := t.activeCell()
	a, ok := sel.area(g)
	if !ok {
		t.partHint(t.T("table"))
		t.Button(t.T("gridData"), false, false, func() { t.runTool("gridData") })
		return
	}
	// The selection can extend on a Shift click without replacing the part.
	// Bind a field to exactly the range that was displayed when it opened.
	if sel != nil {
		frozen := *sel
		sel = &frozen
	}
	p := tableInspector{contextTarget: t, g: g, sel: sel, area: a}
	ui.Row().Style(centeredRow, s.NoShrink(true)).Children(func() {
		if sel != nil {
			t.drawTool(fittedTool{k: "partBack", w: t.Metrics().Control})
		}
		name := t.T("table")
		if sel != nil {
			name = t.label
		}
		ui.Text(name).Style(fillRest, s.SingleLine(true), s.FontSize(15), s.FontWeight(s.Bold)).Tooltip(name)
		t.partHint(fmt.Sprintf(t.T("gridCount"), a.LastR-a.R+1, a.LastC-a.C+1))
		t.ToolIcon("table", t.T("gridData"), false, false, func() { t.runTool("gridData") }).Tooltip(t.T("gridData"))
	})
	t.PanelTabs("gridPanel", []string{"gridDesign", "tableCell", "gridLayout"}, tabs, nil)
	switch tab {
	case "gridDesign":
		p.design()
	case "tableCell":
		p.cell()
	case "gridLayout":
		p.layoutPanel()
	}
}

func (p tableInspector) current() bool {
	if !p.valid() || p.blocked || p.cv.ReadOnly || p.frame == nil || p.frame.ByID(p.id) == nil || p.h.doc.Read().Revision != p.revision {
		return false
	}
	live := p.activeCell()
	if p.sel == nil {
		return live == nil
	}
	return live != nil && *live == *p.sel
}
func (p tableInspector) patch(data O) {
	if p.current() {
		p.fail(p.localData(p.id, O{"data": data}))
	}
}
func (p tableInspector) format(delta O) {
	if !p.current() {
		return
	}
	if p.sel != nil && p.sel.scope == "cell" && p.area.Count() > 50000 {
		p.notify(p.T("LIMIT_EXCEEDED"))
		return
	}
	p.patch(cellStyles(p.g, p.sel, delta, true))
}
func (p tableInspector) heading(key string) {
	ui.Text(p.T(key)).Style(s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Bold), s.NoShrink(true)).Tooltip(p.T(key))
}
func (p tableInspector) row(key string, content func()) {
	ui.Row().Style(centeredRow, s.NoShrink(true)).Children(func() {
		ui.Text(p.T(key)).Style(fillRest, s.SingleLine(true), s.FontSize(13), s.TextColor(s.Palette.TextMuted)).Tooltip(p.T(key))
		content()
	})
}
func (p tableInspector) pair(left, right func()) {
	ui.Row().Style(centeredRow, s.NoShrink(true)).Children(func() {
		for _, fn := range []func(){left, right} {
			ui.Column().Style(fillRest, s.Gap(4), s.Align(s.Stretch)).Children(fn)
		}
	})
}
func (p tableInspector) button(key, id string, disabled bool) {
	label := p.T(key)
	p.Button(label, false, disabled, func() {
		if p.current() {
			p.runTool(id)
		}
	}).Style(s.MinWidth(0), s.Padding(0, 5), s.SingleLine(true), s.FontSize(13)).Tooltip(label)
}
func (p tableInspector) number(key string, value float64, mixed bool, lo, hi float64, apply func(float64)) {
	label := p.T(key)
	p.partHint(label)
	raw := numStr(math.Round(value*100) / 100)
	if mixed {
		raw = ""
	}
	p.ToolNumber(label, raw, mixed, func(s string) {
		if !p.current() {
			return
		}
		val, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil || math.IsNaN(val) || val < lo || val > hi {
			p.notify(p.T("invalid"))
			return
		}
		apply(val)
	}).Style(s.Width(s.Fill))
}
func (p tableInspector) field(key, initial string, fn func(string)) {
	value := ui.NewSignal(initial)
	field := p.Field(p.T(key), value)
	field.Style(s.Width(s.Fill), s.MinWidth(0))
	controls.BindFieldCommit(ui.Current(), field, value, func() bool { return !p.current() }, func(next string) {
		if p.current() && next != initial {
			fn(next)
		}
	})
}
func (p tableInspector) swatch(key, raw, fallback string, fn func(string)) {
	p.row(key, func() {
		label := p.T(key)
		col, err := s.ParseHex(raw)
		if err != nil {
			col = s.Hex(fallback)
		}
		open := ui.NewSignal(false)
		button := ui.ButtonBase().Label(label).FocusRing(true).Style(s.Width(117), s.Height(p.Metrics().Control), s.Radius(7), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Padding(0, 6), s.Cursor(s.CursorPointer)).Tooltip(label).OnClick(func() { open.Set(true) })
		button.Children(func() {
			ui.Row().Style(centeredRow, s.Grow(1)).Children(func() {
				ui.Box().Style(s.Width(17), s.Height(17), s.Radius(4), s.Background(col), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
				ui.Text(cmp.Or(raw, p.T("gridAutoDigits"))).Style(fillRest, s.FontSize(12), s.SingleLine(true))
			})
		})
		ui.Popover(button, open, func(panel ui.Element) {
			panel.Style(s.Width(265), s.Padding(10), s.Gap(8), s.Align(s.Stretch))
			p.heading(key)
			picked := ui.NewSignal(col)
			commit := func(v string) {
				open.Set(false)
				if p.current() {
					fn(v)
				}
			}
			ui.Row().Style(centeredRow, s.Gap(5)).Children(func() {
				for _, v := range contextPalette {
					ui.ButtonBase().Label(v).FocusRing(true).Style(s.Width(22), s.Height(22), s.Radius(5), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Hex(v))).OnClick(func() { commit(v) })
				}
			})
			ui.ColorPicker(picked).Label(label)
			ui.Row().Style(centeredRow).Children(func() {
				p.ToolValue(p.T("resetColor"), func() { commit("") })
				ui.Spacer()
				p.Button(p.T("apply"), true, false, func() { commit(hexColorTool(picked.Peek())) })
			})
		})
	})
}

func (p tableInspector) design() {
	n := p.g.Node
	cfg := n.Data
	p.heading("gridStyle")
	selected := "plain"
	for _, k := range []string{"noBorders", "threeLine", "bandRows", "bandColumns"} {
		if cfg[k] == true {
			selected = k
			break
		}
	}
	if selected == "bandRows" && cfg["headerColor"] == "#4386ef38" {
		selected = "theme"
	}
	p.styleSamples(selected)
	p.Toggle(p.T("gridShowHeader"), cfg["header"] != false, func(bool) {
		if !p.current() {
			return
		}
		p.runTool("gridHeader")
		if p.sel != nil && p.area.R == 0 {
			p.clearPart()
		}
	})
	for _, k := range []string{"gridBandRows", "gridBandCols"} {
		field := map[string]string{"gridBandRows": "bandRows", "gridBandCols": "bandColumns"}[k]
		p.Toggle(p.T(k), cfg[field] == true, func(on bool) { p.patch(store.With(cfg, O{field: on})) })
	}
	for _, field := range []string{"headerColor", "gridColor"} {
		label := "gridHeadFill"
		if field == "gridColor" {
			label = "gridLineColor"
		}
		p.swatch(label, store.Str(cfg[field]), "#8190a7", func(v string) {
			p.patch(store.With(cfg, O{field: optionalPaint(v)}))
		})
	}
	ui.Divider()
	p.heading("gridSectionLabels")
	p.partData(n)
	p.pair(func() { p.button("gridData", "gridData", false) }, func() {
		p.ToolDropdown(p.T("gridNote"), p.childTools("gridNote"), p.runTool).Style(s.MinWidth(0))
	})
	ui.Divider()
	p.heading("gridProperties")
	p.Toggle(p.T("visible"), p.item["visible"] != false, func(on bool) {
		if p.current() {
			p.do("visible", strconv.FormatBool(on))
		}
	})
	p.pair(func() {
		p.number("opacity", store.Num(p.item["opacity"], 1), false, 0, 1, func(v float64) { p.fail(p.localData(p.id, O{"opacity": v})) })
	}, func() {
		p.number("rotateZ", store.Num(p.item["rotateZ"], 0), false, -36000, 36000, func(v float64) { p.do("prop.rotateZ", numStr(v)) })
	})
}
func optionalPaint(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (p tableInspector) cell() {
	g, a := p.g, p.area
	st := g.Style(a.R, a.C)
	if p.sel == nil || p.sel.scope == "table" {
		p.heading("gridTableScope")
		st = store.Obj(g.Node.Data["cellStyle"])
	} else {
		p.heading("gridCellScope")
		p.partData(g.Node)
		if !a.One() {
			p.partHint(fmt.Sprintf(p.T("gridRefHint"), gridCellName(a.R, a.C)))
		}
		if a.One() {
			source := g.Node.Dataset
			pos := anchorAt(g, a.R, a.C)
			raw := store.GridString(store.GridValue(source, a.R, a.C))
			if !store.GridReadOnly(source) && !store.GridReadOnly(store.GridRow(source, a.R)) && !store.GridReadOnly(store.GridColumn(source, a.C)) && !strings.ContainsAny(raw, "\n\r") {
				p.field("gridValue", raw, func(next string) {
					p.fail(p.gridEdit(g.Node, gridBatch{edits: []any{pos.set(source, next)}}))
				})
			}
		}
	}
	// Use effective values at the reference cell, but edit only the chosen
	// style layer. Higher-precedence styles and inline spans stay intact.
	font := store.TextFormatting([]O{{"style": store.With(g.Node.Style, st)}})
	weight := store.Num(st["fontWeight"], store.Num(g.Node.Style["fontWeight"], 400))
	if a.R == 0 && p.sel != nil && p.sel.scope != "table" && st["fontWeight"] == nil {
		weight = 650
	}
	if st["bold"] == true {
		weight = 700
	} else if st["bold"] == false {
		weight = 400
	}
	if len(p.h.fonts) > 0 {
		family := ui.NewSignal(font.Family)
		p.FontPicker(family, p.h.fonts)
		ui.Watch(family.Get, func(next, prev string) {
			if prev != "" && next != "" && next != prev {
				p.format(O{"fontFamily": next})
			}
		})
	} else {
		p.field("fontFamily", font.Family, func(f string) { p.format(O{"fontFamily": optionalPaint(strings.TrimSpace(f))}) })
	}
	ui.Row().Style(centeredRow, s.NoShrink(true)).Children(func() {
		p.ToolNumber(p.T("fontSize"), p.displaySize(font.Size), false, func(raw string) {
			v, err := strconv.ParseFloat(raw, 64)
			if p.SizeUnit() == "pt" {
				v /= 0.75
			}
			if err != nil || math.IsNaN(v) || v <= 0 || v > 2048 {
				p.notify(p.T("invalid"))
				return
			}
			p.format(O{"fontSize": math.Round(v*1e6) / 1e6})
		}).Style(fillRest)
		p.ToolKey(p.SizeUnit(), false, func() { p.runTool("fontUnit") }).Label(p.T("fontUnit")).Tooltip(p.T("fontUnit"))
		for _, k := range []string{"bold", "italic", "underline"} {
			active := st[k] == true || st[k] == nil && g.Node.Style[k] == true
			if k == "bold" {
				active = weight >= 600
			}
			p.ToolIcon(k, p.T(k), active, false, func() {
				if k == "bold" {
					p.format(O{"fontWeight": map[bool]int{true: 400, false: 700}[active]})
				} else {
					p.format(O{k: !active})
				}
			}).Tooltip(p.T(k))
		}
	})
	p.swatch("color", font.Color, "#17223b", func(v string) { p.format(O{"color": optionalPaint(v)}) })
	p.swatch("bg", store.Str(st["bg"]), "#ffffff", func(v string) { p.format(O{"bg": optionalPaint(v)}) })
	p.pair(func() {
		p.partHint(p.T("gridAlignX"))
		p.Select(p.T("gridAlignX"), "paragraphAlign="+cmp.Or(store.Str(st["align"]), store.Str(g.Node.Style["textAlign"]), "center"), p.childTools("paragraphAlign"), func(id string) { p.format(O{"textAlign": strings.TrimPrefix(id, "paragraphAlign=")}) })
	}, func() {
		p.partHint(p.T("gridAlignY"))
		p.Select(p.T("gridAlignY"), "verticalAlign="+cmp.Or(store.Str(st["verticalAlign"]), store.Str(g.Node.Style["verticalAlign"]), "middle"), p.childTools("verticalAlign"), func(id string) { p.format(O{"verticalAlign": strings.TrimPrefix(id, "verticalAlign=")}) })
	})
	p.Toggle(p.T("gridWrap"), st["wrap"] != false, func(v bool) { p.format(O{"wrap": v}) })
	ui.Divider()
	p.heading("gridNumber")
	p.pair(func() {
		p.partHint(p.T("gridDecimals"))
		items := []desktop.Choice{{ID: "-1", Label: p.T("gridAutoDigits")}}
		for i := 0; i <= 12; i++ {
			items = append(items, desktop.Choice{ID: strconv.Itoa(i), Label: strconv.Itoa(i)})
		}
		p.Select(p.T("gridDecimals"), strconv.Itoa(int(store.Num(st["precision"], -1))), items, func(raw string) { v, _ := strconv.Atoi(raw); p.format(O{"precision": v}) })
	}, func() {
		p.partHint(p.T("gridUnit"))
		p.field("gridUnit", store.Str(st["unit"]), func(next string) { p.format(O{"unit": next}) })
	})
	p.Toggle(p.T("gridPercent"), st["percent"] == true, func(v bool) { p.format(O{"percent": v}) })
	padding := func(label, k string, f float64) func() {
		return func() {
			p.number(label, store.Num(st[k], store.Num(g.Node.Data[k], font.Size*f)), false, 0, 1000, func(v float64) { p.format(O{k: v}) })
		}
	}
	p.pair(padding("gridPadX", "paddingX", .52), padding("gridPadY", "paddingY", .22))
	reset := "gridReset"
	if p.sel != nil && p.sel.scope != "table" {
		reset = "gridCellReset"
	}
	p.button(reset, "gridReset", false)
}

func (p tableInspector) layoutPanel() {
	n, a := p.g.Node, p.area
	p.heading("gridSize")
	p.Toggle(p.T("gridFixed"), n.Data["fixed"] == true, func(fixed bool) { p.patch(store.With(n.Data, O{"fixed": fixed})) })
	size := func(label, axis string, start, end int) func() {
		return func() {
			sizes, _ := tableSizes(p.g, axis)
			mixed := false
			for i := start + 1; i <= end; i++ {
				if math.Abs(float64(sizes[i]-sizes[start])) > .01 {
					mixed = true
					break
				}
			}
			p.number(label, float64(sizes[start]), mixed, 1, 100000, func(v float64) {
				patch, ok := tableSizePatch(p.g, axis, start, end, float32(v))
				if !ok {
					p.notify(p.T("gridFixedHint"))
					return
				}
				p.fail(p.localData(p.id, patch))
			})
		}
	}
	p.pair(size("gridColWidth", "widths", a.C, a.LastC), size("gridRowHeight", "heights", a.R, a.LastR))
	p.pair(func() {
		p.ToolDropdown(p.T("gridAutoFit"), p.childTools("gridSize"), p.runTool).Style(s.MinWidth(0), s.Padding(0, 3))
	}, func() {
		p.ToolDropdown(p.T("gridMember"), p.childTools("gridMember"), p.runTool).Style(s.MinWidth(0), s.Padding(0, 3))
	})
	if p.sel != nil {
		merge := p.g.Span(a.R, a.C)
		overlapping := false
		for _, m := range p.g.Merges {
			if a.Intersects(m) {
				overlapping = true
				break
			}
		}
		p.pair(func() { p.button("gridMerge", "gridMerge", a.One() || a == merge || a.R == 0 && a.LastR > 0) }, func() { p.button("gridSplit", "gridSplit", !overlapping) })
	} else {
		p.button("gridCell", "gridCell", false)
	}
	ui.Divider()
	p.heading("gridBorders")
	edge := store.Obj(store.Obj(p.g.Style(a.R, a.C)["edges"])["top"])
	place, pattern := "all", cmp.Or(store.Str(edge["pattern"]), "solid")
	if pattern == "none" {
		pattern = "solid"
	}
	p.pair(func() {
		p.Select(p.T("gridBorderPlace"), place, p.gridChoice("all:gridAll outside:gridOutside inside:gridInside top:alignTop bottom:alignBottom left:alignLeft right:alignRight clear:gridErase"), func(v string) { place = v })
	}, func() {
		p.Select(p.T("gridLine"), pattern, p.gridChoice("solid:gridSolid dash:gridDash dot:gridDot"), func(v string) { pattern = v })
	})
	weight := ui.NewSignal(numStr(store.Num(edge["width"], 1)))
	color := ui.NewSignal(cmp.Or(store.Str(edge["color"]), store.Str(n.Data["gridColor"]), "#8190a7"))
	p.row("lineWeight", func() { p.Field(p.T("lineWeight"), weight).Style(s.Width(90)) })
	ui.Dynamic(func() {
		p.swatch("gridEdgeColor", color.Get(), "#8190a7", func(v string) { color.Set(cmp.Or(v, "#8190a7")) })
	})
	p.Button(p.T("gridBorderApply"), false, a.Count() > 50000, func() {
		if !p.current() || a.Count() > 50000 {
			return
		}
		w, err := strconv.ParseFloat(weight.Peek(), 64)
		if place == "clear" {
			w, err = 0, nil
		}
		if err != nil || math.IsNaN(w) || w < 0 || w > 64 {
			p.notify(p.T("invalid"))
			return
		}
		p.patch(tableBorders(p.g, a, place, O{"pattern": pattern, "width": w, "color": color.Peek()}))
	})
	ui.Divider()
	p.heading("geometry")
	coords := func(k string) func() {
		return func() {
			lo := -100000.
			if k == "w" || k == "h" {
				lo = 1
			}
			label := cmp.Or(map[string]string{"w": "gridBoxW", "h": "gridBoxH"}[k], k)
			p.number(label, store.Num(p.item[k], 0), false, lo, 100000, func(v float64) { p.do("prop."+k, numStr(v)) })
		}
	}
	p.pair(coords("x"), coords("y"))
	p.pair(coords("w"), coords("h"))
	p.button("gridSetBounds", "precision", false)
}

func (p tableInspector) gridChoice(items string) []desktop.Choice {
	var result []desktop.Choice
	for _, entry := range strings.Fields(items) {
		k, label, _ := strings.Cut(entry, ":")
		result = append(result, desktop.Choice{ID: k, Label: p.T(label)})
	}
	return result
}

// Preserve unselected sizes in flexible mode. At a fixed outer size distribute
// remaining space proportionally and reject impossible inputs as one transaction.
func tableSizePatch(g stage.TableLayout, axis string, start, end int, size float32) (O, bool) {
	values, first := tableSizes(g, axis)
	if start < first || end < start || end >= len(values) || size < 1 || size > 100000 || math.IsNaN(float64(size)) {
		return nil, false
	}
	var delta, other float32
	for i := first; i < len(values); i++ {
		if i >= start && i <= end {
			delta += size - values[i]
			values[i] = size
		} else {
			other += values[i]
		}
	}
	patch := O{}
	if g.Node.Data["fixed"] == true {
		if other <= 0 || other <= delta {
			return nil, false
		}
		for i := first; i < len(values); i++ {
			if i < start || i > end {
				values[i] *= (other - delta) / other
				if values[i] < 1 {
					return nil, false
				}
			}
		}
	} else if axis == "widths" {
		patch["w"] = float64(g.Node.Width + delta)
	} else {
		patch["h"] = float64(g.Node.Height + delta)
	}
	patch["data"] = gridDimensions(g, axis, values)
	return patch, true
}

func (p tableInspector) styleSamples(selected string) {
	choices := p.childTools("gridStyle")
	for start := 0; start < len(choices); start += 3 {
		ui.Row().Style(centeredRow, s.NoShrink(true)).Children(func() {
			for _, item := range choices[start:min(start+3, len(choices))] {
				k := strings.TrimPrefix(item.ID, "gridStyle=")
				ink := s.Hex(p.cv.Theme.Border)
				head := s.Hex(p.cv.Theme.Accent)
				band := head
				band.A = 55
				btn := ui.ButtonBase().Label(item.Label).FocusRing(true).Tooltip(item.Label).Style(fillRest, s.Cursor(s.CursorPointer), s.Height(54), s.Radius(7), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.Border)))
				if k == selected {
					btn.Style(s.BorderColor(s.Palette.Accent), s.Background(s.Hex(p.cv.Theme.Selected)))
				}
				btn.OnClick(func() {
					if p.current() {
						p.runTool(item.ID)
					}
				})
				btn.Children(func() {
					ui.Column().PassThrough(true).Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(2)).Children(func() {
						ui.Box().Style(s.Width(43), s.Height(25)).Draw(func(b *ui.Painter, r ui.Rect) {
							for i := 0; i < 4; i++ {
								for j := 0; j < 3; j++ {
									x, y := r.X+1+14*float32(j), r.Y+1+6*float32(i)
									if k == "theme" && i == 0 {
										b.Fill(ui.Rect{X: x, Y: y, W: 13, H: 5}, head, 0)
									} else if k == "bandRows" && i%2 == 0 || k == "bandColumns" && j == 1 || k == "theme" && i == 2 {
										b.Fill(ui.Rect{X: x, Y: y, W: 13, H: 5}, band, 0)
									}
									if k == "noBorders" || k == "threeLine" {
										b.Fill(ui.Rect{X: x + 3, Y: y + 2, W: 7, H: 1}, ink, 0)
									}
								}
							}
							if k != "noBorders" {
								for i := 0; i < 5; i++ {
									if k == "threeLine" && i > 1 && i < 4 {
										continue
									}
									b.Fill(ui.Rect{X: r.X, Y: r.Y + 6*float32(i), W: 43, H: 1}, ink, 0)
								}
								if k != "threeLine" {
									for i := 0; i < 4; i++ {
										b.Fill(ui.Rect{X: r.X + 14*float32(i), Y: r.Y, W: 1, H: 25}, ink, 0)
									}
								}
							}
						})
						ui.Text(item.Label).Style(s.FontSize(11), s.SingleLine(true), s.MinWidth(0))
					})
				})
			}
		})
	}
}
