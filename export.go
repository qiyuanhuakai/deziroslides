package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func init() {
	ready = append(ready, func(h *host) {
		h.actions["export"] = func() error { return h.author("deliver", nil) }
	})
	cli = append(cli, func(args []string) bool {
		if len(args) == 0 || args[0] != "export" && args[0] != "validate" && args[0] != "migrate" {
			return false
		}
		if err := exportCLI(args); err != nil {
			log.Fatal(err)
		}
		return true
	})
}

func parseExport(args []string) (exporter.Options, bool, bool, error) {
	var o exporter.Options
	f := flag.NewFlagSet("export", flag.ContinueOnError)
	f.StringVar(&o.Pages, "pages", "", "page numbers or ranges (1,3-5)")
	f.StringVar(&o.States, "states", "final", "base, final, all, step ID, or page.step")
	f.StringVar(&o.Route, "route", "", "route ID")
	f.StringVar(&o.Stage, "stage", "", "comparison stage ID")
	f.StringVar(&o.Mode, "mode", "", "single, pair, four or overview")
	f.Func("views", "comma-separated view IDs", func(s string) error { o.ViewIDs = strings.Split(s, ","); return nil })
	f.Func("interactions", "JSON array of playback actions", func(s string) error { return json.Unmarshal([]byte(s), &o.Interactions) })
	f.StringVar(&o.Language, "language", "", "language for playback labels (en or zh)")
	f.StringVar(&o.SceneID, "scene", "", "scene ID")
	f.BoolVar(&o.IncludeHidden, "include-hidden", false, "include hidden pages in reading order")
	f.BoolVar(&o.Supplements, "supplements", false, "append public supplementary scenes")
	f.BoolVar(&o.Notes, "notes", false, "include notes in HTML")
	f.Float64Var(&o.Scale, "scale", 1, "PNG pixel scale")
	f.IntVar(&o.Width, "width", 0, "PNG width")
	f.IntVar(&o.Height, "height", 0, "PNG height")
	f.Func("camera", "JSON camera override", func(s string) error { return json.Unmarshal([]byte(s), &o.Camera) })
	f.Func("position-ms", "elapsed milliseconds", func(s string) error { v, e := strconv.ParseFloat(s, 64); o.Position = &v; return e })
	f.Func("progress", "normalized comparison progress", func(s string) error { v, e := strconv.ParseFloat(s, 64); o.Progress = &v; return e })
	overwrite := f.Bool("overwrite", false, "replace an existing single output")
	planOnly := f.Bool("preflight", false, "show page selection and warnings without writing")
	err := f.Parse(args)
	if err == nil && f.NArg() != 0 {
		err = errors.New("INVALID_ARGUMENT")
	}
	if err == nil && (o.Scale <= 0 || o.Width < 0 || o.Height < 0) {
		err = errors.New("INVALID_SIZE")
	}
	return o, *overwrite, *planOnly, err
}

func exportCLI(args []string) error {
	if len(args) < 2 || args[0] == "export" && len(args) < 3 || args[0] == "validate" && len(args) != 2 || args[0] == "migrate" && len(args) != 3 {
		return errors.New("validate file.deziro.json | migrate input.deziro.json new.deziro.json | export file.deziro.json out.html|out.pdf|out.png [--pages 1-3] [--states base|final|all] [--route ID] [--scale N] [--notes] [--overwrite]")
	}
	raw, err := os.ReadFile(args[1])
	if err != nil {
		return err
	}
	doc, err := store.Parse(raw)
	if err != nil {
		return err
	}
	if args[0] == "migrate" {
		if !strings.HasSuffix(strings.ToLower(args[2]), ".deziro.json") {
			return outputProblem("UNSUPPORTED_FORMAT")
		}
		doc, err = store.Migrate(doc)
		if err != nil {
			return err
		}
	}
	plan, err := store.Compile(doc)
	if err != nil {
		return err
	}
	if args[0] == "validate" {
		if plan.Book != nil && len(plan.Book.Warnings) > 0 {
			return json.NewEncoder(os.Stdout).Encode(O{"warnings": plan.Book.Warnings})
		}
		return nil
	}
	path := args[2]
	if args[0] == "migrate" {
		// Project copies preserve notes and authoring data. Never replace
		// the source or an existing destination, even via an alias.
		_, err = deliver(context.Background(), filepath.Dir(path), filepath.Base(path), plan, exporter.Options{}, "", false, false)
		return err
	}
	extension := strings.ToLower(filepath.Ext(path))
	if extension != ".html" && extension != ".png" && extension != ".pdf" {
		return outputProblem("UNSUPPORTED_FORMAT")
	}
	opt, overwrite, preview, err := parseExport(args[3:])
	if err != nil {
		return err
	}
	if preview {
		d, e := exporter.PlanDelivery(plan, extension, opt)
		if e != nil {
			return e
		}
		return json.NewEncoder(os.Stdout).Encode(O{"pages": len(d.States), "width": d.Width, "height": d.Height, "states": d.States, "warnings": d.Warnings, "files": d.Names(filepath.Base(path))})
	}
	run := func() error {
		result, err := deliver(context.Background(), filepath.Dir(path), filepath.Base(path), plan, opt, "zh", false, overwrite)
		if err != nil {
			return err
		}
		if extension != ".html" {
			return json.NewEncoder(os.Stdout).Encode(result)
		}
		return nil
	}
	if extension == ".html" {
		return run()
	}
	// Command-line static exports need the same system web engine as the GUI,
	// without loading the editor, user settings, updates or a project window.
	frontend, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		return err
	}
	mygo.SetFrontend(frontend)
	mygo.App.SetName("DeziroSlides")
	mygo.Bind(printer)
	// Rendering can finish before the worker has published staged files.
	// Keep the CLI alive until the worker explicitly reports completion.
	mygo.App.OnWindowAllClosed(func() {})
	done := make(chan error, 1)
	mygo.App.WhenReady(func() {
		go func() { done <- run(); mygo.RunOnMain(mygo.App.Quit) }()
	})
	if err = mygo.App.Run(); err != nil {
		return err
	}
	select {
	case e := <-done:
		return e
	default:
		return fmt.Errorf("RENDER_INTERRUPTED")
	}
}
