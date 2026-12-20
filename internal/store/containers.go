package store

import (
	"cmp"
	"math"
	"slices"
	"strconv"
)

// Containers are solved in the local coordinate space shared by their
// children. Only the lowered scene is changed. Keyframe offsets thus animate
// the solution without continuously moving surrounding items.
type box struct{ x, y, w, h float64 }
type layoutItem struct {
	node, opts     O
	id             string
	nested, locked bool
}

func (it layoutItem) request(dim string) (string, float64, float64, float64) {
	option := cmp.Or(Str(it.opts[dim]), "fill")
	suffix := "Width"
	if dim == "h" {
		suffix = "Height"
	}
	lo, hi := max(0, Num(it.opts["min"+suffix], 1)), Num(it.opts["max"+suffix], math.Inf(1))
	size := Num(it.node[dim], lo)
	if option == "fit" {
		size = Num(it.opts["natural"+suffix], size)
	}
	if it.locked {
		option = "fixed"
	}
	return option, lo, hi, max(lo, min(hi, size))
}
func (it layoutItem) within(start, room float64, axis, align string) (float64, float64, bool) {
	kind, lo, hi, natural := it.request(axis)
	size := min(room, hi)
	switch kind {
	case "fixed":
		size = natural
	case "fit":
		size = min(size, natural)
	}
	if size < lo-1e-6 || size > room+1e-6 || lo > hi {
		return 0, 0, false
	}
	return aligned(start, room-size, align), size, true
}
func aligned(pos, free float64, align string) float64 {
	switch align {
	case "center":
		return pos + free/2
	case "end":
		return pos + free
	}
	return pos
}

func applyContainers(d, scene O, path string) error {
	list := List(scene["containers"])
	if len(list) == 0 {
		return nil
	}
	path += "/containers"
	index, err := indexCollection(list, path)
	if err != nil {
		return err
	}
	elements := map[string]O{}
	for _, o := range allObjects(d) {
		elements[Str(o["id"])] = o
	}
	parent := map[string]string{}
	paths := map[string]string{}
	for i, v := range list {
		c := Obj(v)
		id := Str(c["id"])
		where := path + "/" + strconv.Itoa(i)
		paths[id] = where
		if elements[id] != nil {
			return issue("LAYOUT_CONFLICT", where, id)
		}
		for j, raw := range List(c["children"]) {
			key := Str(raw)
			if index[key] == nil && elements[key] == nil {
				return issue("DANGLING_REFERENCE", where+"/children/"+strconv.Itoa(j), id, key)
			}
			if before := parent[key]; before != "" {
				return issue("LAYOUT_CONFLICT", where, id, key, before)
			}
			parent[key] = id
		}
	}
	done := map[string]bool{}
	for _, v := range list {
		id := Str(Obj(v)["id"])
		var chain []string
		for name := id; name != "" && !done[name]; name = parent[name] {
			if i := slices.Index(chain, name); i >= 0 {
				return issue("LAYOUT_CYCLE", paths[name], append(chain[i:], name)...)
			}
			if len(chain) > 256 {
				return issue("LAYOUT_DEPTH", paths[name], name)
			}
			chain = append(chain, name)
		}
		for _, name := range chain {
			done[name] = true
		}
	}
	var place func(O, int) error
	place = func(c O, depth int) error {
		cid := Str(c["id"])
		where := paths[cid]
		if depth > 256 {
			return issue("LAYOUT_DEPTH", where, cid)
		}
		children := List(c["children"])
		if len(children) == 0 {
			return nil
		}
		pad, gap := Num(c["padding"], 0), Num(c["gap"], 0)
		area := box{Num(c["x"], 0) + pad, Num(c["y"], 0) + pad, Num(c["w"], 0) - 2*pad, Num(c["h"], 0) - 2*pad}
		invalid := func(id string) error { return issue("UNSATISFIABLE_LAYOUT", where, Str(scene["id"]), cid, id) }
		if area.w <= 0 || area.h <= 0 || gap < 0 || pad < 0 {
			return invalid(cid)
		}
		var items []layoutItem
		var common string
		for i, raw := range children {
			id := Str(raw)
			node := elements[id]
			nested := index[id] != nil
			if nested {
				node = Copy(index[id])
			}
			if node["type"] == "edge" || node["type"] == "group" || Has(node, "x-master") {
				return issue("INVALID_LAYOUT_TARGET", where, cid, id)
			}
			scope := Str(node["parentId"])
			if i == 0 {
				common = scope
			} else if common != scope {
				return issue("LAYOUT_SPACE_MISMATCH", where, cid, id)
			}
			opts := Obj(node["x-layout"])
			if nested {
				opts = Obj(node["layout"])
			}
			locked := Obj(node["meta"])["lockedLayout"] == true || node["x-locked"] == true
			items = append(items, layoutItem{node, opts, id, nested, locked})
		}
		var boxes []box
		var problem error
		switch Str(c["mode"]) {
		case "row", "column":
			boxes, problem = flow(c, area, items, invalid)
		case "grid", "":
			boxes, problem = grid(c, area, items, invalid)
		default:
			return issue("INVALID_LAYOUT_MODE", where, cid)
		}
		if problem != nil {
			return problem
		}
		for i, item := range items {
			o := item.node
			if !item.nested {
				o["x-containerId"] = cid
			}
			if !item.locked {
				rect := boxes[i]
				o["x"], o["y"], o["w"], o["h"] = round(rect.x), round(rect.y), round(rect.w), round(rect.h)
			}
			if item.nested {
				if err := place(o, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, v := range list {
		if c := Obj(v); parent[Str(c["id"])] == "" {
			if err := place(c, 0); err != nil {
				return err
			}
		}
	}
	return nil
}

// Reserve cells before auto placement so a later explicit span cannot push
// another object into it. Place the other children in row-major reading order.
func grid(c O, a box, items []layoutItem, invalid func(string) error) ([]box, error) {
	cols, rows := int(Num(c["columns"], 1)), int(Num(c["rows"], 0))
	if cols < 1 || cols > 1024 || rows < 0 || rows > 10000 {
		return nil, invalid(Str(c["id"]))
	}
	gap := Num(c["gap"], 0)
	align := Str(c["align"])
	occupied := map[int]bool{}
	cells := make([][4]int, len(items))
	usedRows, offset := 0, 0
	for _, explicit := range []bool{true, false} {
		for i, it := range items {
			opts := it.opts
			if (Has(opts, "row") || Has(opts, "column")) != explicit {
				continue
			}
			spanX, spanY := int(Num(opts["colSpan"], 1)), int(Num(opts["rowSpan"], 1))
			if spanX <= 0 || spanY <= 0 || spanX > cols || spanY > 10000 || spanX*spanY > 1000000-len(occupied) {
				return nil, invalid(it.id)
			}
			row, col := int(Num(opts["row"], float64(i/cols))), int(Num(opts["column"], float64(i%cols)))
			fits := func() bool {
				if row < 0 || col < 0 || col > cols-spanX || row > 10000-spanY || rows > 0 && row > rows-spanY {
					return false
				}
				for y := row; y < row+spanY; y++ {
					for x := col; x < col+spanX; x++ {
						if occupied[y*cols+x] {
							return false
						}
					}
				}
				return true
			}
			if !explicit {
				for {
					row, col = offset/cols, offset%cols
					offset++
					if row >= 10000 || rows > 0 && row >= rows {
						return nil, invalid(it.id)
					}
					if fits() {
						break
					}
				}
			} else if !fits() {
				return nil, invalid(it.id)
			}
			for y := row; y < row+spanY; y++ {
				for x := col; x < col+spanX; x++ {
					occupied[y*cols+x] = true
				}
			}
			cells[i] = [4]int{col, row, spanX, spanY}
			usedRows = max(usedRows, row+spanY)
		}
	}
	if rows == 0 {
		rows = usedRows
	}
	cw, ch := (a.w+gap)/float64(cols)-gap, (a.h+gap)/float64(rows)-gap
	if cw <= 0 || ch <= 0 || cw < Num(c["minWidth"], 0) || ch < Num(c["minHeight"], 0) {
		return nil, invalid(items[0].id)
	}
	out := make([]box, len(items))
	for i, it := range items {
		cell := cells[i]
		x, w, okX := it.within(a.x+float64(cell[0])*(cw+gap), float64(cell[2])*(cw+gap)-gap, "w", align)
		y, h, okY := it.within(a.y+float64(cell[1])*(ch+gap), float64(cell[3])*(ch+gap)-gap, "h", align)
		if (!okX || !okY) && !it.locked {
			return nil, invalid(it.id)
		}
		out[i] = box{x, y, w, h}
	}
	return out, nil
}

// Flow computes each line independently. Natural measurements are supplied
// by the shared WebView measurer. A saved frame is the offline fallback.
func flow(c O, a box, items []layoutItem, invalid func(string) error) ([]box, error) {
	vertical := c["mode"] == "column"
	axis, cross := "w", "h"
	mainMin, crossMin := Num(c["minWidth"], 0), Num(c["minHeight"], 0)
	if vertical {
		axis, cross = "h", "w"
		a = box{a.y, a.x, a.h, a.w}
		mainMin, crossMin = crossMin, mainMin
	}
	gap := Num(c["gap"], 0)
	type demand struct {
		min, max, ideal float64
		fill            bool
	}
	needs := make([]demand, len(items))
	lines := []int{0}
	occupied := 0.
	for i, it := range items {
		kind, lo, hi, ideal := it.request(axis)
		if kind == "fixed" {
			lo = ideal
			hi = ideal
		} else {
			lo = max(lo, mainMin)
			if kind == "fit" {
				ideal = max(ideal, lo)
				hi = min(ideal, hi)
			}
		}
		if lo > hi || lo > a.w || math.IsInf(lo, 0) {
			return nil, invalid(it.id)
		}
		fill := kind != "fixed" && kind != "fit"
		ideal = max(lo, min(hi, ideal))
		if fill {
			ideal = lo
		}
		needs[i] = demand{lo, hi, ideal, fill}
		if c["wrap"] == true && occupied > 0 && occupied+gap+ideal > a.w+1e-6 {
			lines = append(lines, i)
			occupied = 0
		}
		if occupied != 0 {
			occupied += gap
		}
		occupied += ideal
	}
	step := (a.h + gap) / float64(len(lines))
	height := step - gap
	if height <= 0 || height < crossMin {
		return nil, invalid(items[0].id)
	}
	lines = append(lines, len(items))
	result := make([]box, len(items))
	sizes := make([]float64, len(items))
	for j, first := range lines[:len(lines)-1] {
		last := lines[j+1]
		free := a.w - gap*float64(last-first-1)
		preferred := 0.
		for i := first; i < last; i++ {
			q := needs[i]
			sizes[i] = q.min
			free -= sizes[i]
			if !q.fill {
				preferred += q.ideal - q.min
			}
			if free < -1e-6 {
				return nil, invalid(items[i].id)
			}
		}
		if preferred > 0 {
			fraction := min(1., free/preferred)
			for i := first; i < last; i++ {
				q := needs[i]
				if q.fill {
					continue
				}
				extra := fraction * (q.ideal - q.min)
				sizes[i] += extra
				free -= extra
			}
		}
		// Solve equal shares for fill items, clamping individual minima/maxima.
		var active []int
		total := free
		for i := first; i < last; i++ {
			if needs[i].fill {
				active = append(active, i)
				total += sizes[i]
			}
		}
		if len(active) > 0 {
			// A high minimum and a low maximum can both bind initially.
			// Solve the monotonic sum instead of freezing both prematurely.
			lo, hi := 0., total
			share := total / float64(len(active))
			for range 54 {
				used := 0.
				for _, i := range active {
					q := needs[i]
					sizes[i] = max(q.min, min(q.max, share))
					used += sizes[i]
				}
				if math.Abs(total-used) < 1e-10 {
					break
				}
				if used > total {
					hi = share
				} else {
					lo = share
				}
				share = (lo + hi) / 2
			}
		}
		free = a.w - gap*float64(last-first-1)
		for i := first; i < last; i++ {
			free -= sizes[i]
		}
		if free < -1e-6 {
			return nil, invalid(items[first].id)
		}
		cursor := aligned(a.x, free, Str(c["justify"]))
		space := gap
		if c["justify"] == "between" && last-first > 1 {
			space += free / float64(last-first-1)
		}
		for i := first; i < last; i++ {
			it := items[i]
			pos, h, ok := it.within(a.y+float64(j)*step, height, cross, cmp.Or(Str(it.opts["align"]), Str(c["align"])))
			if !ok && !it.locked {
				return nil, invalid(it.id)
			}
			result[i] = box{cursor, pos, sizes[i], h}
			if vertical {
				result[i] = box{pos, cursor, h, sizes[i]}
			}
			cursor += sizes[i] + space
		}
	}
	return result, nil
}
