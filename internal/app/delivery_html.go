package app

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// All derived files stay inside a new, single-use directory underneath the
// grant. No cleanup recurses through an existing user-owned destination.
func stageDirectory(root *os.Root) (*os.Root, string, func(), error) {
	tmp := store.Unique(".slides-stage-")
	if err := root.Mkdir(tmp, 0700); err != nil {
		return nil, "", nil, outputProblem("OUTPUT_FAILED")
	}
	dir, err := root.OpenRoot(tmp)
	if err != nil {
		_ = root.Remove(tmp)
		return nil, "", nil, outputProblem("OUTPUT_FAILED")
	}
	cleanup := func() { _ = dir.Close(); _ = root.RemoveAll(tmp) }
	return dir, tmp, cleanup, nil
}
func writeResource(dir *os.Root, name string, raw []byte) error {
	f, e := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return outputProblem("OUTPUT_FAILED")
	}
	_, e = f.Write(raw)
	if e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return outputProblem("OUTPUT_FAILED")
	}
	return nil
}
func newDirectory(root *os.Root, temp, base string) error {
	if _, err := root.Lstat(base); !os.IsNotExist(err) {
		return outputProblem("OUTPUT_EXISTS")
	}
	if err := root.Rename(temp, base); err != nil {
		return outputProblem("OUTPUT_FAILED")
	}
	return nil
}
func htmlDelivery(ctx context.Context, root *os.Root, name string, d *exporter.Delivery, keep, replace bool) (O, error) {
	pack, e := exporter.BuildHTML(d, keep)
	if e != nil {
		return nil, e
	}
	dir, tmp, closeDir, e := stageDirectory(root)
	if e != nil {
		return nil, e
	}
	defer closeDir()
	files := []string{name}
	if d.Options.Folder {
		files = []string{name + "/index.html"}
		if len(pack.Files) > 1 {
			if e = dir.Mkdir("media", 0700); e != nil {
				return nil, outputProblem("OUTPUT_FAILED")
			}
		}
		for _, path := range slices.Sorted(maps.Keys(pack.Files)) {
			if e = ctx.Err(); e != nil {
				return nil, e
			}
			if e = writeResource(dir, path, pack.Files[path]); e != nil {
				return nil, e
			}
			files = append(files, name+"/"+path)
		}
	}
	if e = writeResource(dir, "index.html", pack.Index); e != nil {
		return nil, e
	}
	report := pack.Report
	smoke, e := checkPublishedHTML(ctx, filepath.Join(dir.Name(), "index.html"))
	if e != nil {
		if d.Options.Verify || e.Error() != "BROWSER_UNAVAILABLE" {
			return nil, e
		}
		smoke = O{"status": "unavailable", "reason": "BROWSER_UNAVAILABLE"}
	}
	report["smoke"] = smoke
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	_ = dir.Close()
	switch {
	case d.Options.Folder:
		e = newDirectory(root, tmp, name)
	case replace:
		e = root.Rename(filepath.Join(tmp, "index.html"), name)
	default:
		e = publishNew(root, filepath.Join(tmp, "index.html"), name)
	}
	if e != nil {
		if errors.Is(e, os.ErrExist) {
			return nil, outputProblem("OUTPUT_EXISTS")
		}
		var problem *store.Problem
		if errors.As(e, &problem) {
			return nil, e
		}
		return nil, outputProblem("OUTPUT_FAILED")
	}
	return O{"scope": report["scope"], "files": files, "bytes": report["bytes"], "pages": len(d.States), "warnings": d.Warnings, "delivery": report}, nil
}
func checkPublishedHTML(ctx context.Context, path string) (O, error) {
	child, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()
	browser, closeBrowser, e := openBrowser(child, 1280, 720)
	if e != nil {
		return nil, e
	}
	defer closeBrowser()
	abs, e := filepath.Abs(path)
	if e != nil {
		return nil, outputProblem("OUTPUT_FAILED")
	}
	abs = filepath.ToSlash(abs)
	if !strings.HasPrefix(abs, "/") {
		abs = "/" + abs
	}
	location := (&url.URL{Scheme: "file", Path: abs}).String()
	if e = chromedp.Do(browser, chromedp.Navigate(location)); e != nil {
		return nil, outputProblem("PLAYER_START_FAILED")
	}
	result, e := chromedp.Run(browser, chromedp.Evaluate[json.RawMessage]("window.dzsCheckDelivery?.() ?? null", chromedp.EvalAwaitPromise))
	var info O
	if e != nil || json.Unmarshal(result, &info) != nil || info["status"] != "passed" {
		return nil, outputProblem("PLAYER_CHECK_FAILED")
	}
	return info, nil
}
