package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/mark3labs/mcp-go/server"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	agent "github.com/qiyuanhuakai/deziroslides/internal/mcp"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type connections struct {
	mcpCancel    context.CancelFunc
	authorPolicy store.Task
}

func init() {
	ready = append(ready, func(h *host) {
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
				coords, err := stage.Arrange(ctx, req)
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
		if h.mcpArgs == nil {
			return
		}
		rest, access, err := parseLuaAccess(h.mcpArgs)
		if err != nil {
			log.Fatal(err)
		}
		project, dir, grants, err := mcpArguments(rest)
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
			previews, e := savePreviews(ctx, p, c, store.Str(c.Meta["x-coverSlideId"]), renderExport, h.doc.PreviewBaseline(c))
			if errors.Is(e, errNoPreview) {
				return previews, nil
			}
			return previews, e
		}
		access.Document = h.doc.Read().DocumentID()
		svc := agent.Service{Lua: access, CheckLayout: checkSnapshot, Files: files, Store: h.doc, Current: func() (i int) { mygo.RunOnMain(func() { i = h.index }); return }, ReadOnly: func() (v bool) { mygo.RunOnMain(func() { v = h.readonly }); return }, Edited: func() { mygo.RunOnMain(h.refresh) }, Layout: stage.Arrange}
		captures := new(captures)
		svc.Preview = func(ctx context.Context, r store.Snapshot, i int, opts O) (O, error) {
			mygo.RunOnMain(func() { opts["language"] = h.prefs.Language })
			return captures.render(ctx, r, i, opts)
		}
		svc.Release = captures.release
		svc.Selection = func() (o O) {
			mygo.RunOnMain(func() {
				o = O{"scene_id": h.sceneID, "slide_id": h.slideID, "element_ids": append([]string{}, h.selection...), "step_index": h.index}
			})
			return
		}
		svc.AuthorPolicy = func() (t store.Task) { mygo.RunOnMain(func() { t = h.authorPolicy }); return }
		svc.ReviewChanged = func() { mygo.RunOnMain(func() { h.reviewsChanged() }) }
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
