package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	agent "github.com/qiyuanhuakai/deziroslides/internal/mcp"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// No editor, preferences, recovery drafts or event loop for a stdio session.
// A renderer is only needed for a visual tool, never to start the server.
func mcpCommand(args []string) error {
	gui := slices.Contains(args, "--gui")
	if gui {
		args = slices.DeleteFunc(slices.Clone(args), func(s string) bool { return s == "--gui" })
	}
	rest, access, err := parseLuaAccess(args)
	if err != nil {
		return err
	}
	project, dir, grants, err := mcpArguments(rest)
	if err != nil {
		return err
	}
	if gui {
		runEditor(append([]string{"--mcp"}, args...))
		return nil
	}
	doc, err := store.New(store.NewPresentation(), "")
	if err != nil {
		return err
	}
	if project != "" {
		p, err := store.OpenProject(project, true)
		if err != nil {
			return err
		}
		if a := p.Origin.Container.Archive; a != nil {
			defer a.Close()
		}
		if p.Origin.Kind() != dzs.Presentation {
			grants = append(grants, project)
		}
		if p.Origin.Kind() == dzs.Template {
			p, err = p.Instance()
			if err != nil {
				return err
			}
		}
		doc.Adopt(p)
	}
	files, err := agent.NewFiles(dir, grants)
	if err != nil {
		return err
	}
	files.Previews = func(ctx context.Context, p *store.Plan, c dzs.Package) (map[string][]byte, error) {
		images, err := savePreviews(ctx, p, c, store.Str(c.Meta["x-coverSlideId"]), renderExport, doc.PreviewBaseline(c))
		if errors.Is(err, errNoPreview) {
			return images, nil
		}
		return images, err
	}
	previews := new(captures)
	defer previews.close()
	access.Document = doc.Read().DocumentID()
	svc := agent.Service{Lua: access, CheckLayout: checkSnapshot, Store: doc, Files: files, Layout: stage.Arrange, Preview: previews.render, Release: previews.release}
	if dir != "" {
		svc.Export = exportGrant(dir, renderExport)
	}
	return server.NewStdioServer(svc.Server(version)).Listen(context.Background(), os.Stdin, os.Stdout)
}

type captures struct{ paths sync.Map }

func (c *captures) release(id string) {
	if path, ok := c.paths.LoadAndDelete(id); ok {
		_ = os.Remove(path.(string))
	}
}
func (c *captures) close() {
	c.paths.Range(func(k, v any) bool { c.release(k.(string)); return true })
}

func (c *captures) render(ctx context.Context, r store.Snapshot, i int, opts O) (O, error) {
	if r.Book != nil {
		plan, err := r.InspectScene(store.Str(opts["scene_id"]))
		if err != nil {
			return nil, err
		}
		r.Plan = plan
	}
	w, h := store.Viewport(r.Doc)
	size := exporter.Options{Width: int(store.Num(opts["width"], 0)), Height: int(store.Num(opts["height"], 0))}
	if opts["capture_backend"] == nil {
		size.Scale = min(1., 1280/w, 900/h)
	}
	width, height, err := exporter.ViewportSize(r.Doc, size)
	if err != nil {
		return nil, err
	}
	if opts["capture_backend"] != "chromium.headless" && opts["target"] != "html" && opts["target"] != "web" {
		return c.nativePreview(ctx, r.Plan, i, width, height, opts)
	}
	tab, closeTab, err := openBrowser(ctx, width, height)
	if err != nil {
		return nil, err
	}
	defer closeTab()
	if opts["language"] == nil {
		opts["language"] = "zh"
	}
	expr, err := browserCall("dzsPreview", O{"plan": r.Plan, "index": i, "options": opts})
	if err != nil {
		return nil, err
	}
	out, err := chromedp.Run(tab, chromedp.Evaluate[O](expr, chromedp.EvalAwaitPromise))
	if err != nil || out == nil {
		return nil, fmt.Errorf("PREVIEW_FAILED")
	}
	if code := store.Str(out["error"]); code != "" {
		return nil, &store.Problem{Code: code, Path: "/interactions"}
	}
	shot, err := chromedp.Run(tab, chromedp.CaptureScreenshot())
	if err != nil || len(shot) < 100 {
		return nil, fmt.Errorf("CAPTURE_UNAVAILABLE")
	}
	return c.keep(ctx, out, shot, "chromium.headless")
}

func (c *captures) keep(ctx context.Context, out O, shot []byte, source string) (O, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.CreateTemp("", "dzs-preview-*.png")
	if err != nil {
		return nil, fmt.Errorf("CAPTURE_UNAVAILABLE")
	}
	_, err = f.Write(shot)
	if end := f.Close(); err != nil || end != nil {
		_ = os.Remove(f.Name())
		return nil, fmt.Errorf("CAPTURE_UNAVAILABLE")
	}
	id := store.Unique("preview")
	c.paths.Store(id, f.Name())
	time.AfterFunc(time.Minute, func() { c.release(id) })
	if config, err := png.DecodeConfig(bytes.NewReader(shot)); err == nil {
		out["width"], out["height"] = config.Width, config.Height
	}
	out["content_digest"] = contract.Digest(shot)
	out["ready"], out["preview_id"] = true, id
	out["capture_target"], out["capture_source"] = filepath.Clean(f.Name()), source
	return out, nil
}

func checkSnapshot(ctx context.Context, r store.Snapshot, a O) (O, error) {
	opts := exporter.Options{Language: "zh"}
	raw, _ := json.Marshal(a)
	if err := json.Unmarshal(raw, &opts); err != nil {
		return nil, &store.Problem{Code: "INVALID_ARGUMENT", Path: "/options"}
	}
	if a["motion"] == true || opts.MinProjected > 0 {
		opts.Visual = true
	}
	if key := store.Str(a["backend"]); key != "" && opts.Target != "html" {
		opts.Target = key
	}
	if opts.Target == "desktop" {
		opts.Target = "auto"
	}
	if id := store.Str(a["step_id"]); id != "" && opts.States == "" {
		opts.States = id
	}
	if store.Has(a, "step_index") {
		v := store.Num(a["step_index"], -1)
		if opts.States != "" || v < 0 || float64(int(v)) != v {
			return nil, &store.Problem{Code: "INVALID_ARGUMENT", Path: "/step_index"}
		}
		opts.States = strconv.Itoa(int(v))
		if page, err := strconv.Atoi(opts.Pages); err == nil && page > 0 {
			opts.States = opts.Pages + "." + opts.States
		}
	}
	for k, target := range map[string]*string{"pages": &opts.Pages, "states": &opts.States, "route": &opts.Route} {
		if store.Has(a, k) {
			*target = store.Str(a[k])
			if *target == "" {
				return nil, &store.Problem{Code: "INVALID_ARGUMENT", Path: "/" + k}
			}
		}
	}
	for k, target := range map[string]*bool{"include_hidden": &opts.IncludeHidden, "supplements": &opts.Supplements} {
		if store.Has(a, k) {
			v, ok := a[k].(bool)
			if !ok {
				return nil, &store.Problem{Code: "INVALID_ARGUMENT", Path: "/" + k}
			}
			*target = v
		}
	}
	minimum := store.Num(a["min_font_px"], 0)
	if store.Has(a, "min_font_px") && minimum <= 0 {
		return nil, &store.Problem{Code: "INVALID_ARGUMENT", Path: "/min_font_px"}
	}
	result := O{"revision": r.Revision}
	err := measureLayout(ctx, r.Plan, opts, minimum, result)
	return result, err
}
