package main

import (
	"cmp"
	"fmt"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// A recording is private by default. Listening, committing a draft and
// including audio in a movie are three separate, explicit actions.
func (d *editDialog) recordingsForm() {
	d.width = 755
	data := ui.NewSignal[*O](nil)
	snapshot, pending := d.h.doc.Read(), d.h.pendingTake
	selected := ""
	act := func(action string, args O) {
		if d.busy.Peek() {
			return
		}
		rev, payload := d.rev, jsonText(args)
		var result O
		d.async(func() error {
			var err error
			result, err = d.api.Recordings(rev, action, payload)
			return err
		}, func() {
			if result["launched"] == true {
				d.dismiss()
				return
			}
			if n, ok := result["revision"].(uint64); ok {
				d.rev = n
			}
			selected = recID(args)
			result = normalizeData[O](result)
			data.Set(&result)
			if action == "rest" {
				d.msg.Set(d.T("recRestSaved"))
			} else if action == "save" {
				d.msg.Set(d.T("recSaved"))
			} else {
				d.msg.Set("")
			}
		})
	}
	d.build = func() {
		d.hint(d.T("recPrivate"))
		var out O
		ui.Watch(d.dialogOpen.Get, func(open, _ bool) {
			if open {
				d.async(func() error { out = normalizeData[O](takeReport(snapshot, pending)); return nil }, func() { data.Set(&out) })
			}
		})
		ui.Dynamic(func() {
			p := data.Get()
			if p == nil {
				return
			}
			report := *p
			if draft := store.Obj(report["draft"]); len(draft) > 0 {
				d.takeDetail(draft, true, act)
				return
			}
			ui.Row().Style(centeredRow).Children(func() {
				d.Button(d.T("recFromStart"), true, false, func() { act("start", O{}) })
				d.Button(d.T("recFromHere"), false, false, func() { act("current", O{}) })
			})
			takes := store.List(report["takes"])
			if len(takes) == 0 {
				return
			}
			if lookup(takes, selected) == nil {
				selected = recID(recAt(takes, 0))
			}
			choices := make([]desktop.Choice, 0, len(takes))
			for i, raw := range takes {
				row := store.Obj(raw)
				name := cmp.Or(store.Str(row["title"]), fmt.Sprintf("%s %d", d.T("recNew"), i+1))
				choices = append(choices, desktop.Choice{ID: recID(row), Label: name + " · " + elapsedTime(store.Num(row["durationMs"], 0))})
			}
			cur := d.pick("recordings", selected, choices)
			ui.Dynamic(func() { d.takeDetail(lookup(takes, cur.Get()), false, act) })
		})
	}
}

func (d *editDialog) confirmButton(label string, submit func()) {
	ask := ui.NewSignal(false)
	ui.Dynamic(func() {
		if !ask.Get() {
			d.Button(d.T(label), false, false, func() { ask.Set(true) })
			return
		}
		d.Button(d.T("cancel"), false, false, func() { ask.Set(false) })
		d.Button(d.T(label), true, false, submit)
	})
}

func (d *editDialog) takeDetail(row O, draft bool, act func(string, O)) {
	id := recID(row)
	visits := store.List(row["visits"])
	issue := store.Str(row["issue"])
	bad := issue != ""
	for _, v := range visits {
		bad = bad || store.Str(store.Obj(v)["issue"]) != ""
	}
	if draft {
		d.header(map[bool]string{true: "recRetakeDraft", false: "recDraft"}[store.Str(row["retake"]) != ""])
	}
	for _, k := range []string{"warning", "issue"} {
		if code := store.Str(row[k]); code != "" {
			d.hint(d.T(code))
		}
	}
	title := ui.NewSignal(store.Str(row["title"]))
	if store.Str(row["retake"]) == "" {
		d.header("recTitle")
		ui.Row().Style(centeredRow).Children(func() {
			d.Field(d.T("recTitle"), title).Style(fillRest)
			if !draft {
				d.Button(d.T("rename"), false, false, func() { act("rename", O{"id": id, "title": title.Peek()}) })
			}
		})
	}
	voice := ui.NewSignal(false)
	if row["voice"] == true {
		voice = d.flag("recSounds", false)
	}
	if draft {
		cut := ui.NewSignal(false)
		if row["cut"] == true {
			d.hint(d.T("RECORDING_EXIT_MISMATCH"))
			cut = d.flag("recCut", false)
		}
		ui.Row().Style(centeredRow).Children(func() {
			d.Button(d.T("recReplay"), false, bad, func() { act("preview", O{"id": id, "voice": voice.Peek()}) })
			ui.Box().Style(fillRest)
			d.confirmButton("recDiscard", func() { act("discard", O{"id": id}) })
			ui.Dynamic(func() {
				allowed := cut.Get()
				d.Button(d.T(map[bool]string{true: "recReplace", false: "recCommit"}[store.Str(row["retake"]) != ""]), true, issue != "" || row["cut"] == true && !allowed, func() {
					act("save", O{"id": id, "title": title.Peek(), "allowCut": allowed})
				})
			})
		})
		if store.Str(row["retake"]) != "" {
			d.hint(d.T("recDropHint"))
		}
	} else {
		ui.Row().Style(centeredRow).Children(func() {
			d.Button(d.T("recReplay"), true, bad, func() { act("play", O{"id": id, "voice": voice.Peek()}) })
			d.Button("MP4", false, bad, func() {
				if !d.busy.Peek() {
					d.report(d.h.author("deliver", O{"format": "mp4", "movie": O{"timing": "recording", "recording_id": id}}))
				}
			})
			ui.Box().Style(fillRest)
			d.confirmButton("recDelete", func() { act("delete", O{"id": id}) })
		})
		d.hint(d.T("recReplayHint"))
	}
	d.header("recVisits")
	for i, item := range visits {
		v := store.Obj(item)
		vid, code := recID(v), store.Str(v["issue"])
		start := store.Num(v["startMs"], 0)
		line := fmt.Sprintf("%02d  %s – %s    %s", i+1, elapsedTime(start), elapsedTime(start+store.Num(v["durationMs"], 0)), cmp.Or(store.Str(v["title"]), store.Str(v["slideId"]), store.Str(v["sceneId"])))
		rests := store.List(v["rests"])
		editing := ui.NewSignal(false)
		ui.Divider()
		ui.Row().Style(centeredRow).Children(func() {
			ui.Text(line).Style(fillRest, s.SingleLine(true), s.FontSize(14)).Tooltip(line)
			if draft {
				return
			}
			if len(rests) > 0 && code == "" && issue == "" {
				d.Button(d.T("recEditRest"), false, false, func() { editing.Set(!editing.Peek()) })
			}
			d.Button(d.T("recTry"), false, code != "" || issue != "", func() { act("play", O{"id": id, "visit": vid, "voice": voice.Peek() && v["voice"] == true}) })
			d.Button(d.T("recRestart"), false, v["canRetake"] != true || issue != "", func() { act("retake", O{"id": id, "visit": vid}) })
			d.confirmButton("recRemove", func() { act("clearVisit", O{"id": id, "visit": vid}) })
		})
		ui.Dynamic(func() {
			if editing.Get() {
				d.restControls(id, vid, rests, v["voice"] == true, act)
			}
		})
		if code != "" {
			d.hint(d.T(code))
			var old, targets []desktop.Choice
			for _, step := range normalizeData[[]string](v["oldSteps"]) {
				old = append(old, desktop.Choice{ID: step, Label: cmp.Or(step, d.T("recBegin"))})
			}
			for _, raw := range store.List(v["targets"]) {
				o := store.Obj(raw)
				targets = append(targets, desktop.Choice{ID: fmt.Sprint(o["index"]), Label: fmt.Sprintf("%v · %s", o["step"], cmp.Or(store.Str(o["stepId"]), d.T("recBegin")))})
			}
			if !draft && len(old) > 0 && len(targets) > 0 {
				var from, to *inputValue
				d.pair(func() { from = d.pick("recOld", old[0].ID, old) }, func() { to = d.pick("recTarget", "", targets) })
				ui.Dynamic(func() {
					d.Button(d.T("recRebind"), false, to.Get() == "", func() {
						if n, err := strconv.Atoi(to.Peek()); err == nil {
							act("rebind", O{"id": id, "visit": vid, "stepId": from.Peek(), "index": n})
						}
					})
				})
			}
		}
	}
}

func (d *editDialog) restControls(id, visit string, rests []any, voice bool, act func(string, O)) {
	var rows []desktop.Choice
	for i, raw := range rests {
		r := store.Obj(raw)
		start := store.Num(r["startMs"], 0)
		label := fmt.Sprintf("%02d   %s – %s   ·   %s", i+1, replayTime(start), replayTime(start+store.Num(r["durationMs"], 0)), cmp.Or(store.Str(r["stepId"]), d.T("recBegin")))
		rows = append(rows, desktop.Choice{ID: strconv.Itoa(i), Label: label})
	}
	if len(rows) == 0 {
		return
	}
	pick := d.pick("recRestWindow", rows[0].ID, rows)
	ui.Dynamic(func() {
		i, err := strconv.Atoi(pick.Get())
		if err != nil || i < 0 || i >= len(rests) {
			return
		}
		rest := store.Obj(rests[i])
		current := store.Num(rest["durationMs"], 0)
		ms := int(current + 0.5)
		value := ui.NewSignal(clockText(ms))
		ui.Row().Style(centeredRow).Children(func() {
			d.header("recRestSeconds")
			d.Field(d.T("recRestSeconds"), value).Style(fillRest)
			ui.Dynamic(func() {
				n, ok := readMilliseconds(value.Get(), 86400000)
				if ok {
					diff := float64(n) - current
					if n == ms {
						diff = 0
					}
					ui.Text(fmt.Sprintf("%+.3f s", diff/1000)).Style(smallLabel)
				} else {
					d.hint(d.T("timeInvalid"))
				}
				d.Button(d.T("recApplyRest"), true, !ok || n == ms, func() {
					if ok && n != ms {
						act("rest", O{"id": id, "visit": visit, "event": rest["event"], "durationMs": n})
					}
				})
			})
		})
	})
	d.hint(d.T("recRestHint"))
	if voice {
		d.hint(d.T("recRestNarration"))
	}
}
