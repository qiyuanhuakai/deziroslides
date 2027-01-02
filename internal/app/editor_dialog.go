package app

import (
	"errors"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// Dialog content is mounted once, including its input clients and undo
// histories. Repaint dependent rows individually when a control changes.
type draftPlayback struct {
	plan  *store.Plan
	index int
}
type editDialog struct {
	sourceTime  *timeDraftPosition
	fieldDraft  func() (store.TimedChange, error)
	player      *ui.Signal[*draftPlayback]
	previewStop *ui.Signal[string]
	keyCursor   *ui.Signal[keyframeCursor]
	entry       *entryInspector
	previewMS   *int
	*nativeEditor
	desktop.Prefs
	kind, title, ok string
	cancelKey       string
	rev             uint64
	scene, page     string
	request         O
	width           float32
	build           func()
	apply           func() error
	draft           editDraft
	footer          func()
	previewImage    *ui.Signal[*ui.Bitmap]
	cancel          func()
	err, msg        *ui.Signal[string]
	busy            *ui.Signal[bool]
}

func (e *nativeEditor) newDialog(kind string, width float32) *editDialog {
	d := &editDialog{nativeEditor: e, Prefs: e.h.prefs, kind: kind, title: e.h.prefs.T(kind), width: width, rev: e.cv.Revision, scene: e.cv.Navigator.Scene, page: e.cv.Navigator.Current, ok: e.h.prefs.T("apply"), err: ui.NewSignal(""), msg: ui.NewSignal(""), busy: ui.NewSignal(false)}
	if e.inTime() {
		d.sourceTime = &timeDraftPosition{e.clock.address, e.clock.ms}
	}
	return d
}
func (d *editDialog) show() {
	if last := d.dialog.Peek(); last != nil && last != d && last.cancel != nil {
		last.cancel()
	}
	d.previewImage = ui.NewSignal[*ui.Bitmap](nil)
	switch d.kind {
	case "compositeEditor", "dynamicsEditor", "ruleEditor", "shapeTrack", "termEditor", "algorithmCompareEdit", "algorithmEditor", "diagramEditor", "timeImpact", "timeInstanceField", "seqValues", "seqMoveStep", "seqTiming", "seqOffsetKeys", "seqSpreadKeys", "seqStagger", "seqScale", "seqDuration", "seqRetarget", "seqReanchor", "seqJoin", "seqKeyValue", "seqReviewKey", "spaceMotion", "motionEditor", "motionAdvanced", "motionTransition", "changeTransition", "motionArrange", "motionStyle", "motionLibrary", "timeEditor":
		d.player = ui.NewSignal[*draftPlayback](nil)
		d.width = 1040
	}
	d.dialog.Set(d)
	d.dialogOpen.Set(true)
}
func (d *editDialog) active() bool { return d.dialog.Peek() == d && d.dialogOpen.Peek() }
func (d *editDialog) dismiss() {
	if d.active() {
		d.dialogOpen.Set(false)
	}
}
func (d *editDialog) report(err error) {
	if err != nil {
		d.err.Set(d.h.fileError(err))
	} else {
		d.err.Set("")
	}
}
func (d *editDialog) submit() {
	if d.apply == nil || d.busy.Peek() {
		return
	}
	if err := d.apply(); err != nil {
		d.report(err)
		return
	}
	if !d.busy.Peek() {
		d.dismiss()
	}
}
func (d *editDialog) async(fn func() error, done func()) {
	if d.busy.Peek() {
		return
	}
	d.busy.Set(true)
	d.err.Set("")
	ctx := d.ctx
	go func() {
		err := fn()
		ctx.Post(func() {
			if !d.active() {
				return
			}
			d.busy.Set(false)
			if err != nil {
				d.report(err)
				return
			}
			if done != nil {
				done()
			}
		})
	}()
}
func (d *editDialog) hint(value string) {
	if value != "" {
		ui.Text(value).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(13))
	}
}
func (d *editDialog) header(key string) {
	ui.Text(d.T(key)).Style(s.FontSize(14), s.FontWeight(s.Bold))
}
func (d *editDialog) field(key, value string) *ui.Signal[string] {
	signal := ui.NewSignal(value)
	d.header(key)
	d.Field(d.T(key), signal).Style(s.Width(s.Fill))
	return signal
}
func (d *editDialog) area(key, value string, height float32, code bool) *ui.Signal[string] {
	v := ui.NewSignal(value)
	if key != "" {
		d.header(key)
	}
	d.Area(d.T(key), v, false, code).Style(s.Width(s.Fill), s.Height(s.Length(height)), s.NoShrink(true), s.FontSize(13))
	return v
}
func (d *editDialog) choices(ids ...string) []desktop.Choice {
	var list []desktop.Choice
	for _, id := range ids {
		list = append(list, desktop.Choice{ID: id, Label: d.T(id)})
	}
	return list
}
func (d *editDialog) pick(label, value string, options []desktop.Choice) *ui.Signal[string] {
	v := ui.NewSignal(value)
	if label != "" {
		d.header(label)
	}
	d.Select(d.T(label), value, options, v.Set).Style(s.Width(s.Fill))
	return v
}
func (d *editDialog) flag(key string, value bool) *ui.Signal[bool] {
	v := ui.NewSignal(value)
	d.Toggle(d.T(key), value, v.Set)
	return v
}
func (d *editDialog) act(k string, v any) error {
	if d.h.doc.Read().Revision != d.rev || d.scene != d.h.sceneID {
		return errors.New("CONFLICT")
	}
	raw, ok := v.(string)
	if !ok {
		raw = jsonText(v)
	}
	return d.h.act(k, raw)
}
func (d *editDialog) commands(commands []any, params O) error {
	if params == nil {
		params = O{}
	}
	params["revision"] = d.rev
	params["scene"] = d.scene
	params["commands"] = commands
	return d.act("page.commands", params)
}
func (d *editDialog) commit(cmd O) error { return d.commands([]any{cmd}, nil) }
func (e *nativeEditor) dialogs() {
	p := e.h.prefs
	ui.Watch(e.dialogOpen.Get, func(open, prev bool) {
		if !open && prev {
			d := e.dialog.Peek()
			if d != nil && d.cancel != nil {
				d.cancel()
			}
			if e.dialog.Peek() == d {
				e.dialog.Set(nil)
			}
		}
	})
	p.Dialog(e.dialogOpen, func(panel ui.Element) {
		panel.Style(s.Padding(20), s.Gap(14), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.MinWidth(260), s.Align(s.Stretch))
		ui.Dynamic(func() {
			d := e.dialog.Get()
			if d == nil {
				return
			}
			panel.Style(s.Width(s.Length(d.width)))
			ui.Row().Style(centeredRow).Children(func() {
				ui.Text(d.title).Style(fillRest, s.FontSize(19), s.SingleLine(true), s.FontWeight(s.Bold)).Tooltip(d.title)
				d.Icon("closeWindow", d.T("close"), false, false, d.dismiss)
			})
			ui.Divider()
			ui.Dynamic(func() {
				if im := d.previewImage.Get(); im != nil {
					showBitmap(im, min(214, ui.Current().Size().Get().Height*.24))
				}
			})
			if d.player == nil {
				ui.Column().Style(s.MinHeight(0), s.Padding(0, 6, 0, 0), s.Overflow(s.Scroll), s.Gap(9), s.Align(s.Stretch)).Children(func() {
					if d.build != nil {
						d.build()
					}
				})
			} else {
				ui.Row().Style(s.MinHeight(0), s.Align(s.Stretch), s.Gap(18)).Children(func() {
					ui.Column().Style(s.Width(s.Percent(44)), s.NoShrink(true), s.Gap(9), s.Overflow(s.Scroll)).Children(func() {
						ui.Dynamic(func() {
							state := d.player.Get()
							if state == nil {
								if plan, e := d.h.doc.Read().InspectScene(d.scene); e == nil {
									state = &draftPlayback{plan, d.cv.Index}
								}
							}
							if state != nil {
								index := state.index
								if d.previewStop != nil {
									if key := d.previewStop.Get(); key != "" {
										if current := state.plan.Index(key); current > 0 {
											index = current
										}
									}
								}
								d.planPlayer(state.plan, nil, index)
							}
							if d.entry == nil {
								d.hint(d.T("manualDraftHint"))
							} else {
								d.hint(d.T("entryInspectHint"))
							}
						})
					})
					ui.Column().Style(fillRest, s.Padding(0, 6, 0, 0), s.Overflow(s.Scroll), s.Gap(9), s.Align(s.Stretch)).Children(func() {
						if d.build != nil {
							d.build()
						}
					})
				})
			}
			ui.Dynamic(func() {
				if value := d.err.Get(); value != "" {
					ui.Text(value).Style(s.TextColor(s.RGB(220, 71, 55)), s.FontSize(13), s.MaxHeight(90)).Selectable()
				}
				if info := d.msg.Get(); info != "" {
					d.hint(info)
				}
			})
			ui.Row().Style(centeredRow, s.Justify(s.End)).Children(func() {
				ui.Dynamic(func() {
					busy := d.busy.Get()
					if d.footer != nil {
						d.footer()
						ui.Box().Style(fillRest)
					}
					if d.draft != nil || d.fieldDraft != nil && !d.cv.ReadOnly {
						if d.player != nil && d.player.Get() != nil {
							d.Button(d.T("hideDraft"), false, false, func() { d.player.Set(nil) })
						}
						if d.previewImage.Get() != nil {
							d.Button(d.T("hideDraft"), false, false, func() { d.previewImage.Set(nil) })
						}
						d.Button(d.T("draftPreview"), false, busy, d.showDraft)
						ui.Box().Style(fillRest)
					}
					if busy {
						ui.Text(d.T("working")).Style(smallLabel)
					}
					label := "close"
					if d.apply != nil {
						label = "cancel"
						if d.cancelKey != "" {
							label = d.cancelKey
						}
					}
					d.Button(d.T(label), false, false, d.dismiss)
					if d.apply != nil {
						d.Button(d.ok, true, busy || d.entry != nil && d.entry.changes.Get() == 0, d.submit)
					}
				})
			})
		})
	})
}
func (e *nativeEditor) rename(id, title string, section bool) {
	key, cmd := "rename", "page.edit"
	if section {
		key, cmd = "sectionRename", "page.sectionEdit"
	}
	d := e.newDialog(key, 410)
	value := ui.NewSignal(title)
	d.build = func() { d.Field(d.title, value).OnSubmit(d.submit).AutoFocus() }
	d.apply = func() error {
		name := strings.TrimSpace(value.Peek())
		if name == "" {
			return errors.New(d.T("invalid"))
		}
		return d.act(cmd, O{"ids": []string{id}, "patch": O{"title": name}})
	}
	d.show()
}
func (e *nativeEditor) guideOptions() {
	d := e.newDialog("editGuide", 505)
	p := e.h.prefs
	var types [8]*ui.Signal[bool]
	var grid *ui.Signal[bool]
	var reach, step, margin *inputValue
	var show, snap, clear *ui.Signal[bool]
	d.build = func() {
		show = d.flag("useGuides", e.rulers.Peek())
		snap = d.flag("showSnap", e.snap.Peek())
		d.hint(d.T("snapAltHelp"))
		for i := 0; i < len(types); i += 2 {
			d.pair(func() { types[i] = d.flag(snapLabels[i], p.SnapOff&(1<<i) == 0) }, func() { types[i+1] = d.flag(snapLabels[i+1], p.SnapOff&(1<<(i+1)) == 0) })
		}
		d.pair(func() { reach = d.num("snapReach", float64(orInt(p.SnapReach, 5))) }, func() { margin = d.num("snapMargin", float64(orInt(p.Margin, 32))) })
		d.pair(func() { grid = d.flag("snapGrid", p.SnapGrid) }, func() { step = d.num("snapPitch", float64(orInt(p.GridStep, 16))) })
		clear = d.flag("removeGuides", false)
		d.hint(d.T("rulerHint"))
	}
	d.apply = func() error {
		r, err := d.integer(reach, 1, 20)
		if err != nil {
			return err
		}
		g, err := d.integer(step, 1, 512)
		if err != nil {
			return err
		}
		m, err := d.integer(margin, 1, 4096)
		if err != nil {
			return err
		}
		pref := &e.h.prefs
		pref.SnapOff = 0
		for i, v := range types {
			if !v.Peek() {
				pref.SnapOff |= 1 << i
			}
		}
		pref.SnapGrid, pref.GridStep, pref.Margin, pref.SnapReach = grid.Peek(), g, m, r
		pref.NoSnap, pref.Rulers = !snap.Peek(), show.Peek()
		if e.h.win != nil {
			if err := e.h.writePrefs(); err != nil {
				e.h.prefs = p
				return err
			}
		}
		e.rulers.Set(show.Peek())
		e.snap.Set(snap.Peek())
		if clear.Peek() {
			delete(e.guides, d.scene)
		}
		e.repaint()
		return nil
	}
	d.show()
}
func (e *nativeEditor) openAuthor(req O) error {
	kind := store.Str(req["kind"])
	switch kind {
	case "editGuide":
		e.guideOptions()
		return nil
	case "pagePreview":
		e.do("reading", "")
		return nil
	}
	d := e.newDialog(kind, 685)
	d.request = req
	if sourceKind(kind) {
		return d.beginSource()
	}
	if !d.configure() {
		return fmt.Errorf("%s · %s", d.T("invalid"), kind)
	}
	d.show()
	return nil
}
func (d *editDialog) configure() bool {
	switch d.kind {
	case "motionEditor", "motionAdvanced", "motionArrange":
		d.motionEditor()
		return true
	case "motionTransition", "changeTransition":
		d.transitionEditor()
		return true
	case "componentShelf":
		d.packageShelf()
		return true
	case "generatedItem":
		d.generatedItem()
		return true
	case "motionLibrary":
		d.motionLibrary()
		return true
	case "timeEditor":
		d.opTimeline()
		return true
	case "motionStyle":
		d.motionStyle()
		return true
	case "spaceMap":
		d.spaceMap()
		return true
	case "spacePlanes", "spaceLayers":
		d.spaceContainers()
		return true
	case "spaceStyle":
		d.spaceStyle()
		return true
	case "spaceTags":
		d.spaceTags()
		return true
	case "spaceMotion":
		d.spaceMotion()
		return true
	case "semanticLinks":
		d.linkSets()
		return true
	case "compareEditor":
		d.comparison()
		return true
	case "simulateEvents":
		d.simulation()
		return true
	case "eventsEditor":
		d.eventForm()
		return true
	case "subsceneLibrary":
		d.subscenes()
		return true
	case "dataBindings":
		d.bindingsForm()
		return true
	case "briefEditor":
		d.briefForm()
		return true
	case "beatEditor":
		d.beatForm()
		return true
	case "compositeEditor":
		d.compositeForm()
		return true
	case "dynamicsEditor":
		d.dynamicsForm()
		return true
	case "ruleEditor":
		d.build = d.generatorForm
		return true
	case "scienceExamples":
		d.build = func() { d.transaction(d.exampleForm("sine", store.Lessons)) }
		return true
	case "componentEditor":
		d.componentsForm()
		return true
	case "controlEditor":
		d.controlsForm()
		return true
	case "relationEditor":
		d.relations()
		return true
	case "semanticObject":
		d.entityForm()
		return true
	case "guardEditor":
		d.guardForm()
		return true
	case "review", "proposalEditor":
		d.proposals()
		return true
	case "visualEditor", "layoutProblems":
		d.visualForm()
		return true
	case "fontsAndAssets":
		d.resourceForm()
		return true
	case "unlink", "pasteLinks":
		d.linkDecisions()
		return true
	case "citation", "reference", "autoAgenda", "bibliography":
		d.referencesForm()
		return true
	case "recordings":
		d.recordingsForm()
		return true
	case "timings":
		d.timingForm()
		return true
	case "file":
		d.filePanel()
		return true
	case "deliver":
		d.delivery()
		return true
	case "pageSize":
		d.pageSize()
		return true
	case "themeEditor":
		d.themeForm()
		return true
	case "dateTime":
		d.timeForm()
		return true
	case "masters":
		d.masterForm()
		return true
	case "savedLayout":
		d.saveLayout()
		return true
	case "batchLayout":
		d.batchLayout()
		return true
	case "editRoutes":
		d.editRoutes()
		return true
	case "styleOrigin":
		d.styleOrigin()
		return true
	case "frameOrder":
		d.frameOrder()
		return true
	case "alignObjects":
		d.align()
		return true
	case "layoutBox":
		d.container()
		return true
	case "image", "svg", "figure", "table", "chart":
		d.insert()
		return true
	}
	return false
}
