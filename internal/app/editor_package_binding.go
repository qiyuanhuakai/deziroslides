package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (d *editDialog) boundParameters(b *compose.Binding) {
	d.title = fmt.Sprintf(d.T("pkgStage"), b.ID)
	if b.Kind == "lua" {
		d.authorParameters(b)
		return
	}
	unit := b.Packages[0]
	ver := unit.Origin.Package
	d.footer = func() {
		d.Button(d.T("pkgShelve"), false, d.busy.Peek(), func() { d.shelf("pkgDeck", "") })
		d.Button(d.T("pkgDetach"), false, d.busy.Peek() || d.cv.ReadOnly, func() { d.reviewDetach(b) })
	}
	d.build = func() {
		d.hint(packageVersion(ver) + "/" + unit.Origin.Export)
		idx, err := pkgmanager.User().List()
		if err != nil {
			d.report(err)
			return
		}
		choices := []desktop.Choice{}
		records := map[string]pkgmanager.Record{}
		selected := ""
		for _, r := range idx.Packages {
			id := r.Package
			if id.ID != ver.ID || id.Version == ver.Version && id.SHA256 != ver.SHA256 {
				continue
			}
			if !slices.ContainsFunc(r.Exports, func(x pkgmanager.Entry) bool { return x.ID == unit.Origin.Export && !fileExport(x.Kind) }) {
				continue
			}
			choices = append(choices, desktop.Choice{ID: id.Version, Label: packageVersion(id)})
			records[id.Version] = r
			if id == ver {
				selected = id.Version
			}
		}
		if selected == "" {
			d.hint(d.T("pkgUnavailable"))
			if len(choices) == 0 {
				return
			}
		}
		if len(choices) > 1 || selected == "" {
			d.hint(d.T("pkgCheckVersion"))
			change := ui.NewSignal(selected)
			d.Select(d.T("pkgChooseVersion"), selected, choices, change.Set).Style(s.Width(s.Fill))
			ui.Dynamic(func() {
				d.Button(d.T("pkgAccess"), true, change.Get() == "" || d.busy.Get(), func() { d.viewPackage(records[change.Peek()], unit.Origin.Export, b) })
			})
			return
		}
		// Opening a bound object is read-only. Only open/inspect this exact
		// version; never fall forward to a newer package without selection.
		ui.Current().Post(func() {
			if d.active() {
				d.viewPackage(records[selected], unit.Origin.Export, b)
			}
		})
	}
}
func (d *editDialog) dependencySummary(b *compose.Binding) {
	d.headerText(b.ID + "  ·  " + b.API + "  " + b.Runtime)
	if b.Pending != "" {
		d.hint(d.T("pkgChanged"))
	}
	if len(b.Packages)+len(b.Datasets) > 0 {
		d.header("pkgDependency")
		for _, p := range b.Packages {
			d.hint(packageVersion(p.Origin.Package) + "/" + p.Origin.Export)
			for _, dep := range p.Origin.Dependencies {
				d.hint("    " + packageVersion(dep))
			}
		}
		for _, k := range contract.Sorted(b.Datasets) {
			d.hint(k)
		}
	}
}
func (d *editDialog) reviewDetach(b *compose.Binding) {
	v := d.newDialog("pkgDetachInfo", 660)
	v.rev, v.scene, v.page = d.rev, d.scene, d.page
	v.build = func() {
		v.hint(v.T("pkgDetachHint"))
		v.dependencySummary(b)
		v.header("pkgInputs")
		names := []string{}
		for _, p := range b.Parameters {
			names = append(names, cmp.Or(p.Label, p.ID))
		}
		for _, p := range b.Packages {
			names = append(names, contract.Sorted(p.Input)...)
		}
		if len(names) == 0 {
			v.hint(v.T("pkgNoFields"))
		} else {
			v.hint(strings.Join(names, "  ·  "))
		}
	}
	v.ok = v.T("pkgDetach")
	v.apply = func() error {
		h, err := v.editorHead()
		if err != nil {
			return err
		}
		c, err := compose.Detach(h, v.scene, b.ID, b.Ref())
		if err != nil {
			return err
		}
		if _, err = c.Preview(store.Task{}); err != nil {
			return err
		}
		return v.commands(c.Commands, nil)
	}
	v.show()
}
func (d *editDialog) libraryFooter(b *compose.Binding) {
	d.footer = func() {
		tab := "pkgBrowse"
		if b != nil {
			tab = "pkgDeck"
		}
		d.Button(d.T("pkgShelve"), false, d.busy.Peek(), func() { d.shelf(tab, "") })
		if b != nil {
			d.Button(d.T("pkgDetach"), false, d.busy.Peek() || d.cv.ReadOnly, func() { d.reviewDetach(b) })
		}
	}
}
func (d *editDialog) needRun(approval *ui.Signal[bool], text string) {
	ui.Divider()
	d.hint(d.T(text))
	ui.Dynamic(func() {
		// Resetting approval also resets the visual state of the switch.
		d.Toggle(d.T("pkgGrant"), approval.Get(), approval.Set)
	})
}

func (d *editDialog) authorParameters(b *compose.Binding) {
	form := newLibraryForm(authorSchema(b), b.Values)
	permit := ui.NewSignal(false)
	show := ui.NewSignal(false)
	d.libraryFooter(b)
	d.build = func() {
		d.dependencySummary(b)
		d.packageInputs(form)
		d.Toggle(d.T("pkgSource"), show.Peek(), show.Set)
		ui.Dynamic(func() {
			if show.Get() {
				d.hint(d.T("pkgNoRun"))
				d.hint(b.Ref())
				d.Area(d.T("pkgSource"), ui.NewSignal(b.Source), true, true).Style(s.Width(s.Fill), s.Height(200))
			}
		})
		d.needRun(permit, "pkgSourceConsent")
	}
	d.ok = d.T("pkgPreviewRun")
	d.apply = func() error {
		if !permit.Peek() {
			return errors.New(d.T("pkgNoAccess"))
		}
		data, err := form.read()
		if err != nil {
			return err
		}
		permit.Set(false)
		q := compose.Request{Scene: d.scene, Binding: b.ID, Digest: b.Ref(), Source: b.Source, Parameters: data, Seed: b.Seed}
		return d.packagePreview(false, func(ctx context.Context, h store.Snapshot) (*compose.Candidate, error) {
			o := compose.Local()
			o.ExistingExportsOnly = true
			o.Exports = map[string]bool{}
			for _, p := range b.Packages {
				// Limit the grant to exports from the saved binding. The composer
				// resolves each through its existing lock and checks the definition.
				ref := p.Origin.Package.ID + "/" + p.Origin.Export
				o.Exports[ref] = true
				o.Exports[packageVersion(p.Origin.Package)+"/"+p.Origin.Export] = true
			}
			tables, err := compose.FromDocument(ctx, h.Doc, contract.Sorted(b.Datasets))
			if err != nil {
				return nil, err
			}
			o.Tables = tables
			return compose.Run(ctx, h, q, o)
		})
	}
}

func (d *editDialog) instanceParameters(item *shelfItem, b *compose.Binding) {
	desc := item.desc
	initial := item.sample
	id := store.Unique("component")
	x, y, scale := 0., 0., 1.
	ref := packageVersion(item.rec.Package) + "/" + desc.ID
	d.title = packageName(d.Language, desc.Name, desc.ID)
	if b != nil {
		inst := b.Packages[0]
		initial = inst.Input
		id = b.ID
		x, y, scale = inst.X, inst.Y, inst.Scale
	}
	form := newLibraryForm(desc.Input, initial)
	generator := desc.Kind == "generator"
	existing := b != nil && compose.HasPlayback(store.Find(d.deck(), "scenes", d.scene), id)
	grant := ui.NewSignal(false)
	remove := ui.NewSignal(false)
	permit := ui.NewSignal(false)
	coords := []*inputValue{ui.NewSignal(fmt.Sprint(x)), ui.NewSignal(fmt.Sprint(y)), ui.NewSignal(fmt.Sprint(scale))}
	d.libraryFooter(b)
	d.build = func() {
		d.hint(ref)
		if len(item.preview) > 0 {
			if img, err := ui.DecodeBitmap(item.preview); err == nil && img != nil {
				showBitmap(img, 138)
			}
		}
		d.hint(desc.Description)
		d.packageGuide(item.guide)
		d.packageInputs(form)
		place := ui.NewSignal(false)
		d.Toggle(d.T("pkgPlacement"), false, place.Set)
		ui.Dynamic(func() {
			if !place.Get() {
				return
			}
			ui.Row().Style(centeredRow).Children(func() {
				for i, label := range []string{"X", "Y", d.T("pkgScale")} {
					d.headerText(label)
					d.Field(label, coords[i]).Style(fillRest)
				}
			})
		})
		if item.control != "" || existing {
			ui.Divider()
			if item.control != "" {
				d.hint(d.T("pkgPlaybackWarning"))
				show := ui.NewSignal(false)
				d.Toggle(d.T("pkgReviewControl"), false, show.Set)
				ui.Dynamic(func() {
					if show.Get() {
						d.Area(d.T("pkgReviewControl"), ui.NewSignal(item.control), true, false).Style(s.Height(190), s.Width(s.Fill))
					}
				})
				if pkgmanager.Enabled("playback") {
					ui.Dynamic(func() {
						d.Toggle(d.T("pkgShareControl"), grant.Get(), func(v bool) {
							grant.Set(v)
							if v {
								remove.Set(false)
							}
						})
					})
				} else {
					d.hint(d.T("pkgPlaybackOff"))
				}
			}
			if existing {
				d.hint(d.T("pkgPlaybackRefresh"))
				ui.Dynamic(func() {
					d.Toggle(d.T("pkgRemoveControl"), remove.Get(), func(v bool) {
						remove.Set(v)
						if v {
							grant.Set(false)
						}
					})
				})
			}
		}
		if generator {
			if item.rec.Source == pkgmanager.Verified {
				d.hint(d.T("pkgSigned"))
			} else {
				d.hint(d.T("pkgLocal"))
			}
			d.needRun(permit, "pkgGeneratorNotice")
		}
	}
	if b == nil {
		d.ok = d.T("pkgPreview")
	} else {
		d.ok = d.T("pkgRebuild")
	}
	if generator {
		d.ok = d.T("pkgPreviewRun")
	}
	d.apply = func() error {
		if generator && !permit.Peek() {
			return errors.New(d.T("pkgNoAccess"))
		}
		data, err := form.read()
		if err != nil {
			return err
		}
		cmd := O{"type": "insert_package_item", "scene_id": d.scene, "id": id, "ref": ref, "target_sha256": item.rec.Package.SHA256, "input": data}
		for i, k := range []string{"x", "y", "scale"} {
			n, err := numberField(coords[i], -1e6, 1e6)
			if err != nil || i == 2 && n <= 0 {
				return contract.Error("invalid_input", k, coords[i].Peek())
			}
			cmd[k] = n
		}
		if b != nil {
			cmd["type"] = "refresh_package_item"
			cmd["source_digest"] = b.Ref()
		}
		opt := compose.Local()
		if grant.Peek() {
			opt.Playback = compose.IncludePlayback
		} else if remove.Peek() {
			opt.Playback = compose.RemovePlayback
		}
		grant.Set(false)
		remove.Set(false)
		permit.Set(false)
		return d.packagePreview(b == nil, func(ctx context.Context, h store.Snapshot) (*compose.Candidate, error) {
			return compose.Package(ctx, h, cmd, opt, generator)
		})
	}
}
