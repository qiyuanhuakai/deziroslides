package store

import "slices"

// closingPath finds a shortest explanation for a dependency rejected at
// 'target'. Start with all its sources so a long first branch can't hide a
// shorter conflict. A node is visited at most once per search.
func closingPath(edges map[string][]string, target string, sources []string, member map[string]bool, limit int) []string {
	type hop struct {
		id          string
		prev, depth int
	}
	queue := []hop{{target, -1, 0}}
	seen := map[string]bool{target: true}
	for i := 0; i < len(queue); i++ {
		at := queue[i]
		if limit > 0 && at.depth+2 >= limit {
			break
		}
		next := edges[at.id]
		if i == 0 {
			next = sources
		}
		for _, s := range next {
			if s == target {
				path := make([]string, at.depth+2)
				path[len(path)-1] = target
				for j := i; j >= 0; j = queue[j].prev {
					path[queue[j].depth] = queue[j].id
				}
				return path
			}
			if seen[s] || member != nil && !member[s] {
				continue
			}
			seen[s] = true
			queue = append(queue, hop{s, i, at.depth + 1})
		}
	}
	return nil
}

// A healthy dependency graph is checked in O(V+E). Search only cyclic
// strongly connected components for the shortest actionable conflict.
// IDs and outgoing edges retain declaration order to make ties stable.
func cycles(edges map[string][]string, roots []string, code, path string) error {
	type point struct {
		pos, low int
		active   bool
	}
	var stack, best []string
	vertices := map[string]*point{}
	check := func(group []string) {
		if len(best) == 2 {
			return
		}
		if len(group) == 1 {
			id := group[0]
			if slices.Contains(edges[id], id) {
				best = []string{id, id}
			}
			return
		}
		if len(best) == 3 {
			for _, id := range group {
				if slices.Contains(edges[id], id) {
					best = []string{id, id}
					return
				}
			}
			return
		}
		member := map[string]bool{}
		for _, id := range group {
			member[id] = true
		}
		// In a simple ring, every rotation has the same length.
		branches := false
		for _, id := range group {
			count := 0
			for _, to := range edges[id] {
				if member[to] {
					count++
				}
			}
			if count > 1 {
				branches = true
				break
			}
		}
		for _, id := range group {
			if chain := closingPath(edges, id, edges[id], member, len(best)); len(chain) > 0 {
				best = chain
			}
			if len(best) == 2 || !branches {
				break
			}
		}
	}
	var visit func(string)
	visit = func(id string) {
		here := &point{len(vertices), len(vertices), true}
		vertices[id] = here
		stack = append(stack, id)
		for _, next := range edges[id] {
			if n := vertices[next]; n == nil {
				visit(next)
				here.low = min(here.low, vertices[next].low)
			} else if n.active {
				here.low = min(here.low, n.pos)
			}
		}
		if here.low != here.pos {
			return
		}
		start := len(stack)
		for {
			start--
			v := stack[start]
			vertices[v].active = false
			if v == id {
				break
			}
		}
		check(stack[start:])
		stack = stack[:start]
	}
	for _, id := range roots {
		if vertices[id] == nil {
			visit(id)
		}
		if len(best) == 2 {
			break
		}
	}
	if len(best) > 0 {
		return issue(code, path, best...)
	}
	return nil
}
