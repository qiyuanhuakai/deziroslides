package compose

import (
	"context"
	"fmt"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/lessonpacks/tracegen"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Expand is the only path from package commands to ordinary changes. It
// pins the input revision and keeps expanded operations within their group.
// Subsequent instances see earlier materialized members.
func Expand(ctx context.Context, h store.Snapshot, commands []any, o Options, generator bool) ([]any, []Report, error) {
	if !slices.ContainsFunc(commands, func(v any) bool {
		kind := store.Str(store.Obj(v)["type"])
		return IsPackage(kind) || kind == "rebuild_algorithm"
	}) {
		return commands, nil, nil
	}
	var expanded []any
	var reports []Report
	prev := 0
	traceCount := 0
	for index, v := range commands {
		cmd := store.Obj(v)
		if !IsPackage(store.Str(cmd["type"])) && cmd["type"] != "rebuild_algorithm" {
			if store.Has(cmd, "depends_on") {
				return nil, nil, contract.Error("invalid_input", "depends_on", "use one atomic group for package edits")
			}
			expanded = append(expanded, v)
			continue
		}
		if len(reports) >= 64 {
			return nil, nil, budget("package_items")
		}
		if prev < len(expanded) {
			next, err := store.PreviewBook(h.Plan, expanded[prev:])
			if err != nil {
				return nil, nil, err
			}
			h.Plan = next
			prev = len(expanded)
		}
		if cmd["type"] == "rebuild_algorithm" {
			traceCount++
			if traceCount > 64 {
				return nil, nil, budget("trace")
			}
			ready, err := Algorithm(ctx, h.Doc, cmd, o, generator)
			if err != nil {
				return nil, nil, err
			}
			expanded = append(expanded, ready)
			continue
		}
		c, err := Package(ctx, h, cmd, o, generator)
		if err != nil {
			d := *contract.Explain(err)
			d.Path = fmt.Sprintf("commands[%d].%s", index, d.Path)
			return nil, nil, &d
		}
		if c.Review {
			d := contract.Error("requires_review", store.Str(cmd["id"]), "rebuild conflicts with existing edits")
			d.Hint = "Review the generated instance and current slide together in the editor."
			return nil, nil, d
		}
		expanded = append(expanded, c.Commands...)
		reports = append(reports, c.Reports...)
	}
	return expanded, reports, nil
}

// Algorithm prepares externally computed facts once at the grant boundary.
// Playing, previewing or committing the returned request does not rerun it.
func Algorithm(ctx context.Context, doc, request O, opts Options, allow bool) (O, error) {
	var task store.TraceComputer
	if opts.Exports != nil {
		allow = opts.Exports[tracegen.Trace]
	}
	if allow {
		task = tracegen.Compute(ctx, opts.Manager, opts.Runner)
	}
	return store.PrepareAlgorithm(doc, request, task)
}
