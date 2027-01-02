package store

import (
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// Part names correspond to the shared chart renderer and table geometry.
// Use dataset member IDs, never the current screen index.
const TableParts = "body header row column cell"
const ChartParts = "chartArea plotArea chartTitle note source xAxis yAxis xTick yTick xTitle yTitle series point legend value share grid errorBar"

func CellStyleDelta(old, patch O) O {
	st := maps.Clone(old)
	if st == nil {
		st = O{}
	}
	for k, v := range patch {
		if k == "textAlign" {
			k = "align"
		}
		if k == "fontWeight" {
			delete(st, "bold")
		}
		if v == nil {
			delete(st, k)
		} else {
			st[k] = v
		}
	}
	return st
}

func ChartPartStyle(cfg O, key string, delta O) O {
	styles := maps.Clone(Obj(cfg["partStyles"]))
	if styles == nil {
		styles = O{}
	}
	out := With(cfg, O{"partStyles": styles})
	st := With(Obj(styles[key]), delta)
	for k, v := range st {
		if v == nil {
			delete(st, k)
		}
	}
	if len(st) == 0 {
		delete(styles, key)
	} else {
		styles[key] = st
	}
	return out
}

func editPart(local, node, c, dataset O) error {
	bad := func(s string) error { return issue("INVALID_COMMAND", "/edit_part/"+s) }
	kind, row, col := Str(c["part"]), Str(c["row_id"]), Str(c["column_id"])
	if Has(c, "row_id") && row == "" || Has(c, "column_id") && col == "" {
		return bad("part")
	}
	cfg := Obj(node["data"])
	table := node["type"] == "table"
	if !table && node["type"] != "chart" {
		return bad("element_id")
	}
	colAxis, rowAxis := "columns", "rows"
	if !table && cfg["transpose"] == true {
		colAxis, rowAxis = rowAxis, colAxis
	}
	if domain := EmbeddedParts(cfg); domain != nil && !table {
		if kind != "point" && kind != "chartArea" || kind == "point" && !domain.Contains(col, row) {
			return bad("part")
		}
	} else if dataset == nil {
		return bad("element_id")
	} else if col != "" && Find(dataset, colAxis, col) == nil {
		return bad("column_id")
	} else if row != "" && Find(dataset, rowAxis, row) == nil {
		n, err := strconv.ParseFloat(row, 64)
		if err != nil || !isFiniteGrid(n) || (kind != "xTick" && kind != "yTick") {
			return bad("row_id")
		}
	}
	attr, key := "", ""
	if table {
		switch kind {
		case "body", "header":
			if col != "" || row != "" {
				return bad("part")
			}
			attr = "cellStyle"
			if kind == "header" {
				attr = "headerStyle"
			}
		case "row":
			if row == "" || col != "" {
				return bad("row_id")
			}
			attr, key = "rowStyles", row
		case "column":
			if col == "" || row != "" {
				return bad("column_id")
			}
			attr, key = "columnStyles", col
		case "cell":
			if col == "" {
				return bad("column_id")
			}
			attr = "cellStyles"
			if row == "" {
				key = CellKey(nil, col)
			} else {
				key = CellKey(row, col)
			}
		default:
			return bad("part")
		}
	} else {
		if !slices.Contains(strings.Fields(ChartParts), kind) {
			return bad("part")
		}
		switch kind {
		case "series":
			if col == "" || row != "" {
				return bad("column_id")
			}
		case "legend":
			if col == "" {
				return bad("column_id")
			}
		case "point", "value", "errorBar", "share":
			if row == "" || col == "" {
				return bad("row_id")
			}
		case "xTick", "yTick":
			if row == "" || col != "" {
				return bad("row_id")
			}
		default:
			if row != "" || col != "" {
				return bad("part")
			}
		}
		attr, key = "partStyles", partKey(kind, col, row)
	}
	old := Obj(cfg[attr])
	if key != "" {
		old = Obj(old[key])
	}
	if Has(c, "expected") {
		if Obj(c["expected"]) == nil {
			return bad("expected")
		}
		for name, want := range Obj(c["expected"]) {
			if !reflect.DeepEqual(old[name], want) {
				return issue("CONFLICT", "/expected/"+name, Str(node["id"]), kind)
			}
		}
	}
	delta := maps.Clone(Obj(c["patch"]))
	if delta == nil {
		delta = O{}
	}
	for _, v := range List(c["unset"]) {
		if Str(v) == "" || Has(delta, Str(v)) {
			return bad("unset")
		}
		delta[Str(v)] = nil
	}
	patch := O{}
	if len(delta) > 0 {
		if !table {
			patch[attr] = ChartPartStyle(cfg, key, delta)[attr]
		} else if key == "" {
			patch[attr] = CellStyleDelta(old, delta)
		} else {
			updates := O{}
			maps.Copy(updates, Obj(cfg[attr]))
			next := CellStyleDelta(old, delta)
			if len(next) > 0 {
				updates[key] = next
			} else {
				delete(updates, key)
			}
			patch[attr] = updates
		}
	}
	if Has(c, "label") {
		if table || !slices.Contains(strings.Fields("legend xTick yTick share value"), kind) {
			return bad("label")
		}
		labels := O{}
		maps.Copy(labels, Obj(cfg["labelOverrides"]))
		if v, ok := c["label"].(string); ok {
			labels[key] = v
		} else if c["label"] == nil {
			delete(labels, key)
		} else {
			return bad("label")
		}
		patch["labelOverrides"] = labels
	}
	if len(patch) == 0 {
		return bad("patch")
	}
	// Each submap already includes untouched members. A recursive merge here
	// would resurrect the very overrides that were just cleared.
	change := localOverride(local, Str(node["id"]), O{"data": patch})
	if props := Obj(change["data"]); len(props) > 0 {
		maps.Copy(Ensure(node, "data"), props)
	}
	return nil
}
