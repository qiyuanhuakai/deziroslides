package engine

import "math"

func (g *graphic) animate(frames []Object) {
	var groups []*graphic
	rows, cols := map[string]int{}, map[string]int{}
	for _, v := range g.children {
		if v.attrs["data-item"] == nil {
			continue
		}
		r, c := str(v.attrs["data-item"]), str(v.attrs["data-series"])
		if _, ok := rows[r]; !ok {
			rows[r] = len(rows)
		}
		if _, ok := cols[c]; !ok {
			cols[c] = len(cols)
		}
		groups = append(groups, v)
	}
	if len(groups) == 0 {
		return
	}
	for _, m := range frames {
		a := obj(m["a"])
		k := str(a["kind"])
		r := num(m["r"], 0)
		if !oneOf(k, "line", "grow", "rows", "columns", "rowHighlight", "max") {
			continue
		}
		if k == "line" {
			for _, l := range g.children {
				if len(l.path) > 0 {
					if path := chartPath(l.path, r); path != "" {
						l.attrs["d"] = path
					} else {
						l.attrs["opacity"] = 0.
					}
				}
			}
		}
		row, col := str(a["rowId"]), str(a["columnId"])
		peak := math.Inf(-1)
		if k == "max" {
			for _, v := range groups {
				if num(v.attrs["opacity"], 0) != 0 && (col == "" || v.attrs["data-series"] == col) {
					peak = max(peak, num(v.attrs["data-numeric"], math.Inf(-1)))
				}
			}
		}
		order := ranks(a)
		for i, v := range groups {
			item, series := str(v.attrs["data-item"]), str(v.attrs["data-series"])
			if row != "" && item != row || col != "" && series != col {
				continue
			}
			id, index, count := item, rows[item], len(rows)
			if k == "columns" {
				id, index, count = series, cols[series], len(cols)
			}
			if a["index"] != nil && num(a["index"], -1) != float64(index) {
				continue
			}
			gap := num(a["staggerMs"], 0)
			switch k {
			case "line", "grow":
				if k == "grow" && v.attrs["data-zero"] != nil {
					t := order.fraction(m, id, i, len(groups), gap)
					base := num(v.attrs["data-zero"], 0)
					for _, child := range v.children {
						p := child.attrs
						if child.tag == "rect" {
							h := num(p["height"], 0) * t
							p["height"], p["y"], p["rx"] = h, mix(base, num(p["y"], 0), t), min(num(p["rx"], 0), h/2)
						} else if child.tag == "text" {
							p["opacity"] = t
						}
					}
				} else {
					t := unit(r*float64(len(groups)) - float64(i))
					if order != nil {
						t = order.fraction(m, id, i, len(groups), gap)
					}
					v.attrs["opacity"] = num(v.attrs["opacity"], 1) * t
				}
			case "max", "rowHighlight":
				if k == "max" && num(v.attrs["data-numeric"], math.NaN()) != peak || k == "rowHighlight" && row == "" && a["index"] == nil && rows[item] != 0 {
					continue
				}
				t := r
				if !truth(a["hold"]) {
					t = math.Sin(math.Pi * r)
				}
				if t > .001 {
					color := "#ffd265"
					if k == "max" {
						color = "#ffb950"
					}
					for _, child := range v.children {
						if oneOf(child.tag, "rect", "path", "circle") {
							child.attrs["stroke"], child.attrs["stroke-width"] = ink(a["color"], color), 3*t
						}
					}
				}
			default:
				t := r
				if order != nil || a["index"] == nil && row == "" && col == "" {
					if gap == 0 {
						gap = math.Round(num(m["duration"], 0) / float64(count) * .68)
					}
					t = order.fraction(m, id, index, count, gap)
				}
				v.attrs["opacity"] = num(v.attrs["opacity"], 1) * t
			}
		}
	}
}
