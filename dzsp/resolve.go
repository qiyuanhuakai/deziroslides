package dzsp

import (
	"context"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"golang.org/x/mod/semver"
)

type versionRange struct{ lo, hi string }

func parseRange(s string) (versionRange, bool) {
	if core.Version(s) {
		return versionRange{lo: s}, true
	}
	if !strings.HasPrefix(s, "[") || !strings.HasSuffix(s, ")") {
		return versionRange{}, false
	}
	lower, upper, ok := strings.Cut(s[1:len(s)-1], ",")
	lower = strings.TrimSpace(lower)
	upper = strings.TrimSpace(upper)
	return versionRange{lower, upper}, ok && core.Version(lower) && core.Version(upper) && semver.Compare("v"+lower, "v"+upper) < 0
}

// Matches implements exact versions and half-open stable release ranges.
func Matches(raw, version string) bool {
	r, ok := parseRange(raw)
	if !ok || !core.Version(version) {
		return false
	}
	if r.hi == "" {
		return version == r.lo
	}
	return semver.Prerelease("v"+version) == "" && semver.Compare("v"+r.lo, "v"+version) <= 0 && semver.Compare("v"+version, "v"+r.hi) < 0
}

type constraint struct {
	dep  Dependency
	from string
}
type resolver struct {
	ctx     context.Context
	left    int
	locked  map[string]core.Identity
	choices map[string][]*state
}

func missing(id, reason string, chain []string) *core.Diagnostic {
	d := contract.Error("missing_dependency", "dependencies", reason)
	d.Ref = id
	d.Chain = slices.Clone(chain)
	d.Hint = "keep the current package or supply a compatible exact version"
	return d
}

// Resolve never consults a global package directory. A lock, when supplied,
// must be complete and still available, including all transitive hashes.
func Resolve(ctx context.Context, p *Package, options Options) ([]core.Identity, error) {
	s, err := resolve(ctx, p, options)
	if err != nil {
		return nil, err
	}
	return locks(s), nil
}
func locks(states []*state) []core.Identity {
	var out []core.Identity
	for _, dep := range states[1:] {
		out = append(out, dep.id)
	}
	return out
}
func resolve(ctx context.Context, p *Package, o Options) ([]*state, error) {
	root := p.current.Load()
	if root == nil {
		return nil, closed()
	}
	if len(o.Dependencies) > 4096 || len(o.Locked) > 256 {
		return nil, budget("dependencies", "too many dependencies")
	}
	r := resolver{ctx: ctx, left: 25000, choices: map[string][]*state{}}
	if o.Locked != nil {
		r.locked = map[string]core.Identity{}
		for _, id := range o.Locked {
			if !id.Valid() || r.locked[id.ID].ID != "" || id.ID == root.id.ID {
				return nil, bad(id.ID, "invalid lock")
			}
			r.locked[id.ID] = id
		}
	}
	seen := map[string]core.Identity{}
	seen[root.id.ID+"@"+root.id.Version] = root.id
	for _, pkg := range o.Dependencies {
		if pkg == nil {
			return nil, bad("dependency", "nil candidate")
		}
		s := pkg.current.Load()
		if s == nil {
			return nil, closed()
		}
		id := s.id
		k := id.ID + "@" + id.Version
		if prior, ok := seen[k]; ok {
			if prior != id {
				return nil, contract.Error("export_conflict", k, "same version has two different digests")
			}
			continue
		}
		seen[k] = id
		if r.locked == nil || r.locked[id.ID] == id {
			r.choices[id.ID] = append(r.choices[id.ID], s)
		}
	}
	for _, list := range r.choices {
		slices.SortFunc(list, func(a, b *state) int {
			if c := semver.Compare("v"+b.id.Version, "v"+a.id.Version); c != 0 {
				return c
			}
			return strings.Compare(a.id.Version, b.id.Version)
		})
	}
	selected := map[string]*state{root.id.ID: root}
	if err := r.solve(root, selected); err != nil {
		return nil, err
	}
	out := []*state{root}
	for _, id := range contract.Sorted(selected) {
		if id != root.id.ID {
			out = append(out, selected[id])
		}
	}
	return out, nil
}

func (r *resolver) solve(root *state, chosen map[string]*state) error {
	if err := r.ctx.Err(); err != nil {
		return err
	}
	r.left--
	if r.left < 0 || len(chosen) > 256 {
		return budget("dependencies", "dependency resolution limit")
	}
	stack := []string{}
	visiting, done := map[string]bool{}, map[string]bool{}
	pending := map[string][]constraint{}
	var visit func(*state) error
	visit = func(s *state) error {
		id := s.id.ID
		if done[id] {
			return nil
		}
		if visiting[id] {
			return missing(id, "dependency cycle", append(stack, id))
		}
		stack = append(stack, id)
		visiting[id] = true
		for _, d := range s.manifest.Dependencies {
			r.left--
			if r.left < 0 {
				return budget("dependencies", "dependency work limit")
			}
			if next := chosen[d.ID]; next != nil {
				if !Matches(d.Range, next.id.Version) {
					return missing(d.ID, "version conflict", append(stack, d.ID+"@"+d.Range))
				}
				if err := visit(next); err != nil {
					return err
				}
			} else {
				pending[d.ID] = append(pending[d.ID], constraint{d, strings.Join(stack, " / ")})
			}
		}
		stack = stack[:len(stack)-1]
		visiting[id] = false
		done[id] = true
		return nil
	}
	if err := visit(root); err != nil {
		return err
	}
	if len(pending) == 0 {
		if r.locked != nil && len(chosen)-1 != len(r.locked) {
			return missing(root.id.ID, "lock contains unreachable packages", nil)
		}
		return nil
	}
	id := contract.Sorted(pending)[0]
	var problem error
	for _, s := range r.choices[id] {
		ok := true
		for _, constraint := range pending[id] {
			r.left--
			if r.left < 0 {
				return budget(id, "dependency choices limit")
			}
			if !Matches(constraint.dep.Range, s.id.Version) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		chosen[id] = s
		err := r.solve(root, chosen)
		if err == nil {
			return nil
		}
		delete(chosen, id)
		if contract.Code(err) != "missing_dependency" {
			return err
		}
		problem = err
	}
	if problem != nil {
		return problem
	}
	chain := []string{}
	for _, c := range pending[id] {
		chain = append(chain, c.from+" / "+id+"@"+c.dep.Range)
	}
	return missing(id, "no candidate satisfies every constraint and lock", chain)
}
