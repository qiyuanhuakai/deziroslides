package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/reactive"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"github.com/qiyuanhuakai/deziroslides/luaplay"
)

// All presentation and UI state lives on the main thread. Only the public
// job crosses the process boundary. The speaker already mirrors the same
// committed stage.Delta and never starts a second evaluator.
type liveControls struct {
	core                 *engine.Controls
	pool                 *luaplay.Executor
	visible              *ui.Signal[bool]
	opened               *ui.Signal[bool]
	structure            *ui.Signal[string]
	values               *ui.Signal[uint64]
	post                 func(func())
	data                 reactive.View
	unavailable          string
	closed               bool
	revision, epoch      uint64
	index                int
	mode, scene, barrier string
	serial               float64
}

func newLiveControls(plan *store.Plan) *liveControls {
	ctl := engine.NewControls(plan)
	if ctl == nil {
		return nil
	}
	return &liveControls{core: ctl, index: -1, visible: ui.NewSignal(false), opened: ui.NewSignal(false), structure: ui.NewSignal(""), values: ui.NewSignal(uint64(0)), post: func(f func()) { mygo.RunOnMain(f) }}
}
func (x *liveControls) close() {
	if x == nil || x.closed {
		return
	}
	x.closed = true
	x.pool.Close()
	x.core.Close()
	x.data = reactive.View{}

}

func (a *audienceSurface) admitControls(k *sampleKey, opts O, mode string) {
	x := a.live
	if x == nil || x.closed {
		return
	}
	if x.barrier != "" || x.index != k.index || x.serial != k.serial || x.mode != mode || x.scene != k.scene {
		action := x.barrier
		x.barrier = ""
		if action == "" {
			action = "status"
		}
		if x.index != k.index || x.scene != k.scene {
			if action != "seek" {
				action = "visit"
			}

		}
		x.index, x.scene, x.serial, x.mode = k.index, k.scene, k.serial, mode
		a.liveCommand(reactive.Command{Action: action}, true)
	}
	x.visible.Set(a.ink.Blackout != "black" && a.ink.Blackout != "white" && (len(x.data.Controls) > 0 || x.unavailable != ""))
	k.controls = x.revision
	if l := x.core.Layer(); l != nil {
		opts["reactionLayer"] = l
	}
}

func (a *audienceSurface) liveCommand(c reactive.Command, navigating bool) {
	x := a.live
	if x == nil || x.closed {
		return
	}
	if (c.Action == "enable" || c.Action == "event" || c.Action == "finish") && (!pkgmanager.Enabled("playback") || a.show.host.readonly) {
		c = reactive.Command{Action: "revoke"}
	}
	r := x.core.Command(a.index(), max(a.ink.Position, 0), a.ink.Explore, c)
	if r.Problem == "stale_result" {
		return
	}
	for _, key := range r.Cancel {
		if x.pool != nil && (r.Job == nil || key != c.Key) {
			x.pool.Cancel(key)
		}
	}
	if c.Action == "revoke" || c.Action == "disable" && !slices.ContainsFunc(r.Controls, func(v reactive.Control) bool { return v.Enabled }) {
		x.pool.Close()
		x.pool = nil
	}
	if c.Action == "status" && r.Revision != x.data.Revision {
		x.epoch++
	}
	x.data = r.View
	x.unavailable = r.Unavailable
	if r.Problem != "" && c.Action != "finish" {
		a.warning.Set(a.prefs.T("playValueInvalid"))
	}
	var signature strings.Builder
	signature.WriteString(r.Unavailable)
	for _, row := range r.Controls {
		fmt.Fprintf(&signature, "|%s/%t/%t/%t", row.Key, row.Enabled, row.Blocked, row.Failed != nil)
	}
	if c.Action == "undo" || c.Action == "reset" || c.Action == "resetAll" || c.Action == "seek" || c.Action == "visit" {
		x.epoch++
	}
	fmt.Fprintf(&signature, "#%d/%t", x.epoch, r.CanRevokeAll)
	x.structure.Set(signature.String())
	x.values.Set(r.Revision)
	if len(r.Controls) == 0 && r.Unavailable == "" {
		x.opened.Set(false)
	}
	if r.Job != nil {
		if x.pool == nil {
			x.pool = luaplay.NewExecutor(func(key string, answer reaction.Answer) {
				x.post(func() {
					if !x.closed && a.show.host.show == a.show {
						a.liveCommand(reactive.Command{Action: "finish", Key: key, Answer: &answer}, false)
					}
				})
			})
		}
		if !x.pool.Submit(c.Key, *r.Job) {
			a.liveCommand(reactive.Command{Action: "finish", Key: c.Key, Answer: &reaction.Answer{Ticket: r.Job.Ticket, Failure: "budget_exceeded"}}, false)
		}
	}
	if r.Changed {
		x.revision++
		if !navigating {
			a.show.emit()
		}
	}
}

func (x *liveControls) current(key string) reactive.Control {
	for _, v := range x.data.Controls {
		if v.Key == key {
			return v
		}
	}
	return reactive.Control{}
}

func (a *audienceSurface) livePanel() {
	x := a.live
	if x == nil {
		return
	}
	p, t := a.prefs, a.prefs.T
	ui.Dynamic(func() {
		if !x.visible.Get() {
			return
		}
		ui.Column().Style(s.Position(s.Absolute), s.Top(14), s.Right(14), s.MaxWidth(s.Percent(96)), s.MaxHeight(s.Percent(76)), s.Align(s.End), s.Gap(8)).Children(func() {
			ui.Dynamic(func() {
				x.structure.Get()
				title := t("playInteractive")
				if len(x.data.Controls) == 0 {
					title = t("playSaved")
				}
				p.Button(title, x.opened.Get(), false, func() { x.opened.Set(!x.opened.Peek()) })
			})
			ui.Dynamic(func() {
				if !x.opened.Get() {
					return
				}
				x.structure.Get()
				box := ui.Column().Style(p.FloatingBar(), s.Width(344), s.MaxWidth(s.Percent(100)), s.MinHeight(0), s.Padding(14), s.Gap(11), s.Radius(14), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Overflow(s.Scroll))
				p.GlassRim(box)
				p.ContextMenu(box, a.menu, a.menuItems)
				box.Children(func() {
					if x.unavailable != "" {
						ui.Text(t("playSavedOnly")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					}
					if x.data.CanRevokeAll {
						p.Button(t("playUndoAll"), false, false, func() { a.liveCommand(reactive.Command{Action: "revoke"}, false) })
					}
					for i, v := range x.data.Controls {
						if i > 0 {
							ui.Divider()
						}
						a.liveRow(v)
					}
				})
			})
		})
	})
}

func (a *audienceSurface) liveRow(v reactive.Control) {
	x, p := a.live, a.prefs
	key := v.Key
	run := func(action string) { a.liveCommand(reactive.Command{Action: action, Key: key}, false) }
	label := v.Handler
	if len(v.Inputs) == 1 {
		label = v.Inputs[0].Label
	}
	ui.Row().Style(centeredRow, s.NoShrink(true)).Children(func() {
		ui.Text(label).Style(s.FontWeight(s.Bold), s.FontSize(14), fillRest, s.SingleLine(true)).Tooltip(label)
		if v.Enabled {
			ui.Dynamic(func() {
				x.values.Get()
				p.Button(p.T("undo"), false, !x.current(key).CanUndo, func() { run("undo") })
			})
			p.Button(p.T("playReset"), false, false, func() { run("reset") })
			p.Button(p.T("playRevoke"), false, false, func() { run("disable") })
		}
	})
	if !v.Enabled {
		ui.Text(p.T("playPermission")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		detail := ui.NewSignal(false)
		p.Toggle(p.T("playLicense"), false, detail.Set)
		ui.Dynamic(func() {
			if detail.Get() {
				p.Area(p.T("playLicense"), ui.NewSignal(v.Handler+" · "+v.Instance+"\nSHA-256 "+v.SHA256+"\n\n"+v.Notice), true, false).Style(s.Height(110), s.NoShrink(true))
			}
		})
	}
	for i, f := range v.Inputs {
		title := f.Label
		if len(v.Inputs) == 1 {
			title = p.T("playCommitted")
		}
		ui.Text(func() string {
			x.values.Get()
			row := x.current(key)
			if i >= len(row.Inputs) {
				return ""
			}
			text := fmt.Sprint(title, "   ", row.Inputs[i].ValueNow)
			if e := row.Pending; e != nil && e.Name == f.Name {
				text += fmt.Sprint("     ", p.T("playPending"), "   ", e.Value)
			}
			return text
		}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		if v.Enabled && !v.Blocked {
			a.liveField(key, f)
		}
	}
	ui.Text(func() string {
		x.values.Get()
		return controlResult(p, x.current(key))
	}).Style(s.FontSize(13), s.FontWeight(s.Bold), s.NoShrink(true))
	if !v.Enabled {
		p.Button(p.T("playEnable"), true, false, func() { run("enable") })
		return
	}
	if v.Failed != nil {
		p.Button(p.T("playRetry"), false, false, func() {
			if retry := x.current(key).Failed; retry != nil {
				a.liveCommand(reactive.Command{Action: "event", Key: key, Event: retry}, false)
			}
		})
	}

}

func controlResult(p desktop.Prefs, c reactive.Control) string {
	var result []string
	for _, key := range contract.Sorted(c.Readout) {
		name := c.Labels[key]
		if name == "" {
			name = key
		}
		result = append(result, fmt.Sprint(name, " = ", c.Readout[key]))
	}
	switch {
	case c.Pending != nil:
		result = append(result, p.T("playComputing")+"…")
	case c.Blocked:
		result = append(result, p.T("playResetFailed"))
	case c.Failure == "timeout":
		result = append(result, p.T("playWorkerTimeout"))
	case c.Failure != "":
		result = append(result, p.T("playFailed"))
	}
	return strings.Join(result, " · ")
}

func (a *audienceSurface) liveField(key string, f reactive.Input) {
	p := a.prefs
	send := func(v any) {
		a.liveCommand(reactive.Command{Action: "event", Key: key, Event: &reaction.Event{Name: f.Name, Value: v}}, false)
	}
	switch {
	case f.Kind == "click":
		p.Button(f.Label, false, false, func() { send(f.Initial) })
	case len(f.Value.Enum) > 0:
		var items []desktop.Choice
		for _, v := range f.Value.Enum {
			items = append(items, desktop.Choice{ID: fmt.Sprint(v), Label: fmt.Sprint(v)})
		}
		p.Select(f.Label, fmt.Sprint(f.ValueNow), items, func(val string) {
			for _, v := range f.Value.Enum {
				if val == fmt.Sprint(v) {
					send(v)
					return
				}
			}
		})
	case f.Value.Type == "boolean":
		p.Toggle(f.Label, f.ValueNow == true, func(v bool) { send(v) })
	default:
		lo, hi, step := *f.Value.Minimum, *f.Value.Maximum, f.Step
		if step <= 0 {
			step = (hi - lo) / 1000
		}
		if f.Value.Type == "integer" {
			step = max(1, step)
		}
		value := ui.NewSignal(store.Num(f.ValueNow, lo))
		ui.Row().Style(centeredRow, s.NoShrink(true)).Children(func() {
			p.Range(f.Label, value, lo, hi, step)
			if f.Kind != "absolute" {
				p.Button(p.T("playStartControl"), false, false, func() { send(value.Peek()) })
			}
		})
		if f.Kind == "absolute" {
			watchChange(value.Get, func(now, prev float64) {
				if now != prev {
					send(now)
				}
			})
		}
	}
}
