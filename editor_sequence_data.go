package main

import (
	"errors"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (t *motionTimeline) dataMotion(l *seqLane) {
	var id string
	if l != nil {
		id = l.owner
	} else if len(t.selection) == 1 {
		id = t.selection[0]
	}
	o := t.cv.Plan.At(t.source).S.Elements[id]
	data := store.Obj(o["x-dataset"])
	rows, columns := store.List(data["rows"]), store.List(data["columns"])
	if len(rows) == 0 || len(columns) == 0 {
		t.warn("seqNoData")
		return
	}
	d := t.newDialog("seqData", 505)
	d.build = func() {
		modes := "rows columns"
		if o["x-kind"] == "chart" {
			modes += " grow"
		}
		if l != nil && l.kind == "dataMorph" {
			modes += " dataMorph"
		}
		mode := "rows"
		delay := 95.
		if l != nil && slices.Contains(strings.Fields(modes), l.kind) {
			mode = l.kind
			delay = store.Num(l.spec["staggerMs"], delay)
		}
		effects := []desktop.Choice{}
		for _, k := range strings.Fields(modes) {
			label := (&seqLane{kind: k}).visualName(t)
			effects = append(effects, desktop.Choice{ID: k, Label: label})
		}
		kind := d.pick("seqData", mode, effects)
		gap := d.num("seqGap", delay)
		series := []desktop.Choice{{ID: "", Label: t.msg("seqAll")}}
		for _, v := range columns {
			col := store.Obj(v)
			series = append(series, desktop.Choice{ID: recID(col), Label: componentName(col)})
		}
		original := ""
		if l != nil {
			original = store.Str(l.raw["columnId"])
		}
		seriesID := d.pick("seqMeasure", original, series)
		d.hint(t.msg("seqDataHint"))
		var list *inputValue
		ui.Dynamic(func() {
			names := rows
			if kind.Get() == "columns" {
				names = columns
			}
			values := valsFromRecords(names)
			if l != nil && l.kind == kind.Get() && len(store.List(l.raw["dataOrder"])) > 0 {
				values = vals(store.List(l.raw["dataOrder"]))
			}
			list = d.area("seqOrder", strings.Join(values, "\n"), 148, false)
		})
		d.apply = func() error {
			if t.cv.Revision != d.rev {
				return errors.New("CONFLICT")
			}
			ms, err := d.integer(gap, 0, 600000)
			if err != nil {
				return err
			}
			keys := []string{}
			names := rows
			if kind.Peek() == "columns" {
				names = columns
			}
			for _, s := range strings.Split(list.Peek(), "\n") {
				if s == "" {
					continue
				}
				if slices.Contains(keys, s) || lookup(names, s) == nil {
					return errors.New(t.msg("seqBadOrder"))
				}
				keys = append(keys, s)
			}
			if len(keys) == 0 || len(keys) > 1024 {
				return errors.New(t.msg("seqBadOrder"))
			}
			patch := O{"kind": kind.Peek(), "staggerMs": ms, "dataOrder": keys, "ease": "smooth"}
			if k := seriesID.Peek(); k != "" && (kind.Peek() == "grow" || kind.Peek() == "dataMorph") {
				patch["columnId"] = k
			}
			if l != nil && slices.Contains(strings.Fields(modes), l.kind) {
				c := l.patch(patch, "index", "rowId", "columnId", "partKey")
				return t.apply([]any{c}, "", d.rev)
			}
			patch["version"] = 1
			patch["targets"] = []string{id}
			patch["durationMs"] = min(600000, 400+ms*(len(keys)-1))
			t.insert([]O{patch}, false)
			if msg := t.notice.Peek(); msg != "" {
				return errors.New(msg)
			}
			return nil
		}
	}
	d.show()
}
func valsFromRecords(rows []any) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, recID(store.Obj(row)))
	}
	return out
}
