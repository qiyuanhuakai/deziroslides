package app

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func jsonText(v any) string { b, _ := json.Marshal(v); return string(b) }
func selectedIDs(ids []string, id string, toggle bool) []string {
	if id == "" {
		if toggle {
			return ids
		}
		return nil
	}
	i := slices.Index(ids, id)
	if toggle {
		if i >= 0 {
			return slices.Delete(slices.Clone(ids), i, i+1)
		}
		return append(slices.Clone(ids), id)
	}
	if i >= 0 {
		return ids
	}
	return []string{id}
}

type editorZoom struct{ x, y, scale float32 }
type pagePick struct {
	anchor   string
	ids      []string
	sections bool
}
type guideSet struct {
	x, y []float32
}
type nativeEditor struct {
	clock                                editClock
	returnTo                             *ui.Signal[*replayReturn]
	gpu                                  graphicsDisplay
	seq                                  *motionTimeline
	film                                 *canvasFilm
	sourceBar                            *ui.Signal[*sourceStrip]
	sourceRecent, typstRecent            []string
	sourceDocked                         bool
	sheet                                *ui.Signal[*dataDock]
	part                                 *canvasPart
	gridGrant                            [3]string
	chartFocus                           chartSelection
	partDrag                             *partGesture
	crop                                 *cropSession
	brush                                *brushSession
	placing, shapeKind                   string
	context                              *canvasTools
	lastSearch                           store.SearchQuery
	carets                               map[[2]string]int
	perf                                 *perfTrace
	scaleDPI                             float32
	viewStamp                            uint64
	viewRecords                          map[uint64]editorPosition
	restoring                            *editorPosition
	keyMove                              *editGesture
	group                                *ui.Signal[string]
	h                                    *host
	api                                  *editorServices
	ctx                                  *ui.Context
	plane                                ui.Element
	cv                                   *CanvasView
	state                                *ui.Signal[*CanvasView]
	renderer                             *stage.Renderer
	eval                                 *stage.Evaluator
	frame                                *stage.Delta
	problem                              string
	hint                                 *ui.Signal[string]
	clearHint                            func()
	selection                            []string
	hover                                string
	below                                []string
	keyObject                            string
	panKey                               bool
	cursor                               *ui.Signal[s.CursorShape]
	scroll, lastScroll                   time.Time
	wheel                                float32
	drag                                 *editGesture
	pan                                  editorZoom
	display                              *ui.Signal[editorZoom]
	text                                 *inlineEdit
	inline                               *ui.Signal[*inlineEdit]
	previewing                           *ui.Signal[bool]
	progress                             *ui.Signal[float64]
	stopPreview                          func()
	previewFromBase                      bool
	snapped                              guideSet
	guides                               map[string]guideSet
	rulers, snap                         *ui.Signal[bool]
	saved                                map[string]editorZoom
	pick                                 pagePick
	picked                               *ui.Signal[int]
	sort, collapsed                      *ui.Signal[bool]
	thumbSize                            *ui.Signal[float32]
	thumbWidth                           *ui.Signal[float32]
	thumbs                               thumbnailBank
	pageScroll                           *ui.ScrollState
	sorterScroll                         *ui.ScrollState
	lastRevealed                         [2]string
	treeScroll, linkScroll, reviewScroll *ui.ScrollState
	navFilter                            *ui.Signal[string]
	wholeTree                            *ui.Signal[bool]
	componentScope                       *ui.Signal[string]
	owners                               map[string]*componentOwner
	foldedObjects                        map[string]bool
	linksFrom                            string
	follow                               *followSelection
	linksOrigin                          *navOrigin
	dialog                               *ui.Signal[*editDialog]
	dialogOpen                           *ui.Signal[bool]
	reviews                              *ui.Signal[int]
	sectionField, slot                   string
	lastPanel                            string
	starterHidden                        *ui.Signal[string]
	drafts                               *ui.Signal[int]
	generation                           int
}

func newNativeEditor(h *host) *nativeEditor {
	e := &nativeEditor{sourceBar: ui.NewSignal[*sourceStrip](nil), sheet: ui.NewSignal[*dataDock](nil), context: newCanvasTools(), group: ui.NewSignal(""), h: h, starterHidden: ui.NewSignal(""), drafts: ui.NewSignal(0), api: &editorServices{h}, renderer: stage.NewRenderer(), state: ui.NewSignal[*CanvasView](nil),
		cursor: ui.NewSignal(s.CursorDefault), display: ui.NewSignal(editorZoom{scale: 1}), pan: editorZoom{scale: 1}, saved: map[string]editorZoom{},
		previewing: ui.NewSignal(false), progress: ui.NewSignal(1.), hint: ui.NewSignal(""), inline: ui.NewSignal[*inlineEdit](nil),
		rulers: ui.NewSignal(h.prefs.Rulers), snap: ui.NewSignal(!h.prefs.NoSnap), guides: map[string]guideSet{}, picked: ui.NewSignal(0),
		treeScroll: ui.NewScrollState(), linkScroll: ui.NewScrollState(), reviewScroll: ui.NewScrollState(), navFilter: ui.NewSignal(""), pageScroll: ui.NewScrollState(), sorterScroll: ui.NewScrollState(), sort: ui.NewSignal(false), collapsed: h.shell.FoldLeft, thumbSize: ui.NewSignal(float32(202)), thumbWidth: h.shell.LeftWidth,
		dialog: ui.NewSignal[*editDialog](nil), dialogOpen: ui.NewSignal(false), reviews: ui.NewSignal(0)}
	e.wholeTree = ui.NewSignal(false)
	e.componentScope = ui.NewSignal("")
	e.foldedObjects = map[string]bool{}
	e.clock.changed = ui.NewSignal(uint64(0))
	e.returnTo = ui.NewSignal[*replayReturn](nil)
	e.seq = newMotionTimeline(e)
	h.shell.MotionDock = e.seq.draw
	h.shell.MotionInspector = e.seq.inspector
	h.shell.AnimationPane = e.seq.animationPane
	h.shell.EntryPreview = e.inspectEntry
	h.shell.EntryTargets = e.entryTargets
	h.shell.TimeInspector = e.timeInspector
	h.shell.DrivenField = e.drivenField
	h.shell.PartInspector = e.partInspector
	h.shell.MotionName = func(o O) string { return (&seqLane{raw: o, kind: store.Str(o["kind"])}).visualName(e.seq) }
	h.shell.SelectMotion = func(key string) {
		if !h.shell.MotionOpen() {
			h.shell.ShowMotion()
		}
		t := e.seq
		if t.idx == 0 && t.source != 0 {
			t.seek(1)
		}
		if l := t.lookup["m"+key]; l != nil {
			t.selectLane(l, false, true)
			t.reveal(l)
		}
	}
	h.shell.MotionValues = e.seq.fieldValues
	h.shell.MotionKey = e.seq.fieldKey
	h.shell.BeforeWorkspace = e.seq.finishPose
	h.shell.OnWorkspace = func() {
		if !h.shell.MotionOpen() {
			e.seq.halt()
			e.seq.auto = false
			e.seq.pending = ""
			e.seq.drag = nil
			e.seq.overview = false
			if e.seq.mode == "seqAction" && e.cv != nil && e.seq.idx > 0 {
				e.seq.sampleAt(e.seq.head, nil)
			}
			e.seq.touch()
		} else if e.cv != nil {
			e.seq.sync(false, true)
		}
		e.sort.Set(false)
		if e.ctx != nil {
			if h.shell.FocusMode.Peek() {
				// Wait for menu dismissal and the canvas to return from slide
				// sorter view. In-place text editors keep their own Escape behavior.
				e.ctx.Post(func() {
					if h.shell.FocusMode.Peek() && !e.sort.Peek() && e.text == nil && !e.dialogOpen.Peek() {
						e.plane.Focus()
					}
				})
			}
			e.repaint()
		}
	}
	e.thumbs.init(e)
	e.refresh(h.canvas())
	return e
}
func (h *host) reviewsChanged() {
	if h.editor != nil {
		r := h.editor.reviews
		r.Set(r.Peek() + 1)
	}
}
func (e *nativeEditor) close() {
	if e.dialog != nil {
		if d := e.dialog.Peek(); d != nil && d.cancel != nil {
			d.cancel()
		}
	}
	e.clock.pause()
	e.clock.cancelSeek()
	if e.seq != nil {
		e.seq.halt()
	}
	if e.drag != nil {
		e.drag.stop()
	}
	e.endTrace()
	e.clearTimeMovies()
	e.stopFilm()
	if d := e.editingSource(); d != nil {
		d.stop()
	}
	e.sourceRecent, e.typstRecent = nil, nil
	e.thumbs.close()
	e.renderer.Release()
	resource.Shared.TrimIdle(time.Now())
	if e.stopPreview != nil {
		e.stopPreview()
	}
	if e.clearHint != nil {
		e.clearHint()
	}
	e.generation++
}
func (e *nativeEditor) refresh(v CanvasView) {
	prev := e.cv
	workspace := prev == nil || prev.Navigator.Workspace != v.Navigator.Workspace
	e.capturePosition(workspace)
	changed := workspace || prev.Navigator.Scene != v.Navigator.Scene || prev.Navigator.Current != v.Navigator.Current ||
		!slices.EqualFunc(prev.Navigator.Trail, v.Navigator.Trail, func(a, b SceneCrumb) bool { return a.ID == b.ID })
	// Finishing a paged open replaces the provisional plan without an edit.
	// Its revision stays unchanged, but the page list and evaluator are new.
	reloaded := workspace || prev.Revision != v.Revision || prev.Navigator.Indexing != v.Navigator.Indexing
	update := changed || reloaded || e.eval == nil
	sample := update || prev.Index != v.Index || prev.Ortho != v.Ortho
	if sample {
		e.owners = nil
		e.follow = nil
		e.keyMove = nil
		if changed || (e.group.Peek() != "" && e.h.local(e.h.doc.Visible()).At(v.Index).S.Elements[e.group.Peek()]["type"] != "group") {
			e.group.Set("")
		}
	}
	if changed {
		e.componentScope.Set("")
		if workspace {
			if e.returnTo != nil {
				e.returnTo.Set(nil)
			}
			e.gridGrant = [3]string{}
			e.sourceRecent, e.typstRecent = nil, nil
			e.brush = nil
			e.crop = nil
			if prev != nil {
				e.renderer.Reset()
				resource.Shared.TrimIdle(time.Now())
				requestReclaim()
			}
			clear(e.saved)
			clear(e.carets)
			e.lastSearch = store.SearchQuery{}
			clear(e.guides)
			e.sort.Set(false)
			e.lastRevealed = [2]string{}
			e.navFilter.Set("")
			e.treeScroll.ScrollTo(0, 0)
			e.linkScroll.ScrollTo(0, 0)
			e.reviewScroll.ScrollTo(0, 0)
			e.pageScroll.ScrollTo(0, 0)
			e.sorterScroll.ScrollTo(0, 0)
			e.pick = pagePick{}
		} else {
			e.saved[prev.Navigator.Scene] = e.pan
		}
		e.pan = e.saved[v.Navigator.Scene]
		if e.pan.scale <= 0 {
			e.pan = editorZoom{scale: 1}
		}
		e.display.Set(e.pan)
		e.wheel = 0
		e.placing = ""
		e.crop = nil
		e.hover = ""
	}
	if changed {
		if !slices.Contains(e.pick.ids, v.Navigator.Current) || e.pick.sections {
			e.setPick(pagePick{anchor: v.Navigator.Current, ids: []string{v.Navigator.Current}})
		}
	}
	if d := e.editingSource(); d != nil && !d.writing && (changed || prev.Index != v.Index) {
		d.finish()
	}
	if sample {
		e.clearTimeMovies()
		e.clock.prepare(&v, e.restoring)
		if e.seq != nil {
			e.seq.halt()
		}
	}
	e.cv = &v
	e.selection = slices.Clone(v.Selection)
	if f := e.film; f != nil && (changed || prev.Index != v.Index || len(e.selection) != 1 || e.selection[0] != f.owner || f.clipID() != f.id) {
		e.stopFilm()
	}
	if sample || len(e.selection) != 1 || e.chartFocus.source != nil && e.chartFocus.source.ID != e.selection[0] {
		e.chartFocus = chartSelection{}
	}
	if e.part != nil && (changed || len(e.selection) != 1 || e.selection[0] != e.part.owner) {
		e.clearPart()
	}
	if changed || !slices.Contains(e.selection, e.keyObject) {
		e.keyObject = ""
	}
	if sample {
		e.cancelPreview()
		if e.drag != nil {
			e.drag.stop()
			e.snapped = guideSet{}
			e.cursor.Set(s.CursorDefault)
		}
		e.drag = nil
		e.toolDrag(false)
		if update {
			// Changing the current page alone keeps every rendered thumbnail valid.
			if reloaded {
				e.thumbs.sync(&v)
			}
			if workspace || e.eval == nil || prev.Plan != v.Plan {
				e.renderer.Bind(v.Plan)
				var err error
				e.eval, err = stage.NewCanvasEvaluator(v.Plan)
				if err != nil {
					e.problem = err.Error()
					e.frame = nil
				}
			}
		}
		e.sample(math.Inf(1), nil)
	}
	if e.seq != nil {
		e.seq.sync(changed, sample)
	}
	e.finishPosition()
	if e.sheet != nil {
		if d := e.sheet.Peek(); d != nil && (sample || d.node() == nil) {
			if workspace || changed {
				d.close()
			} else {
				d.refresh()
			}
		}
	}
	e.state.Set(e.cv)
	if e.h.files.panel == nil {
		if d := e.dialog.Peek(); d != nil && d.kind == "file" && d.active() {
			d.dismiss()
		}
	} else if e.lastPanel != e.h.files.panel.token {
		e.lastPanel = e.h.files.panel.token
		e.openAuthor(O{"kind": "file", "file": v.Files})
	}
	e.repaint()
}
func (e *nativeEditor) sample(ms float64, patches map[string]O) {
	if e.eval == nil {
		return
	}
	authorClock := math.IsInf(ms, 1) && e.clock.enabled && (e.cv.Index > 0 || e.clock.branch != nil)
	if authorClock {
		if len(patches) == 0 {
			e.drawMoment(e.clock.ms)
			return
		}
		ms = float64(e.clock.ms)
	}
	opts := O{"handles": true}
	if authorClock {
		e.editOptions(e.cv.Index, opts)
	}
	// Resting on an ordinary slide always exposes its authored objects.
	// Finite samples are a deliberate animation preview.
	if math.IsInf(ms, 1) && len(e.cv.Plan.Steps) > 0 && e.cv.Plan.OrdinarySlide() {
		opts["contentOnly"] = true
	}
	if e.cv.Ortho {
		opts["flat"] = true
	}
	if len(patches) > 0 {
		opts["edit"] = patches
	}
	if e.perf != nil && e.perf.active {
		if !math.IsInf(ms, 1) {
			e.traceAction("perfSampling")
		}
		start := time.Now()
		defer func() { e.perf.evaluation += time.Since(start) }()
	}
	// Large canvases repeatedly project the same objects while the author
	// drags one selection. Acknowledge only the frame we actually display.
	// SampleDelta checks its plan revision and falls back to a full frame
	// after edits, page changes or an intervening preview.
	if len(e.cv.Plan.Base.Order) >= 32 || e.frame != nil && len(e.frame.Nodes) >= 32 {
		next, err := e.eval.SampleDelta(e.cv.Index, ms, opts, e.frame)
		if err != nil {
			e.problem = err.Error()
			return
		}
		e.frame = next
	} else {
		f, err := e.eval.Sample(e.cv.Index, ms, opts)
		if err != nil {
			e.problem = err.Error()
			return
		}
		e.frame = &stage.Delta{Frame: *f}
	}
	e.problem = ""
	e.repaint()
}

func (e *nativeEditor) repaint() { e.plane.Repaint() }
func (e *nativeEditor) notify(label string) {
	if e.clearHint != nil {
		e.clearHint()
	}
	e.hint.Set(label)
	if e.ctx != nil {
		e.clearHint = e.ctx.After(3200*time.Millisecond, func() { e.hint.Set("") })
	}
}
func (e *nativeEditor) fail(err error) {
	if err != nil && err != errDataDialog {
		e.notify(e.h.fileError(err))
	}
}
func (e *nativeEditor) do(k, v string) { e.fail(e.h.act(k, v)) }
func (e *nativeEditor) tool(k string)  { e.do("author", k) }
func (e *nativeEditor) selectObjects(ids []string) {
	if e.inTime() {
		e.clock.ghost = nil
		e.clock.focus = slices.Clone(ids)
		ids = e.timeSelection(ids)
		e.h.selection = slices.Clone(ids)
	}
	if e.film != nil && (len(ids) != 1 || ids[0] != e.film.owner) {
		e.stopFilm()
	}
	e.selection = slices.Clone(ids)
	if e.inTime() {
		e.clock.signal()
	}
	if e.seq != nil {
		e.seq.objectSelection()
	}
	e.chartFocus = chartSelection{}
	e.toolsChanged()
	if !slices.Contains(ids, e.keyObject) {
		e.keyObject = ""
	}
	e.hover = ""
	e.repaint()
}
func (e *nativeEditor) choose(ids []string) {
	if !slices.Equal(ids, e.selection) || e.inTime() && !slices.Equal(ids, e.clock.focus) {
		e.do("selection", jsonText(ids))
	}
}
func (e *nativeEditor) cancelPreview() {
	if e.stopPreview != nil {
		e.stopPreview()
		e.stopPreview = nil
	}
	e.previewing.Set(false)
	e.previewFromBase = false
	e.progress.Set(1)
}
func (e *nativeEditor) preview() {
	e.clock.pause()
	e.clock.cancelSeek()
	if t := e.seq; t != nil && e.h.shell.MotionOpen() {
		t.toggle(1)
		return
	}
	e.stopFilm()
	if e.previewing.Peek() {
		base := e.previewFromBase
		e.cancelPreview()
		if base {
			e.do("seek", "0")
			return
		}
		e.sample(math.Inf(1), nil)
		return
	}
	base := e.cv != nil && e.cv.Index == 0
	if e.ctx == nil || clockIndex(e.cv) == 0 || !e.beginClock() {
		return
	}
	duration := float64(e.cv.Plan.At(e.cv.Index).Duration)
	start := time.Now()
	e.clearTimeMovies()
	e.previewFromBase = base
	e.previewing.Set(true)
	var next func()
	next = func() {
		ms := min(duration, time.Since(start).Seconds()*1000)
		e.progress.Set(ms / max(1, duration))
		e.sample(ms, nil)
		if ms >= duration {
			e.cancelPreview()
			e.drawMoment(int(duration))
			return
		}
		e.stopPreview = e.ctx.After(16*time.Millisecond, next)
	}
	next()
}
func (e *nativeEditor) content() {
	e.ctx = ui.Current()
	root := ui.Row().Style(fillRest, s.Align(s.Stretch), s.Overflow(s.Clip), e.h.shell.DockOrientation())
	root.Children(func() {
		hasNav := ui.NewMemo(func() bool { return len(e.state.Get().Navigator.Sections) > 0 })
		ui.Dynamic(func() {
			if hasNav.Get() && !e.sort.Get() && !e.h.shell.FocusMode.Get() {
				e.sidebar()
			}
		})
		ui.Column().Style(fillRest, s.Overflow(s.Clip)).Children(func() {
			ui.Dynamic(func() {
				nav := e.state.Get().Navigator
				if len(nav.Trail) > 0 {
					p := e.h.prefs
					ui.Row().Style(centeredRow, s.Padding(4, 10), p.Chrome(), s.Overflow(s.ScrollX)).Children(func() {
						for _, crumb := range nav.Trail {
							p.Button(crumb.Title, false, crumb.ID == nav.Scene, func() { e.do("page.scene", crumb.ID) })
						}
					})
				}
			})
			outer := ui.Column().Style(fillRest, s.Overflow(s.Clip))
			outer.Children(func() {
				ui.Dynamic(func() {
					if e.sort.Get() {
						e.sorter()
					} else {
						e.canvas()
					}
				})
				e.quickBar(outer)
				e.feedback()
			})
			e.recordingBar()
			e.branchBar()
			e.timeBar()
			e.dataPanel()
		})
	})
	e.dialogs()
}
func (e *nativeEditor) canvas() {
	p := e.h.prefs
	e.plane = ui.Box().Focusable().TextClient(canvasClient{e}).FocusRing(false).Label(p.T("canvasMenu")).Style(fillRest, s.Width(s.Fill), s.Overflow(s.Clip), s.Dynamic(func() s.Attr { return s.Cursor(e.cursor.Get()) })).
		Draw(e.paint).OnPointer(e.pointer).OnPointerMove(e.move).OnScroll(e.onScroll).OnKey(e.key).OnKeyUp(e.keyUp).OnFocus(func(on bool) {
		if !on {
			e.panKey = false
			if e.partDrag != nil {
				e.partPointer(ui.PointerEvent{Kind: ui.PointerCancel})
			}
			if e.drag != nil {
				e.abandonDrag()
			}
			e.cursor.Set(s.CursorDefault)
			e.fail(e.endNudge(true))
		}
	})
	e.plane.OnHover(func(on bool) {
		if !on && e.drag == nil {
			e.cursor.Set(s.CursorDefault)
		}
		if !on && e.hover != "" {
			e.hover = ""
			e.repaint()
		}
	})
	e.plane.OnMenuPress(func(at ui.Point) {
		if e.text != nil || e.editingSource() != nil {
			if err := e.commitText(); err != nil {
				e.fail(err)
				return
			}
		}
		e.plane.Focus()
		r := e.plane.Bounds()
		e.below = e.objectsAt(at.X-r.X, at.Y-r.Y)
		_, id := e.hit(at.X-r.X, at.Y-r.Y)
		// Right-clicking a visible overlap keeps an explicitly chosen lower object.
		if len(e.selection) == 1 && slices.Contains(e.below, e.selection[0]) {
			return
		}
		e.choose(selectedIDs(e.selection, id, false))
	})
	p.ContextMenu(e.plane, nil, e.canvasMenu)
	e.groupBar()
	e.seq.captureBadge()
	e.inlineView()
	e.starter()
	e.contextBar()
	e.sourcePanel()
}
func (e *nativeEditor) feedback() {
	p := e.h.prefs
	ui.Dynamic(func() {
		f := e.state.Get().Files
		label := e.hint.Get()
		busy := store.Str(f["progress"])
		switch {
		case busy != "":
			label = p.T(busy)
		case label != "":
		case f["cancelled"] == true:
			label = p.T("CANCELLED")
		case f["indexing"] == true:
			label = p.T("indexing")
		case e.problem != "":
			label = p.T("nativeFrameError") + " · " + e.problem
		case e.reviews.Get() > 0:
			label = p.T("reviewSaved")
		case e.previewing.Get():
			label = fmt.Sprintf("%s  %.0f%%", p.T("preview"), 100*e.progress.Get())
		}
		if label == "" {
			return
		}
		ui.Row().Style(centeredRow, s.Position(s.Absolute), s.Bottom(33+p.Metrics().Control), s.Right(13), s.MaxWidth(s.Percent(86)), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Radius(10), s.Padding(6, 10), p.FloatingBar()).Children(func() {
			ui.Text(label).Style(s.FontSize(13), s.MinWidth(0), s.SingleLine(true)).Tooltip(label)
			if busy != "" {
				p.Button(p.T("cancel"), false, busy == "cancellingWrite", func() { e.do("files.cancel", "") })
			} else if e.reviews.Peek() > 0 {
				p.Button(p.T("review"), true, false, func() { e.reviews.Set(0); e.tool("review") })
			}
		})
	})
}
func (e *nativeEditor) quickBar(outer ui.Element) {
	p, t := e.h.prefs, e.h.prefs.T
	m := p.Metrics()
	compact := ui.NewMemo(func() bool {
		width := outer.Size().Get().Width
		return width > 0 && width < 8*m.Control+121
	})
	tiny := ui.NewMemo(func() bool {
		width := outer.Size().Get().Width
		return width > 0 && width < 4*m.Control+128
	})
	ui.Dynamic(func() {
		sorting := e.sort.Get()
		row := ui.Row().Style(s.Position(s.Absolute), s.Bottom(12), s.Right(12), s.MaxWidth(s.Percent(98)), s.Gap(2), s.Align(s.Center), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Padding(4), s.Radius(12), p.FloatingBar())
		options := []desktop.Choice{{ID: "play", Label: t("playStart")}, {ID: "current", Label: t("current")}, {ID: "reading", Label: t("readingView")}, {ID: "rehearse", Label: t("rehearse")}, {ID: "timings", Label: t("timings")}, {ID: "recordings", Label: t("recordings")}, {ID: "reopen", Label: t("presenter")}}
		run := func(k string) { e.do(k, "") }
		p.ContextMenu(row, nil, func() []desktop.Command { return actionsFor(options, run) })
		row.Children(func() {
			resize := func(v float32) {
				if sorting {
					e.thumbSize.Set(min(460, max(116, e.thumbSize.Peek()*v)))
				} else {
					r := e.plane.Bounds()
					e.zoom(v, r.W/2, r.H/2)
				}
			}
			fit := func() {
				if sorting {
					e.thumbSize.Set(202)
				} else {
					e.setPan(editorZoom{scale: 1})
				}
			}
			if compact.Get() {
				normal, grid, small := t("normalView"), t("sorterView"), tiny.Get()
				items := []desktop.Choice{{ID: "normal", Label: normal}, {ID: "grid", Label: grid, Disabled: len(e.cv.Navigator.Sections) == 0}}
				items = append(items, options...)
				if small {
					for _, key := range []string{"zoomOut", "zoomIn", "fit", "actualSize"} {
						items = append(items, desktop.Choice{ID: key, Label: t(key)})
					}
				}
				p.ToolMenu("⋯", items, func(k string) {
					switch k {
					case "normal":
						e.sort.Set(false)
					case "grid":
						e.sort.Set(true)
					case "zoomOut":
						resize(1 / 1.15)
					case "zoomIn":
						resize(1.15)
					case "fit":
						fit()
					case "actualSize":
						e.actualSize(sorting)
					default:
						run(k)
					}
				}).Style(s.Width(m.Control), s.Padding(0)).Label(t("quickViewMenu")).Tooltip(t("quickViewMenu"))
				if small {
					return
				}
			} else {
				p.ToolIcon("sidebar", t("normalView"), !sorting, false, func() { e.sort.Set(false) })
				p.ToolIcon("grid", t("sorterView"), sorting, len(e.cv.Navigator.Sections) == 0, func() { e.sort.Set(!sorting) })
				p.ToolIcon("book", t("readingView"), false, false, func() { run("reading") })
				p.ToolIcon("play", t("current"), false, false, func() { run("current") })
				p.ToolDropdown("", options, run).Label(t("showOptions")).Style(s.Width(m.Target(29)), s.Padding(0))
				ui.Divider().Style(s.Height(21))
			}
			p.ToolIcon("zoomOut", t("zoomOut"), false, false, func() { resize(1 / 1.15) })
			ui.Dynamic(func() {
				v := e.thumbSize.Get() / 202
				one := func() { e.actualSize(sorting) }
				if !sorting {
					e.display.Get()
					e.state.Get()
					bounds := e.plane.Size().Get()
					v = e.transform(bounds.Width, bounds.Height).k
				}
				p.ToolValue(fmt.Sprintf("%.0f%%", v*100), one).Style(s.MinWidth(53), s.Padding(0, 6)).Label(t("actualSize")).Tooltip(t("actualSize"))
			})
			p.ToolIcon("add", t("zoomIn"), false, false, func() { resize(1.15) })
			p.ToolIcon("fit", t("fit"), false, false, fit)
		})
	})
}

func (e *nativeEditor) actualSize(sorting bool) {
	if sorting {
		e.thumbSize.Set(202)
		return
	}
	if k := e.tr().k; k > 0 {
		e.setPan(editorZoom{scale: e.pan.scale / k})
	}
}
