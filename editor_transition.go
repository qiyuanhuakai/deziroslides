package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (d *editDialog) transitionEditor() {
	current := d.slide()
	spec := store.Obj(current["transition"])
	ids := normalizeData[[]string](d.extra()["slides"])
	if len(ids) == 0 {
		ids = []string{d.page}
	}
	var kind, ms, direction, previous *inputValue
	var lock, override *ui.Signal[bool]
	var selection func() []string
	pairs := slices.Clone(store.List(spec["matches"]))
	d.build = func() {
		pages := d.pages()
		from := []desktop.Choice{}
		first := ""
		for i, page := range pages {
			if page.ID == d.page {
				if i > 0 {
					first = pages[i-1].ID
				}
				continue
			}
			from = append(from, desktop.Choice{ID: page.ID, Label: fmt.Sprintf("%02d   %s", page.Number, page.Title)})
		}
		d.pair(func() {
			kind = d.selectEnum("transition", cmp.Or(store.Str(spec["type"]), "cut"), "cut fade slide cover=fx.cover morph pushIn pullOut")
		}, func() {
			value := 350.
			if spec["type"] == "morph" {
				value = 600
			}
			if spec["type"] != "cut" {
				value = store.Num(spec["duration"], value)
			}
			ms = d.num("duration", value)
		})
		watchChange(kind.Get, func(k, old string) {
			if k == "morph" && ms.Peek() == "350" {
				ms.Set("600")
			} else if old == "morph" && ms.Peek() == "600" {
				ms.Set("350")
			}
		})
		showWhen(func() bool { return kind.Get() == "cover" || kind.Get() == "slide" }, func() {
			direction = d.enum("fx.direction", cmp.Or(store.Str(spec["direction"]), "left"), "left right up down", "fx.")
		})
		d.pair(func() { lock = d.flag("motionLock", spec["locked"] == true) }, func() { override = d.flag("fx.includeLocked", false) })
		if first == "" {
			d.hint(d.T("fx.firstPage"))
			if len(from) > 0 {
				first = from[0].ID
			}
		}
		previous = ui.NewSignal("")
		if first != "" {
			previous = d.pick("fx.sourcePage", first, from)
			showWhen(func() bool { return kind.Get() == "morph" }, func() {
				ui.Dynamic(func() { d.transitionLinks(previous.Get(), &pairs) })
			})
		}
		d.header("fx.pages")
		ui.Column().Style(s.Overflow(s.Scroll), s.MaxHeight(180), s.Gap(4)).Children(func() {
			rows := []any{}
			for _, p := range pages {
				rows = append(rows, O{"id": p.ID, "title": fmt.Sprintf("%d   %s", p.Number, p.Title)})
			}
			selection = d.setOf(rows, ids, componentName)
		})
	}
	d.transaction(func() ([]any, O, error) {
		duration := 0
		if kind.Peek() != "cut" {
			var err error
			duration, err = d.integer(ms, 0, 600000)
			if err != nil {
				return nil, nil, err
			}
		}
		var commands []any
		for _, id := range selection() {
			orig := store.Obj(store.Find(d.deck(), "slides", id)["transition"])
			if orig["locked"] == true && !override.Peek() {
				continue
			}
			next := store.With(orig, O{"type": kind.Peek(), "locked": lock.Peek(), "duration": duration, "direction": direction.Peek()})
			if id == d.page && (len(pairs) > 0 || spec["matches"] != nil) {
				next["matches"] = append([]any{}, pairs...)
			}
			commands = append(commands, updateSlide(id, O{"transition": next}))
		}
		if len(commands) == 0 {
			return nil, nil, errors.New(d.T("fx.noChange"))
		}
		return commands, O{"previewFrom": previous.Peek()}, nil
	})
}

func (d *editDialog) transitionLinks(from string, pairs *[]any) {
	source := store.Find(d.deck(), "scenes", store.Str(store.Find(d.deck(), "slides", from)["sceneId"]))
	objects := store.Definitions(source)
	targets := store.Definitions(d.local())
	var choices []desktop.Choice
	for _, o := range objects {
		if o["type"] != "edge" {
			choices = append(choices, desktop.Choice{ID: recID(o), Label: d.elementTitle(o)})
		}
	}
	if len(choices) == 0 || len(targets) == 0 {
		d.hint(d.T("fx.noMatching"))
		return
	}
	offers, e := stage.AuthorMotion("matches", O{"from": objects, "to": targets})
	if e != nil {
		d.report(e)
		return
	}
	all := map[string]O{}
	for _, v := range store.List(offers["offers"]) {
		o := store.Obj(v)
		all[store.Str(o["from"])] = o
	}
	picked := d.pick("fx.track", choices[0].ID, choices)
	rev := ui.NewSignal(0)
	active := func(id string) string {
		dest := ""
		if offer := all[id]; offer["stable"] == true {
			dest = store.Str(offer["to"])
		}
		for _, v := range *pairs {
			q := store.Obj(v)
			if q["slideId"] != from {
				continue
			}
			if q["from"] == id {
				if q["disabled"] == true {
					return ""
				}
				return store.Str(q["to"])
			}
			if q["to"] == dest && q["disabled"] != true {
				dest = ""
			}
		}
		return dest
	}
	updatePair := func(id, to string) {
		src := store.Definition(source, id)
		if src == nil {
			return
		}
		dest := active(id)
		if to != "" {
			if !canLinkObjects(src, store.Definition(d.local(), to)) {
				d.err.Set(d.T("seqPairType"))
				return
			}
			for _, q := range *pairs {
				item := store.Obj(q)
				if item["slideId"] == from && item["from"] != id && item["to"] == to && item["disabled"] != true {
					d.err.Set(d.T("seqDuplicatePair"))
					return
				}
			}
		}
		d.err.Set("")
		list := slices.DeleteFunc(slices.Clone(*pairs), func(x any) bool {
			q := store.Obj(x)
			return q["slideId"] == from && q["from"] == id
		})
		if to != "" || dest != "" {
			list = append(list, O{"slideId": from, "from": id, "to": cmp.Or(to, dest), "disabled": to == ""})
		}
		*pairs = list
		rev.Set(rev.Peek() + 1)
	}
	d.transitionCanvas(recID(source), d.scene, picked, rev, active, updatePair)
	ui.Dynamic(func() {
		rev.Get()
		id := picked.Get()
		offer := all[id]
		if offer != nil {
			tag := "fx.suggest"
			if offer["stable"] == true {
				tag = "fx.stable"
			} else if offer["ambiguous"] == true {
				tag = "fx.ambiguous"
			}
			d.hint(fmt.Sprintf("%s  ·  %s  ·  %.0f", d.T(tag), d.elementTitle(store.Definition(d.local(), store.Str(offer["to"]))), store.Num(offer["score"], 0)))
		}
		dest := active(id)
		opts := []desktop.Choice{{ID: "", Label: d.T("fx.notLinked")}}
		src := store.Definition(source, id)
		for _, v := range targets {
			if canLinkObjects(src, v) {
				opts = append(opts, desktop.Choice{ID: recID(v), Label: d.elementTitle(v)})
			}
		}
		update := func(to string) { updatePair(id, to) }
		d.Select(d.T("fx.to"), dest, opts, update)
		ui.Row().Style(centeredRow).Children(func() {
			d.Button(d.T("fx.link"), false, offer == nil || offer["to"] == dest, func() { update(store.Str(offer["to"])) })
			d.Button(d.T("fx.cancelLink"), false, dest == "", func() { update("") })
		})
		var summary []string
		for _, raw := range *pairs {
			o := store.Obj(raw)
			if o["slideId"] == from && o["disabled"] != true {
				summary = append(summary, store.Str(o["from"])+" → "+store.Str(o["to"]))
			}
		}
		d.hint(strings.Join(summary, "    "))
	})
}
