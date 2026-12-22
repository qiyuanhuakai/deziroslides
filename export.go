package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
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
			exitDiagnostic(err, slices.Contains(args, "--json"))
		}
		return true
	})
}

func parseExport(args []string) (exporter.Options, bool, bool, error) {
	var o exporter.Options
	f := flag.NewFlagSet("export", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&o.Pages, "pages", "", "page numbers or ranges (1,3-5)")
	f.StringVar(&o.States, "states", "final", "base, final, all, step ID, or page.step")
	f.StringVar(&o.Route, "route", "", "route ID")
	f.StringVar(&o.Stage, "stage", "", "comparison stage ID")
	f.StringVar(&o.Mode, "mode", "", "single, pair, four, focus, row, summary or overview")
	f.StringVar(&o.NamedView, "named-view", "", "saved camera view ID for static output")
	f.Func("views", "comma-separated view IDs", func(s string) error { o.ViewIDs = strings.Split(s, ","); return nil })
	f.Func("interactions", "JSON array of playback actions", func(s string) error { return json.Unmarshal([]byte(s), &o.Interactions) })
	f.StringVar(&o.Language, "language", "", "language for playback labels (en or zh)")
	f.StringVar(&o.SceneID, "scene", "", "scene ID")
	f.BoolVar(&o.IncludeHidden, "include-hidden", false, "include hidden pages in reading order")
	f.BoolVar(&o.Supplements, "supplements", false, "append public supplementary scenes")
	f.BoolVar(&o.Notes, "notes", false, "include notes in HTML")
	f.Float64Var(&o.Scale, "scale", 1, "PNG or PPTX pixel scale")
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
	if len(args) < 2 {
		return outputProblem("INVALID_ARGUMENT")
	}
	if args[0] == "validate" {
		return filesCLI(args, false)
	}
	jsonOutput := slices.Contains(args, "--json")
	args = slices.DeleteFunc(slices.Clone(args), func(s string) bool { return s == "--json" })
	if len(args) < 3 || args[0] == "migrate" && len(args) != 3 {
		return outputProblem("INVALID_ARGUMENT")
	}
	project, err := store.OpenProject(args[1], true)
	if err != nil {
		return err
	}
	if a := project.Origin.Container.Archive; a != nil {
		defer a.Close()
	}
	plan := project.Plan
	path := args[2]
	if args[0] == "migrate" && (!project.Origin.Legacy || !strings.HasSuffix(strings.ToLower(path), ".deziro.json")) {
		return outputProblem("UNSUPPORTED_FORMAT")
	}
	// The single-scene JSON playback contract is still available to v1 users.
	if args[0] == "export" && project.Origin.V1 {
		plan, err = project.SingleCanvas()
		if err != nil {
			return err
		}
	}
	if dzs.SamePath(args[1], path) && args[0] != "migrate" {
		return outputProblem("CONFLICT")
	}
	if args[0] == "migrate" {
		// Project copies preserve notes and authoring data. Never replace
		// the source or an existing destination, even via an alias.
		result, err := deliver(context.Background(), filepath.Dir(path), filepath.Base(path), plan, exporter.Options{}, "", false, false)
		if jsonOutput && err == nil {
			return json.NewEncoder(os.Stdout).Encode(result)
		}
		return err
	}
	extension := strings.ToLower(filepath.Ext(path))
	if extension != ".html" && extension != ".png" && extension != ".pdf" && extension != ".pptx" {
		return outputProblem("UNSUPPORTED_FORMAT")
	}
	flags := args[3:]
	headless := slices.Contains(flags, "--headless")
	if headless {
		flags = slices.DeleteFunc(flags, func(a string) bool { return a == "--headless" })
	}
	opt, overwrite, preview, err := parseExport(flags)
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
	render := printer.render
	if headless {
		render = browserExport
	}
	run := func() error {
		result, err := deliverUsing(context.Background(), filepath.Dir(path), filepath.Base(path), plan, opt, "zh", false, overwrite, render)
		if err != nil {
			return err
		}
		if extension != ".html" || jsonOutput {
			return json.NewEncoder(os.Stdout).Encode(result)
		}
		return nil
	}
	if extension == ".html" || headless {
		return run()
	}
	return runWithRenderer(run)
}
func runWithRenderer(run func() error) error {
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
