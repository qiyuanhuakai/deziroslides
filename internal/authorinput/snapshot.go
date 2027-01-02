// Package authorinput compares saved results with the authoring revision.
// It does not load an extension, parse source text or run a script.
package authorinput

import (
	"context"
	"encoding/hex"

	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

const Bindings = "x-authoring"
const Pending = "PENDING_REBUILD"

func Table(ctx context.Context, doc store.O, id string) (*batch.Table, error) {
	ds := store.Find(doc, "datasets", id)
	if ds == nil || store.IsPrivate(ds) {
		return nil, contract.Error("missing_dataset", id, "select an available table")
	}
	a := store.List(ds["rows"])
	if len(a) > batch.MaxRows {
		return nil, contract.Error("budget_exceeded", id, "authoring budget exceeded")
	}
	rows := make([]store.O, len(a))
	for i, row := range a {
		if i%256 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		r := store.Obj(row)
		if store.IsPrivate(r) {
			return nil, contract.Error("permission_denied", id, "private rows require explicit projection")
		}
		v := store.Copy(store.Obj(r["values"]))
		if v == nil || store.Has(v, "row_id") && v["row_id"] != r["id"] {
			return nil, contract.Error("invalid_output", id, "missing values or ambiguous row_id")
		}
		v["row_id"] = r["id"]
		rows[i] = v
	}
	return batch.Rows(ctx, id, "row_id", rows)
}

// Warnings reports only the version in use. No source, alternate digest,
// dataset rows, author parameters or hidden slide text enter export metadata.
// A dataset's revision is computed at most once per inspection.
func Warnings(ctx context.Context, plan *store.Plan) []store.Problem {
	if plan == nil || plan.Book == nil {
		return nil
	}
	seen := map[string]bool{}
	revisions := map[string]string{}
	var result []store.Problem
	for _, stop := range plan.Stops {
		if ctx.Err() != nil {
			return nil
		}
		scene := stop.SceneID
		if seen[scene] {
			continue
		}
		seen[scene] = true
		sc := plan.Book.Get("scenes", scene)
		if store.IsPrivate(sc) {
			continue
		}
		for _, raw := range store.List(sc[Bindings]) {
			b := store.Obj(raw)
			built, pending := store.Str(b["source_digest"]), store.Str(b["pending_digest"])
			stale := pending != "" && built != pending
			for k, v := range store.Obj(b["datasets"]) {
				if stale {
					break
				}
				rev, ok := revisions[k]
				if !ok {
					if table, err := Table(ctx, plan.Doc, k); err == nil {
						rev = table.Revision()
					}
					revisions[k] = rev
				}
				stale = rev == "" || rev != store.Str(v)
			}
			if !stale {
				continue
			}
			if len(built) != 64 {
				built = "?"
			} else if _, err := hex.DecodeString(built); err != nil {
				built = "?"
			}
			id := store.Str(b["id"])
			if !contract.Key(id) {
				id = "?"
			}
			result = append(result, store.Problem{Code: Pending, Path: "/scenes/" + scene + "/" + Bindings, IDs: []string{scene, id, built}})
		}
	}
	return result
}
