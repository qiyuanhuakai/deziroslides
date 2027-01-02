package store

import (
	"fmt"
	"math"

	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

// The renderer never has to guess whether a subpath has a start or whether
// a partial mapping applies to this particular pair of keys.
func checkShapePath(a O, st, prev State, path string) error {
	targets := motionIDs(a, "targets")
	fixed, _ := a["shapeKeys"].(*trajectory.Contours)
	keys, _ := a["shapeKeys"].([]any)
	if a["kind"] != "shapePath" || len(targets) != 1 || fixed == nil && (len(keys) < 2 || len(keys) > 128) {
		return issue("MOTION_PATH", path+"/shapeKeys", Str(a["id"]))
	}
	node := st.Elements[targets[0]]
	if node == nil {
		node = prev.Elements[targets[0]]
	}
	if node["type"] != "shape" || node["shape"] != "freeform" && node["shape"] != "polyline" {
		return issue("MOTION_TARGET", path+"/targets", targets[0])
	}
	if fixed != nil {
		// The columns have a checked clock, fixed vertex count and no
		// subpaths or handles. Preserve the original cumulative limit.
		if i := 8192 / fixed.Path(0).Len(); i < fixed.Len() {
			return issue("MOTION_PATH", fmt.Sprintf("%s/shapeKeys/%d/points", path, i))
		}
		return nil
	}
	prior, total, last := 0, 0, -1.
	for i, raw := range keys {
		k := Obj(raw)
		at := fmt.Sprintf("%s/shapeKeys/%d", path, i)
		t := Num(k["t"], -1)
		if !finiteParam(t) || t <= last || i == 0 && t != 0 || i == len(keys)-1 && t != 1 {
			return issue("MOTION_KEY_TIME", at+"/t", Str(a["id"]))
		}
		last = t
		n := pointCount(k["points"])
		total += n
		if total > 8192 || n < 2 || n > 512 {
			return issue("MOTION_PATH", at+"/points")
		}
		// A packed key has only x,y, so all its vertices form one contour.
		pts, plain := k["points"].([]any)
		count, size := 0, 0
		if !plain {
			count = 1
		}
		for j, point := range pts {
			v := Obj(point)
			if v["move"] == true && size > 0 {
				if size < 2 {
					return issue("MOTION_PATH", fmt.Sprintf("%s/points/%d", at, j))
				}
				count++
				size = 0
			}
			size++
			if v["close"] == true {
				if size < 2 {
					return issue("MOTION_PATH", fmt.Sprintf("%s/points/%d", at, j))
				}
				count++
				size = 0
			}
		}
		if size == 1 {
			return issue("MOTION_PATH", at+"/points")
		}
		if size > 1 {
			count++
		}
		if count > 32 {
			return issue("MOTION_PATH", at+"/points")
		}
		if Has(k, "order") {
			order := List(k["order"])
			seen := map[int]bool{}
			if i == 0 || len(order) != count || prior != count {
				return issue("MOTION_PAIR", at+"/order")
			}
			for _, q := range order {
				value := Num(q, -1)
				if math.Trunc(value) != value || value < 0 || value >= float64(count) || seen[int(value)] {
					return issue("MOTION_PAIR", at+"/order")
				}
				seen[int(value)] = true
			}
		}
		if Has(k, "trim") {
			trim := List(k["trim"])
			if len(trim) != 2 || Num(trim[0], -1) < 0 || Num(trim[1], 2) > 1 || Num(trim[0], 0) > Num(trim[1], 1) {
				return issue("INVALID_RANGE", at+"/trim")
			}
		}
		prior = count
	}
	return nil
}
