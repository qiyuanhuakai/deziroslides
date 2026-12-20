package main

import (
	"errors"
	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"log"
	"os"
	"strings"
)

func init() {
	ready = append(ready, func(h *host) {
		h.actions["export"] = func() error {
			if h.readonly {
				return errors.New(h.prefs.T("readonly"))
			}
			path, e := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: h.win, Title: h.prefs.T("export"), DefaultPath: "Slides.html", Filters: []mygo.FileFilter{{Name: "HTML", Extensions: []string{"html"}}}})
			if e != nil || path == "" {
				return e
			}
			if !strings.HasSuffix(strings.ToLower(path), ".html") {
				path += ".html"
			}
			data, e := exporter.Export(h.doc.Read().Plan, h.prefs.Strip, h.prefs.Language, h.prefs.Keep)
			if e != nil {
				return e
			}
			return store.AtomicWrite(path, data)
		}
	})
	cli = append(cli, func(args []string) bool {
		if len(args) == 0 || args[0] != "export" && args[0] != "validate" {
			return false
		}
		if len(args) < 2 || args[0] == "export" && len(args) < 3 {
			log.Fatal("validate project.deziro.json | export project.deziro.json out.html [--notes]")
		}
		raw, e := os.ReadFile(args[1])
		if e != nil {
			log.Fatal(e)
		}
		d, e := store.Parse(raw)
		if e != nil {
			log.Fatal(e)
		}
		p, e := store.Compile(d)
		if e != nil {
			log.Fatal(e)
		}
		if args[0] == "validate" {
			return true
		}
		data, e := exporter.Export(p, len(args) < 4 || args[3] != "--notes", "zh", false)
		if e != nil {
			log.Fatal(e)
		}
		if e = store.AtomicWrite(args[2], data); e != nil {
			log.Fatal(e)
		}
		return true
	})
}
