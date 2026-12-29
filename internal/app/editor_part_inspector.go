package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// The sidebar and the floating bar target the same component of the
// selection. Keep this available when the floating bar has been hidden.
func (e *nativeEditor) partInspector() (string, func()) {
	if e.context == nil {
		return "", nil
	}
	e.context.generation.Get()
	if e.frame == nil || e.previewing.Get() {
		return "", nil
	}
	if e.componentScope.Get() == "" && e.part == nil && e.crop == nil && e.text == nil && len(e.selection) > 0 && !e.seq.isNextPose() {
		if t := e.targetTools(); t != nil && t.definition["atomic"] == true && t.instance != nil {
			return fmt.Sprintf("instance/%s/%d/%s", recID(t.instance), t.revision, t.id), t.parameterPanel
		}
	}
	if e.part == nil && e.crop == nil && (len(e.selection) != 1 || contextKind(e.stateAt().Elements[e.selection[0]]) != "table") {
		return "", nil
	}
	if e.seq != nil {
		e.seq.change.Get()
		if e.seq.active() && e.seq.pose == nil {
			return "", nil
		}
	}
	e.inline.Get()
	t := e.targetTools()
	if t == nil || t.blocked || len(t.ids) != 1 || t.child != nil && t.child.owner != t.id {
		return "", nil
	}
	n := e.frame.ByID(t.id)
	if n == nil {
		return "", nil
	}
	key := t.kind
	if t.child != nil {
		key += "\x00" + t.child.key
	}
	if n.Kind == "table" && (t.kind == "table" || t.kind == "tableCell") {
		tabs := e.context.tableTab
		if t.child != nil {
			tabs = e.context.cellTab
		}
		tab := tabs.Get()
		return key + "\x00" + tab, func() { t.tablePanel(n, tabs, tab) }
	}
	return key, func() { t.partPanel(n) }
}
func (t *contextTarget) partHint(v string) {
	ui.Text(v).Style(s.MinWidth(0), s.NoShrink(true), s.FontSize(12), s.SingleLine(true), s.TextColor(s.Palette.TextMuted)).Tooltip(v)
}
func (t *contextTarget) partPanel(n *stage.Node) {
	main, more := t.layout()
	t.textStatus()
	parent := t.T(contextKind(t.item))
	if t.x != nil && t.child != nil {
		parent += " · " + t.child.label
	}
	ui.Row().Style(centeredRow, s.NoShrink(true)).Children(func() {
		if len(main) > 0 && main[0] == "partBack" {
			t.drawTool(fittedTool{k: main[0], w: t.Metrics().Control})
			main = main[1:]
		}
		if t.x != nil || t.cropping != nil {
			ui.Text(parent).Style(fillRest, s.SingleLine(true), s.FontSize(13), s.TextColor(s.Palette.TextMuted)).Tooltip(parent)
			return
		}
		t.ToolKey(parent, false, func() {
			if t.valid() {
				t.clearPart()
				t.plane.Focus()
			}
		}).Tooltip(t.T("partBack"))
		if _, p := t.seriesParent(); p != nil {
			name := t.chartPartName(n, p)
			ui.Text("›").Style(s.TextColor(s.Palette.TextMuted))
			t.ToolKey(name, false, func() { t.runTool("partBack") }).Style(s.MinWidth(0), s.SingleLine(true)).Tooltip(name)
		}
	})
	ui.Text(t.label).Style(s.FontWeight(s.Bold), s.FontSize(15), s.SingleLine(true), s.MinWidth(0), s.NoShrink(true)).Tooltip(t.label)
	if t.cropping == nil && (n.Kind == "table" || n.Kind == "chart") {
		t.partData(n)
	}
	ui.Divider()
	// Wrapping keeps the same popovers and keyboard bindings at small widths.
	draw := func(keys []string) {
		if len(keys) == 0 {
			return
		}
		ui.Row().Style(centeredRow, s.Wrap(true), s.NoShrink(true), s.Gap(5)).Children(func() {
			for _, k := range keys {
				t.drawTool(fittedTool{k: k, w: t.measure(k, 540)})
			}
		})
	}
	if t.kind == "run" {
		main = append(slices.DeleteFunc(main, func(k string) bool { return k == "apply" }), "apply", "cancel")
		more = slices.DeleteFunc(more, func(k string) bool { return k == "cancel" })
	}
	draw(main)
	if len(more) > 0 {
		ui.Row().Style(centeredRow, s.NoShrink(true)).Children(func() { t.ToolMenu(t.T("more"), t.toolChoices(more), t.runTool) })
	}
}

func (t *contextTarget) partData(n *stage.Node) {
	id := store.Str(n.Dataset["id"])
	if id != "" {
		t.partHint(fmt.Sprintf(t.T("gridSource"), cmp.Or(store.Str(n.Dataset["title"]), id), len(store.GridBindings(t.h.doc.Read().Doc, id))))
	}
	source := func(r, c int) {
		if r >= 0 && c >= 0 {
			t.partHint(fmt.Sprintf(t.T("partSourceCell"), gridCellName(r, c), store.GridString(store.GridValue(n.Dataset, r, c))))
		}
	}
	if n.Kind == "chart" {
		p := t.chartPart(n)
		if p == nil {
			return
		}
		if row, col, ok := p.BoundCell(n); ok {
			source(store.GridIndex(n.Dataset, row, col))
		}
		if _, ok := store.Obj(n.Data["labelOverrides"])[p.Key]; ok {
			t.partHint(t.T("partLocalLabel"))
		}
		if len(store.Obj(store.Obj(n.Data["partStyles"])[p.Key])) > 0 {
			t.partHint(t.T("partLocalStyle"))
		} else {
			t.partHint(t.T("partSharedStyle"))
		}
	} else if sel := t.activeCell(); sel != nil {
		g := stage.TableGrid(n)
		a, ok := sel.area(g)
		if !ok {
			return
		}
		if !a.One() {
			t.partHint(fmt.Sprintf(t.T("partCount"), a.Count()))
			return
		}
		source(a.R, a.C)
		row, col := g.Keys(a.R, a.C)
		parts := []string{t.T("table")}
		add := func(key string, v any) {
			if len(store.Obj(v)) > 0 {
				parts = append(parts, t.T(key))
			}
		}
		if row == nil {
			add("gridHeader", n.Data["headerStyle"])
		}
		add("partColumnStyle", store.Obj(n.Data["columnStyles"])[col])
		if row != nil {
			add("partRowStyle", store.Obj(n.Data["rowStyles"])[store.Str(row)])
		}
		add("tableCell", store.Obj(n.Data["cellStyles"])[store.CellKey(row, col)])
		t.partHint(t.T("partCellLayers") + " · " + strings.Join(parts, " › "))
	}
}
