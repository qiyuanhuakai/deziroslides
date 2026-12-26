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
	f.StringVar(&o.States, "states", "", "base, final, all, step ID, or page.step")
	f.StringVar(&o.Route, "route", "", "route ID")
	f.StringVar(&o.Stage, "stage", "", "comparison stage ID")
	f.StringVar(&o.Mode, "mode", "", "single, pair, four, focus, row, summary or overview")
	f.StringVar(&o.NamedView, "named-view", "", "saved camera view ID for static output")
	f.Func("views", "comma-separated view IDs", func(s string) error { o.ViewIDs = strings.Split(s, ","); return nil })
	f.Func("interactions", "JSON array of playback actions", func(s string) error { return json.Unmarshal([]byte(s), &o.Interactions) })
	f.StringVar(&o.Target, "renderer", "", "auto, mygo or web for headless output")
	f.StringVar(&o.Language, "language", "", "language for playback labels (en or zh)")
	f.StringVar(&o.SceneID, "scene", "", "scene ID")
	f.BoolVar(&o.IncludeHidden, "include-hidden", false, "include hidden pages in reading order")
	f.BoolVar(&o.Supplements, "supplements", false, "append public supplementary scenes")
	f.BoolVar(&o.Sequence, "sequence", false, "write a PNG sequence folder")
	f.BoolVar(&o.Sequence, "png-sequence", false, "write a PNG sequence folder")
	f.IntVar(&o.FPS, "fps", 0, "30 or 60")
	f.StringVar(&o.Resolution, "resolution", "", "720p, 1080p or 4k")
	f.StringVar(&o.Quality, "quality", "", "standard or high")
	f.StringVar(&o.Timing, "timing", "", "animation, fixed, rehearsal or recording")
	f.Func("hold-ms", "hold in milliseconds", func(s string) error { n, e := strconv.ParseFloat(s, 64); o.HoldMS = &n; return e })
	f.StringVar(&o.Background, "background", "", "source, #RRGGBB or transparent")
	f.BoolVar(&o.Transparent, "transparent", false, "PNG sequence without slide backgrounds")
	f.StringVar(&o.RecordingID, "recording", "", "recording ID")
	f.StringVar(&o.Visits, "visits", "", "visit ID or contiguous range")
	f.BoolVar(&o.Narration, "narration", false, "include recorded voice")
	f.BoolVar(&o.Laser, "laser", false, "include recorded laser")
	f.BoolVar(&o.Ink, "annotations", false, "include recorded ink")
	f.StringVar(&o.From, "from", "", "first included stop")
	f.StringVar(&o.To, "to", "", "last included stop")
	f.StringVar(&o.PPTXMode, "pptx-mode", "", "image, editable or motion")
	f.StringVar(&o.PPTXText, "pptx-text", "", "editable or layout")
	f.StringVar(&o.PPTXMorph, "pptx-morph", "", "auto or off")
	f.BoolVar(&o.PPTXVideo, "pptx-video", false, "embed selected complex motion as MP4")
	f.BoolVar(&o.PPTXVideo, "pptx-embed-mp4", false, "alias for --pptx-video")
	f.StringVar(&o.PPTXPlay, "pptx-play", "", "click or auto")
	f.BoolVar(&o.Detailed, "detailed", false, "measure objects during preflight")
	for key, ptr := range map[string]*[]string{"pptx-native": &o.PPTXNative, "pptx-raster": &o.PPTXRaster, "pptx-clips": &o.PPTXClips} {
		f.Func(key, "comma-separated values", func(v string) error { *ptr = strings.Split(v, ","); return nil })
	}
	f.BoolVar(&o.Folder, "folder", false, "write an offline directory with index.html and relative media")
	f.BoolVar(&o.Reading, "reading", false, "open HTML in reading mode")
	f.BoolVar(&o.Verify, "verify", false, "require a successful browser check before publishing HTML")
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
	flags := args[3:]
	ctx, cancel := cliContext(slices.Contains(flags, "--progress-json"))
	defer cancel()
	flags = slices.DeleteFunc(flags, func(s string) bool { return s == "--progress-json" })
	headless := slices.Contains(flags, "--headless")
	if headless {
		flags = slices.DeleteFunc(flags, func(a string) bool { return a == "--headless" })
	}
	opt, overwrite, preview, err := parseExport(flags)
	if err != nil {
		return err
	}
	if opt.Folder && opt.Sequence {
		return outputProblem("MOVIE_CONFLICT")
	}
	switch {
	case opt.Folder:
		extension = ".html"
	case opt.Sequence:
		if extension == ".mp4" {
			return outputProblem("MOVIE_CONFLICT")
		}
		extension = ".sequence"
	case !slices.Contains([]string{".html", ".png", ".pdf", ".pptx", ".mp4"}, extension):
		return outputProblem("UNSUPPORTED_FORMAT")
	}
	if preview {
		d, e := exporter.PlanDelivery(plan, extension, opt)
		if e != nil {
			return e
		}
		info, e := previewDeliveryPlan(ctx, d, filepath.Base(path))
		if e != nil {
			return e
		}
		return json.NewEncoder(os.Stdout).Encode(info)
	}
	render := printer.render
	if headless {
		render = browserExport
	}
	run := func() error {
		result, err := deliverUsing(ctx, filepath.Dir(path), filepath.Base(path), plan, opt, "zh", false, overwrite, render)
		if err != nil {
			return err
		}
		if extension != ".html" || jsonOutput || opt.Folder || opt.Verify || opt.Reading {
			return json.NewEncoder(os.Stdout).Encode(result)
		}
		return nil
	}
	if extension == ".mp4" || opt.Sequence || extension == ".html" || headless || extension == ".pptx" && opt.PPTXMode != "" && opt.PPTXMode != "image" {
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

func previewDeliveryPlan(ctx context.Context, d *exporter.Delivery, name string) (O, error) {
	info := O{"pages": len(d.States), "width": d.Width, "height": d.Height, "states": d.States, "warnings": d.Warnings, "files": d.Names(name)}
	if d.Format == "html" {
		pack, e := exporter.BuildHTML(d, false)
		if e != nil {
			return nil, e
		}
		info["delivery"] = pack.Report
	}

	previewMovie(ctx, d, info)
	if err := preflightOffice(ctx, d, info); err != nil {
		return nil, err
	}
	return info, nil
}
