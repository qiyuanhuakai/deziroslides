package core

import (
	"context"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"golang.org/x/mod/semver"
)

func Version(s string) bool {
	v := "v" + s
	return len(v) <= 96 && semver.IsValid(v) && semver.Canonical(v)+semver.Build(v) == v
}
func PackageID(id string) bool {
	if !contract.Key(id) || !strings.Contains(id, ".") || strings.ToLower(id) != id {
		return false
	}
	for _, part := range strings.Split(id, ".") {
		if !contract.Key(part) || part[0] == '-' || strings.HasSuffix(part, "-") {
			return false
		}
	}
	return true
}
func (id Identity) Valid() bool {
	return PackageID(id.ID) && Version(id.Version) && DigestKey(id.SHA256)
}
func (id Identity) String() string { return id.ID + "@" + id.Version + "#" + id.SHA256 }

// Descriptor is all a host needs for discovery and validation. A disabled
// entry is still inspectable. No provider call is needed for inspection.
type Descriptor struct {
	Package       Identity          `json:"package"`
	ID            string            `json:"id"`
	Kind          string            `json:"kind"`
	Name          map[string]string `json:"name,omitempty"`
	Description   string            `json:"description,omitempty"`
	Keywords      []string          `json:"keywords,omitempty"`
	Input         Schema            `json:"input"`
	Output        string            `json:"output"`
	OutputSchema  *Schema           `json:"outputSchema,omitempty"`
	Requires      []string          `json:"requires,omitempty"`
	Editable      []string          `json:"editable,omitempty"`
	Deterministic bool              `json:"deterministic"`
	Portability   string            `json:"portability"`
	Definition    string            `json:"definition"`
	Dependencies  []Identity        `json:"dependencies,omitempty"`
	Unavailable   *Diagnostic       `json:"unavailable,omitempty"`
}

func (d Descriptor) Ref() string    { return d.Package.ID + "/" + d.ID }
func (d Descriptor) Locked() string { return d.Package.String() + "/" + d.ID }
func (d Descriptor) Validate(input Object) error {
	_, err := d.Input.Resolve(input)
	if err != nil {
		return diag(err, d.Ref())
	}
	return nil
}
func (d Descriptor) Check() error {
	if !d.Package.Valid() || !contract.Key(d.ID) || !DigestKey(d.Definition) || !contract.Label(d.Description, 4096) || !Kind(d.Kind) || d.Input.Type != "object" || !contract.Key(d.Output) || !slices.Contains([]string{"portable", "static", "host"}, d.Portability) {
		return invalid(d.Ref(), "invalid descriptor")
	}
	if err := d.Input.Check(); err != nil {
		return err
	}
	if d.OutputSchema != nil {
		if err := d.OutputSchema.Check(); err != nil {
			return err
		}
	}
	if len(d.Name) > 64 || len(d.Editable) > 512 || len(d.Keywords) > 256 || len(d.Requires) > 256 || len(d.Dependencies) > 256 {
		return invalid(d.Ref(), "excessive metadata")
	}
	for lang, n := range d.Name {
		if !contract.Key(lang) || !contract.Label(n, 256) {
			return invalid(d.Ref(), "invalid display name")
		}
	}
	for _, w := range d.Keywords {
		if !contract.Label(w, 256) {
			return invalid(d.Ref(), "invalid keyword")
		}
	}
	for _, a := range [][]string{d.Editable, d.Requires} {
		for i, k := range a {
			if !contract.Key(k) || slices.Contains(a[:i], k) {
				return invalid(k, "invalid metadata key")
			}
		}
	}
	for _, dep := range d.Dependencies {
		if !dep.Valid() {
			return invalid(dep.ID, "invalid dependency")
		}
	}
	return nil
}

func Kind(kind string) bool {
	switch kind {
	case "component", "generator", "rule", "recipe", "style", "scene", "template", "example", "asset", "guide", "test", "mapping", "events", "handler", "dataset":
		return true
	}
	return false
}

// Provider is trusted Go code. A builder, data converter and asset reader
// are independent facets. A catalogue entry need only implement Describe.
type Provider interface{ Describe() Descriptor }
type Builder interface {
	Build(context.Context, Object) (Snapshot, error)
}
type Converter interface {
	Convert(context.Context, Object) (any, error)
}
type Reader interface {
	Read(context.Context) ([]byte, error)
}

type Generator struct {
	Desc     Descriptor
	Generate func(context.Context, Object) (Snapshot, error)
}

func (g Generator) Describe() Descriptor { return g.Desc }
func (g Generator) Build(ctx context.Context, v Object) (Snapshot, error) {
	if g.Generate == nil {
		return Snapshot{}, contract.Error("missing_generator", g.Desc.Ref(), "missing implementation")
	}
	return g.Generate(ctx, v)
}

// Capabilities is a fresh list. Hosts can declare other explicitly installed
// capabilities on an individual Engine. A script VM is never assumed.
func Capabilities() []string {
	return []string{"scene.v1", "events.v1", "tracks.v1", "grid.v1", "batch.v1", "expr.v1", "rules.v1", "assets.v1", "relations.v1", "controls.v1"}
}
func Missing(require, have []string) []string {
	var a []string
	for _, id := range require {
		if !slices.Contains(have, id) {
			a = append(a, id)
		}
	}
	slices.Sort(a)
	return slices.Compact(a)
}
func NotSupported(ref string, missing []string) *Diagnostic {
	d := contract.Error("unsupported_capability", "requires", "required capabilities are unavailable")
	d.Ref = ref
	d.Missing = slices.Clone(missing)
	d.Hint = "use a compatible host or choose the saved result"
	return d
}
