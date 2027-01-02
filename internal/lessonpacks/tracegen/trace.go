//go:build !js

// Package tracegen is available only to authoring hosts, never document readers.
package tracegen

import (
	"context"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/lessonpacks"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/luaext"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

const Trace = "org.deziro.computer-science/trace"

// Compute is only attached to an explicit change/preview request. The Lua
// job receives the items and requested method, never the source document.
func Compute(ctx context.Context, manager pkgmanager.Manager, run luahost.Runner) func(string, []any) ([]any, contract.Object, error) {
	return func(kind string, rows []any) ([]any, contract.Object, error) {
		pkg, id, _ := pkgmanager.Split(Trace)
		session, err := manager.Open(ctx, pkg, nil, dzsp.AllowExtensions())
		if err != nil {
			if contract.Code(err) == "missing_dependency" {
				return nil, nil, lessonpacks.Missing("computer-science")
			}
			return nil, nil, err
		}
		defer session.Close()
		desc, err := session.Package.Describe(id)
		if err != nil || desc.Kind != "generator" || desc.Output != "records.v1" {
			return nil, nil, contract.Error("unsupported_capability", Trace, "trace generator not available")
		}
		if run == nil {
			return nil, nil, contract.Error("permission_denied", Trace, "no approved executor")
		}
		vm := luaext.New(ctx, run, luahost.Limits{})
		defer vm.Close()
		data, err := session.Convert(ctx, id, contract.Object{"method": kind, "items": rows}, "edit-"+kind, vm)
		if err != nil {
			return nil, nil, err
		}
		out, ok := data.([]any)
		if !ok {
			return nil, nil, contract.Error("invalid_output", Trace, "expected event array")
		}
		return out, contract.Object{"package": desc.Package.ID, "version": desc.Package.Version, "sha256": desc.Package.SHA256, "definition": desc.Definition, "export": desc.ID}, nil
	}
}
