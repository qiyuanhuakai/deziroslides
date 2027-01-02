package dzsp

import (
	"context"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
)

// Script carries identity, never mutable VM state. Source text is provided to
// the executor only on an authorized Build. Discovery never invokes it.
type Script struct {
	Package core.Identity `json:"package"`
	ID      string        `json:"export"`
	Role    string        `json:"role"`
	Entry   string        `json:"entry"`
	Digest  string        `json:"sha256"`
}
type Grant struct {
	Script    Script `json:"script"`
	Scope     string `json:"scope"`
	InputHash string `json:"input_sha256"`
}
type Executor interface {
	Execute(context.Context, Grant, []byte, core.Object) (any, error)
}
type Options struct {
	Dependencies []*Package
	Locked       []core.Identity
	Executor     Executor
	Scope        string
	Grants       []Grant
}

// GrantFor freezes one host approval to the effective parameters, package,
// script and task. Its caller is the host, never the package being evaluated.
func (p *Package) GrantFor(id, scope string, input core.Object) (Grant, error) {
	s := p.current.Load()
	if s == nil {
		return Grant{}, closed()
	}
	if !s.policy.extensions {
		return Grant{}, contract.Error("execution_disabled", id, "opened data only")
	}
	if !contract.Key(scope) {
		return Grant{}, contract.Error("permission_denied", id, "explicit task scope required")
	}
	for _, it := range s.items {
		if it.desc.ID != id || it.script == nil {
			continue
		}
		v, err := it.desc.Input.Resolve(input)
		if err != nil {
			return Grant{}, err
		}
		hash, err := contract.Hash(v)
		if err != nil {
			return Grant{}, err
		}
		return Grant{*it.script, scope, hash}, nil
	}
	return Grant{}, contract.Error("missing_generator", id, "not a generator export")
}

// Handler returns a copy for a host that explicitly requests this role. It
// cannot be used as a generator. A player still decides whether to execute it.
func (p *Package) Handler(id string) (reaction.Definition, error) {
	s := p.current.Load()
	if s == nil {
		return reaction.Definition{}, closed()
	}
	if !s.policy.extensions {
		return reaction.Definition{}, contract.Error("execution_disabled", id, "opened data only")
	}
	for _, it := range s.items {
		if it.desc.ID == id && it.definition != nil {
			h, err := contract.Copy(*it.definition)
			if err != nil {
				return reaction.Definition{}, err
			}
			h.Source = string(s.files[it.meta.Path])
			return h, h.Check()
		}
	}
	return reaction.Definition{}, contract.Error("missing_dependency", id, "no such handler")
}

type provider struct{ it item }

func (p provider) Describe() core.Descriptor { return p.it.desc }

type reader struct {
	provider
	data []byte
}

func (p reader) Read(ctx context.Context) ([]byte, error) { return p.data, ctx.Err() }

type conversion struct{ provider }

func (p conversion) Convert(ctx context.Context, input core.Object) (any, error) {
	return p.it.rule.eval(ctx, input)
}

type build struct {
	provider
	executor Executor
	grants   []Grant
	source   []byte
}

func (p build) Build(ctx context.Context, input core.Object) (core.Snapshot, error) {
	switch {
	case p.it.static != nil:
		return *p.it.static, nil
	case p.it.rule != nil:
		v, err := p.it.rule.eval(ctx, input)
		if err != nil {
			return core.Snapshot{}, err
		}
		return p.it.output(ctx, v)
	default:
		data, err := p.execute(ctx, input)
		if err != nil {
			return core.Snapshot{}, err
		}
		return p.it.output(ctx, data)
	}
}

type scriptedMapping struct {
	provider
	run build
}

func (p scriptedMapping) Convert(ctx context.Context, input core.Object) (any, error) {
	return p.run.execute(ctx, input)
}
func (p build) execute(ctx context.Context, input core.Object) (any, error) {
	if p.it.script != nil && p.executor != nil {
		hash, err := contract.Hash(input)
		if err != nil {
			return nil, err
		}
		for _, g := range p.grants {
			if hash != g.InputHash || g.Script != *p.it.script {
				continue
			}
			data, err := p.executor.Execute(ctx, g, slices.Clone(p.source), input)
			if err != nil {
				return nil, err
			}
			return data, nil
		}
		return nil, contract.Error("permission_denied", p.it.desc.ID, "input differs from the task grant")
	}
	return nil, contract.Error("missing_generator", p.it.desc.ID, "implementation unavailable")
}

// Mount fixes dependencies and permissions before making a single atomic
// registry change. Dependencies do not implicitly expose their own exports.
func Mount(ctx context.Context, e *core.Engine, p *Package, o Options) (*core.Mount, error) {
	if p == nil || e == nil {
		return nil, bad("mount", "missing package or engine")
	}
	selected, err := resolve(ctx, p, o)
	if err != nil {
		return nil, err
	}
	root := selected[0]
	if len(o.Grants) > 4096 {
		return nil, budget("grants", "too many grants")
	}
	executable := o.Executor != nil && root.policy.extensions
	have := e.Capabilities()
	if executable {
		have = append(have, GeneratorAPI)
	}
	for _, dep := range selected {
		if miss := core.Missing(dep.manifest.Requires.Capabilities, have); len(miss) != 0 {
			return nil, core.NotSupported(dep.id.ID, miss)
		}
	}
	lock := locks(selected)
	group := core.Group{Package: root.id}
	if executable {
		group.Capabilities = []string{GeneratorAPI}
	}
	if executable && len(o.Grants) > 0 {
		if !contract.Key(o.Scope) {
			return nil, contract.Error("permission_denied", "scope", "missing explicit task")
		}
		group.Policy, _ = contract.Hash([]any{o.Scope, o.Grants})
	}
	for _, it := range root.items {
		it.desc.Dependencies = lock
		var impl core.Provider
		if miss := core.Missing(it.desc.Requires, have); len(miss) != 0 {
			it.desc.Unavailable = core.NotSupported(it.desc.Ref(), miss)
		}
		switch {
		case it.script != nil:
			var grants []Grant
			changed := false
			if executable {
				for _, g := range o.Grants {
					if g.Scope != o.Scope || g.Script.ID != it.desc.ID || g.Script.Package.ID != root.id.ID {
						continue
					}
					if g.Script != *it.script {
						changed = true
						continue
					}
					if core.DigestKey(g.InputHash) {
						grants = append(grants, g)
					}
				}
			}
			var diagnostic *core.Diagnostic
			switch {
			case !executable:
				diagnostic = contract.Error("execution_disabled", it.desc.ID, "host has not enabled Lua generators")
			case changed && len(grants) == 0:
				diagnostic = contract.Error("source_changed", it.desc.ID, "renew authorization for this version and source")
			case len(grants) == 0:
				diagnostic = contract.Error("permission_denied", it.desc.ID, "authorize the exact generator and input for this task")
			}
			if diagnostic != nil {
				diagnostic.Ref = it.desc.Ref()
				it.desc.Unavailable = diagnostic
			}
			builder := build{provider{it}, o.Executor, grants, root.files[it.meta.Path]}
			if it.desc.Output == "records.v1" {
				impl = scriptedMapping{builder.provider, builder}
			} else {
				impl = builder
			}
		case it.definition != nil:
			impl = provider{it}
		case it.rule != nil && it.desc.Kind == "mapping":
			impl = conversion{provider{it}}
		case it.static != nil || it.rule != nil:
			impl = build{provider: provider{it}}
		default:
			impl = reader{provider{it}, root.files[it.meta.Path]}
		}
		group.Providers = append(group.Providers, impl)
	}
	return e.Attach(ctx, group)
}
