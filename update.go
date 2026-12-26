package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/updates"
)

func init() {
	cli = append(cli, func(args []string) bool {
		if len(args) == 0 {
			return false
		}
		switch args[0] {
		case "--version":
			fmt.Println("DeziroSlides v" + version)
		case "--check-feed":
			r, e := updates.New().Manifest(context.Background(), false)
			if e != nil {
				log.Fatal(e)
			}
			defer r.Close()
			io.Copy(os.Stdout, r)
		default:
			return false
		}
		return true
	})
	if !consoleEntry {
		ready = append(ready, setupUpdates)
	}
}

// MyGo replaces top-level directories as a unit. Never let an update
// discard other tools or a personally edited copy of the bundled skill.
func checkUpdateBin(bin string) error {
	if _, err := os.Lstat(bin); os.IsNotExist(err) {
		return nil
	}
	cli := "dzs"
	if runtime.GOOS == "windows" {
		cli += ".exe"
	}
	return filepath.WalkDir(bin, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(bin, path)
		if err != nil {
			return err
		}
		name = filepath.ToSlash(name)
		if (name == "." || name == "resources") && d.IsDir() || name == cli && d.Type().IsRegular() {
			return nil
		}
		conflict := fmt.Errorf("unmanaged or modified file: %s", path)
		rel, ok := strings.CutPrefix(name, "resources/")
		if !ok {
			return conflict
		}
		expected, err := fs.Stat(bundledSkill, rel)
		if err != nil || d.Type() != expected.Mode().Type() {
			return conflict
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() != expected.Size() {
			return conflict
		}
		actual, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		data, err := bundledSkill.ReadFile(rel)
		if err != nil || !bytes.Equal(actual, data) {
			return conflict
		}
		return nil
	})
}

// The app and all update UI state live on the MyGo main thread.
// Network I/O and signature checks run in the background.
func setupUpdates(h *host) {
	mygo.Updater.SetSource(updates.New())
	var next *mygo.Update
	busy, installed := false, false
	notice := func(status string) {
		h.update = status
		h.available = ""
		if next != nil && !busy && !installed {
			h.available = "v" + next.Version
		}
		h.shell.Model.Set(h.model())
	}
	install := func(manual bool) error {
		if busy || installed || next == nil {
			return nil
		}
		if manual && h.doc.Read().Dirty {
			notice("saveFirst")
			return nil
		}
		// The updater installs the original executable name next to the running app.
		name := "DeziroSlides"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		exe, err := os.Executable()
		if err != nil || filepath.Base(exe) != name {
			notice("renamed")
			return nil
		}
		if err := checkUpdateBin(filepath.Join(filepath.Dir(exe), "bin")); err != nil {
			notice("updateBinConflict")
			if manual {
				h.report(fmt.Errorf("%s: %w", h.prefs.T("updateBinConflict"), err))
			}
			return nil
		}
		busy = true
		up := next
		notice("downloading")
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
			defer cancel()
			last := -1
			err := up.Install(ctx, func(done, total int64) {
				if total <= 0 {
					return
				}
				pct := int(done * 100 / total)
				if pct/5 != last {
					last = pct / 5
					mygo.RunOnMain(func() { notice(fmt.Sprintf("%d%%", pct)) })
				}
			})
			mygo.RunOnMain(func() {
				busy = false
				if err != nil {
					notice("error")
					if manual {
						h.report(err)
					}
					return
				}
				installed = true
				notice("installed")
				r := h.doc.Read()
				// A show or a new edit can start while the download is running.
				if !manual || r.Dirty || h.show != nil || h.mcpArgs != nil {
					return
				}
				if r.Path != "" {
					mygo.App.Relaunch(r.Path)
				} else {
					mygo.App.Relaunch()
				}
			})
		}()
		return nil
	}
	check := func(manual bool) error {
		if busy || installed {
			return nil
		}
		if !mygo.Updater.Enabled() {
			if manual {
				notice("disabled")
			}
			return nil
		}
		busy = true
		if manual {
			notice("checking")
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 38*time.Second)
			defer cancel()
			up, err := mygo.Updater.Check(ctx)
			mygo.RunOnMain(func() {
				busy = false
				if err != nil {
					if manual {
						notice("error")
						h.report(err)
					}
					return
				}
				next = up
				if up != nil {
					notice("v" + strings.TrimPrefix(up.Version, "v"))
					if !manual && h.prefs.Auto && h.prefs.AutoInstall {
						_ = install(false)
					}
				} else if manual {
					notice("latest")
				}
			})
		}()
		return nil
	}
	h.actions["check"] = func() error { return check(true) }
	h.actions["install"] = func() error { return install(true) }
	if mygo.Updater.RolledBack() != "" {
		notice("rollback")
	}
	if h.prefs.Auto && h.mcpArgs == nil && testWindowOptions == nil {
		_ = check(false)
	}
}
