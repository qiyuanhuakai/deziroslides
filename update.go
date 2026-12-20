package main

import (
	"context"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/updates"
	"io"
	"log"
	"os"
	"strings"
	"time"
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
	ready = append(ready, func(h *host) {
		mygo.Updater.SetSource(updates.New())
		var next *mygo.Update
		busy := false
		notice := func(msg string) { h.update = msg; h.shell.Model.Set(h.model()) }
		check := func(manual bool) error {
			if busy {
				return nil
			}
			if !mygo.Updater.Enabled() {
				if manual {
					notice(h.prefs.T("disabled"))
				}
				return nil
			}
			busy = true
			if manual {
				notice(h.prefs.T("checking"))
			}
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 38*time.Second)
				defer cancel()
				up, err := mygo.Updater.Check(ctx)
				mygo.RunOnMain(func() {
					busy = false
					if err != nil {
						if manual {
							notice(h.prefs.T("error"))
							h.report(err)
						}
						return
					}
					next = up
					if up != nil {
						notice("v" + strings.TrimPrefix(up.Version, "v"))
					} else if manual {
						notice(h.prefs.T("latest"))
					} else {
						notice("")
					}
				})
			}()
			return nil
		}
		h.actions["check"] = func() error { return check(true) }
		h.actions["install"] = func() error {
			if busy || next == nil {
				return nil
			}
			if h.doc.Read().Dirty {
				notice(h.prefs.T("saveFirst"))
				return nil
			}
			busy = true
			up := next
			notice(h.prefs.T("downloading"))
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
				defer cancel()
				last := -1
				e := up.Install(ctx, func(done, total int64) {
					if total > 0 {
						pct := int(done * 100 / total)
						if pct/5 != last {
							last = pct / 5
							mygo.RunOnMain(func() { notice(fmt.Sprintf("%d%%", pct)) })
						}
					}
				})
				mygo.RunOnMain(func() {
					busy = false
					if e != nil {
						notice("v" + up.Version)
						h.report(e)
						return
					}
					r := h.doc.Read()
					if r.Dirty {
						notice(h.prefs.T("saveFirst"))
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
		if h.prefs.Auto {
			check(false)
		}
	})
}
