package app

import (
	"errors"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// Preview is a temporary layer over liveFrame. It never seeks the editor,
// replays interactions, changes the document or borrows the editor's clock.
type effectPicker struct {
	*motionTimeline
	sceneID string
	rev     uint64
	stepID  int
	ids     []string
	replace bool
	item    *ui.Signal[string]
	message *ui.Signal[string]
	groups  []desktop.Choice
	frame   *stage.Delta
	hovered string
	stop    func()
}

func (t *motionTimeline) openEffectPicker(replace bool) {
	if t.pose != nil || t.cv.ReadOnly {
		return
	}
	if old := t.browser.picker.Peek(); old != nil {
		old.cancel()
	}
	if t.playIndex != 0 {
		t.stopPlayback()
	}
	if t.lookup == nil {
		t.readLanes()
	}
	t.clock.pause()
	a := &effectPicker{motionTimeline: t, sceneID: t.scene, rev: t.cv.Revision, stepID: t.cv.Index, ids: slices.Clone(t.selection), item: ui.NewSignal(""), message: ui.NewSignal(""), replace: replace}
	targets := a.ids
	if replace {
		l := t.current()
		if l == nil || l.legacy || t.locked(l) {
			t.warn("seqLocked")
			return
		}
		targets = l.targets
	}
	// Suitability depends on the object's kind, not on the number selected.
	valid := map[string]bool{}
	checked := map[string]bool{}
	first := true
	for _, id := range targets {
		o := t.stateAt().Elements[id]
		if o == nil {
			o = store.Definition(t.cv.Plan.Doc, id)
		}
		kind := store.Str(o["type"])
		if checked[kind] {
			continue
		}
		checked[kind] = true
		options, err := stage.AuthorMotion("suitable", O{"objects": []any{o}})
		if err != nil {
			t.fail(err)
			return
		}
		allowed := vals(store.List(options["ids"]))
		if first {
			for _, v := range allowed {
				valid[v] = true
			}
			first = false
		} else {
			for k := range valid {
				if !slices.Contains(allowed, k) {
					delete(valid, k)
				}
			}
		}
	}
	for _, g := range t.catalog(replace) {
		group := g
		group.Children = nil
		for _, item := range g.Children {
			_, k, _ := strings.Cut(item.ID, "=")
			if len(targets) == 0 && g.ID != "camera" && k != "layout" || len(targets) > 0 && (!valid[k] || g.ID == "camera") {
				continue
			}
			item.ID = k
			item.Disabled = false
			group.Children = append(group.Children, item)
		}
		if len(group.Children) > 0 {
			a.groups = append(a.groups, group)
		}
	}
	t.h.shell.ShowAnimations()
	t.browser.picker.Set(a)
}
func (a *effectPicker) valid() bool {
	return a.cv != nil && a.cv.Revision == a.rev && a.sceneID == a.cv.Navigator.Scene && a.cv.Index == a.stepID && slices.Equal(a.ids, a.selection) && a.h.shell.AnimationsOpen()
}
func (a *effectPicker) restore() {
	if a.stop != nil {
		a.stop()
		a.stop = nil
	}
	a.hovered = ""
	if a.frame != nil {
		a.frame = nil
		a.repaint()
	}
}
func (a *effectPicker) cancel() {
	a.restore()
	if a.browser.picker.Peek() == a {
		a.browser.picker.Set(nil)
	}
}
func (a *effectPicker) problem(err error) {
	msg := a.h.fileError(err)
	if text := a.msg(err.Error()); text != err.Error() {
		msg = text
	}
	a.message.Set(msg)
}
func (a *effectPicker) planEffect(k string) ([]any, string, string, *store.Plan, error) {
	if !a.valid() {
		return nil, "", "", nil, errors.New("CONFLICT")
	}
	effects, err := a.effectActions(k, a.replace)
	if err != nil {
		return nil, "", "", nil, err
	}
	if a.replace && len(effects) > 1 {
		return nil, "", "", nil, errors.New("fx.unavailable")
	}
	cmds, step, id := a.effectCommands(effects, a.replace)
	candidate, err := store.PreviewCommands(a.h.doc.Read().Plan, a.sceneID, normalizeData[[]any](cmds))
	return cmds, step, id, candidate, err
}
func (a *effectPicker) watch(k string, hover bool) {
	if hover && a.ctx.Preferences().ReduceMotion {
		return
	}
	a.restore()
	a.hovered = k
	delay := time.Duration(0)
	if hover {
		delay = 175 * time.Millisecond
	}
	a.stop = a.ctx.After(delay, func() {
		a.stop = nil
		if !a.valid() || a.hovered != k {
			return
		}
		_, step, id, preview, err := a.planEffect(k)
		if err != nil {
			a.problem(err)
			return
		}
		index := preview.Index(step)
		if index <= 0 {
			return
		}
		runner, err := stage.NewCanvasEvaluator(preview)
		if err != nil {
			a.problem(err)
			return
		}
		a.message.Set("")
		lo, hi := 0, preview.At(index).Duration
		for _, v := range preview.At(index).Motion {
			if recID(v.Spec) == id {
				lo, hi = v.Start, v.End
				break
			}
		}
		now := time.Now()
		var draw func()
		draw = func() {
			a.stop = nil
			if !a.valid() || a.hovered != k {
				a.restore()
				return
			}
			t := min(1., float64(time.Since(now).Milliseconds())/float64(min(1200, max(240, hi-lo))))
			f, err := runner.Sample(index, float64(lo)+float64(hi-lo)*t, O{"flat": a.cv.Ortho})
			if err != nil {
				a.restore()
				a.problem(err)
				return
			}
			a.frame = &stage.Delta{Frame: *f}
			a.repaint()
			if t == 1 {
				a.stop = a.ctx.After(230*time.Millisecond, a.restore)
				return
			}
			a.stop = a.ctx.After(time.Second/60, draw)
		}
		draw()
	})
}
func (a *effectPicker) applyEffect(k string) {
	a.restore()
	cmds, step, id, _, err := a.planEffect(k)
	if err != nil {
		a.problem(err)
		return
	}
	if err = a.apply(cmds, step, a.rev); err != nil {
		a.problem(err)
		return
	}
	a.cancel()
	if i := a.cv.Plan.Index(step); i > 0 {
		a.focusAnimation(i, "m"+id, false)
	}
}
func (a *effectPicker) view() {
	ui.OnCleanup(a.restore)
	p := a.h.prefs
	title := "motionEditor"
	if a.replace {
		title = "animationReplace"
	}
	ui.Row().Style(centeredRow, s.NoShrink(true)).Children(func() {
		a.navTitle(title)
		ui.Spacer()
		p.ToolIcon("closeWindow", a.msg("cancel"), false, false, a.cancel)
	})
	if a.replace {
		a.navHint(a.msg("effectHold"))
	}
	if len(a.ids) == 0 {
		a.navHint(a.msg("effectPickTarget"))
	}
	if len(a.cv.Plan.Steps) == 0 {
		a.navHint(a.msg("animationAdded"))
	}
	p.Toggle(a.msg("motionQuick"), !p.ConfirmMotion, func(v bool) {
		a.h.prefs.ConfirmMotion = !v
		if err := a.h.writePrefs(); err != nil {
			a.h.prefs.ConfirmMotion = v
			a.problem(err)
		}
	})
	ui.Dynamic(func() {
		if msg := a.message.Get(); msg != "" {
			a.navHint(msg)
		}
		if k := a.item.Get(); k != "" {
			ui.Row().Style(centeredRow, s.Wrap(true), s.NoShrink(true)).Children(func() {
				p.ToolAction("preview", a.msg("effectPreview"), false, func() { a.watch(k, false) })
				p.ToolAction("check", a.msg("apply"), false, func() { a.applyEffect(k) })
			})
		}
	})
	for _, group := range a.groups {
		a.navTitle(group.ID)
		ui.Row().Style(centeredRow, s.Wrap(true), s.NoShrink(true), s.Gap(4)).Children(func() {
			for _, opt := range group.Children {
				k := opt.ID
				b := p.ToolKey(opt.Label, false, func() {
					if !a.h.prefs.ConfirmMotion && !a.replace {
						a.applyEffect(k)
						return
					}
					a.item.Set(k)
					a.watch(k, false)
				})
				b.OnHover(func(on bool) {
					if on {
						a.watch(k, true)
					} else if a.hovered == k {
						a.restore()
					}
				}).OnKey(func(ev ui.KeyEvent) bool {
					if ev.Key == ui.KeyEscape {
						a.cancel()
						return true
					}
					if ev.Key == ui.KeySpace && ev.Mods&ui.Shift != 0 {
						a.item.Set(k)
						a.watch(k, false)
						return true
					}
					return false
				}).AccessSelected(func() bool { return a.item.Get() == k }).Style(s.Dynamic(func() s.Attr {
					if a.item.Get() == k {
						return s.Background(s.Hex(a.cv.Theme.Selected))
					}
					return s.Of()
				}))
			}
		})
	}
	ui.Divider()
	p.ToolAction("motionEditor", a.msg("effectAdvanced"), false, func() { a.cancel(); a.fail(a.h.author("motionEditor", nil)) })
	p.ToolAction("motionTransition", a.msg("motionTransition"), false, func() { a.cancel(); a.tool("motionTransition") })
}
