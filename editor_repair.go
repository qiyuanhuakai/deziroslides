package main

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/recording"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (d *editDialog) repairControls(id string, ordinal int, v O, act func(string, O)) {
	rows := store.List(v["intervals"])
	groups := store.List(v["groups"])
	var intervals []desktop.Choice
	for i, raw := range rows {
		f := store.Obj(raw)
		kind := "recHold"
		if f["status"] == "playing" {
			kind = "recForward"
			if f["direction"] == "reverse" {
				kind = "recReverse"
			}
		}
		step := cmp.Or(store.Str(f["stepId"]), d.T("recBegin"))
		label := fmt.Sprintf("%02d   %s – %s   ·   %s   ·   %s / %s", i+1, replayTime(store.Num(f["startMs"], 0)), replayTime(store.Num(f["endMs"], 0)), d.T(kind), store.Str(f["sceneId"]), step)
		intervals = append(intervals, desktop.Choice{ID: strconv.Itoa(i), Label: label})
	}
	pick := d.pick("recAffected", "0", intervals)
	ui.Dynamic(func() {
		i, err := strconv.Atoi(pick.Get())
		f := recAt(rows, i)
		if err != nil || f == nil {
			return
		}
		d.hint(d.T(store.Str(f["code"])))
		a, b := store.Num(f["sourceMs"], 0), store.Num(f["sourceEndMs"], 0)
		old := store.Num(f["durationMs"], 0)
		step := store.Str(f["stepId"])
		d.hint(fmt.Sprintf("%s   ·   %s  %s   ·   %s  %s → %s  /  %s", fmt.Sprintf(d.T("recVisitAt"), ordinal), d.T("recOld"), cmp.Or(step, d.T("recBegin")), d.T("recStepClock"), replayTime(a), replayTime(b), replayTime(old)))
		group := recAt(groups, int(store.Num(f["group"], -1)))
		targets := store.List(group["targets"])
		if len(targets) == 0 {
			d.hint(d.T("recNoTarget"))
			return
		}
		chosen := ""
		var options []desktop.Choice
		occurrence := int(store.Num(f["occurrence"], 0))
		for j, raw := range targets {
			target := store.Obj(raw)
			choice := strconv.Itoa(j)
			route := ""
			if n := int(store.Num(target["route"], 0)); n > 0 {
				route = fmt.Sprintf(d.T("recRoutePage"), n) + "   ·   "
			}
			if target["stepId"] == step {
				if occurrence == 0 || route == "" {
					chosen = choice
				}
				occurrence--
			}
			label := fmt.Sprintf("%s%s   %s   ·   %s", route, fmt.Sprintf(d.T("recDestinationStep"), int(store.Num(target["step"], 0))), cmp.Or(store.Str(target["stepId"]), d.T("recBegin")), replayTime(store.Num(target["durationMs"], 0)))
			options = append(options, desktop.Choice{ID: choice, Label: label})
		}
		if chosen == "" {
			options = append([]desktop.Choice{{ID: "", Label: d.T("recChooseStep")}}, options...)
		}
		selected := d.pick("recTarget", chosen, options)
		all := ui.NewSignal(false)
		if count := int(store.Num(f["count"], 1)); count > 1 {
			d.Toggle(fmt.Sprintf(d.T("recRelated"), count), false, all.Set)
		}
		ui.Dynamic(func() {
			j, err := strconv.Atoi(selected.Get())
			target := recAt(targets, j)
			disabled := err != nil || target == nil
			duration := store.Num(target["durationMs"], 0)
			position := func(ms float64) float64 {
				if old > 0 {
					return math.Min(duration, duration*ms/old)
				}
				if f["direction"] == "reverse" {
					return 0
				}
				return duration
			}
			ui.Row().Style(centeredRow).Children(func() {
				line := ""
				if !disabled {
					line = fmt.Sprintf("%s   %s → %s  /  %s", d.T("recMapped"), replayTime(position(a)), replayTime(position(b)), replayTime(duration))
				}
				ui.Text(line).Style(fillRest, s.FontSize(13), s.SingleLine(true)).Tooltip(line)
				d.Button(d.T("recInspectTarget"), false, disabled, func() {
					if disabled || d.busy.Peek() {
						return
					}
					if d.h.doc.Read().Revision != d.rev {
						d.report(errors.New("CONFLICT"))
						return
					}
					mark := recording.Bookmark{SlideID: store.Str(v["slideId"]), SceneID: store.Str(group["sceneId"]), StepID: store.Str(target["stepId"]), SourceMS: position(a)}
					if err := d.focusRecordedSource(mark); err != nil {
						d.report(err)
						return
					}
					d.dismiss()
				})
				d.Button(d.T("recRebind"), true, disabled, func() {
					if disabled {
						return
					}
					act("rebind", O{"id": id, "visit": recID(v), "event": f["event"], "stepId": step, "index": target["index"], "all": all.Peek()})
				})
			})
		})
		d.hint(d.T("recMapHint"))
	})
}
