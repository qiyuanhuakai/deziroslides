package app

import (
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Resolve by the exact authored action when a member participates in several
// effects. The name is editable, while slot, step and action IDs remain stable.
func (d *editDialog) motionChoices(step, action O, id, label string) []*paramChoice {
	var choices []*paramChoice
	kind, aid := store.Str(action["kind"]), recID(action)
	group := d.T("componentTiming")
	push := func(k, key, typ string, value any, live bool, lo, hi, increment float64, unit, help string) {
		target := O{"slot": "slot_" + id, "stepId": recID(step), "actionId": aid, "property": k}
		p := O{"id": "motion_" + aid + "_" + k, "type": typ, "default": value, "group": group, "bindings": []any{target}}
		if live {
			p["step"] = increment
		}
		title := label + " · " + d.T(key)
		ch := &paramChoice{item: p, on: ui.NewSignal(false), initial: title + "  ·  " + aid, name: ui.NewSignal(title), units: ui.NewSignal(unit), low: ui.NewSignal(""), high: ui.NewSignal("")}
		if typ == "number" {
			v := store.Num(value, math.NaN())
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return
			}
			p["step"] = increment
			ch.low.Set(numStr(min(v, lo)))
			ch.high.Set(numStr(max(v, hi)))
		}
		if live {
			ch.live = ui.NewSignal(false)
		}
		if help != "" {
			ch.help = d.T(help)
		}
		choices = append(choices, ch)
	}
	if action["durationLock"] != true {
		if store.Has(action, "durationMs") {
			push("durationMs", "duration", "number", action["durationMs"], false, 1, max(3000, store.Num(action["durationMs"], 0)*2), 1, "ms", "componentSpeed")
		}
		push("speed", "fx.speed", "number", store.Num(action["speed"], 1), false, .05, 4, .05, "×", "componentSpeed")
	}
	if kind == "particles" {
		group = d.T("componentEmitter")
		push("rate", "fx.rate", "number", store.Num(action["rate"], 1), true, -4, 4, .05, "×", "componentRate")
		count := store.Num(action["count"], 42)
		push("count", "fx.count", "number", count, true, 1, min(20000, max(160, 3*count)), 1, "", "")
		push("trail", "fx.trail", "number", store.Num(action["trail"], .038), true, 0, 1, .001, "", "")
		push("amount", "fx.amount", "number", store.Num(action["amount"], 5), true, .5, 30, .5, "px", "")
		push("intensity", "fx.intensity", "number", store.Num(action["intensity"], 1), true, 0, 1, .01, "", "")
		if action["effect"] != "trail" {
			push("feather", "fx.feather", "number", store.Num(action["feather"], 3), true, 0, 16, .5, "px", "")
		}
	} else {
		group = d.T("componentVisual")
		if action["amount"] != nil {
			push("amount", "fx.amount", "number", action["amount"], false, 0, 100, .1, "", "")
		}
		if action["intensity"] != nil {
			push("intensity", "fx.intensity", "number", action["intensity"], false, 0, 2, .01, "", "")
		}
		if action["feather"] != nil {
			push("feather", "fx.feather", "number", action["feather"], false, 0, 24, .5, "px", "")
		}
	}
	for _, key := range []string{"color", "endColor"} {
		v := store.Str(action[key])
		if v == "" && kind == "particles" && key == "color" {
			v = "#5acbef"
		}
		if strings.HasPrefix(v, "#") && (len(v) == 4 || len(v) == 7 || len(v) == 9) {
			push(key, "fx."+key, "color", v, false, 0, 0, 0, "", "")
		}
	}
	return choices
}
