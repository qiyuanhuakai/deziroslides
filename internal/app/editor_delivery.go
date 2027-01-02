package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/authorinput"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type deliveryFields func() (exporter.Options, error)

func (d *editDialog) delivery() {
	d.width = 750
	d.title = d.T("export")
	d.ok = d.T("saveAs")
	seed := cmp.Or(store.Str(d.extra()["format"]), "html")
	result := ui.NewSignal("")
	notice := ui.NewSignal("")
	exported := ui.NewSignal(false)
	var current *inputValue
	var fields deliveryFields
	var extra *inputValue
	start := func(choose bool) error {
		if d.busy.Peek() {
			return nil
		}
		kind := current.Peek()
		opts, err := fields()
		if err != nil {
			return err
		}
		opts.Language = d.Language
		if kind == "html" {
			opts.PlayerTheme, opts.PlayerDark = d.ThemeKey(), d.Dark
		}
		// Optional expert fields share the CLI schema. Refuse unknown options
		// rather than ignoring the user's intended range or privacy setting.
		if raw := strings.TrimSpace(extra.Peek()); raw != "" && raw != "{}" {
			dec := json.NewDecoder(strings.NewReader(raw))
			dec.DisallowUnknownFields()
			if !json.Valid([]byte(raw)) || !strings.HasPrefix(raw, "{") {
				return errors.New(d.T("invalid"))
			}
			if err := dec.Decode(&opts); err != nil {
				return err
			}
		}
		payload := jsonText(opts)
		d.msg.Set("")
		result.Set("")
		notice.Set("")
		exported.Set(false)
		var report O
		d.async(func() error {
			var e error
			report, e = d.api.Delivery(d.rev, kind, payload, choose)
			return e
		}, func() {
			d.msg.Set("")
			if report == nil {
				return
			}
			exported.Set(choose)
			if choose {
				d.msg.Set(d.T("exported"))
			} else {
				summary := fmt.Sprintf(d.T("outputPlan"), store.Num(report["pages"], 0), store.Num(report["width"], 0), store.Num(report["height"], 0))
				if warnings := normalizeData[[]O](report["warnings"]); len(warnings) > 0 {
					summary += "    " + fmt.Sprintf(d.T("outputWarnings"), len(warnings))
				}
				d.msg.Set(summary)
				notice.Set(d.deliveryDisclosure(report))
			}
			result.Set(indentJSON(report))
		})
		if choose {
			d.progress(d.api.DeliveryProgress)
		}
		return nil
	}
	d.build = func() {
		d.sourceWarnings()
		options := []desktop.Choice{}
		for _, k := range []string{"html", "pdf", "png", "pptx", "mp4", "sequence"} {
			label := strings.ToUpper(k)
			if k == "sequence" {
				label = d.T("movieSequence")
			}
			options = append(options, desktop.Choice{ID: k, Label: label})
		}
		current = d.pick("deliveryFormat", seed, options)
		watchChange(current.Get, func(_, _ string) {
			result.Set("")
			notice.Set("")
			exported.Set(false)
			d.msg.Set("")
			d.err.Set("")
		})
		ui.Dynamic(func() {
			kind := current.Get()
			switch kind {
			case "mp4", "sequence":
				fields = d.videoOptions(kind)
			default:
				fields = d.stillOptions(kind)
			}
			extra = d.area("additionalOptions", "", 73, true)
		})
		ui.Dynamic(func() {
			if report := result.Get(); report != "" {
				d.header("exportResult")
				d.hint(notice.Get())
				d.Area(d.T("exportResult"), ui.NewSignal(report), true, true).Style(s.Width(s.Fill), s.Height(190), s.NoShrink(true))
			}
		})
	}
	d.footer = func() {
		active := d.busy.Get()
		d.Button(d.T("outputPreflight"), false, active, func() { d.report(start(false)) })
		if exported.Get() {
			d.Button(d.T("revealDelivery"), false, false, d.api.RevealDelivery)
		}
	}
	d.cancel = func() {
		if d.busy.Peek() {
			d.api.CancelDelivery()
		}
	}
	d.apply = func() error { return start(true) }
}

// Aggregate the preflight in the dialog instead of prompting per page.
// Keep the underlying report available for programs and detailed inspection.
func (d *editDialog) deliveryDisclosure(report O) string {
	scope := store.Obj(report["scope"])
	if len(scope) == 0 {
		return ""
	}
	var lines []string
	for _, key := range []string{"limitedPages", "hiddenPages"} {
		numbers := normalizeData[[]int](scope[key])
		if len(numbers) == 0 {
			continue
		}
		list := make([]string, 0, min(len(numbers), 9))
		for _, n := range numbers[:min(len(numbers), 8)] {
			list = append(list, strconv.Itoa(n))
		}
		if len(numbers) > 8 {
			list = append(list, "…")
		}
		lines = append(lines, fmt.Sprintf(d.T("delivery."+key), strings.Join(list, ", ")))
	}
	if scope["notes"] == true {
		lines = append(lines, d.T("deliveryNotes"))
	}
	tables, controls, aux := int(store.Num(scope["embeddedDataTables"], 0)), int(store.Num(scope["liveControls"], 0)), int(store.Num(scope["linkedScenes"], 0))
	if tables+controls+aux > 0 {
		lines = append(lines, fmt.Sprintf(d.T("delivery.exposure"), tables, controls, aux))
	}
	return strings.Join(lines, "\n")
}

func (d *editDialog) progress(status func() O) {
	var next func()
	next = func() {
		if !d.active() || !d.busy.Peek() {
			return
		}
		info := status()
		if info["active"] == true {
			message := d.T(store.Str(info["phase"]))
			if store.Num(info["total"], 0) > 0 {
				message += fmt.Sprintf("   %v / %v", info["done"], info["total"])
			}
			d.msg.Set(message)
		}
		d.ctx.After(180*time.Millisecond, next)
	}
	next()
}
func (d *editDialog) routeSelect(initial string) *inputValue {
	return d.listSelect("exportRoute", initial, store.List(d.deck()["routes"]), "defaultRoute")
}
func (d *editDialog) stillOptions(kind string) deliveryFields {
	var route, pages *inputValue
	d.pair(func() { route = d.routeSelect(d.h.routeID) }, func() { pages = d.field("deliveryPages", "") })
	hidden := d.flag("exportHidden", false)
	ui.Dynamic(func() {
		if hidden.Get() {
			d.hint(d.T("delivery.hidden"))
		}
	})
	if kind == "html" {
		folder := d.flag("deliveryFolder", false)
		reading := d.flag("deliveryReading", false)
		standard := ui.NewSignal(false)
		for _, scene := range store.List(d.deck()["scenes"]) {
			if len(store.List(store.Obj(scene)["x-playback"])) != 0 {
				standard = d.flag("deliveryStandard", false)
				d.hint(d.T("deliveryPlayback"))
				break
			}
		}
		notes := d.flag("exportNotes", false)
		ui.Dynamic(func() {
			d.hint(d.T("delivery.htmlScope"))
			if notes.Get() {
				d.hint(d.T("deliveryNotes"))
			} else {
				d.hint(d.T("deliveryPublic"))
			}
			if folder.Get() {
				d.hint(d.T("deliveryOffline"))
			}
		})
		verify := d.flag("deliveryVerify", false)
		return func() (exporter.Options, error) {
			return exporter.Options{Route: route.Peek(), Pages: pages.Peek(), IncludeHidden: hidden.Peek(), Folder: folder.Peek(), Reading: reading.Peek(), Standard: standard.Peek(), Notes: notes.Peek(), Verify: verify.Peek()}, nil
		}
	}
	supplements := d.flag("deliverySupplements", false)
	ui.Dynamic(func() {
		if supplements.Get() {
			d.hint(d.T("delivery.supplements"))
		}
	})
	d.hint(d.T("delivery.staticScope"))
	var stops, custom, scale *inputValue
	d.pair(func() {
		stops = d.selectEnum("stateChoice", "auto", "auto=defaultChoice final=finalState base=baseState all=allStates custom=deliveryCustom")
	}, func() { custom = d.field("deliveryCustom", "") })
	if kind == "pdf" {
		d.hint(d.T("deliveryPDF"))
	} else {
		scale = d.num("scale", 1)
	}
	var position, view, mode, ids, stage, progress *inputValue
	if kind == "png" {
		d.pair(func() { position = d.field("deliveryAt", "") }, func() { view = d.field("deliveryView", "") })
		for _, row := range store.List(d.deck()["scenes"]) {
			if len(store.List(store.Obj(row)["views"])) == 0 {
				continue
			}
			d.pair(func() { stage = d.field("phase", "") }, func() { progress = d.field("phaseProgress", "") })
			d.pair(func() {
				mode = d.selectEnum("compareEditor", "", "=defaultChoice single=compare_single pair=compare_pair four=compare_four overview=compare_overview focus=compare_focus summary=compare_summary row=compare_row")
			}, func() { ids = d.field("viewIds", "") })
			break
		}
	}
	var pptx, views, text, morph, play, clips, native, raster *inputValue
	var video, detail, notes *ui.Signal[bool]
	if kind == "pptx" {
		d.hint(d.T("officeConversion"))
		pptx = d.selectEnum("pptxMode", "editable", "editable=pptxMode_editable motion=pptxMode_motion image=pptxMode_image")
		var hasViews bool
		for _, scene := range store.List(d.deck()["scenes"]) {
			if len(store.List(store.Obj(scene)["views"])) > 0 {
				hasViews = true
				break
			}
		}
		views = ui.NewSignal("layout")
		ui.Dynamic(func() {
			if !hasViews || pptx.Get() == "image" {
				return
			}
			d.header("pptxViews")
			d.Select(d.T("pptxViews"), views.Peek(), []desktop.Choice{
				{ID: "layout", Label: d.T("pptxViewsLayout")}, {ID: "sequential", Label: d.T("pptxViewsSequential")},
			}, views.Set).Style(s.Width(s.Fill))
			ui.Dynamic(func() {
				if views.Get() == "sequential" {
					d.hint(d.T("pptxViewsHint"))
				} else {
					d.hint(d.T("pptxLayoutHint"))
				}
			})
		})
		text = ui.NewSignal("editable")
		morph = ui.NewSignal("auto")
		ui.Dynamic(func() {
			if pptx.Get() == "image" {
				return
			}
			d.pair(func() {
				text = d.selectEnum("pptxText", text.Peek(), "editable=officeTextEditable layout=officeTextLayout")
			}, func() {
				ui.Dynamic(func() {
					if pptx.Get() == "motion" || views.Get() == "sequential" {
						morph = d.selectEnum("pptxMorph", morph.Peek(), "auto=defaultChoice off=offChoice")
					}
				})
			})
		})
		notes = d.flag("exportNotes", false)
		ui.Dynamic(func() {
			if notes.Get() {
				d.hint(d.T("deliveryNotes"))
			}
		})
		ui.Dynamic(func() {
			if pptx.Get() != "editable" || views.Get() == "sequential" {
				return
			}
			video = d.flag("officeClips", false)
			ui.Dynamic(func() {
				if !video.Get() {
					return
				}
				d.pair(func() { clips = d.field("officeWhichClips", "") }, func() { play = d.selectEnum("pptxPlay", "click", "click=clickToPlay auto=autoPlayClip") })
			})
		})
		ui.Dynamic(func() {
			if pptx.Get() == "image" {
				return
			}
			native = d.field("officeNative", "")
			raster = d.field("officeRaster", "")
			detail = d.flag("officeDetail", true)
		})
	}
	return func() (exporter.Options, error) {
		opt := exporter.Options{Route: route.Peek(), Pages: pages.Peek(), IncludeHidden: hidden.Peek(), Supplements: supplements.Peek()}
		switch stops.Peek() {
		case "auto":
		case "custom":
			opt.States = strings.TrimSpace(custom.Peek())
			if opt.States == "" {
				return opt, errors.New(d.T("INVALID_STATES"))
			}
		default:
			opt.States = stops.Peek()
		}
		if scale != nil {
			v, err := numberField(scale, .01, 16)
			if err != nil {
				return opt, err
			}
			opt.Scale = v
		}
		if kind == "png" {
			if position.Peek() != "" {
				v, err := numberField(position, 0, 1e9)
				if err != nil {
					return opt, err
				}
				opt.Position = &v
			}
			opt.NamedView = view.Peek()
			if mode != nil {
				opt.Mode = mode.Peek()
				opt.ViewIDs = stringsOf(ids.Peek())
				opt.Stage = stage.Peek()
				if progress.Peek() != "" {
					v, err := numberField(progress, 0, 1)
					if err != nil {
						return opt, err
					}
					opt.Progress = &v
				}
			}
		}
		if pptx != nil {
			opt.PPTXMode = pptx.Peek()
			if opt.PPTXMode != "image" {
				opt.PPTXViews = views.Peek()
				opt.PPTXText = text.Peek()
				opt.PPTXNative = stringsOf(native.Peek())
				opt.PPTXRaster = stringsOf(raster.Peek())
				opt.Detailed = detail.Peek()
				if opt.PPTXMode == "motion" || opt.PPTXViews == "sequential" {
					opt.PPTXMorph = morph.Peek()
				} else if video != nil && video.Peek() {
					opt.PPTXVideo = true
					opt.PPTXClips = stringsOf(clips.Peek())
					opt.PPTXPlay = play.Peek()
				}
			}
			opt.Notes = notes.Peek()
		}
		return opt, nil
	}
}
func (d *editDialog) videoOptions(kind string) deliveryFields {
	d.hint(d.T("delivery.movieScope"))
	seq := kind == "sequence"
	initial := store.Obj(d.extra()["movie"])
	d.hint(d.T(map[bool]string{true: "movieSequenceHint", false: "movieMp4Hint"}[seq]))
	var resolution, fps *inputValue
	d.pair(func() { resolution = d.selectEnum("movieResolution", "1080p", "720p 1080p 4k") }, func() { fps = d.selectEnum("movieFps", "30", "30 60") })
	quality := ui.NewSignal("")
	if !seq {
		quality = d.selectEnum("movieQuality", "standard", "standard=movieStandard high=movieHigh")
	}
	takes := normalizeData[[]any](store.RecordingSummaries(d.deck()))
	menu := "animation=movieTiming_animation fixed=movieTiming_fixed rehearsal=movieTiming_rehearsal"
	if len(takes) > 0 {
		menu += " recording=movieTiming_recording"
	}
	timing := d.selectEnum("movieTiming", cmp.Or(store.Str(initial["timing"]), "animation"), menu)
	var fields deliveryFields
	ui.Dynamic(func() {
		mode := timing.Get()
		if mode == "recording" {
			rec := d.listSelect("movieTake", store.Str(initial["recording_id"]), takes, "")
			visits := d.field("movieVisits", store.Str(initial["visits"]))
			ink := d.flag("movieInk", initial["annotations"] == true)
			laser := d.flag("movieLaser", initial["laser"] == true)
			narration := ui.NewSignal(false)
			if !seq {
				narration = d.flag("movieNarration", initial["narration"] == true)
			}
			fields = func() (exporter.Options, error) {
				return exporter.Options{RecordingID: rec.Peek(), Visits: visits.Peek(), Ink: ink.Peek(), Laser: laser.Peek(), Narration: narration.Peek()}, nil
			}
		} else {
			route := d.routeSelect(d.h.routeID)
			pages := d.field("deliveryPages", "")
			var from, to, hold *inputValue
			d.pair(func() { from = d.field("movieFrom", "") }, func() { to = d.field("movieTo", "") })
			if mode != "animation" {
				hold = d.num("holdMs", 2000)
			}
			fields = func() (exporter.Options, error) {
				opt := exporter.Options{Route: route.Peek(), Pages: pages.Peek(), From: from.Peek(), To: to.Peek()}
				if hold != nil {
					v, e := numberField(hold, 0, 86400000)
					if e != nil {
						return opt, e
					}
					opt.HoldMS = &v
				}
				return opt, nil
			}
		}
	})
	background := d.field("solidColor", "")
	alpha := ui.NewSignal(false)
	if seq {
		alpha = d.flag("movieAlpha", false)
	}
	return func() (exporter.Options, error) {
		opt, err := fields()
		opt.Timing = timing.Peek()
		opt.Resolution = resolution.Peek()
		opt.FPS, _ = strconv.Atoi(fps.Peek())
		opt.Quality = quality.Peek()
		opt.Sequence = seq
		opt.Transparent = alpha.Peek()
		if !opt.Transparent {
			opt.Background = background.Peek()
		}
		return opt, err
	}
}

// Keep dataset comparison off the UI thread and independent of the
// export transaction. Never run deferred authoring work in this view.
func (d *editDialog) sourceWarnings() {
	plan := d.h.doc.Read().Plan
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	lines := ui.NewSignal("")
	post := ui.Current()
	go func() {
		warnings := authorinput.Warnings(ctx, plan)
		if len(warnings) == 0 || ctx.Err() != nil {
			return
		}
		post.Post(func() {
			if ctx.Err() != nil || !d.active() {
				return
			}
			items := []string{}
			for _, w := range warnings[:min(len(warnings), 3)] {
				items = append(items, fmt.Sprintf(d.T("pkgDeliverPrior"), w.IDs[0], w.IDs[1], w.IDs[2][:min(12, len(w.IDs[2]))]))
			}
			if len(warnings) > len(items) {
				items = append(items, fmt.Sprintf(d.T("outputWarnings"), len(warnings)))
			}
			lines.Set(strings.Join(items, "\n"))
		})
	}()
	ui.Dynamic(func() { d.hint(lines.Get()) })
}
