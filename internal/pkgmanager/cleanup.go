package pkgmanager

import (
	"context"
	"os"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core"
)

// Clean prunes verified, unreferenced install payloads only. It does not
// follow links, walk user data or recognize files by extension alone.
func (m Manager) Clean(ctx context.Context) error {
	f, err := m.writer()
	if err != nil {
		return err
	}
	defer f.Close()
	i, err := m.List()
	if err != nil {
		return err
	}
	live := map[string]bool{}
	for _, r := range i.Packages {
		live[r.Package.SHA256] = true
	}
	a, err := os.ReadDir(m.Dir)
	if err != nil {
		return err
	}
	for _, d := range a {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := d.Name()
		digest := strings.TrimSuffix(strings.TrimPrefix(name, "payload-"), ".dzsp")
		if !live[digest] && core.DigestKey(digest) && name == "payload-"+digest+".dzsp" && d.Type().IsRegular() {
			m.removePayload(core.Identity{SHA256: digest})
		}
	}
	return nil
}
