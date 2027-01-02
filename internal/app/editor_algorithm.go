package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func (e *nativeEditor) lessonInspector() {
	if e.cv == nil || e.h.doc == nil || e.h.doc.Visible().Book == nil {
		return
	}
	sc := e.h.doc.Visible().Book.Get("scenes", e.cv.Navigator.Scene)
	p := e.h.prefs
	if len(store.List(sc["composites"])) > 0 {
		p.ToolAction("layers", p.T("compositeEditor"), e.cv.ReadOnly, func() { e.tool("compositeEditor") })
	}
	if len(store.List(sc["simulations"])) > 0 {
		p.ToolAction("timeline", p.T("dynamicsEditor"), e.cv.ReadOnly, func() { e.tool("dynamicsEditor") })
	}
	if len(store.List(sc["generators"])) > 0 {
		p.ToolAction("settings", p.T("ruleEditor"), e.cv.ReadOnly, func() { e.tool("ruleEditor") })
	}
	if e.hasTerms(sc) {
		p.ToolAction("equation", p.T("termEditor"), e.cv.ReadOnly, e.openTerms)
	}
	if cfg := store.Obj(sc["algorithmComparison"]); cfg != nil {
		p.ToolAction("settings", p.T("algorithmCompareEdit"), e.cv.ReadOnly, e.editAlgorithmPair)
		e.navHint(p.T("algorithmAlign." + store.Str(cfg["alignment"])))
	}
	if m := store.Obj(sc["algorithm"]); m != nil {
		p.ToolAction("settings", p.T("algorithmEditor"), e.cv.ReadOnly, e.openAlgorithm)
		e.navHint(fmt.Sprintf(p.T("algorithmOverview"), len(store.List(m["input"])), len(store.List(m["events"])), len(store.List(sc["steps"]))))
	}
	if len(store.List(sc["diagrams"])) > 0 && (len(e.selection) == 0 || e.selectedComponent(e.selection) == nil) {
		target := ""
		if len(e.selection) == 1 {
			target = e.selection[0]
		}
		p.ToolAction("equation", p.T("diagramEditor"), e.cv.ReadOnly, func() { e.openDiagram(target) })
	}
}
func algorithmTokens(s string) []string {
	return strings.FieldsFunc(s, func(c rune) bool { return strings.ContainsRune(",，、;； \n\t\r", c) })
}
func parseAlgorithmInput(s string) ([]any, error) {
	parts := algorithmTokens(s)
	if len(parts) == 0 || len(parts) > 16 {
		return nil, errors.New("ALGORITHM_LIMIT")
	}
	items := []any{}
	for _, p := range parts {
		id, v, keyed := strings.Cut(p, "=")
		if !keyed {
			v = id
		}
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || n < -999 || n > 999 {
			return nil, errors.New("INVALID_RANGE")
		}
		var val any = float64(n)
		if keyed {
			val = O{"id": id, "value": val}
		}
		items = append(items, val)
	}
	return items, nil
}
func (e *nativeEditor) openAlgorithm() {
	d := e.newDialog("algorithmEditor", 630)
	model := store.Obj(d.local()["algorithm"])
	if model == nil {
		return
	}
	d.ok = d.T("algorithmUse")
	d.build = func() {
		mode := d.enum("algorithmMode", store.Str(model["kind"]), "insertion bubble trace", "algorithm.")
		input := d.area("algorithmInput", store.AlgorithmInputText(d.local()), 65, false)
		d.hint(d.T("algorithmInputHint"))
		grant := d.flag("algorithmComputeGrant", false)
		route := store.Str(model["route"])
		custom := vals(store.List(model["stops"]))
		if len(custom) > 0 {
			route = "custom"
		} else {
			for _, v := range store.List(model["events"]) {
				custom = append(custom, recID(store.Obj(v)))
			}
		}
		pace := d.enum("algorithmRoute", route, "full brief custom", "algorithm.")
		var stops, source *inputValue
		ui.Dynamic(func() {
			if pace.Get() == "custom" {
				stops = d.area("algorithmEventsIDs", strings.Join(custom, ", "), 96, false)
			}
		})
		ui.Dynamic(func() {
			if mode.Get() == "trace" {
				d.hint(d.T("algorithmFresh"))
				source = d.jsonArea("algorithmEvents", model["events"], 174)
			}
		})
		request := func() (O, error) {
			rows, err := parseAlgorithmInput(input.Peek())
			if err != nil {
				return nil, errors.New(d.T("algorithmHelp"))
			}
			command := O{"type": "rebuild_algorithm", "scene_id": d.scene, "kind": mode.Peek(), "input": rows, "route": pace.Peek()}
			if pace.Peek() == "custom" {
				list := algorithmTokens(stops.Peek())
				if len(list) == 0 {
					return nil, errors.New(d.T("algorithmEventsIDs"))
				}
				command["route"] = "full"
				command["stops"] = normalizeData[[]any](list)
			}
			if mode.Peek() == "trace" {
				var events []any
				if len(source.Peek()) > 2<<20 || json.Unmarshal([]byte(source.Peek()), &events) != nil {
					return nil, errors.New(d.T("algorithmFresh"))
				}
				if store.Digest(events) == store.Digest(model["events"]) && store.Digest(rows) != store.Digest(model["input"]) {
					return nil, errors.New(d.T("algorithmFresh"))
				}
				command["events"] = events
			}
			return compose.Algorithm(context.Background(), d.deck(), command, compose.Local(), grant.Peek())
		}
		d.draft = func() ([]any, O, error) {
			c, err := request()
			if err != nil {
				return nil, nil, err
			}
			next, err := store.RebuildAlgorithm(d.local(), c)
			if err != nil {
				return nil, nil, err
			}
			c["accept_candidate"] = next.Digest
			return []any{c}, nil, nil
		}
		d.apply = func() error {
			c, err := request()
			if err != nil {
				return err
			}
			return d.reviewAlgorithm(c)
		}
	}
	d.show()
}
func (d *editDialog) reviewAlgorithm(cmd O) error {
	r := d.h.doc.Read()
	if r.Revision != d.rev {
		return errors.New("CONFLICT")
	}
	preview := store.PreviewAlgorithm
	if cmd["type"] == "rebuild_generator" {
		preview = store.PreviewGenerator
	}
	proposal, info, err := preview(r.Plan, cmd)
	if err != nil {
		return err
	}
	if info["requires_review"] != true {
		return d.commit(cmd)
	}
	original, err := r.InspectScene(d.scene)
	if err != nil {
		return err
	}
	next, err := proposal.InspectScene(d.scene)
	if err != nil {
		return err
	}
	view := d.newDialog("algorithmReview", 980)
	view.ok = view.T("algorithmAccept")
	view.cancelKey = "algorithmKeep"
	view.build = func() {
		view.hint(view.T("algorithmConflict"))
		view.hint(strings.Join(info["review"].([]string), " · "))
		view.planPlayer(original, next, d.cv.Index)
	}
	view.apply = func() error {
		if view.h.doc.Read().Revision != d.rev {
			return errors.New("CONFLICT")
		}
		return view.commit(store.With(cmd, O{"accept_candidate": info["candidate_digest"]}))
	}
	view.show()
	return nil
}

func (e *nativeEditor) editAlgorithmPair() {
	d := e.newDialog("algorithmCompareEdit", 630)
	sc := d.local()
	cfg := store.Obj(sc["algorithmComparison"])
	views := store.List(sc["views"])
	if len(views) != 2 || cfg == nil {
		return
	}
	first := store.Find(d.deck(), "scenes", store.Str(store.Obj(views[0])["sceneId"]))
	d.ok = d.T("algorithmUse")
	d.build = func() {
		input := d.area("algorithmInput", store.AlgorithmInputText(first), 65, false)
		d.hint(d.T("algorithmInputHint"))
		grant := d.flag("algorithmComputeGrant", false)
		align := d.enum("algorithmSync", store.Str(cfg["alignment"]), "move compare", "algorithmAlign.")
		d.hint(d.T("algorithmPairHint"))
		request := func() (O, error) {
			rows, err := parseAlgorithmInput(input.Peek())
			if err != nil {
				return nil, errors.New(d.T("algorithmHelp"))
			}
			return compose.Algorithm(context.Background(), d.deck(), O{"type": "rebuild_algorithm", "scene_id": d.scene, "alignment": align.Peek(), "input": rows}, compose.Local(), grant.Peek())
		}
		d.draft = func() ([]any, O, error) {
			cmd, err := request()
			if err != nil {
				return nil, nil, err
			}
			_, info, err := store.PreviewAlgorithm(d.h.doc.Read().Plan, cmd)
			if err != nil {
				return nil, nil, err
			}
			cmd["accept_candidate"] = info["candidate_digest"]
			return []any{cmd}, nil, nil
		}
		d.apply = func() error {
			cmd, err := request()
			if err != nil {
				return err
			}
			return d.reviewAlgorithm(cmd)
		}
	}
	d.show()
}
