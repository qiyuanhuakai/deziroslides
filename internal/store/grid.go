package store

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// A header uses null for its row key. Keep JSON.stringify compatibility for
// Unicode text, '<', '>' and '&' in existing identifiers.
func CellKey(row any, column string) string { return partKey(row, column) }
func partKey(ids ...any) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(ids)
	return strings.ReplaceAll(strings.ReplaceAll(strings.TrimSuffix(b.String(), "\n"), "\\u2028", "\u2028"), "\\u2029", "\u2029")
}
func GridRow(data O, index int) O {
	rows := List(data["rows"])
	if index < 1 || index > len(rows) {
		return nil
	}
	return Obj(rows[index-1])
}
func GridColumn(data O, index int) O {
	cols := List(data["columns"])
	if index < 0 || index >= len(cols) {
		return nil
	}
	return Obj(cols[index])
}
func GridValue(data O, r, c int) any {
	col := GridColumn(data, c)
	if r == 0 {
		return col["title"]
	}
	return Obj(GridRow(data, r)["values"])[Str(col["id"])]
}
func GridString(v any) string {
	if v == nil {
		return ""
	}
	if n, ok := v.(float64); ok {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}
func GridIndex(data O, row, col string) (int, int) {
	r := 0
	if row != "" {
		r = indexOf(List(data["rows"]), "id", row) + 1
		if r == 0 {
			r = -1
		}
	}
	return r, indexOf(List(data["columns"]), "id", col)
}
func GridLabel(v any, st O) string {
	if label, ok := st["label"].(string); ok {
		return label
	}
	raw := GridString(v)
	if raw == "" {
		return ""
	}
	if st["precision"] != nil || st["percent"] == true || st["unit"] != nil {
		n, err := strconv.ParseFloat(raw, 64)
		if err == nil && isFiniteGrid(n) {
			suffix := Str(st["unit"])
			if st["percent"] == true {
				n *= 100
				suffix = "%" + suffix
			}
			return strconv.FormatFloat(n, 'f', min(12, max(-1, int(Num(st["precision"], -1)))), 64) + suffix
		}
	}
	return raw
}
func isFiniteGrid(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func GridStyle(cfg O, row any, column string) O {
	var out O
	add := func(src O) {
		if len(src) > 0 {
			if out == nil {
				out = O{}
			}
			maps.Copy(out, src)
		}
	}
	add(Obj(cfg["cellStyle"]))
	if row == nil {
		add(Obj(cfg["headerStyle"]))
	}
	add(Obj(Obj(cfg["columnStyles"])[column]))
	if row != nil {
		add(Obj(Obj(cfg["rowStyles"])[Str(row)]))
	}
	if cells := Obj(cfg["cellStyles"]); len(cells) > 0 {
		add(Obj(cells[CellKey(row, column)]))
	}
	return out
}
func GridReadOnly(rec O) bool {
	return rec["locked"] == true || rec["readOnly"] == true || rec["derived"] == true || rec["expression"] != nil || rec["formula"] != nil
}

type DatasetUse struct {
	Scene, Element string
	Locked         bool
}

func DatasetUses(doc O, id string) []DatasetUse {
	seen := map[[2]string]int{}
	var result []DatasetUse
	for _, ref := range GridBindings(doc, id) {
		key := [2]string{ref.Scene, ref.Element}
		if i, ok := seen[key]; ok {
			result[i].Locked = result[i].Locked || ref.Locked
			continue
		}
		seen[key] = len(result)
		result = append(result, ref.DatasetUse)
	}
	return result
}

func gridCellValue(v any, header bool, col O) (any, error) {
	if header {
		return GridString(v), nil
	}
	switch v.(type) {
	case int, float64, nil, string, bool:
	default:
		return nil, issue("INVALID_CELL", "/value")
	}
	if GridReadOnly(col) {
		return nil, issue("READ_ONLY_CELL", "/columns", Str(col["id"]))
	}
	if v == nil || v == "" {
		return v, nil
	}
	if col["type"] == "number" || col["type"] == "integer" {
		n, err := strconv.ParseFloat(strings.TrimSpace(GridString(v)), 64)
		if err != nil || !isFiniteGrid(n) || col["type"] == "integer" && math.Trunc(n) != n {
			return nil, issue("INVALID_CELL", "/columns", Str(col["id"]))
		}
		return n, nil
	}
	return v, nil
}
func growGridMembers(axis string, items []any, total int, id string) []any {
	if len(items) >= total {
		return items
	}
	prefix := "row"
	if axis == "columns" {
		prefix = "col"
	}
	var used map[string]bool
	if id == "" {
		used = make(map[string]bool, len(items))
		for _, v := range items {
			used[Str(Obj(v)["id"])] = true
		}
	}
	seq := len(items)
	items = slices.Grow(items, total-len(items))
	for len(items) < total {
		if id == "" {
			for {
				seq++
				id = prefix + strconv.Itoa(seq)
				if !used[id] {
					break
				}
			}
		}
		item := O{"id": id}
		if axis == "columns" {
			item["title"] = ""
		} else {
			item["values"] = O{}
		}
		items = append(items, item)
		id = ""
	}
	return items
}

// EditGrid creates a new dataset using row-level copy-on-write. Changes are
// staged in memory and never partially applied on invalid input.
func EditGrid(data O, edits []any) (O, error) {
	if data == nil || len(edits) == 0 {
		return nil, issue("INVALID_COMMAND", "/edits")
	}
	if GridReadOnly(data) {
		return nil, issue("READ_ONLY_CELL", "/dataset_id", Str(data["id"]))
	}
	out := maps.Clone(data)
	columns, rows := slices.Clone(List(data["columns"])), slices.Clone(List(data["rows"]))
	if len(columns) == 0 {
		return nil, issue("NOT_FOUND", "/columns")
	}
	changed := map[string]bool{}
	writable := func(i int) O {
		row := Obj(rows[i])
		if id := Str(row["id"]); !changed[id] {
			row = maps.Clone(row)
			row["values"] = maps.Clone(Obj(row["values"]))
			rows[i] = row
			changed[id] = true
		}
		return row
	}
	locate := func(r, c int) string { return fmt.Sprintf("/grid/%d/%d", r, c+1) }
	set := func(r, c int, v any) error {
		if r < 0 || c < 0 || r > len(rows) || c >= len(columns) {
			return issue("NOT_FOUND", locate(r, c))
		}
		col := Obj(columns[c])
		if GridReadOnly(col) {
			return issue("READ_ONLY_CELL", locate(r, c))
		}
		value, err := gridCellValue(v, r == 0, col)
		if err != nil {
			return issue("INVALID_CELL", locate(r, c))
		}
		if r == 0 {
			columns[c] = With(col, O{"title": value})
			return nil
		}
		if GridReadOnly(Obj(rows[r-1])) {
			return issue("READ_ONLY_CELL", locate(r, c))
		}
		row := writable(r - 1)
		Ensure(row, "values")[Str(col["id"])] = value
		return nil
	}
	for i, raw := range edits {
		cmd := Obj(raw)
		action := Str(cmd["kind"])
		row, col := Str(cmd["row_id"]), Str(cmd["column_id"])
		out["rows"], out["columns"] = rows, columns
		r, c := GridIndex(out, row, col)
		switch action {
		case "set":
			if !Has(cmd, "value") {
				return nil, issue("INVALID_COMMAND", "/edits/value")
			}
			if Has(cmd, "expected") && GridString(cmd["expected"]) != GridString(GridValue(out, r, c)) {
				return nil, issue("CONFLICT", locate(r, c))
			}
			if err := set(r, c, cmd["value"]); err != nil {
				return nil, err
			}
		case "paste":
			matrix := List(cmd["values"])
			if len(matrix) == 0 || r < 0 || c < 0 {
				return nil, issue("INVALID_COMMAND", "/edits/values")
			}
			width := 0
			for _, line := range matrix {
				width = max(width, len(List(line)))
			}
			if width == 0 || width+c > 4096 || len(matrix)+r > 100001 || uint64(width)*uint64(len(matrix)) > 2e6 {
				return nil, issue("LIMIT_EXCEEDED", "/edits/values")
			}
			if cmd["expand"] != true && (r+len(matrix) > len(rows)+1 || c+width > len(columns)) {
				return nil, issue("PASTE_OUTSIDE", "/edits/values")
			}
			rows = growGridMembers("rows", rows, r+len(matrix)-1, "")
			columns = growGridMembers("columns", columns, c+width, "")
			for x, line := range matrix {
				for y, v := range List(line) {
					if err := set(r+x, c+y, v); err != nil {
						return nil, err
					}
				}
			}
		case "insert_row", "insert_column", "delete_row", "delete_column", "move_row", "move_column":
			axis, members, index, maxCount := "rows", rows, r-1, 100000
			if strings.HasSuffix(action, "column") {
				axis, members, index, maxCount = "columns", columns, c, 4096
			}
			switch {
			case strings.HasPrefix(action, "insert"):
				id := Str(cmd["id"])
				if len(members) >= maxCount || id != "" && indexOf(members, "id", id) >= 0 {
					return nil, issue("INVALID_ID", "/edits/id", id)
				}
				item := Obj(growGridMembers(axis, members, len(members)+1, id)[len(members)])
				if axis == "columns" {
					item["title"] = Str(cmd["title"])
				}
				pos := index + 1
				if cmd["before"] == true {
					pos = max(0, index)
				}
				if axis == "rows" && row != "" && index < 0 || axis == "columns" && col != "" && index < 0 {
					return nil, issue("NOT_FOUND", "/edits")
				}
				members = slices.Insert(members, pos, any(item))
			case strings.HasPrefix(action, "delete"):
				if index < 0 || len(members) <= 1 || GridReadOnly(Obj(members[index])) {
					return nil, issue("INVALID_GRID_DELETE", "/"+axis)
				}
				members = slices.Delete(members, index, index+1)
				if axis == "columns" {
					for i, v := range rows {
						if Has(Obj(Obj(v)["values"]), col) {
							if GridReadOnly(Obj(v)) {
								return nil, issue("READ_ONLY_CELL", "/rows")
							}
							delete(Obj(writable(i)["values"]), col)
						}
					}
				}
			default:
				to := indexOf(members, "id", Str(cmd["to_id"]))
				if index < 0 || to < 0 {
					return nil, issue("NOT_FOUND", "/edits/to_id")
				}
				v := members[index]
				members = slices.Delete(members, index, index+1)
				members = slices.Insert(members, to, v)
			}
			if axis == "columns" {
				columns = members
			} else {
				rows = members
			}
		default:
			return nil, issue("INVALID_COMMAND", fmt.Sprintf("/edits/%d/kind", i), action)
		}
	}
	out["rows"], out["columns"] = rows, columns
	return out, nil
}

// edit_grid is a document command. Source updates require an explicit
// choice for shared bindings. Local formatting stays on the object.
func editGridCommand(d, cmd O, scene string, affect func(string)) error {
	sid := Str(cmd["dataset_id"])
	id := Str(cmd["element_id"])
	sc := Find(d, "scenes", scene)
	el := Definition(sc, id)
	binding, err := gridSourceRecord(sc, cmd, el)
	if err != nil {
		return err
	}
	if el == nil || sid == "" || Str(binding["datasetId"]) != sid || !slices.Contains([]string{"chart", "table"}, Str(el["type"])) {
		return issue("NOT_FOUND", "/dataset_id", sid)
	}
	if GridReadOnly(el) || el["x-locked"] == true {
		return issue("READ_ONLY_CELL", "/element_id", id)
	}
	shared := GridBindings(d, sid)
	mode := Str(cmd["mode"])
	if mode != "" && mode != "local" && mode != "shared" {
		return issue("INVALID_COMMAND", "/mode")
	}
	if len(shared) > 1 && mode == "" {
		return issue("SHARED_DATASET", "/mode", sid)
	}
	edits := List(cmd["edits"])
	if len(edits) == 0 {
		return issue("INVALID_COMMAND", "/edits")
	}
	original := Find(d, "datasets", sid)
	data, err := EditGrid(original, edits)
	if err != nil {
		return err
	}
	validated := map[[2]string]bool{}
	for _, ref := range shared {
		if mode == "local" && !ref.matches(scene, cmd) {
			continue
		}
		if ref.Locked {
			return issue("READ_ONLY_CELL", "/dataset_id", ref.Element)
		}
		sceneDoc := Find(d, "scenes", ref.Scene)
		source := Definition(sceneDoc, ref.Element)
		if source == nil {
			continue
		}
		if GridReadOnly(source) || source["x-locked"] == true {
			return issue("READ_ONLY_CELL", "/element_id", ref.Element)
		}
		if source["type"] == "chart" && len(List(data["columns"])) < 2 {
			return issue("INVALID_CHART_DATA", "/columns", ref.Element)
		}
		shape := source
		if ref.OpID != "" {
			row, e := gridSourceRecord(sceneDoc, O{"step_id": ref.StepID, "op_id": ref.OpID, "element_id": ref.Element}, source)
			if e != nil {
				return e
			}
			if Has(row, "data") {
				shape = With(source, O{"data": row["data"]})
			}
		}
		if err = validateBoundNumbers(shape, original, data); err != nil {
			return err
		}
		consumer := [2]string{ref.Scene, ref.Element}
		if validated[consumer] {
			continue
		}
		validated[consumer] = true
		if err = gridRemap(sceneDoc, source, original, data, mode == "local"); err != nil {
			return err
		}
		affect(ref.Scene)
	}
	if mode == "local" {
		target := Str(cmd["new_dataset_id"])
		if target == "" {
			target = Unique("dataset")
		}
		if Find(d, "datasets", target) != nil {
			return issue("INVALID_ID", "/new_dataset_id", target)
		}
		data["id"] = target
		binding["datasetId"] = target
	}
	affect(Str(data["id"]))
	return putRecord(d, "datasets", data)
}

func remapGridMembers(sc, el, before, after O) error {
	id := Str(el["id"])
	cfg := Obj(el["data"])
	for _, axis := range []string{"rows", "columns"} {
		prev, next := List(before[axis]), List(after[axis])
		if len(prev) == len(next) && slices.EqualFunc(prev, next, func(a, b any) bool { return Obj(a)["id"] == Obj(b)["id"] }) {
			continue
		}
		ids := map[string]int{}
		for i, v := range next {
			ids[Str(Obj(v)["id"])] = i
		}
		pos := "rowId"
		sizes := "heights"
		offset := 1
		if axis == "columns" {
			pos = "columnId"
			sizes = "widths"
			offset = 0
		}
		for _, step := range List(sc["steps"]) {
			for _, m := range List(Obj(step)["motion"]) {
				action := Obj(m)
				if !slices.Contains(List(action["targets"]), any(id)) {
					continue
				}
				if order := List(action["dataOrder"]); len(order) > 0 && (axis == "columns") == (action["kind"] == "columns") {
					for _, key := range order {
						if _, ok := ids[Str(key)]; !ok && indexOf(prev, "id", key) >= 0 {
							return issue("GRID_MEMBER_IN_USE", "/motion/dataOrder", Str(key), Str(action["id"]))
						}
					}
				}
				for _, k := range []string{pos, "partKey", "seriesId"} {
					if k == "seriesId" && axis != "columns" {
						continue
					}
					key := Str(action[k])
					if key == "" {
						continue
					}
					if _, ok := ids[key]; !ok && indexOf(prev, "id", key) >= 0 {
						return issue("GRID_MEMBER_IN_USE", "/motion", key, Str(action["id"]))
					}
				}
				if action["index"] != nil && (axis == "columns" && action["kind"] == "columns" || axis == "rows" && slices.Contains([]string{"rows", "rowHighlight", "series", "points"}, Str(action["kind"]))) {
					j := int(Num(action["index"], -1))
					if j >= 0 && j < len(prev) {
						key := Str(Obj(prev[j])["id"])
						index, ok := ids[key]
						if !ok || index != j && (action["locked"] == true || len(List(action["targets"])) > 1) {
							return issue("GRID_MEMBER_IN_USE", "/motion", key)
						}
						action["index"] = index
					}
				}
			}
		}
		for _, key := range []string{"category", "value", "x", "y", "labelColumn", "valueColumn", "categoryId", "xColumn", "yColumn", "errorColumn"} {
			if axis == "columns" {
				if ref := Str(cfg[key]); ref != "" {
					if _, ok := ids[ref]; !ok && indexOf(prev, "id", ref) >= 0 {
						return issue("GRID_MEMBER_IN_USE", "/data/"+key, ref)
					}
				}
			}
		}
		for _, k := range []string{"filter", "series", "emphasis", "hidden"} {
			if axis == "columns" && k != "series" || axis == "rows" && k == "series" {
				continue
			}
			for _, raw := range List(cfg[k]) {
				if key := Str(raw); key != "" {
					if _, ok := ids[key]; !ok && indexOf(prev, "id", key) >= 0 {
						return issue("GRID_MEMBER_IN_USE", "/data/"+k, key)
					}
				}
			}
		}
		// An index assigned to the first series by default must not change
		// which column is the horizontal coordinate after a reorder.
		if axis == "columns" && el["type"] == "chart" && Str(cfg["x"]) == "" && len(prev) > 0 && len(next) > 0 {
			x := Str(Obj(prev[0])["id"])
			if _, exists := ids[x]; !exists {
				return issue("GRID_MEMBER_IN_USE", "/data/x", x)
			}
			if x != Str(Obj(next[0])["id"]) {
				cfg = Ensure(el, "data")
				cfg["x"] = x
			}
		}
		for _, mapKey := range []string{"labelOverrides", "partStyles"} {
			for part := range Obj(cfg[mapKey]) {
				var parts []string
				if json.Unmarshal([]byte(part), &parts) != nil || len(parts) != 3 {
					continue
				}
				idx := 1
				if (axis == "rows") != (cfg["transpose"] == true) {
					idx = 2
				}
				ref := parts[idx]
				if ref == "" {
					continue
				}
				if _, found := ids[ref]; !found && indexOf(prev, "id", ref) >= 0 {
					return issue("GRID_MEMBER_IN_USE", "/data/"+mapKey, ref)
				}
			}
		}
		if old := List(cfg[sizes]); len(old) > 0 {
			sizes2 := make([]any, len(next)+offset)
			if offset > 0 {
				sizes2[0] = old[0]
			}
			for i, v := range prev {
				key := Str(Obj(v)["id"])
				if j, ok := ids[key]; ok && i+offset < len(old) {
					sizes2[j+offset] = old[i+offset]
				}
			}
			sum, count := 0., 0
			for _, v := range old {
				if w := Num(v, 0); w > 0 {
					sum += w
					count++
				}
			}
			for i, v := range sizes2 {
				if v == nil {
					if i >= offset && sum >= 99 && count > 0 {
						sizes2[i] = sum / float64(count)
					} else {
						sizes2[i] = 0.
					}
				}
			}
			if len(next) != len(prev) && sum >= 99 {
				total := 0.
				for _, v := range sizes2 {
					total += Num(v, 0)
				}
				if total > 0 {
					for i, v := range sizes2 {
						sizes2[i] = Num(v, 0) * 100 / total
					}
				}
			}
			cfg[sizes] = sizes2
		}
		for _, v := range List(cfg["merges"]) {
			merge := Obj(v)
			p, length := "row", "rows"
			if axis == "columns" {
				p, length = "column", "cols"
			}
			first, count := int(Num(merge[p], 0)), int(Num(merge[length], 1))
			if first < 0 || count < 1 || first > len(prev)+offset || count > len(prev)+offset-first {
				return issue("INVALID_GRID_MERGE", "/data/merges")
			}
			target := -1
			for j := first; j < first+count; j++ {
				k := 0
				if j >= offset {
					key := Str(Obj(prev[j-offset])["id"])
					at, ok := ids[key]
					if !ok {
						return issue("GRID_MERGE_CONFLICT", "/data/merges", key)
					}
					k = at + offset
				}
				if target < 0 {
					target = k
				}
				if k != target+j-first {
					return issue("GRID_MERGE_CONFLICT", "/data/merges")
				}
			}
			merge[p] = target
		}
	}
	return nil
}

// ValidateGridSource protects bindings when the advanced editor replaces
// several cells or imports a whole sheet. The same checks apply to CLI updates.
func ValidateGridSource(d, before, after O) error {
	if before == nil || reflect.DeepEqual(before, after) {
		return nil
	}
	if GridReadOnly(before) {
		return issue("READ_ONLY_CELL", "/datasets", Str(before["id"]))
	}
	for _, axis := range []string{"columns", "rows"} {
		byID := map[string]O{}
		for _, v := range List(after[axis]) {
			member := Obj(v)
			byID[Str(member["id"])] = member
		}
		for _, v := range List(before[axis]) {
			member := Obj(v)
			key := Str(member["id"])
			cur := byID[key]
			if GridReadOnly(member) && !reflect.DeepEqual(member, cur) {
				return issue("READ_ONLY_CELL", "/"+axis, key)
			}
		}
	}
	prevCols, prevRows := map[string]O{}, map[string]O{}
	for _, v := range List(before["columns"]) {
		col := Obj(v)
		prevCols[Str(col["id"])] = col
	}
	for _, v := range List(before["rows"]) {
		row := Obj(v)
		prevRows[Str(row["id"])] = row
	}
	for i, v := range List(after["rows"]) {
		row := Obj(v)
		old := Obj(prevRows[Str(row["id"])]["values"])
		for key, next := range Obj(row["values"]) {
			if reflect.DeepEqual(next, old[key]) {
				continue
			}
			if _, err := gridCellValue(next, false, prevCols[key]); err != nil {
				return issue("INVALID_CELL", fmt.Sprintf("/grid/%d/%s", i+1, key))
			}
		}
		for key, prev := range old {
			if GridReadOnly(prevCols[key]) && !reflect.DeepEqual(Obj(row["values"])[key], prev) {
				return issue("READ_ONLY_CELL", "/columns", key)
			}
		}
	}
	return nil
}

func validateBoundNumbers(src, before, after O) error {
	if src["type"] != "chart" {
		return nil
	}
	cfg := Obj(src["data"])
	first := cmp.Or(Str(cfg["x"]), Str(GridColumn(after, 0)["id"]))
	series := List(cfg["series"])
	nums := map[string]bool{}
	for _, col := range List(after["columns"]) {
		key := Str(Obj(col)["id"])
		nums[key] = key == first && cfg["chartType"] == "scatter" || key != first && (len(series) == 0 || slices.Contains(series, any(key))) || key == cfg["errorColumn"]
	}
	old := map[string]O{}
	for _, v := range List(before["rows"]) {
		row := Obj(v)
		old[Str(row["id"])] = Obj(row["values"])
	}
	for i, v := range List(after["rows"]) {
		row := Obj(v)
		prior := old[Str(row["id"])]
		for key, val := range Obj(row["values"]) {
			if !nums[key] || val == nil || val == "" || reflect.DeepEqual(val, prior[key]) {
				continue
			}
			n, err := strconv.ParseFloat(strings.TrimSpace(GridString(val)), 64)
			if err != nil || !isFiniteGrid(n) {
				return issue("INVALID_CELL", fmt.Sprintf("/grid/%d/%d", i+1, indexOf(List(after["columns"]), "id", key)+1), Str(src["id"]), key)
			}
		}
	}
	return nil
}
