package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/updates"
)

func (d *editDialog) packageContext() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	if before := d.cancel; before != nil {
		before()
	}
	d.cancel = cancel
	return ctx
}

func packageName(lang string, names map[string]string, alternate string) string {
	return cmp.Or(names[lang], names["en"], names["zh"], alternate)
}
func packageVersion(p core.Identity) string { return p.ID + "@" + p.Version }
func (d *editDialog) packageTitle(rec pkgmanager.Record) {
	ui.Text(packageName(d.Language, rec.Name, rec.Package.ID)).Style(s.FontSize(18), s.FontWeight(s.Bold))
	d.hint(packageVersion(rec.Package))
}
func (d *editDialog) packageDetails(rec pkgmanager.Record) {
	d.packageTitle(rec)
	origin := "pkgLocal"
	if rec.Source == pkgmanager.Verified {
		origin = "pkgSigned"
	}
	ui.Text(d.T(origin)).Style(s.FontSize(14), s.FontWeight(s.Bold))
	d.hint(d.T("pkgChecks") + "  ·  " + rec.Package.SHA256)
	if len(rec.Dependencies) != 0 {
		d.header("pkgDependency")
		for _, v := range rec.Dependencies {
			d.hint(v.ID + "  " + v.Range)
		}
	}
	scripts := false
	names := []string{}
	for _, x := range rec.Exports {
		scripts = scripts || x.Kind == "generator" || x.Kind == "handler"
		if len(names) < 6 {
			names = append(names, packageName(d.Language, x.Name, x.ID))
		}
	}
	d.headerText(fmt.Sprintf(d.T("pkgActions"), len(rec.Exports)))
	d.hint(strings.Join(names, "   ·   "))
	if scripts {
		d.header("pkgScripts")
		d.hint(d.T("pkgGeneratorNotice"))
	}
}

func (d *editDialog) headerText(label string) {
	ui.Text(label).Style(s.FontSize(14), s.FontWeight(s.Bold))
}

func (e *nativeEditor) shelf(tab, feedback string) {
	d := e.newDialog("componentShelf", 870)
	d.request = O{"extra": O{"tab": tab}}
	d.packageShelf()
	if feedback != "" {
		d.msg.Set(d.T(feedback))
	}
	d.show()
}

// Both an OS file-open event and a drop reach this read-only review.
// No path re-open after approval: commit the exact byte slice reviewed.
func (h *host) reviewPackage(path string) error {
	e := h.editor
	if e == nil || e.cv == nil || path == "" {
		return errors.New(h.prefs.T("pkgImportMissing"))
	}
	if last := e.dialog.Peek(); last != nil && last.active() && (last.kind != "componentShelf" || last.busy.Peek()) {
		return errors.New(h.prefs.T("pkgBlocked"))
	}
	d := e.newDialog("pkgImport", 670)
	ctx := d.packageContext()
	m := pkgmanager.User()
	var data []byte
	var signed *pkgmanager.Signed
	signatureRequested := ui.NewSignal(false)
	type result struct {
		rec                pkgmanager.Record
		existing, conflict bool
	}
	ready := ui.NewSignal[*result](nil)
	validate := func() {
		var r result
		var incoming []byte
		d.async(func() error {
			b, err := pkgmanager.ReadFile(path)
			if err != nil {
				return err
			}
			rec, err := m.Verify(ctx, b)
			if err != nil {
				return err
			}
			r.rec = rec
			idx, err := m.List()
			if err != nil {
				return err
			}
			if old, err := idx.Find(packageVersion(rec.Package)); err == nil {
				r.existing = true
				r.conflict = old.Package != rec.Package
				if !r.conflict {
					r.rec.Source = old.Source
				}
			}
			incoming = b
			return nil
		}, func() { data = incoming; ready.Set(&r) })
	}
	d.footer = func() { d.Button(d.T("pkgShelve"), false, d.busy.Peek(), func() { e.shelf("pkgManage", "") }) }
	d.build = func() {
		d.hint(filepath.Base(path))
		d.hint(d.T("pkgImportNotice"))
		ui.Divider()
		ui.Dynamic(func() {
			state := ready.Get()
			busy := d.busy.Get()
			requireSignature := signatureRequested.Get()
			if state == nil {
				if d.err.Get() == "" {
					d.hint(d.T("pkgImportWait"))
				}
				return
			}
			rec := state.rec
			d.packageDetails(rec)
			if state.conflict {
				d.hint(d.T("pkgConflict"))
				return
			}
			if state.existing {
				d.hint(d.T("pkgSame"))
			}
			ui.Divider()
			d.hint(d.T("pkgSafety"))
			ui.Row().Style(centeredRow).Children(func() {
				if signed == nil && rec.Source != pkgmanager.Verified {
					d.Button(d.T("pkgSignedFile"), false, busy, func() {
						paths, err := d.openFile("pkgSignedFile", false, "json")
						if err != nil || len(paths) == 0 {
							d.report(err)
							return
						}
						signatureRequested.Set(true)
						var checked pkgmanager.Record
						var c pkgmanager.Signed
						d.async(func() error {
							if err := readCLIData(paths[0], 8<<20, &c); err != nil {
								return err
							}
							var err error
							checked, err = m.VerifySigned(ctx, data, c, updates.PublicKey(), 1)
							return err
						}, func() {
							signed = &c
							ready.Set(&result{rec: checked, existing: state.existing && state.rec.Source == pkgmanager.Verified})
						})
					})
				}
				ui.Box().Style(fillRest)
				d.Button(d.T("pkgInstall"), true, busy || state.existing || requireSignature && signed == nil, func() {
					d.async(func() error {
						if signed != nil {
							_, err := m.InstallSigned(ctx, data, *signed, updates.PublicKey(), 1)
							return err
						}
						_, err := m.Install(ctx, data)
						return err
					}, func() { e.shelf("pkgBrowse", "pkgInstalled") })
				})
			})
		})
		ui.Current().Post(func() {
			if d.active() {
				validate()
			}
		})
	}
	d.show()
	return nil
}

func (d *editDialog) choosePackage() {
	paths, err := d.openFile("pkgImport", false, "dzsp")
	if err == nil && len(paths) > 0 {
		err = d.h.reviewPackage(paths[0])
	}
	if err != nil {
		d.report(err)
	}
}

func (e *nativeEditor) removePackage(rec pkgmanager.Record) {
	d := e.newDialog("pkgRemove", 620)
	ctx := d.packageContext()
	d.build = func() { d.packageDetails(rec); ui.Divider(); d.hint(d.T("pkgRemoveHint")) }
	d.apply = func() error {
		d.async(func() error { _, err := pkgmanager.User().RemoveExact(ctx, rec.Package); return err }, func() { e.shelf("pkgManage", "pkgRemoved") })
		return nil
	}
	d.ok = d.T("pkgRemove")
	d.footer = func() { d.Button(d.T("pkgShelve"), false, d.busy.Peek(), func() { e.shelf("pkgManage", "") }) }
	d.show()
}

func packageDiagnostic(t func(string) string, err error) string {
	d := contract.Explain(err)
	key := "pkgError." + d.Code
	message := t(key)
	if message == key {
		message = t("pkgError.general")
	}
	detail := strings.TrimSpace(d.Code + "   " + d.Path)
	if d.Ref != "" && d.Ref != d.Path {
		detail += "   " + d.Ref
	}
	if len(d.Chain) > 0 {
		detail += "   " + strings.Join(d.Chain, ", ")
	}
	if d.Message != "" {
		detail += "\n" + d.Message
	}
	return message + "\n" + detail
}
