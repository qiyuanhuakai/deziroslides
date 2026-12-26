package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type timingKey struct{ slide, step string }
type timedStop struct {
	stop     store.Stop
	label    string
	existing float64
	active   *ui.Signal[bool]
	seconds  *inputValue
}

// Route positions can share a slide and step. Only the dwell time belongs
// to the document, never the raw rehearsal or the time spent animating.
func combineTimings(visits []presenter.Timing) []presenter.Timing {
	offsets := map[timingKey]int{}
	var out []presenter.Timing
	for _, v := range visits {
		k := timingKey{v.Slide, v.Step}
		if i, ok := offsets[k]; ok {
			out[i].Visits += v.Visits
			out[i].Total += v.Total
			out[i].Motion += v.Motion
			continue
		}
		offsets[k] = len(out)
		out = append(out, v)
	}
	return out
}
func readTimings(data []byte, rows []timedStop) ([]presenter.Timing, error) {
	var in struct {
		Format string
		Visits []O
	}
	invalid := errors.New("INVALID_TIMINGS")
	if json.Unmarshal(data, &in) != nil || in.Format != "deziroslides.timings/1" || len(in.Visits) == 0 {
		return nil, invalid
	}
	known := map[timingKey]bool{}
	for _, r := range rows {
		known[timingKey{r.stop.SlideID, r.stop.StepID}] = true
	}
	out := make([]presenter.Timing, 0, len(in.Visits))
	for _, row := range in.Visits {
		slide, ok := row["slideId"].(string)
		step, ok2 := row["stepId"].(string)
		visits, ok3 := row["visits"].(float64)
		total, ok4 := row["elapsedMs"].(float64)
		motion, ok5 := row["motionMs"].(float64)
		if !ok || !ok2 || !ok3 || !ok4 || !ok5 || visits < 0 || visits > 9007199254740991 || math.Trunc(visits) != visits || total < 0 || motion < 0 || motion > total+.0001 {
			return nil, invalid
		}
		k := timingKey{slide, step}
		valid, ok := known[k]
		if !ok {
			return nil, errors.New("TIMING_MISMATCH")
		}
		if !valid {
			return nil, invalid
		}
		known[k] = false
		out = append(out, presenter.Timing{Slide: slide, Step: step, Visits: int(visits), Total: total, Motion: motion})
	}
	return out, nil
}
func (r timedStop) key() timingKey { return timingKey{r.stop.SlideID, r.stop.StepID} }
func (r timedStop) reset(v presenter.Timing) {
	ms := r.existing
	if v.Visits > 0 {
		ms = min(86400000, max(100, math.Round((v.Total-v.Motion)/float64(v.Visits))))
	}
	r.seconds.Set(numStr(ms / 1000))
	r.active.Set(v.Visits > 0)
}
func (d *editDialog) timingForm() {
	extra := d.extra()
	if rev, ok := extra["revision"]; ok && fmt.Sprint(rev) != fmt.Sprint(d.rev) {
		d.build = func() { d.hint(d.T("timingChanged")) }
		return
	}
	deck := d.deck()
	var rows []timedStop
	seen := map[timingKey]bool{}
	for _, stop := range normalizeData[[]store.Stop](extra["stops"]) {
		r := timedStop{stop: stop, active: ui.NewSignal(false), seconds: ui.NewSignal("0"), label: d.T("base")}
		if seen[r.key()] {
			continue
		}
		seen[r.key()] = true
		rec := store.Find(deck, "slides", stop.SlideID)
		if stop.StepID != "" {
			rec = store.Find(store.Find(deck, "scenes", stop.SceneID), "steps", stop.StepID)
			r.label = fmt.Sprintf("%d · %s", stop.Index, cmp.Or(store.Str(rec["title"]), stop.StepID))
		}
		r.existing = store.Num(rec["advanceMs"], 0)
		rows = append(rows, r)
	}
	if len(rows) == 0 {
		d.build = func() { d.hint(d.T("timingEmpty")) }
		return
	}
	visits := combineTimings(normalizeData[[]presenter.Timing](extra["visits"]))
	measured := ui.NewSignal(0)
	seenVisits := map[timingKey]presenter.Timing{}
	reset := func() {
		clear(seenVisits)
		for _, v := range visits {
			seenVisits[timingKey{v.Slide, v.Step}] = v
		}
		for _, r := range rows {
			r.reset(seenVisits[r.key()])
		}
		measured.Set(measured.Peek() + 1)
	}
	reset()
	all := ui.NewSignal("5")
	set := func(value string) {
		for _, r := range rows {
			r.seconds.Set(value)
			r.active.Set(true)
		}
	}
	d.build = func() {
		d.hint(d.T("timingDesc"))
		ui.Row().Style(centeredRow).Children(func() {
			d.Button(d.T("timingImport"), false, false, func() {
				files, err := d.openFile("timingImport", false, "json")
				if err != nil || len(files) == 0 {
					d.report(err)
					return
				}
				data, err := readInputFile(files[0], 16<<20)
				if err == nil {
					var parsed []presenter.Timing
					parsed, err = readTimings(data, rows)
					if err == nil {
						visits = parsed
						reset()
					}
				}
				d.report(err)
			})
			ui.Dynamic(func() {
				measured.Get()
				if len(visits) == 0 {
					return
				}
				var total float64
				for _, v := range visits {
					total += v.Total
				}
				d.Button(d.T("timingSave"), false, false, func() {
					out := visits
					d.async(func() error { return d.api.SaveTimings(out) }, nil)
				})
				d.Button(d.T("timingMeasured"), false, false, reset)
				d.hint(fmt.Sprintf("%s %.2f s", d.T("timingAll"), total/1000))
			})
		})
		ui.Row().Style(centeredRow).Children(func() {
			d.Field(d.T("timingHold"), all).Style(s.Width(100))
			d.Button(d.T("timingAllHold"), false, false, func() { set(all.Peek()) })
			d.Button(d.T("timingReset"), false, false, func() { set("0") })
		})
		ui.Dynamic(func() {
			measured.Get()
			if len(visits) > 0 {
				d.hint(d.T("timingResultDesc"))
			}
			ui.Row().Style(centeredRow).Children(func() {
				ui.Text(d.T("step")).Style(fillRest)
				if len(visits) > 0 {
					ui.Text(d.T("timingActual") + "  /  " + d.T("timingMotion")).Style(smallLabel)
				}
				ui.Text(d.T("timingHold")).Style(s.Width(116), smallLabel)
			})
			page := ""
			for _, r := range rows {
				if page != r.stop.SlideID {
					page = r.stop.SlideID
					ui.Divider()
					ui.Text(fmt.Sprintf("%d · %s", r.stop.Number, cmp.Or(r.stop.Title, fmt.Sprintf(d.T("showSlide"), r.stop.Number)))).Style(s.FontWeight(s.Bold), s.SingleLine(true)).Tooltip(r.stop.Title)
				}
				ui.Row().Style(centeredRow).Children(func() {
					ui.Dynamic(func() { d.Toggle(r.label, r.active.Get(), r.active.Set).Style(fillRest).Tooltip(r.label) })
					if len(visits) > 0 {
						v := seenVisits[r.key()]
						line := "—"
						if v.Visits > 0 {
							line = fmt.Sprintf("%.2f / %.2f s", v.Total/1000, v.Motion/1000)
							if v.Visits > 1 {
								line += fmt.Sprintf(" · %d %s", v.Visits, d.T("timingRuns"))
							}
						}
						d.hint(line)
					}
					d.Field(r.label+" · "+d.T("timingHold"), r.seconds).Style(s.Width(116)).OnChange(func() { r.active.Set(true) })
				})
			}
		})
	}
	d.apply = func() error {
		var cmds []any
		for _, r := range rows {
			if !r.active.Peek() {
				continue
			}
			val, err := numberField(r.seconds, 0, 86400)
			if err != nil {
				return errors.New(d.T("timingValue"))
			}
			ms := math.Round(val * 1000)
			if r.existing == ms {
				continue
			}
			if r.stop.StepID != "" {
				var advance any = ms
				if ms == 0 {
					advance = nil
				}
				cmds = append(cmds, O{"type": "update_step_meta", "scene_id": r.stop.SceneID, "step_id": r.stop.StepID, "patch": O{"advanceMs": advance}})
			} else if ms == 0 {
				cmds = append(cmds, O{"type": "update_slide", "slide_id": r.stop.SlideID, "unset": []string{"advanceMs"}})
			} else {
				cmds = append(cmds, updateSlide(r.stop.SlideID, O{"advanceMs": ms}))
			}
		}
		if len(cmds) == 0 {
			return nil
		}
		return d.commands(cmds, nil)
	}
}
