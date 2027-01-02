package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func outputProblem(code string) error { return &store.Problem{Code: code, Path: "/filename"} }
func outputName(name string) bool {
	return name != "" && name != "." && filepath.IsLocal(name) && filepath.Base(name) == name && !strings.ContainsAny(name, "/\\:\x00") && strings.TrimSpace(name) == name && !strings.HasSuffix(name, ".")
}
func (h *host) exportGrant(dir string) func(context.Context, store.Snapshot, O) (O, error) {
	return exportGrant(dir, renderExport)
}
func exportGrant(dir string, render renderDelivery) func(context.Context, store.Snapshot, O) (O, error) {
	return func(ctx context.Context, r store.Snapshot, a O) (O, error) {
		name := store.Str(a["filename"])
		if !outputName(name) {
			return nil, outputProblem("INVALID_OUTPUT_NAME")
		}
		var opt exporter.Options
		b, err := json.Marshal(a)
		if err != nil || json.Unmarshal(b, &opt) != nil {
			return nil, outputProblem("INVALID_OPTIONS")
		}
		opt.Revision = r.Revision
		if a["preflight"] == true {
			ext := filepath.Ext(name)
			if opt.Folder {
				ext = ".html"
			}
			d, err := exporter.PlanDelivery(r.Plan, ext, opt)
			if err != nil {
				return nil, err
			}
			return previewDeliveryPlan(ctx, d, name)
		}
		return deliverUsing(ctx, dir, name, r.Plan, opt, "zh", false, false, render)
	}
}
func deliver(ctx context.Context, dir, name string, plan *store.Plan, opt exporter.Options, lang string, keep, replace bool) (O, error) {
	return deliverUsing(ctx, dir, name, plan, opt, lang, keep, replace, renderExport)
}
func deliverUsing(ctx context.Context, dir, name string, plan *store.Plan, opt exporter.Options, lang string, keep, replace bool, render renderDelivery, beforeWrite ...func([]store.Problem)) (O, error) {
	if opt.Language == "" {
		opt.Language = lang
	} else {
		lang = opt.Language
	}
	if !outputName(name) {
		return nil, outputProblem("INVALID_OUTPUT_NAME")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, outputProblem("OUTPUT_NOT_GRANTED")
	}
	defer root.Close()
	names := []string{name}
	var d *exporter.Delivery
	if opt.Sequence || opt.Folder || !strings.HasSuffix(strings.ToLower(name), ".deziro.json") {
		ext := filepath.Ext(name)
		if opt.Folder {
			ext = ".html"
		}
		d, err = exporter.PlanDelivery(plan, ext, opt)
		if err != nil {
			return nil, err
		}
		for _, report := range beforeWrite {
			report(d.Warnings)
		}
		names = d.Names(name)
	}
	for _, target := range names {
		if !outputName(target) {
			return nil, outputProblem("INVALID_OUTPUT_NAME")
		}
		if st, err := root.Lstat(target); err == nil {
			if opt.Sequence || opt.Folder || !replace || len(names) > 1 || !st.Mode().IsRegular() {
				return nil, &store.Problem{Code: "OUTPUT_EXISTS", Path: "/filename", IDs: []string{target}}
			}
		} else if !os.IsNotExist(err) {
			return nil, outputProblem("OUTPUT_FAILED")
		}
	}
	if d != nil && d.Timeline != nil {
		return movieDelivery(ctx, root, name, d, replace)
	}
	if d != nil && d.Format == "html" {
		return htmlDelivery(ctx, root, name, d, keep, replace)
	}
	// Stage the whole batch. Interrupted rendering leaves neither partial
	// PNGs nor an overwritten destination. Grants never replace existing files.
	files := make([]string, len(names))
	defer func() {
		for _, f := range files {
			if f != "" {
				_ = root.Remove(f)
			}
		}
	}()
	bytes := 0
	stage := func(i int, produce func(*os.File) error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		tmp := store.Unique(".slides") + ".tmp"
		f, e := root.OpenFile(tmp, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return outputProblem("OUTPUT_FAILED")
		}
		files[i] = tmp
		if e = produce(f); e == nil {
			e = f.Sync()
		}
		if e == nil {
			var info os.FileInfo
			info, e = f.Stat()
			if e == nil {
				bytes += int(info.Size())
				if d != nil && d.Format == "pptx" {
					progressDelivery(ctx, "verifyingOutput", len(d.States), len(d.States))
					e = exporter.VerifyPowerPoint(ctx, f, info.Size(), len(d.States))
					if e == nil {
						d.OfficeReport["verified"] = true
					}
				}
			}
		}
		if closeErr := f.Close(); e == nil {
			e = closeErr
		}
		return e
	}
	write := func(i int, raw []byte) error {
		progressDelivery(ctx, "exporting", i, len(names))
		return stage(i, func(f *os.File) error { _, err := f.Write(raw); return err })
	}
	var warnings []any
	count := 1
	if d == nil {
		var data []byte
		data, err = json.Marshal(plan.Doc)
		if err == nil {
			err = write(0, data)
		}
	} else {
		count = len(d.States)
		timed, cancel := context.WithTimeout(ctx, max(3*time.Minute, time.Duration(count)*15*time.Second))
		defer cancel()
		if d.Format == "pptx" {
			err = stage(0, func(f *os.File) error {
				if d.Editable() {
					var e error
					warnings, e = writeEditable(timed, d, f)
					return e
				}
				d.OfficeReport = d.OfficeForecast()
				d.OfficeReport["officeLayoutTested"] = false
				ppt, err := exporter.NewPowerPoint(f, d.Width, d.Height)
				if err != nil {
					return err
				}
				warnings, err = render(timed, d, func(i int, png []byte) error {
					progressDelivery(ctx, "exporting", i, count)
					return ppt.AppendStill(d, i, png)
				})
				if err != nil {
					return err
				}
				return ppt.Close()
			})
		} else {
			warnings, err = render(timed, d, write)
		}
	}
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	for i, target := range names {
		if files[i] == "" {
			return nil, fmt.Errorf("MISSING_OUTPUT")
		}
		if replace && len(names) == 1 {
			err = root.Rename(files[i], target)
		} else {
			err = publishNew(root, files[i], target)
		}
		if err != nil {
			if errors.Is(err, os.ErrExist) {
				return nil, outputProblem("OUTPUT_EXISTS")
			}
			return nil, outputProblem("OUTPUT_FAILED")
		}
	}
	result := O{"files": names, "bytes": bytes, "pages": count, "warnings": warnings}
	if d != nil {
		for _, issue := range d.Warnings {
			warnings = append(warnings, issue)
		}
		result["warnings"] = warnings
		result["scope"] = d.Disclosure()
	}
	if d != nil && d.OfficeReport != nil {
		result["pptx"] = d.OfficeReport
	}
	if d != nil && d.Renderer != "" {
		result["renderer"] = d.Renderer
		result["fallback"] = d.Fallback
	}
	return result, nil
}
func publishNew(root *os.Root, src, dst string) error {
	err := root.Link(src, dst)
	if err == nil || errors.Is(err, os.ErrExist) {
		return err
	}
	// Filesystems without hard links still support exclusive creation.
	data, e := root.ReadFile(src)
	if e != nil {
		return e
	}
	f, e := root.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	if _, e = f.Write(data); e == nil {
		e = f.Sync()
	}
	if e2 := f.Close(); e == nil {
		e = e2
	}
	if e != nil {
		_ = root.Remove(dst)
	}
	return e
}
