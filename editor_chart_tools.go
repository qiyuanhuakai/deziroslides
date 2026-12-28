package main

import (
	"cmp"
	"errors"
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"slices"
	"strconv"
	"strings"
)

func (t *contextTarget) chartTool(k, v string) bool {
	n := t.frame.ByID(t.id)
	if n == nil || n.Kind != "chart" {
		return false
	}
	p := t.chartPart(n)
	var cfg O
	switch k {
	case "chartCurrent":
		t.selectChartPart(n, v)
		return true
	case "chartElements":
		t.chartElements(n)
		return true
	case "chartSource":
		if p == nil {
			return true
		}
		row, col, ok := p.BoundCell(n)
		if !ok {
			t.notify(t.T("chartUnbound"))
			return true
		}
		t.gridSource(n, gridAnchor{row, col}, p.Key)
		return true
	case "chartAxis":
		t.axisDialog(n)
		return true
	case "chartOptions":
		t.plotDialog(n, p)
		return true
	case "chartSwitch":
		t.changePlot(n, v)
		return true
	case "chartReset":
		if p == nil {
			cfg = store.With(n.Data, O{"partStyles": O{}, "seriesStyles": O{}, "labelOverrides": O{}, "colors": O{}, "palette": []any{}, "gap": .27, "startAngle": 0})
		} else {
			cfg = t.chartRemove(n.Data, p.Key, "partStyles")
		}
	case "chartAuto":
		if p != nil {
			cfg = t.chartRemove(n.Data, p.Key, "labelOverrides")
		}
	case "chartMoveBack":
		if p != nil {
			cfg = chartPartStyle(n.Data, p.Key, O{"dx": nil, "dy": nil, "angle": nil})
		}
	case "chartTemplate":
		patch := O{"palette": []any{}}
		switch v {
		case "ink":
			patch["palette"] = []any{"#203353", "#5274AC", "#408A8B", "#9CA8B9"}
		case "contrast":
			patch["palette"] = []any{"#0067A2", "#E77418", "#148267", "#8D429E", "#B5463E"}
		case "compact":
			patch["legend"] = false
			patch["gap"] = .14
			patch["values"] = true
		case "academic":
			patch["legend"] = true
			patch["grid"] = true
			patch["gap"] = .26
			patch["values"] = false
		}
		cfg = store.With(n.Data, patch)
	case "chartHighlight":
		if p != nil && p.Row != "" {
			cfg = store.With(n.Data, O{"emphasis": []any{p.Row}})
			if slices.Contains(store.List(n.Data["emphasis"]), any(p.Row)) {
				cfg["emphasis"] = []any{}
			}
		}
	case "chartTranspose":
		cfg = store.With(n.Data, O{"transpose": n.Data["transpose"] != true})
	default:
		return false
	}
	if cfg != nil {
		t.fail(t.localData(n.ID, O{"data": cfg}))
	}
	return true
}
func (t *contextTarget) chartRemove(cfg O, key, mapKey string) O {
	out, labels := nestedStyles(cfg, mapKey)
	delete(labels, key)
	return out
}
func (t *contextTarget) gridSource(n *stage.Node, pos gridAnchor, key string) {
	r, c := pos.index(stage.TableGrid(n))
	if r < 0 || c < 0 {
		return
	}
	d := t.newDialog("chartSource", 412)
	var field *inputValue
	var restore *ui.Signal[bool]
	d.build = func() {
		d.hint(fmt.Sprintf(d.T("gridSource"), cmp.Or(store.Str(n.Dataset["title"]), store.Str(n.Dataset["id"])), len(store.GridBindings(t.h.doc.Read().Doc, store.Str(n.Dataset["id"])))))
		d.hint(gridCellName(r, c) + " · " + pos.row + " / " + pos.col)
		if t.inTime() {
			if f := t.clockSource(n.ID, "datasetId"); f.OpID != "" {
				d.hint(fmt.Sprintf(d.T("gridBinding"), f.StepID, f.OpID))
			}
		}
		field = d.field("gridValue", store.GridString(store.GridValue(n.Dataset, r, c)))
		if store.Obj(n.Data["labelOverrides"])[key] != nil {
			restore = d.flag("chartAuto", true)
		}
	}
	d.apply = func() error {
		if !t.valid() {
			return errors.New("CONFLICT")
		}
		edit := gridBatch{edits: []any{pos.set(n.Dataset, field.Peek())}}
		if restore != nil && restore.Peek() {
			edit.patch = t.chartRemove(n.Data, key, "labelOverrides")
		}
		if _, err := store.EditGrid(n.Dataset, edit.edits); err != nil {
			return err
		}
		err := t.gridEdit(n, edit)
		if err == errDataDialog {
			return nil
		}
		return err
	}
	d.show()
}
func (t *contextTarget) chartElements(n *stage.Node) {
	d := t.newDialog("chartElements", 467)
	cfg := n.Data
	fields := []string{"title", "legend", "axes", "grid", "xTitle", "yTitle", "values", "note", "source"}
	flags := map[string]*ui.Signal[bool]{}
	var errorsCol *inputValue
	showName := func(k string) string { return "show" + strings.ToUpper(k[:1]) + k[1:] }
	visible := func(k string) bool {
		switch k {
		case "grid", "legend", "axes":
			return cfg[k] != false
		case "values":
			return cfg[k] == true
		case "xTitle":
			if cfg["chartType"] == "scatter" {
				return cfg["showXTitle"] != false
			}
		}
		return store.Str(cfg[k]) != "" && cfg[showName(k)] != false
	}
	colOptions := []desktop.Choice{{ID: "", Label: t.T("none")}}
	for i, v := range store.List(n.Dataset["columns"]) {
		if i > 0 {
			c := store.Obj(v)
			colOptions = append(colOptions, desktop.Choice{ID: recID(c), Label: cmp.Or(store.Str(c["title"]), recID(c))})
		}
	}
	d.build = func() {
		d.hint(d.T("chartBindingHint"))
		flag := func(k string) { flags[k] = d.flag("chart."+k, visible(k)) }
		for i := 0; i < len(fields); i += 2 {
			d.pair(func() { flag(fields[i]) }, func() {
				if i+1 < len(fields) {
					flag(fields[i+1])
				}
			})
		}
		errorsCol = d.pick("chartError", store.Str(cfg["errorColumn"]), colOptions)
		if cfg["chartType"] == "pie" {
			d.hint(d.T("chartPieHint"))
		}
	}
	d.apply = func() error {
		patch := O{}
		first := ""
		for _, k := range fields {
			v := flags[k].Peek()
			if v == visible(k) {
				continue
			}
			switch k {
			case "grid", "legend", "axes", "values":
				patch[k] = v
			default:
				patch[showName(k)] = v
				if v && store.Str(cfg[k]) == "" {
					patch[k] = d.T("chart." + k)
					if first == "" {
						first = k
						if k == "title" {
							first = "chartTitle"
						}
					}
				}
			}
		}
		if errorsCol.Peek() != store.Str(cfg["errorColumn"]) {
			patch["errorColumn"] = errorsCol.Peek()
			patch["errorBars"] = errorsCol.Peek() != ""
		}
		if !t.valid() {
			return errors.New("CONFLICT")
		}
		if err := t.localData(n.ID, O{"data": store.With(cfg, patch)}); err != nil {
			return err
		}
		t.clearPart()
		if first != "" {
			t.ctx.Post(func() {
				n := t.frame.ByID(t.id)
				if sc := t.chartScene(n); sc != nil {
					for _, part := range sc.Parts {
						if part.Kind == first && t.selectChartPart(n, part.Key) {
							t.showPartText(nil, true)
							break
						}
					}
				}
			})
		}
		return nil
	}
	d.show()
}
func (t *contextTarget) changePlot(n *stage.Node, v string) {
	if v == "" || n.Data["chartType"] == v {
		return
	}
	cfg := store.With(n.Data, O{"chartType": v})
	tmp := *n
	tmp.Data = cfg
	model, err := t.eval.ChartScene(&tmp, true, false, "")
	if err != nil {
		t.fail(err)
		return
	}
	t.previewNodes(func(node *stage.Node) { node.ChartEdit = model; node.Data = cfg })
	d := t.newDialog("chartSwitch", 442)
	d.cancel = t.endPreview
	d.build = func() {
		d.header(v)
		d.hint(d.T("chartKeep"))
		if v == "pie" {
			d.hint(d.T("chartPieHint"))
		}
		if v == "scatter" {
			d.hint(d.T("chartXYHint"))
		}
		for _, w := range model.Warnings {
			d.hint(d.T("plot.warn." + w))
		}
	}
	d.apply = func() error {
		if !t.valid() {
			return errors.New("CONFLICT")
		}
		if slices.Contains(model.Warnings, "noData") {
			return errors.New(t.T("plot.warn.noData"))
		}
		t.endPreview()
		if err := t.localData(n.ID, O{"data": cfg}); err != nil {
			return err
		}
		t.clearPart()
		return nil
	}
	d.show()
}
func (t *contextTarget) plotDialog(n *stage.Node, p *stage.ChartPart) {
	cfg := n.Data
	st := O{}
	kind := store.Str(cfg["chartType"])
	if p != nil {
		st = p.Style
	}
	d := t.newDialog("chartOptions", 466)
	var size, marker, weight, line, angle, gap, rotation *inputValue
	d.build = func() {
		d.hint(t.chartPartName(n, p))
		if p != nil {
			if p.IsLabel() {
				rotation = d.num("chartDirection", float64(p.Angle))
				d.hint(d.T("chartBindingHint"))
			} else {
				d.pair(func() {
					line = d.selectEnum("gridLine", cmp.Or(store.Str(st["lineStyle"]), "solid"), "solid=gridSolid dash=gridDash dot=gridDot none")
				}, func() { weight = d.num("lineWeight", store.Num(st["lineWidth"], 2)) })
				if kind == "line" || kind == "scatter" {
					d.pair(func() {
						marker = d.selectEnum("chartMarker", cmp.Or(store.Str(st["marker"]), "circle"), "circle=circle square=chartSquare diamond triangle none")
					}, func() { size = d.num("chartDiameter", store.Num(st["markerSize"], 9)) })
				}
			}
		}
		if kind == "pie" {
			angle = d.num("chartAngle", store.Num(cfg["startAngle"], 0))
		} else if kind != "line" && kind != "scatter" {
			gap = d.num("chartGap", store.Num(cfg["gap"], .27)*100)
		}
		if scene := t.chartScene(n); scene != nil {
			for _, w := range scene.Warnings {
				d.hint(d.T("plot.warn." + w))
			}
		}
	}
	d.apply = func() error {
		if !t.valid() {
			return errors.New("CONFLICT")
		}
		patch := O{}
		style := O{}
		for _, f := range []struct {
			v    *inputValue
			k    string
			a, b float64
		}{{angle, "startAngle", -360, 360}, {gap, "gap", 0, 96}, {weight, "lineWidth", 0, 64}, {size, "markerSize", 1, 300}, {rotation, "angle", -360, 360}} {
			if f.v == nil {
				continue
			}
			v, err := numberField(f.v, f.a, f.b)
			if err != nil {
				return err
			}
			if f.v == angle {
				patch[f.k] = v
			} else if f.v == gap {
				patch[f.k] = v / 100
			} else {
				style[f.k] = v
			}
		}
		if marker != nil {
			style["marker"] = marker.Peek()
		}
		if line != nil {
			style["lineStyle"] = line.Peek()
		}
		if p != nil && p.Kind == "point" && kind == "line" {
			style["outlineWidth"] = style["lineWidth"]
			style["outlineStyle"] = style["lineStyle"]
		}
		data := store.With(cfg, patch)
		if len(style) > 0 {
			data = chartPartStyle(data, p.Key, style)
		}
		return t.localData(t.id, O{"data": data})
	}
	d.show()
}
func (t *contextTarget) axisDialog(n *stage.Node) {
	d := t.newDialog("chartAxis", 522)
	type inputs struct {
		fields         map[string]*inputValue
		percent, ticks *ui.Signal[bool]
	}
	vals := map[string]*inputs{}
	d.build = func() {
		d.hint(d.T("chartAxisHint"))
		for _, axis := range []string{"axisY", "axisX"} {
			st := store.Obj(n.Data[axis])
			v := &inputs{fields: map[string]*inputValue{}}
			vals[axis] = v
			d.header("chart." + axis)
			pair := func(a, b string) {
				d.pair(func() { v.fields[a] = d.field("chart."+a, store.GridString(st[a])) }, func() { v.fields[b] = d.field("chart."+b, store.GridString(st[b])) })
			}
			pair("min", "max")
			pair("step", "precision")
			d.pair(func() { v.fields["unit"] = d.field("gridUnit", store.Str(st["unit"])) }, func() {
				v.percent = d.flag("gridPercent", st["percent"] == true)
				v.ticks = d.flag("chartTicks", st["ticks"] != false)
			})
		}
	}
	d.apply = func() error {
		if !t.valid() {
			return errors.New("CONFLICT")
		}
		cfg := store.With(n.Data, O{})
		for _, axis := range []string{"axisY", "axisX"} {
			v := vals[axis]
			st := store.With(store.Obj(cfg[axis]), O{"percent": v.percent.Peek(), "ticks": v.ticks.Peek(), "unit": v.fields["unit"].Peek()})
			for k, x := range v.fields {
				if k == "unit" {
					continue
				}
				raw := strings.TrimSpace(x.Peek())
				if raw == "" {
					delete(st, k)
					continue
				}
				if k == "precision" {
					i, err := strconv.Atoi(raw)
					if err != nil || i < 0 || i > 12 {
						return errors.New(d.T("invalid"))
					}
					st[k] = i
					continue
				}
				f, err := numberField(x, -1e100, 1e100)
				if err != nil || k == "step" && f <= 0 {
					return errors.New(d.T("invalid"))
				}
				st[k] = f
			}
			if st["min"] != nil && st["max"] != nil && store.Num(st["min"], 0) >= store.Num(st["max"], 0) {
				return errors.New(d.T("plot.warn.axisRange"))
			}
			cfg[axis] = st
		}
		return t.localData(n.ID, O{"data": cfg})
	}
	d.show()
}
