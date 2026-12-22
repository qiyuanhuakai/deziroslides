package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

const layoutFlags = "layout min-font-size= pages= states= include-hidden route= supplements"

var errLayoutReported = errors.New("LAYOUT_FAILED")

func minSize(raw string) (float64, error) {
	if raw == "" {
		return 0, nil
	}
	s := strings.ToLower(strings.TrimSpace(raw))
	unit := 1.
	if strings.HasSuffix(s, "pt") {
		unit = 96. / 72
		s = strings.TrimSuffix(s, "pt")
	} else {
		s = strings.TrimSuffix(s, "px")
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	v *= unit
	if err != nil || v <= 0 || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, &store.Problem{Code: "INVALID_ARGUMENT", Path: "/min-font-size"}
	}
	return v, nil
}

// Keep structural validation browser-free. An explicitly requested gate
// must never silently fall back to stored thumbnails or skip a failed render.
func checkLayout(ctx context.Context, plan *store.Plan, f fileFlags, result O) error {
	if f["layout"] == "" && f["min-font-size"] == "" {
		for _, key := range []string{"pages", "states", "include-hidden", "route", "supplements"} {
			if f[key] != "" {
				return &store.Problem{Code: "LAYOUT_REQUIRED", Path: "/" + key}
			}
		}
		return nil
	}
	minimum, err := minSize(f["min-font-size"])
	if err != nil {
		return err
	}
	options := exporter.Options{States: f["states"], Pages: f["pages"], Route: f["route"], IncludeHidden: f["include-hidden"] != "", Supplements: f["supplements"] != "", Language: "zh"}
	if err := measureLayout(ctx, plan, options, minimum, result); err != nil {
		return err
	}
	if result["ok"] == true {
		return nil
	}
	if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
		return err
	}
	return errLayoutReported
}

func measureLayout(ctx context.Context, plan *store.Plan, options exporter.Options, minimum float64, result O) error {
	if options.States == "" {
		options.States = "all"
	}
	d, err := exporter.PlanDelivery(plan, "png", options)
	if err != nil {
		return err
	}
	if len(d.States) == 0 {
		return outputProblem("EMPTY_ROUTE")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute+time.Duration(len(d.States))*10*time.Second)
	defer cancel()
	issues, err := runHeadless(ctx, d, minimum, nil)
	if err != nil {
		return err
	}
	result["ok"] = len(issues) == 0
	result["scope"] = "layout"
	result["layout"] = O{"renderer": "chromium.headless", "statesChecked": len(d.States), "minFontPx": minimum, "issues": issues}
	if len(issues) == 0 {
		return nil
	}
	result["code"] = "LAYOUT_FAILED"
	return nil
}

// Accept a single batch or a stream of command objects. No script is
// evaluated here. The caller can generate the stream in any language.
func readBatch(in io.Reader) ([]any, error) {
	maxBytes := dzs.Desktop().Structure
	b, err := io.ReadAll(io.LimitReader(in, maxBytes+1))
	if err != nil {
		return nil, outputProblem("OPEN_FAILED")
	}
	if int64(len(b)) > maxBytes {
		return nil, &store.Problem{Code: "LIMIT_EXCEEDED", Path: "/commands"}
	}
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})))
	invalid := &store.Problem{Code: "INVALID_COMMAND", Path: "/commands"}
	var cmds []any
	for {
		var x any
		if err := decoder.Decode(&x); err == io.EOF {
			break
		} else if err != nil {
			return nil, &store.Problem{Code: "INVALID_JSON", Path: "/commands", Index: new(len(cmds))}
		}
		obj := store.Obj(x)
		if _, ok := x.([]any); ok || store.Has(obj, "commands") {
			if len(cmds) > 0 || decoder.Decode(&x) != io.EOF {
				return nil, invalid
			}
			if obj != nil {
				if len(obj) != 1 {
					return nil, invalid
				}
				x = obj["commands"]
			}
			cmds = store.List(x)
			break
		}
		cmds = append(cmds, x)
	}
	if len(cmds) == 0 {
		return nil, invalid
	}
	for i, c := range cmds {
		if store.Str(store.Obj(c)["type"]) == "" {
			return nil, &store.Problem{Code: "INVALID_COMMAND", Path: "/commands", Index: &i}
		}
	}
	return cmds, nil
}

func applyBatch(ctx context.Context, p *store.Project, src, dst string, f fileFlags) error {
	file := f["commands"]
	if file == "" || p.Origin.Kind() != dzs.Presentation {
		return outputProblem("INVALID_ARGUMENT")
	}
	var in io.Reader = os.Stdin
	if file != "-" {
		stream, err := os.Open(file)
		if err != nil {
			return &store.Problem{Code: "OPEN_FAILED", Path: "/commands"}
		}
		defer stream.Close()
		in = stream
	}
	dry := f["dry-run"] != ""
	overwrite := f["overwrite"] != ""
	isJSON := strings.HasSuffix(strings.ToLower(dst), ".deziro.json")
	if dst != "" && (dzs.SamePath(src, dst) || file != "-" && dzs.SamePath(file, dst)) {
		return outputProblem("CONFLICT")
	}
	if dst != "" && !isJSON && dzs.Kind(dst) != dzs.Presentation {
		return outputProblem("KIND_MISMATCH")
	}
	var baseline dzs.Fingerprint
	if !dry {
		var err error
		baseline, err = dzs.Baseline(dst)
		if err != nil {
			return err
		}
		if baseline.Exists() && !overwrite {
			return outputProblem("CONFLICT")
		}
	}
	cmds, err := readBatch(in)
	if err != nil {
		return err
	}
	var doc store.Store
	doc.Adopt(p)
	// Commit only to a private store, even for a dry run. All validation and
	// rendering must see the final candidate, not the unedited input.
	res, err := doc.Commands(doc.Read().Revision, cmds, true, false)
	if err != nil {
		return err
	}
	next := doc.Read()
	if err = store.ValidateReferences(next.Plan); err != nil {
		return err
	}
	if err = store.ValidateMedia(next.Doc); err != nil {
		return err
	}
	result := O{"ok": true, "dryRun": dry, "written": false, "commands": len(cmds), "applied": res.Applied, "affected": res.Affected, "skipped": res.Skipped, "warnings": res.Warnings}
	if err = checkLayout(ctx, next.Plan, f, result); err != nil {
		return err
	}
	if !dry {
		if isJSON {
			t := dzs.Transaction{Path: dst, Expected: &baseline, Overwrite: overwrite, Protect: []string{src, file}}
			err = store.ExportJSON(ctx, t, next.Doc, p.Origin.Container)
		} else {
			err = doc.SaveProject(ctx, dst, store.SaveOptions{Revision: next.Revision, Expected: &baseline, Copy: true, Overwrite: overwrite})
			if a := doc.Read().Origin.Container.Archive; a != nil && a != p.Origin.Container.Archive {
				defer a.Close()
			}
		}
		if err != nil {
			return err
		}
		result["written"] = true
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}
