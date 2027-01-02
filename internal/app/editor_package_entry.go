package app

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type shelfItem struct {
	control string
	desc    core.Descriptor
	rec     pkgmanager.Record
	guide   string
	sample  O
	preview []byte
	project *store.Project
	player  *store.Plan
}

func fileExport(kind string) bool { return kind == "scene" || kind == "template" || kind == "example" }

func readShelfItem(ctx context.Context, m pkgmanager.Manager, rec pkgmanager.Record, id, lang string, binding *compose.Binding) (*shelfItem, error) {
	var session *pkgmanager.Session
	var err error
	if binding != nil && len(binding.Packages) == 1 && binding.Packages[0].Origin.Package == rec.Package {
		session, err = m.OpenLocked(ctx, binding.Packages[0].Origin, dzsp.DataOnly())
	} else {
		session, err = m.Open(ctx, packageVersion(rec.Package), nil, dzsp.DataOnly())
	}
	if err != nil {
		return nil, err
	}
	defer session.Close()
	if session.Record.Package != rec.Package {
		return nil, contract.Error("source_changed", rec.Package.ID, "package changed since selection")
	}
	p := session.Package
	desc, err := p.Describe(id)
	if err != nil {
		return nil, err
	}
	desc.Dependencies = slices.Clone(session.Options.Locked)
	out := &shelfItem{desc: desc, rec: session.Record}
	mf, err := p.Manifest()
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(mf.Exports, func(x dzsp.Export) bool { return x.ID == id })
	if i < 0 {
		return nil, contract.Error("missing_export", id, "missing selected export")
	}
	meta := mf.Exports[i]
	if meta.Playback != "" {
		files, err := pkgmanager.ReviewControl(p, mf, meta.Playback)
		if err != nil {
			return nil, err
		}
		var spec bytes.Buffer
		if err = json.Indent(&spec, files.Definition, "", "  "); err != nil {
			return nil, err
		}
		out.control = files.Handler + "\n\n" + files.Source + "\n\n" + spec.String() + "\n\n" + files.License
	}
	if meta.Guide != "" {
		data, err := p.Read(meta.Guide)
		if err != nil {
			return nil, err
		}
		if len(data) <= 128<<10 {
			out.guide = string(data)
		}
	}
	if !fileExport(desc.Kind) {
		if meta.Preview != "" {
			data, err := p.Read(meta.Preview)
			if err != nil {
				return nil, err
			}
			if len(data) <= 4<<20 {
				if info, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && info.Width > 0 && info.Height > 0 && info.Width <= 2048 && info.Height <= 2048 {
					out.preview = data
				}
			}
		}
		out.sample, err = p.Sample(id)
		if err != nil {
			return nil, err
		}
		return out, ctx.Err()
	}
	if meta.Kind == "example" && strings.HasSuffix(meta.Path, ".json") {
		data, err := p.Localized(id, lang)
		if err != nil {
			return nil, err
		}
		out.project, err = store.ExampleProject(data.Locales[lang], data.Format)
		if err != nil {
			return nil, err
		}
	} else {
		blob, err := p.Read(meta.Path)
		if err != nil {
			return nil, err
		}
		kind := map[string]string{"example": dzs.Presentation, "template": dzs.Template, "scene": dzs.Scene}[meta.Kind]
		out.project, err = store.EmbeddedProject(blob, kind)
		if err != nil {
			return nil, err
		}
	}
	out.player, err = out.project.Playback(false)
	if err != nil {
		return nil, err
	}
	return out, ctx.Err()
}

func (d *editDialog) viewPackage(rec pkgmanager.Record, id string, binding *compose.Binding) {
	ctx := d.packageContext()
	var item *shelfItem
	lang := d.Language
	m := pkgmanager.User()
	d.async(func() error {
		var err error
		item, err = readShelfItem(ctx, m, rec, id, lang, binding)
		return err
	}, func() {
		if item.project != nil {
			d.viewProject(item)
			return
		}
		v := d.newDialog("pkgAccess", 815)
		v.instanceParameters(item, binding)
		v.show()
	})
}

func (d *editDialog) viewProject(item *shelfItem) {
	v := d.newDialog("pkgPreviewFile", 840)
	name := packageName(v.Language, item.desc.Name, item.desc.ID)
	v.title = name
	v.build = func() {
		ui.Text(packageVersion(item.rec.Package)).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		v.planPlayer(item.player, nil, min(1, len(item.player.Steps)))
		v.hint(item.desc.Description)
		if item.desc.Kind != "scene" {
			v.hint(v.T("pkgOpenProjectHint"))
		}
		v.packageGuide(item.guide)
	}

	insert := func() error {
		if _, err := v.editorHead(); err != nil {
			return err
		}
		project := item.project
		if project.Origin.Kind() != dzs.Scene {
			if project.Book == nil || len(project.Book.Pages) != 1 {
				return contract.Error("invalid_package", item.desc.ID, "expected a single slide")
			}
			bundle, err := store.Extract(project.Plan, store.Selection{SlideID: store.Str(project.Book.Pages[0].Slide["id"])})
			if err != nil {
				return err
			}
			if err = bundle.Ready(); err != nil {
				return err
			}
			plan, err := store.Compile(bundle.Doc)
			if err != nil {
				return err
			}
			project = &store.Project{Plan: plan, Origin: store.Origin{Container: bundle.File}}
		}
		v.dismiss()
		v.h.panelForFile("insert", item.desc.ID+".dzss", project, O{"kind": dzs.Scene, "embedded": true})
		return nil
	}
	v.footer = func() {
		v.Button(v.T("pkgShelve"), false, false, func() { v.shelf("pkgBrowse", "") })
		if item.desc.Kind != "scene" && item.project.Book != nil && len(item.project.Book.Pages) == 1 {
			v.Button(v.T("pkgOpenScene"), false, v.cv.ReadOnly, func() { v.report(insert()) })
		}
	}
	if item.desc.Kind == "scene" {
		v.ok = v.T("pkgOpenScene")
		v.apply = insert
	} else {
		v.ok = v.T("pkgOpenProject")
		v.apply = func() error { v.h.openEditor(item.project, false); return nil }
	}
	v.show()
}
func (d *editDialog) packageGuide(guide string) {
	if guide == "" {
		return
	}
	expanded := ui.NewSignal(false)
	d.Toggle(d.T("pkgGuide"), false, expanded.Set)
	ui.Dynamic(func() {
		if expanded.Get() {
			d.Area(d.T("pkgGuide"), ui.NewSignal(guide), true, false).Style(s.Height(128), s.Width(s.Fill))
		}
	})
}
