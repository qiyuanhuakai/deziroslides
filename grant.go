package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func outputProblem(code string) error { return &store.Problem{Code: code, Path: "/filename"} }
func outputName(name string) bool {
	return name != "" && filepath.IsLocal(name) && filepath.Base(name) == name && !strings.ContainsAny(name, "/\\:\x00") && strings.TrimSpace(name) == name && !strings.HasSuffix(name, ".")
}
func (h *host) exportGrant(dir string) func(context.Context, store.Snapshot, O) (O, error) {
	return func(ctx context.Context, r store.Snapshot, a O) (O, error) {
		name := store.Str(a["filename"])
		if !outputName(name) {
			return nil, outputProblem("INVALID_OUTPUT_NAME")
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			return nil, outputProblem("OUTPUT_NOT_GRANTED")
		}
		defer root.Close()
		var raw []byte
		switch {
		case strings.HasSuffix(strings.ToLower(name), ".deziro.json"):
			raw, err = json.Marshal(r.Doc)
		case strings.EqualFold(filepath.Ext(name), ".html"):
			route, e := r.Route(store.Str(a["route"]), a["include_hidden"] == true)
			if e != nil {
				return nil, e
			}
			raw, err = exporter.Export(route, a["notes"] != true, "zh", false)
		default:
			return nil, outputProblem("UNSUPPORTED_FORMAT")
		}
		if err != nil {
			return nil, err
		}
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if os.IsExist(err) {
			return nil, outputProblem("OUTPUT_EXISTS")
		}
		if err != nil {
			return nil, outputProblem("OUTPUT_FAILED")
		}
		if _, err = file.Write(raw); err == nil {
			err = file.Sync()
		}
		if e := file.Close(); err == nil {
			err = e
		}
		if err != nil {
			_ = root.Remove(name)
			return nil, outputProblem("OUTPUT_FAILED")
		}
		return O{"files": []string{name}, "bytes": len(raw)}, nil
	}
}
