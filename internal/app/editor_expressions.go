package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type formulaFields struct {
	*editDialog
	vars, bindings []any
	input          bool
}

func (d *editDialog) expressions() formulaFields {
	return formulaFields{editDialog: d, vars: append(slices.Clone(store.List(d.deck()["variables"])), store.List(d.local()["variables"])...), bindings: store.List(d.local()["bindings"]), input: true}
}
func defaultValue(kind string, spec O) any {
	switch kind {
	case "boolean":
		return true
	case "ids":
		return []any{}
	case "number":
		return 0.
	case "enum":
		if rows := store.List(spec["options"]); len(rows) > 0 {
			return rows[0]
		}
	}
	return ""
}
func (d *editDialog) literal(label string, def O, initial any) readField {
	if initial == nil {
		initial = defaultValue(store.Str(def["type"]), def)
	}
	switch def["type"] {
	case "ids":
		d.header(label)
		sel := d.setOf(d.objectChoices(), vals(store.List(initial)), componentName)
		return func() (any, error) { return append([]string{}, sel()...), nil }
	case "target":
		v := d.listSelect(label, store.Str(initial), d.objectChoices(), "none")
		return func() (any, error) { return v.Peek(), nil }
	}
	return d.typedValue(label, def, initial)
}
func (d *editDialog) cell(table, original O) func() O {
	rowID, colID := "", ""
	if recID(table) == original["datasetId"] {
		rowID, colID = store.Str(original["rowId"]), store.Str(original["columnId"])
	}
	var row, col *inputValue
	d.pair(func() { row = d.listSelect("fieldRow", rowID, store.List(table["rows"]), "") }, func() { col = d.listSelect("fieldColumn", colID, store.List(table["columns"]), "") })
	return func() O { return O{"datasetId": recID(table), "rowId": row.Peek(), "columnId": col.Peek()} }
}
func bindingKey(b O) string {
	k := store.Str(b["targetId"]) + "." + store.Str(b["property"])
	if b["property"] == "data" {
		k += "." + store.Str(b["rowId"]) + "." + store.Str(b["columnId"])
	}
	return k
}
func (f formulaFields) expression(label string, initial any, def O, depth int) readField {
	obj := store.Obj(initial)
	mode := "direct"
	if obj != nil {
		mode = "raw"
		for _, pair := range [][2]string{{"op", "calc"}, {"time", "time"}, {"memberIndex", "memberIndex"}, {"var", "variable"}, {"datasetId", "cell"}, {"ref", "binding"}, {"input", "input"}, {"literal", "literal"}} {
			if store.Has(obj, pair[0]) {
				mode = pair[1]
				break
			}
		}
	}
	tables := store.List(f.deck()["datasets"])
	options := []string{"direct", "time", "memberIndex"}
	if len(f.vars) > 0 {
		options = append(options, "variable")
	}
	if len(tables) > 0 {
		options = append(options, "cell")
	}
	if len(f.bindings) > 0 {
		options = append(options, "binding")
	}
	if f.input {
		options = append(options, "input")
	}
	if depth < 4 {
		options = append(options, "calc")
	}
	if mode == "literal" {
		options = append(options, "literal")
	}
	options = append(options, "raw")
	if !slices.Contains(options, mode) {
		mode = "raw"
	}
	kind := f.enum(label, mode, strings.Join(options, " "), "exp_")
	var read readField
	ui.Dynamic(func() {
		k := kind.Get()
		data := obj
		if k != mode {
			data = nil
		}
		switch k {
		case "time":
			clock := f.enum("takeValue", cmp.Or(store.Str(data["time"]), "sceneMs"), "sceneMs stepMs localMs progress stepProgress", "clock_")
			read = func() (any, error) { return O{"time": clock.Peek()}, nil }
		case "memberIndex":
			read = func() (any, error) { return O{"memberIndex": true}, nil }
		case "variable", "input", "binding":
			var value *inputValue
			key := "var"
			switch k {
			case "input":
				key = "input"
				value = f.enum("takeValue", cmp.Or(store.Str(data[key]), "value"), "elementId selection viewId key x y dx dy value", "")
			case "variable":
				value = f.listSelect("chooseVariable", store.Str(data[key]), f.vars, "")
			case "binding":
				key = "ref"
				refs := []desktop.Choice{}
				for _, r := range f.bindings {
					ref := bindingKey(store.Obj(r))
					refs = append(refs, desktop.Choice{ID: ref, Label: ref})
				}
				value = f.pick("bindingGroup", cmp.Or(store.Str(data[key]), refs[0].ID), refs)
			}
			read = func() (any, error) { return O{key: value.Peek()}, nil }
		case "cell":
			table := f.listSelect("fieldTable", store.Str(data["datasetId"]), tables, "")
			var cell func() O
			ui.Dynamic(func() { cell = f.cell(lookup(tables, table.Get()), data) })
			read = func() (any, error) { return cell(), nil }
		case "calc":
			keys := strings.Fields("eq ne gt gte lt lte add sub mul div min max and or not if contains count concat sinRad sinDeg cosRad cosDeg tanRad tanDeg pow sqrt abs log exp atan2Rad vec vadd vsub vscale dot vx vy norm")
			symbols := strings.Fields("= ≠ > ≥ < ≤ + − × ÷ min max")
			choices := []desktop.Choice{}
			for i, op := range keys {
				label := f.T("operator_" + op)
				if i < len(symbols) {
					label = symbols[i]
				}
				choices = append(choices, desktop.Choice{ID: op, Label: label})
			}
			op := f.pick("exprOp", cmp.Or(store.Str(data["op"]), map[bool]string{true: "eq", false: "add"}[def["type"] == "boolean"]), choices)
			args := store.List(data["args"])
			if len(args) == 0 {
				var first any = 0.
				if len(f.vars) > 0 {
					first = O{"var": recID(recAt(f.vars, 0))}
				}
				if data["var"] != nil {
					first = O{"var": data["var"]}
				}
				second, ok := data["value"]
				if !ok {
					second = 1.
				}
				args = []any{first, second}
			}
			var fields []readField
			ui.Dynamic(func() {
				n := 2
				switch op.Get() {
				case "not", "count", "sinRad", "cosRad", "tanRad", "sinDeg", "cosDeg", "tanDeg", "sqrt", "abs", "log", "exp", "vx", "vy", "norm":
					n = 1
				case "if":
					n = 3
				}
				if op.Peek() == data["op"] && len(args) > n {
					n = len(args)
				}
				fields = nil
				for i := range n {
					caption := "operandA"
					if i > 0 {
						caption = "operandB"
					}
					if op.Peek() == "if" && i < 3 {
						caption = []string{"exprCondition", "exprTrue", "exprFalse"}[i]
					}
					var v any = 0.
					if i < len(args) {
						v = args[i]
					} else if i == 0 && op.Peek() == "if" {
						v = true
					}
					ui.Column().Style(s.Gap(7), s.Padding(7, 10), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(7), s.NoShrink(true)).Children(func() { fields = append(fields, f.expression(caption, v, nil, depth+1)) })
				}
			})
			read = func() (any, error) {
				values := []any{}
				for _, reader := range fields {
					v, err := reader()
					if err != nil {
						return nil, err
					}
					values = append(values, v)
				}
				return O{"op": op.Peek(), "args": values}, nil
			}
		case "raw":
			raw := f.jsonArea("expressionSource", initial, 110)
			read = func() (any, error) { var v any; err := json.Unmarshal([]byte(raw.Peek()), &v); return v, err }
		default:
			value := initial
			if k != mode {
				value = nil
			} else if k == "literal" {
				value = data["literal"]
			}
			var readValue readField
			if def == nil {
				start := "string"
				switch value.(type) {
				case int, float32, float64:
					start = "number"
				case []any, []string:
					start = "ids"
				case bool:
					start = "boolean"
				}
				valueKind := f.enum("variableType", start, "string number boolean ids", "v_")
				ui.Dynamic(func() {
					t := valueKind.Get()
					val := value
					if t != start {
						val = nil
					}
					readValue = f.literal("takeValue", O{"type": t}, val)
				})
			} else {
				readValue = f.literal("takeValue", def, value)
			}
			read = func() (any, error) {
				v, err := readValue()
				if k == "literal" {
					return O{"literal": v}, err
				}
				return v, err
			}
		}
	})
	return func() (any, error) {
		if read == nil {
			return nil, errors.New(f.T("invalid"))
		}
		return read()
	}
}

func (d *editDialog) variable(v *rowEditor, row O) rowReader {
	name := d.field("variableName", cmp.Or(store.Str(row["title"]), recID(row)))
	kind := d.enum("variableType", store.Str(row["type"]), "number string boolean ids enum", "v_")
	var read readField
	var options *inputValue
	ui.Dynamic(func() {
		typ := kind.Get()
		var value any
		if row["type"] == typ {
			var ok bool
			value, ok = row["initial"]
			if !ok {
				value = row["default"]
			}
		}
		if typ == "enum" {
			opts := vals(store.List(row["options"]))
			if len(opts) == 0 {
				opts = []string{"A", "B"}
			}
			options = d.area("variableOptions", strings.Join(opts, "\n"), 79, false)
			ui.Dynamic(func() {
				choices := lines(options.Get())
				initial := store.Str(value)
				if len(choices) > 0 && !slices.Contains(choices, initial) {
					initial = choices[0]
				}
				read = d.literal("initialValue", O{"type": "enum", "options": normalizeData[[]any](choices)}, initial)
			})
		} else {
			read = d.literal("initialValue", O{"type": typ}, value)
		}
	})
	session := d.flag("sessionWide", row["scope"] == "session" || row["shared"] == true || store.Find(d.deck(), "variables", recID(row)) != nil)
	return func() (O, error) {
		initial, err := read()
		if err != nil {
			return nil, err
		}
		out := store.With(row, O{"title": name.Peek(), "type": kind.Peek(), "initial": initial, "scope": map[bool]string{true: "session", false: "local"}[session.Peek()]})
		delete(out, "default")
		delete(out, "shared")
		delete(out, "options")
		if kind.Peek() == "enum" {
			opts := lines(options.Peek())
			if len(opts) == 0 {
				return nil, errors.New(d.T("invalid"))
			}
			out["options"] = normalizeData[[]any](opts)
		}
		return out, nil
	}
}

func (d *editDialog) bindingsForm() {
	desired := store.Str(d.extra()["bindingKey"])
	tab := ui.NewSignal("varGroup")
	if desired != "" {
		tab.Set("bindingGroup")
	}
	f := d.expressions()
	f.input = false
	old := store.List(d.deck()["variables"])
	var vars, bindings *rowEditor
	d.build = func() {
		d.tabs(tab, []string{"varGroup", "bindingGroup"})
		tabPane(tab, "varGroup", func() {
			vars = d.rowsForm("chooseVariable", f.vars, "", func() O {
				return O{"id": store.Unique("v"), "title": fmt.Sprintf("%s %d", d.T("chooseVariable"), len(vars.rows)+1), "type": "number", "initial": 0.}
			}, d.variable)
			vars.mount()
		})
		ui.Dynamic(func() {
			if tab.Get() != "bindingGroup" {
				return
			}
			entries, err := vars.collect()
			if err != nil {
				d.report(err)
				return
			}
			f.vars = entries
			if bindings != nil {
				if err := bindings.save(); err != nil {
					d.report(err)
					return
				}
				f.bindings = bindings.rows
			}
			initial := cmp.Or(d.targetID(), recID(recAt(d.objectChoices(), 0)), "camera")
			bindings = d.rowsForm("bindingGroup", f.bindings, "", func() O { return O{"targetId": initial} }, func(v *rowEditor, row O) rowReader {
				f.bindings = v.rows
				return f.binding(row)
			})
			bindings.labelRow = bindingKey
			if desired != "" {
				for i, v := range bindings.rows {
					if bindingKey(store.Obj(v)) == desired {
						bindings.index = i
						break
					}
				}
				desired = ""
			}
			bindings.mount()
		})
	}
	d.transaction(func() ([]any, O, error) {
		rows, err := vars.collect()
		if err != nil {
			return nil, nil, err
		}
		binds := f.bindings
		if bindings != nil {
			binds, err = bindings.collect()
			if err != nil {
				return nil, nil, err
			}
		}
		local, global := []any{}, []any{}
		for _, v := range rows {
			o := store.Obj(v)
			if o["scope"] == "session" || o["shared"] == true || o["scope"] == nil && lookup(old, recID(o)) != nil {
				global = append(global, v)
			} else {
				local = append(local, v)
			}
		}
		var cs []any
		for _, v := range old {
			id := recID(store.Obj(v))
			if lookup(global, id) == nil {
				cs = append(cs, removeRecord("", "variables", id))
			}
		}
		for _, v := range global {
			row := store.Obj(v)
			if store.Digest(row) != store.Digest(lookup(old, recID(row))) {
				cs = append(cs, upsert("variables", row))
			}
		}
		return append(cs, d.setScene(O{"variables": local, "bindings": append([]any{}, binds...)})), nil, nil
	})
}
func (f formulaFields) binding(row O) rowReader {
	targets := append(f.objectChoices(), any(O{"id": "camera", "name": f.T("camera")}))
	target := f.chooseObject(store.Str(row["targetId"]), targets, "boundObject")
	var property *inputValue
	var readExpr, fallback readField
	var cell func() O
	ui.Dynamic(func() {
		id := target.Get()
		o := lookup(targets, id)
		props := []string{"visible", "opacity"}
		if id == "camera" {
			props = strings.Fields("target zoom tiltX tiltY roll perspective x y")
		} else {
			if o["type"] == "edge" {
				props = append(props, "style.stroke", "style.strokeWidth")
			} else {
				props = append(props, strings.Fields("x y z scale rotateX rotateY rotateZ")...)
				if o["type"] != "group" {
					props = append(props, strings.Fields("w h style.bg style.color style.border style.fontSize style.radius")...)
				}
			}
			if o["datasetId"] != nil {
				props = append([]string{"data"}, props...)
			}
			if o["type"] == "text" || o["type"] == "edge" || o["type"] == "shape" {
				props = append([]string{textProperty(o)}, props...)
			}
		}
		key := store.Str(row["property"])
		if !slices.Contains(props, key) {
			key = props[0]
		}
		opts := []desktop.Choice{}
		for _, k := range props {
			opts = append(opts, desktop.Choice{ID: k, Label: f.T(cmp.Or(map[string]string{"content": "text", "target": "propTarget", "data": "propData", "style.bg": "fill", "style.color": "textColor", "style.border": "border"}[k], strings.TrimPrefix(k, "style.")))})
		}
		property = f.pick("boundProperty", key, opts)
		ui.Dynamic(func() {
			prop := property.Get()
			t := "number"
			switch prop {
			case "visible":
				t = "boolean"
			case "target":
				t = "target"
			case "text", "label", "content", "style.bg", "style.color", "style.stroke", "style.border":
				t = "string"
			}
			var expr, def any
			if row["targetId"] == target.Peek() && row["property"] == prop {
				expr = row["expr"]
				def = row["fallback"]
			}
			if expr == nil {
				expr = defaultValue(t, nil)
				for _, raw := range f.vars {
					v := store.Obj(raw)
					if t == "string" || v["type"] == t {
						expr = O{"var": recID(v)}
						break
					}
				}
			}
			cell = nil
			if prop == "data" {
				cell = f.cell(store.Find(f.deck(), "datasets", store.Str(o["datasetId"])), row)
			}
			readExpr = f.expression("expressionSource", expr, O{"type": t}, 0)
			fallback = f.literal("errorDefault", O{"type": t}, def)
		})
	})
	return func() (O, error) {
		expr, err := readExpr()
		if err != nil {
			return nil, err
		}
		value, err := fallback()
		if err != nil {
			return nil, err
		}
		item := store.With(row, O{"targetId": target.Peek(), "property": property.Peek(), "expr": expr, "fallback": value})
		for _, k := range []string{"datasetId", "columnId", "rowId"} {
			delete(item, k)
		}
		if cell != nil {
			for k, v := range cell() {
				item[k] = v
			}
		}
		return item, nil
	}
}
