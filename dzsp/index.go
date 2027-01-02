package dzsp

import (
	"context"
	"github.com/qiyuanhuakai/deziroslides/core"
)

// IndexEntry allows an installer to preselect versions using only the
// manifest identities. Mount always verifies a fresh selection against
// actual packages. The index itself cannot authorize or provide code.
type IndexEntry struct {
	Package      core.Identity `json:"package"`
	Dependencies []Dependency  `json:"dependencies,omitempty"`
}

func Select(ctx context.Context, root IndexEntry, candidates []IndexEntry, locked []core.Identity) ([]core.Identity, error) {
	wrap := func(i IndexEntry) (*Package, error) {
		if !i.Package.Valid() || len(i.Dependencies) > 64 {
			return nil, bad(i.Package.ID, "invalid package index entry")
		}
		s := &state{id: i.Package, manifest: Manifest{Dependencies: i.Dependencies}}
		p := &Package{}
		p.current.Store(s)
		return p, nil
	}
	if len(candidates) > 4096 {
		return nil, budget("index", "too many installed packages")
	}
	p, err := wrap(root)
	if err != nil {
		return nil, err
	}
	o := Options{Locked: locked}
	for _, item := range candidates {
		q, err := wrap(item)
		if err != nil {
			return nil, err
		}
		o.Dependencies = append(o.Dependencies, q)
	}
	return Resolve(ctx, p, o)
}
