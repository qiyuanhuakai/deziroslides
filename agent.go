package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/mark3labs/mcp-go/server"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	agent "github.com/qiyuanhuakai/deziroslides/internal/mcp"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type preview struct {
	window *mygo.Window
	data   O
	ready  chan O
	file   string
}
type connections struct {
	mcpCancel    context.CancelFunc
	authorPolicy store.Task
	previews     map[string]*preview
	layouts      map[string]chan string
}

var layoutRequest = mygo.NewEvent[O]("layout")

func init() {
	ready = append(ready, func(h *host) {
		h.connections = connections{previews: map[string]*preview{}, layouts: map[string]chan string{}}
		h.actions["layout"] = func() error {
			r := h.local(h.doc.Read())
			sceneID := h.sceneID
			i, scope := h.index, h.scope
			if h.readonly {
				return fmt.Errorf("%s", h.prefs.T("readonly"))
			}
			s := r.At(i).S
			edges, nodes := []any{}, []any{}
			ids := map[string]bool{}
			for _, id := range s.Order {
				if o := s.Elements[id]; o["type"] == "edge" {
					edges = append(edges, id)
					ids[store.Str(o["from"])] = true
					ids[store.Str(o["to"])] = true
				}
			}
			for _, id := range s.Order {
				if ids[id] || len(edges) == 0 && s.Elements[id]["type"] == "shape" {
					nodes = append(nodes, id)
				}
			}
			req, e := agent.LayoutRequest(r, i, O{"algo": "dagre", "node_ids": nodes, "edge_ids": edges})
			if e != nil {
				return e
			}
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				coords, err := h.layout(ctx, req)
				mygo.RunOnMain(func() {
					if err != nil {
						h.report(err)
						return
					}
					_, e := h.doc.Arrange(r.Revision, sceneID, func(d O, p *store.Plan) error {
						ed := store.Edit{Doc: d, Plan: p, I: i, Scope: scope}
						for _, pos := range coords {
							id := store.Str(pos["id"])
							if store.Obj(s.Elements[id]["meta"])["lockedLayout"] == true {
								continue
							}
							if e := ed.Patch(id, O{"x": pos["x"], "y": pos["y"]}, false); e != nil {
								return e
							}
						}
						return nil
					})
					if e != nil {
						h.report(e)
					}
					h.refresh()
				})
			}()
			return nil
		}
		h.win.OnClosed(func() {
			for id := range h.previews {
				h.release(id)
			}
		})
		if h.mcpArgs == nil {
			return
		}
		project, dir, grants, err := mcpArguments(h.mcpArgs)
		if err != nil {
			log.Fatal(err)
		}
		if project != "" {
			if e := h.load("mcp", project); e != nil {
				log.Fatal(e)
			}
		}
		if k := dzs.Kind(project); k == dzs.Template || k == dzs.Scene {
			grants = append(grants, project)
		}
		files, e := agent.NewFiles(dir, grants)
		if e != nil {
			log.Fatal(store.FileError(e))
		}
		files.Previews = func(ctx context.Context, p *store.Plan, c dzs.Package) (map[string][]byte, error) {
			var disabled bool
			mygo.RunOnMain(func() { disabled = h.prefs.NoPreviews })
			if disabled {
				return nil, nil
			}
			previews, e := savePreviews(ctx, p, c, store.Str(c.Meta["x-coverSlideId"]), printer.render, h.doc.PreviewBaseline(c))
			if errors.Is(e, errNoPreview) {
				return previews, nil
			}
			return previews, e
		}
		svc := agent.Service{CheckLayout: checkSnapshot, Files: files, Store: h.doc, Current: func() (i int) { mygo.RunOnMain(func() { i = h.index }); return }, ReadOnly: func() (v bool) { mygo.RunOnMain(func() { v = h.readonly }); return }, Edited: func() { mygo.RunOnMain(h.refresh) }, Layout: h.layout, Preview: h.preview, Release: h.release}
		captures := new(captures)
		svc.Preview = func(ctx context.Context, r store.Snapshot, i int, a O) (O, error) {
			if store.Str(a["capture_backend"]) != "" {
				return captures.render(ctx, r, i, a)
			}
			return h.preview(ctx, r, i, a)
		}
		svc.Release = func(id string) { captures.release(id); h.release(id) }
		svc.Selection = func() (o O) {
			mygo.RunOnMain(func() {
				o = O{"scene_id": h.sceneID, "slide_id": h.slideID, "element_ids": append([]string{}, h.selection...), "step_index": h.index}
			})
			return
		}
		svc.AuthorPolicy = func() (t store.Task) { mygo.RunOnMain(func() { t = h.authorPolicy }); return }
		svc.ReviewChanged = func() { mygo.RunOnMain(func() { reviewEvent.Emit(h.win, O{"pending": true}) }) }
		svc.Active = func() (id string) { mygo.RunOnMain(func() { id = h.sceneID }); return }
		if dir != "" {
			svc.Export = h.exportGrant(dir)
		}
		ctx, cancel := context.WithCancel(context.Background())
		h.mcpCancel = cancel
		h.win.OnClosed(cancel)
		go func() {
			defer captures.close()
			err := server.NewStdioServer(svc.Server(version)).Listen(ctx, os.Stdin, os.Stdout)
			if err != nil {
				log.Print(err)
			}
			mygo.RunOnMain(func() {
				if ctx.Err() != nil {
					return
				}
				h.mcpCancel = nil
				if !h.doc.Read().Dirty {
					mygo.App.Quit()
				}
			})
		}()
	})
}
func mcpArguments(args []string) (string, string, []string, error) {
	var grants []string
	var path, dir string
	for i := 0; i < len(args); i++ {
		v := args[i]
		switch {
		case v == "--package" && i+1 < len(args):
			i++
			grants = append(grants, args[i])
		case v == "--output-dir" && i+1 < len(args) && dir == "":
			i++
			dir = args[i]
		case !strings.HasPrefix(v, "-") && path == "":
			path = v
		default:
			return "", "", nil, fmt.Errorf("INVALID_ARGUMENT dzs mcp [project] [--package file] [--output-dir directory]")
		}
	}
	if dir != "" {
		p, err := filepath.Abs(dir)
		if err != nil {
			return "", "", nil, fmt.Errorf("INVALID_OUTPUT_DIR")
		}
		info, err := os.Stat(p)
		if err != nil || !info.IsDir() {
			return "", "", nil, fmt.Errorf("INVALID_OUTPUT_DIR")
		}
		dir = p
	}
	return path, dir, grants, nil
}
func (h *host) layout(ctx context.Context, req O) ([]O, error) {
	token := store.Unique("layout")
	req["token"] = token
	c := make(chan string, 1)
	mygo.RunOnMain(func() { h.layouts[token] = c; layoutRequest.Emit(h.win, req) })
	defer mygo.RunOnMain(func() { delete(h.layouts, token) })
	select {
	case raw := <-c:
		var v []O
		e := json.Unmarshal([]byte(raw), &v)
		return v, e
	case <-ctx.Done():
		return nil, fmt.Errorf("TIMEOUT")
	}
}
func (b *Bridge) LayoutDone(id, raw string) {
	mygo.RunOnMain(func() {
		if c, ok := b.h.layouts[id]; ok {
			select {
			case c <- raw:
			default:
			}
		}
	})
}
func (b *Bridge) Preview(id string) O {
	var data O
	mygo.RunOnMain(func() {
		if p := b.h.previews[id]; p != nil {
			data = p.data
		}
	})
	return data
}
func (b *Bridge) Settled(id, diagnostics string) {
	var report O
	if json.Unmarshal([]byte(diagnostics), &report) != nil {
		return
	}
	mygo.RunOnMain(func() {
		if p := b.h.previews[id]; p != nil {
			select {
			case p.ready <- report:
			default:
			}
		}
	})
}
func (h *host) release(id string) {
	mygo.RunOnMain(func() {
		p := h.previews[id]
		if p == nil {
			return
		}
		delete(h.previews, id)
		if p.window != nil && !p.window.IsDestroyed() {
			p.window.Destroy()
		}
		if p.file != "" {
			os.Remove(p.file)
		}
	})
}
func (h *host) preview(ctx context.Context, r store.Snapshot, i int, a O) (out O, err error) {
	mygo.RunOnMain(func() { a["language"] = h.prefs.Language })
	if r.Book != nil {
		r.Plan, err = r.InspectScene(store.Str(a["scene_id"]))
		if err != nil {
			return nil, err
		}
	}
	id := store.Unique("preview")
	p := &preview{data: O{"plan": r.Plan, "index": i, "options": a}, ready: make(chan O, 1)}
	mygo.RunOnMain(func() {
		h.previews[id] = p
		w, ht := store.Viewport(r.Doc)
		scale := min(1., 1280/w, 900/ht)
		p.window = mygo.NewWindow(mygo.WindowOptions{Title: id, URL: "/?mode=preview&id=" + id, Width: max(100, int(w*scale)), Height: max(100, int(ht*scale)), Frameless: true, DisableFocus: true, IgnoreMouseEvents: true, SkipTaskbar: true, Hidden: true, BackgroundColor: "#000000"})
		// WebKitGTK cannot snapshot an unmapped view. Map a transparent,
		// input-passthrough surface without activating it or taking focus.
		if runtime.GOOS == "linux" && p.window != nil {
			p.window.SetOpacity(0)
			p.window.ShowInactive()
		}
	})
	defer func() {
		if err != nil {
			h.release(id)
		}
	}()
	var details O
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("TIMEOUT")
	case details = <-p.ready:
	}
	if code := store.Str(details["error"]); code != "" {
		return nil, &store.Problem{Code: code, Path: "/interactions"}
	}
	if p.window == nil {
		return nil, fmt.Errorf("CAPTURE_UNAVAILABLE")
	}
	png := make(chan []byte, 1)
	go func() {
		raw, e := p.window.CapturePage()
		if e != nil {
			log.Printf("preview capture: %v", e)
		}
		png <- raw
	}()
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("TIMEOUT")
	case raw := <-png:
		if len(raw) < 100 {
			return nil, fmt.Errorf("CAPTURE_UNAVAILABLE")
		}
		f, e := os.CreateTemp("", "deziroslides-preview-*.png")
		if e != nil {
			return nil, fmt.Errorf("CAPTURE_UNAVAILABLE")
		}
		path := f.Name()
		_, e = f.Write(raw)
		if e2 := f.Close(); e == nil {
			e = e2
		}
		if e != nil {
			os.Remove(path)
			return nil, fmt.Errorf("CAPTURE_UNAVAILABLE")
		}
		valid := false
		mygo.RunOnMain(func() {
			if h.previews[id] == p {
				p.file = path
				valid = true
			}
		})
		if !valid {
			os.Remove(path)
			return nil, fmt.Errorf("CAPTURE_UNAVAILABLE")
		}
		time.AfterFunc(time.Minute, func() { h.release(id) })
		return O{"ready": true, "preview_id": id, "capture_target": filepath.Clean(path), "capture_source": "mygo.CapturePage", "automation_window": fmt.Sprintf("w%d", p.window.ID()),
			"bounds": details["bounds"], "layout": details["layout"], "fonts": details["fonts"],
			"state": details["state"], "views": details["views"], "issues": details["issues"],
			"layers": details["layers"], "matches": details["matches"], "renderers": details["renderers"]}, nil
	}
}
