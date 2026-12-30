package engine

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"
)

type vertexBox struct {
	id                    string
	x, y, w, h, r, dx, dy float64
	in, out               []int
}
type connection struct{ from, to int }

var errLayout = errors.New("LAYOUT_UNAVAILABLE")

// Arrange accepts the existing dagre (layered, left to right) and force
// request names. Geometry is a suggestion. It changes a slide only when
// the editor or agent commits the returned coordinates.
func Arrange(ctx context.Context, req Object) ([]Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	nodes, edges := list(req["nodes"]), list(req["edges"])
	width, height := num(req["width"], 1280), num(req["height"], 720)
	byID := make(map[string]int, len(nodes))
	v := make([]vertexBox, len(nodes))
	for i, item := range nodes {
		o := obj(item)
		id := str(o["id"])
		if _, ok := byID[id]; ok || id == "" {
			return nil, errLayout
		}
		byID[id] = i
		w, h := num(o["w"], 0), num(o["h"], 0)
		v[i] = vertexBox{id: id, x: num(o["x"], 0) + w/2, y: num(o["y"], 0) + h/2, w: w, h: h, r: math.Hypot(w, h)/2 + 15}
	}
	links := make([]connection, 0, len(edges))
	for _, item := range edges {
		e := obj(item)
		a, ok := byID[str(e["from"])]
		b, valid := byID[str(e["to"])]
		if !ok || !valid {
			return nil, errLayout
		}
		if a == b {
			continue
		}
		v[a].out = append(v[a].out, b)
		v[b].in = append(v[b].in, a)
		links = append(links, connection{a, b})
	}
	var err error
	switch req["algo"] {
	case "dagre":
		err = layered(ctx, v, width, height)
	case "force":
		err = forceLayout(ctx, v, links, width, height)
	default:
		err = errLayout
	}
	if err != nil {
		return nil, err
	}
	result := make([]Object, len(v))
	for j, p := range v {
		if !finite(p.x + p.y) {
			return nil, errLayout
		}
		result[j] = Object{"id": p.id, "x": p.x - p.w/2, "y": p.y - p.h/2}
	}
	return result, ctx.Err()
}

// Assign ranks on a DAG formed by reversing DFS back edges. The original
// edges and the input order are never rewritten. Alternate barycentric sweeps
// to reduce crossings, then centre each layer using measured object sizes.
func layered(ctx context.Context, v []vertexBox, width, height float64) error {
	if len(v) == 0 {
		return nil
	}
	n := len(v)
	visited := make([]bool, n)
	sequence := make([]int, 0, n)
	type cursor struct{ id, k int }
	for start := range v {
		if visited[start] {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		stack := []cursor{{start, 0}}
		visited[start] = true
		for len(stack) > 0 {
			c := &stack[len(stack)-1]
			p := &v[c.id]
			if c.k >= len(p.out) {
				sequence = append(sequence, c.id)
				stack = stack[:len(stack)-1]
				continue
			}
			id := p.out[c.k]
			c.k++
			if !visited[id] {
				stack = append(stack, cursor{id, 0})
				visited[id] = true
			}
		}
	}
	slices.Reverse(sequence)
	pos, rank := make([]int, n), make([]int, n)
	for i, id := range sequence {
		pos[id] = i
	}
	highest := 0
	for _, id := range sequence {
		for _, neighbors := range [][]int{v[id].out, v[id].in} {
			for _, next := range neighbors {
				if pos[next] > pos[id] {
					rank[next] = max(rank[next], rank[id]+1)
					highest = max(highest, rank[next])
				}
			}
		}
	}
	layers := make([][]int, highest+1)
	for id, k := range rank {
		pos[id] = len(layers[k])
		layers[k] = append(layers[k], id)
	}
	weights := make([]float64, n)
	for pass := 0; pass < 6; pass++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		for step := 1; step <= highest; step++ {
			k := step
			reverse := pass%2 != 0
			if reverse {
				k = highest - step
			}
			layer := layers[k]
			for _, id := range layer {
				sum, count := 0., 0.
				for _, links := range [][]int{v[id].in, v[id].out} {
					for _, j := range links {
						if reverse == (rank[j] > k) {
							sum += (float64(pos[j]) + .5) / float64(len(layers[rank[j]]))
							count++
						}
					}
				}
				weights[id] = (float64(pos[id]) + .5) / float64(len(layer))
				if count > 0 {
					weights[id] = sum / count
				}
			}
			slices.SortStableFunc(layer, func(a, b int) int { return cmp.Compare(weights[a], weights[b]) })
			for j, id := range layer {
				pos[id] = j
			}
		}
	}
	totalW := 0.
	for _, l := range layers {
		tallest, w := -38., 0.
		for _, id := range l {
			w = max(w, v[id].w)
			tallest += v[id].h + 38
		}
		top := (height - tallest) / 2
		for _, id := range l {
			v[id].x = totalW + w/2
			v[id].y = top + v[id].h/2
			top += v[id].h + 38
		}
		totalW += w + 80
	}
	for j := range v {
		v[j].x += (width - totalW + 80) / 2
	}
	return nil
}

// Deterministic damped force layout. Equal starting positions get a fixed
// direction derived from their order. A sweep limits distant pair work on
// large graphs, and each iteration is cancellable.
func forceLayout(ctx context.Context, v []vertexBox, edges []connection, width, height float64) error {
	n := len(v)
	if n == 0 {
		return nil
	}
	order := make([]int, n)
	rmax := 0.
	seen := map[Point]int{}
	for i := range v {
		p := &v[i]
		order[i] = i
		rmax = max(rmax, p.r)
		key := Point{p.x, p.y}
		if k := seen[key]; k > 0 {
			r := p.r * 1.6 * math.Sqrt(float64(k))
			s, c := math.Sincos(float64(k) * 2.399963229728653)
			p.x += r * c
			p.y += r * s
		}
		seen[key]++
	}
	center := func() {
		mx, my := 0., 0.
		for i := range v {
			mx += v[i].x
			my += v[i].y
		}
		mx = mx/float64(n) - width/2
		my = my/float64(n) - height/2
		for i := range v {
			v[i].x -= mx
			v[i].y -= my
		}
	}
	degree := make([]float64, n)
	for i := range v {
		degree[i] = float64(len(v[i].out) + len(v[i].in))
	}
	alpha, decay := 1., math.Pow(.001, 1./300)
	for range 220 {
		if err := ctx.Err(); err != nil {
			return err
		}
		alpha *= decay
		center()
		if n > 256 {
			slices.SortStableFunc(order, func(i, j int) int { return cmp.Compare(v[i].x, v[j].x) })
		}
		for k, i := range order {
			if k&127 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			a := &v[i]
			for _, j := range order[k+1:] {
				b := &v[j]
				dx, dy := b.x-a.x, b.y-a.y
				if n > 256 && dx > max(600, rmax*2+60) {
					break
				}
				if dx == 0 && dy == 0 {
					dx, dy = 1, 1
				}
				amount := 230 * alpha / max(1, dx*dx+dy*dy)
				a.dx -= dx * amount
				a.dy -= dy * amount
				b.dx += dx * amount
				b.dy += dy * amount
			}
		}
		for _, link := range edges {
			a, b := &v[link.from], &v[link.to]
			dx, dy := b.x+b.dx-a.x-a.dx, b.y+b.dy-a.y-a.dy
			dist := max(1, math.Hypot(dx, dy))
			k := (dist - 190) / dist * alpha / min(degree[link.from], degree[link.to])
			bias := degree[link.from] / (degree[link.from] + degree[link.to])
			a.dx += dx * k * (1 - bias)
			a.dy += dy * k * (1 - bias)
			b.dx -= dx * k * bias
			b.dy -= dy * k * bias
		}
		for k, i := range order {
			a := &v[i]
			for _, j := range order[k+1:] {
				b := &v[j]
				if n > 256 && b.x-a.x > rmax*2+240 {
					break
				}
				dx, dy := b.x+b.dx-a.x-a.dx, b.y+b.dy-a.y-a.dy
				if dx == 0 && dy == 0 {
					dx = .001
				}
				radius := a.r + b.r
				if dx*dx+dy*dy >= radius*radius {
					continue
				}
				amount := radius/math.Hypot(dx, dy) - 1
				bias := b.r * b.r / (a.r*a.r + b.r*b.r)
				a.dx -= dx * amount * bias
				a.dy -= dy * amount * bias
				b.dx += dx * amount * (1 - bias)
				b.dy += dy * amount * (1 - bias)
			}
		}
		for i := range v {
			p := &v[i]
			p.dx = clamp(p.dx*.6, -120, 120)
			p.dy = clamp(p.dy*.6, -120, 120)
			p.x += p.dx
			p.y += p.dy
		}

	}
	center()
	return nil
}
