package app

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func (b *editorServices) Delivery(rev uint64, format, raw string, choose bool) (O, error) {
	r := b.h.doc.Read()
	if r.Revision != rev {
		return nil, fmt.Errorf("CONFLICT")
	}
	var opt exporter.Options
	if err := json.Unmarshal([]byte(raw), &opt); err != nil {
		return nil, err
	}
	if format != "png" && format != "pdf" && format != "html" && format != "pptx" && format != "mp4" && format != "sequence" {
		return nil, outputProblem("UNSUPPORTED_FORMAT")
	}
	opt.Revision = r.Revision
	if format == "sequence" {
		opt.Sequence = true
	}
	delivery, err := exporter.PlanDelivery(r.Plan, format, opt)
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	if choose || opt.Detailed {
		var end func()
		ctx, end, err = b.h.exportStatus.start()
		if err != nil {
			return nil, err
		}
		defer end()
	}
	if !choose {
		warnings := []any{}
		missing := map[string]bool{}
		seen := map[string]bool{}
		for _, w := range delivery.Warnings {
			warnings = append(warnings, w)
		}
		for _, state := range delivery.States {
			var current store.State
			if state.Subplan {
				current = r.Book.Scenes[state.Scene].At(state.Index).S
			} else {
				current = delivery.Plan.At(state.Index).S
			}
			for id, o := range current.Elements {
				if !current.Shown(id) {
					continue
				}
				name := store.Str(store.Obj(o["style"])["fontFamily"])
				if name != "" {
					missing[name] = true
				}
				if format == "pdf" && (o["rotateX"] != nil || o["rotateY"] != nil || o["x-mask"] == "diamond") {
					key := state.Scene + "/" + id
					if !seen[key] {
						warnings = append(warnings, O{"code": "PROJECTED_EFFECT", "page": state.Page, "id": id})
						seen[key] = true
					}
				}
			}
		}
		names := []string{}
		for name := range missing {
			names = append(names, name)
		}
		head := O{"scope": delivery.Disclosure(), "width": delivery.Width, "height": delivery.Height, "pages": len(delivery.States), "states": delivery.States, "warnings": warnings, "fonts": names}
		if delivery.Format == "html" {
			pack, e := exporter.BuildHTML(delivery, false)
			if e != nil {
				return nil, e
			}
			head["delivery"] = pack.Report
		}
		previewMovie(ctx, delivery, head)
		if err := preflightOffice(ctx, delivery, head); err != nil {
			return nil, err
		}
		return head, nil
	}
	var path, language string
	var keep bool
	mygo.RunOnMain(func() {
		h := b.h
		language, keep = h.prefs.Language, h.prefs.Keep
		if opt.Sequence {
			path, err = mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: h.win, Title: h.prefs.T("movieSequenceFolder"), DefaultPath: "Frames"})
			return
		}
		path, err = mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: h.win, Title: h.prefs.T("export"), DefaultPath: "Slides." + format, Filters: []mygo.FileFilter{{Name: strings.ToUpper(format), Extensions: []string{format}}}})
	})
	if err != nil || path == "" {
		return nil, err
	}
	if opt.Folder {
		if strings.EqualFold(filepath.Ext(path), ".html") {
			path = strings.TrimSuffix(path, filepath.Ext(path))
		}
		if !outputName(filepath.Base(path)) {
			return nil, outputProblem("INVALID_OUTPUT_NAME")
		}
	}
	confirmed := opt.Sequence || opt.Folder || strings.EqualFold(filepath.Ext(path), "."+format)
	if !confirmed {
		path += "." + format
	}
	if r.Revision != b.h.doc.Read().Revision {
		return nil, fmt.Errorf("CONFLICT")
	}
	result, err := deliver(ctx, filepath.Dir(path), filepath.Base(path), r.Plan, opt, language, keep, confirmed && !opt.Folder && !opt.Sequence)
	if err != nil && ctx.Err() != nil {
		return nil, fmt.Errorf("DELIVERY_CANCELLED")
	}
	if err == nil {
		if files, ok := result["files"].([]string); ok && len(files) > 0 && !opt.Folder {
			path = filepath.Join(filepath.Dir(path), files[0])
		}
		state := &b.h.exportStatus
		state.mu.Lock()
		state.path = path
		state.mu.Unlock()
	}
	return result, err
}
