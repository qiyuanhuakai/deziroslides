package app

import (
	"bytes"
	"context"
	"errors"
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
			channel := loadPrefs().UpdateChannel
			if len(args) > 2 || len(args) == 2 && args[1] != updates.Stable && args[1] != updates.Preview {
				log.Fatal("usage: dzs --check-feed [stable|preview]")
			}
			if len(args) == 2 {
				channel = args[1]
			}
			ctx, cancel := context.WithTimeout(context.Background(), 38*time.Second)
			defer cancel()
			r, e := updateSource().Manifest(ctx, channel == updates.Preview)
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
		if (name == "." || name == "resources" || name == "resources/scripts") && d.IsDir() || name == cli && d.Type().IsRegular() {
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

// Only the MyGo main thread owns the current request and pending install.
// A channel switch retires the old request even if its callback is queued.
type updateCheck struct {
	cancel context.CancelFunc
	manual bool
}

type updateState struct {
	check                 *updateCheck
	next                  *mygo.Update
	installing, installed bool
}

func (u *updateState) locked() bool { return u.installing || u.installed }

func (h *host) updateNotice(status string) {
	h.update = status
	h.available = ""
	if u := &h.updater; u.next != nil && u.check == nil && !u.locked() {
		h.available = "v" + strings.TrimPrefix(u.next.Version, "v")
	}
	h.shell.Model.Set(h.model())
}

func (h *host) setUpdateChannel(channel string) error {
	if channel != updates.Stable && channel != updates.Preview {
		return fmt.Errorf("invalid update channel %q", channel)
	}
	u := &h.updater
	if u.locked() || channel == h.prefs.UpdateChannel {
		return nil
	}
	old := h.prefs.UpdateChannel
	h.prefs.UpdateChannel = channel
	if err := h.writePrefs(); err != nil {
		h.prefs.UpdateChannel = old
		return err
	}
	manual := u.check != nil && u.check.manual
	if u.check != nil {
		u.check.cancel()
		u.check = nil
	}
	u.next = nil
	mygo.Updater.SetPrereleases(channel == updates.Preview)
	h.updateNotice("")
	// A switch is interactive. Show the offer without silently installing it.
	if manual || h.prefs.Auto && mygo.Updater.Enabled() {
		return h.checkUpdates(true)
	}
	return nil
}

func (h *host) installUpdate(manual bool) error {
	u := &h.updater
	if u.locked() || u.check != nil || u.next == nil {
		return nil
	}
	if h.prefs.UpdateChannel != updates.Preview && strings.Contains(u.next.Version, "-rc.") {
		u.next = nil
		h.updateNotice("")
		return nil
	}
	if manual && h.doc.Read().Dirty {
		h.updateNotice("saveFirst")
		return nil
	}
	// The updater installs the original executable name next to the running app.
	name := "DeziroSlides"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	exe, err := os.Executable()
	if err != nil || filepath.Base(exe) != name {
		h.updateNotice("renamed")
		return nil
	}
	if err := checkUpdateBin(filepath.Join(filepath.Dir(exe), "bin")); err != nil {
		h.updateNotice("updateBinConflict")
		if manual {
			h.report(fmt.Errorf("%s: %w", h.prefs.T("updateBinConflict"), err))
		}
		return nil
	}
	h.updater.installing = true
	up := h.updater.next
	h.updateNotice("downloading")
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
				mygo.RunOnMain(func() { h.updateNotice(fmt.Sprintf("%d%%", pct)) })
			}
		})
		mygo.RunOnMain(func() {
			h.updater.installing = false
			if err != nil {
				h.updateNotice("error")
				if manual {
					h.report(err)
				}
				return
			}
			h.updater.installed = true
			h.updater.next = nil
			h.updateNotice("installed")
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

func (h *host) checkUpdates(manual bool) error {
	u := &h.updater
	if u.locked() {
		return nil
	}
	if u.check != nil {
		if manual {
			u.check.manual = true
			h.updateNotice("checking")
		}
		return nil
	}
	if !mygo.Updater.Enabled() {
		if manual {
			h.updateNotice("disabled")
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 38*time.Second)
	request := &updateCheck{cancel: cancel, manual: manual}
	u.check = request
	if manual {
		h.updateNotice("checking")
	}
	go func() {
		defer cancel()
		up, err := mygo.Updater.Check(ctx)
		mygo.RunOnMain(func() { h.updateChecked(request, up, err) })
	}()
	return nil
}

func (h *host) updateChecked(request *updateCheck, up *mygo.Update, err error) {
	u := &h.updater
	if request != u.check {
		return
	}
	u.check = nil
	if err != nil {
		if errors.Is(err, updates.ErrPreviewUnavailable) {
			h.updateNotice("channel.previewUnavailable")
		} else if request.manual {
			h.updateNotice("error")
			h.report(err)
		}
		return
	}
	u.next = up
	if up != nil {
		h.updateNotice("v" + strings.TrimPrefix(up.Version, "v"))
		if !request.manual && h.prefs.Auto && h.prefs.AutoInstall {
			_ = h.installUpdate(false)
		}
	} else if request.manual {
		h.updateNotice("latest")
	}
}

func updateSource() *updates.Source {
	source := updates.New()
	source.RunningVersion = version
	return source
}

func setupUpdates(h *host) {
	mygo.Updater.SetSource(updateSource())
	mygo.Updater.SetPrereleases(h.prefs.UpdateChannel == updates.Preview)
	h.actions["check"] = func() error { return h.checkUpdates(true) }
	h.actions["install"] = func() error { return h.installUpdate(true) }
	if mygo.Updater.RolledBack() != "" {
		h.updateNotice("rollback")
	}
	if h.prefs.Auto && h.mcpArgs == nil && testWindowOptions == nil {
		_ = h.checkUpdates(false)
	}
}
