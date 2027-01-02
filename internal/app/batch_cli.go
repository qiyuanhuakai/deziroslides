package app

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

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/inspection"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

const layoutFlags = "progress-json width= height= layout visual target= elements= min-projected-size= min-font-size= pages= states= include-hidden route= supplements"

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
	if f["layout"] == "" && f["min-font-size"] == "" && f["visual"] == "" && f["min-projected-size"] == "" {
		for _, key := range []string{"width", "height", "pages", "states", "include-hidden", "route", "supplements", "target", "elements"} {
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
	options.Visual = f["visual"] != "" || f["min-projected-size"] != ""
	options.Target = f["target"]
	for key, value := range map[string]*int{"width": &options.Width, "height": &options.Height} {
		if f[key] == "" {
			continue
		}
		if *value, err = strconv.Atoi(f[key]); err != nil || *value <= 0 {
			return &store.Problem{Code: "INVALID_SIZE", Path: "/" + key}
		}
	}
	if f["elements"] != "" {
		options.Elements = strings.Split(f["elements"], ",")
	}
	if options.MinProjected, err = minSize(f["min-projected-size"]); err != nil {
		return &store.Problem{Code: "INVALID_ARGUMENT", Path: "/min-projected-size"}
	}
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
	if options.MinProjected == 0 && options.Visual {
		options.MinProjected = 16
	}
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
	if len(options.Elements) > 0 {
		for _, id := range options.Elements {
			located := false
			for _, v := range d.States {
				if id == "" {
					break
				}
				step := d.StepAt(v)
				if step.S.Elements[id] != nil || step.P.Elements[id] != nil {
					located = true
					break
				}
			}
			if !located {
				return &store.Problem{Code: "NOT_FOUND", Path: "/elements", IDs: []string{id}}
			}
		}
	}
	stops, limited := d.VisualSamples()
	ctx, cancel := context.WithTimeout(ctx, time.Minute+time.Duration(len(d.States))*10*time.Second)
	defer cancel()
	issues, err := runHeadless(ctx, d, minimum, nil)
	if err != nil {
		return err
	}
	progressDelivery(ctx, "visualBusy", len(d.States), len(d.States))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	inspection.Report(plan, d, issues, minimum, result, stops, limited)
	if ctx.Err() != nil {
		return ctx.Err()
	}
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

// Command streams keep their old syntax. A task file uses the MCP scope
// contract, with unknown fields rejected rather than widening permissions.
func readFileTask(f fileFlags) (store.Task, error) {
	task := store.Task{}
	reject := func() (store.Task, error) { return store.Task{}, &store.Problem{Code: "INVALID_SCOPE", Path: "/task"} }
	if file := f["task"]; file != "" {
		in, err := os.Open(file)
		if err != nil {
			return task, &store.Problem{Code: "OPEN_FAILED", Path: "/task"}
		}
		defer in.Close()
		const limit = 1 << 20
		raw, err := io.ReadAll(io.LimitReader(in, limit+1))
		if err != nil || len(raw) > limit {
			return reject()
		}
		raw = bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}))
		if len(raw) == 0 || raw[0] != '{' {
			return reject()
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&task) != nil || decoder.Decode(&struct{}{}) != io.EOF {
			return reject()
		}
	}
	if name := f["mode"]; name != "" {
		if task.Mode != "" && task.Mode != name {
			return reject()
		}
		task.Mode = name
	} else if f["task"] == "" {
		task.Mode = "direct"
	}
	return task, store.ValidateTask(task)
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
	task, err := readFileTask(f)
	if err != nil {
		return err
	}
	dry := f["dry-run"] != ""
	overwrite := f["overwrite"] != ""
	isJSON := strings.HasSuffix(strings.ToLower(dst), ".deziro.json")
	if dst != "" && (dzs.SamePath(src, dst) || file != "-" && dzs.SamePath(file, dst) || dzs.SamePath(f["task"], dst)) {
		return outputProblem("CONFLICT")
	}
	if dst != "" && !isJSON && dzs.Kind(dst) != dzs.Presentation {
		return outputProblem("KIND_MISMATCH")
	}
	if !dry && ((task.Mode == "direct" && dst == "") || (task.Mode == "suggest" || task.Mode == "proposal") && (dst != "" || overwrite)) {
		return outputProblem("INVALID_ARGUMENT")
	}
	var baseline dzs.Fingerprint
	if !dry && dst != "" {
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
	next := doc.Read()
	opts := compose.Local()
	if f["allow-playback"] != "" && f["remove-playback"] != "" {
		return contract.Error("invalid_input", "playback", "choose one playback policy")
	}
	if f["allow-playback"] != "" {
		opts.Playback = compose.IncludePlayback
	}
	if f["remove-playback"] != "" {
		opts.Playback = compose.RemovePlayback
	}
	cmds, packages, err := compose.Expand(ctx, next, cmds, opts, f["allow-generator"] != "")
	if err != nil {
		return err
	}
	var res store.Result
	var proposal *store.Proposal
	if task.Mode == "" || task.Mode == "proposal" {
		proposal, next.Plan, err = store.PrepareProposal(next, task, []store.ChangeGroup{{ID: "batch", Operations: cmds}})
		if err != nil {
			return err
		}
		task = proposal.Task
		res = proposal.Groups[0].Summary
		if !dry && task.Mode == "direct" && dst == "" {
			return outputProblem("INVALID_ARGUMENT")
		}
		if task.Mode == "direct" && !dry {
			// Install the exact preflighted plan (including generated IDs) in
			// this private store so a direct write cannot rerun the commands.
			doc.Adopt(&store.Project{Plan: next.Plan, Origin: p.Origin})
			next = doc.Read()
		}
	} else {
		res, err = doc.CommandsFor(next.Revision, cmds, true, false, task)
		if err != nil {
			return err
		}
		next = doc.Read()
	}
	if err = store.ValidateReferences(next.Plan); err != nil {
		return err
	}
	if err = store.ValidateMedia(next.Doc); err != nil {
		return err
	}
	result := O{"ok": true, "mode": task.Mode, "dryRun": dry, "written": false, "commands": len(cmds), "applied": res.Applied, "affected": res.Affected, "skipped": res.Skipped, "preferred": res.Preferred, "warnings": res.Warnings}
	if len(packages) > 0 {
		result["authoring"] = packages
	}
	if err = checkLayout(ctx, next.Plan, f, result); err != nil {
		return err
	}
	if task.ID != "" {
		result["task_id"] = task.ID
	}
	if err = p.Origin.CheckSource(ctx); err != nil {
		return err
	}
	if !dry && task.Mode == "proposal" {
		if p.Origin.ID() == "" {
			return &store.Problem{Code: "DOCUMENT_ID_REQUIRED", Path: "/document_id"}
		}
		if err = store.LocalReviews().Save(ctx, proposal); err != nil {
			return err
		}
		result["status"] = "pending_review"
		result["proposal_id"] = proposal.ID
		result["document_id"] = proposal.DocumentID
		result["digest"] = proposal.Digest
	}
	if !dry && task.Mode == "direct" {
		if isJSON {
			t := dzs.Transaction{Path: dst, Expected: &baseline, Overwrite: overwrite, Protect: []string{src, file, f["task"]}, Commit: func(swap func() (dzs.Fingerprint, error)) error {
				if e := p.Origin.CheckSource(ctx); e != nil {
					return e
				}
				_, e := swap()
				return e
			}}
			err = store.ExportJSON(ctx, t, next.Doc, p.Origin.Container)
		} else {
			err = doc.SaveProject(ctx, dst, store.SaveOptions{Revision: next.Revision, Expected: &baseline, Copy: true, VerifySource: true, Overwrite: overwrite})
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
