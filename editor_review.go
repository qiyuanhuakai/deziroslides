package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type proposalView struct {
	*editDialog
	list          []O
	proposal      *store.Proposal
	scene         string
	selected      []string
	decisions     O
	comparison    *store.Comparison
	before, after *store.Plan
	conflicts     []O
	repairs       []O
	diagnostics   O
	redraw        *ui.Signal[int]
	requested     O
}

func (d *editDialog) proposals() {
	d.title = d.T("proposalEditor")
	d.width = 888
	v := &proposalView{editDialog: d, scene: d.scene, requested: store.Obj(d.request["extra"]), redraw: ui.NewSignal(0)}
	d.build = func() {
		ui.Watch(d.dialogOpen.Get, func(open, _ bool) {
			if open {
				v.run("list", nil)
			}
		})
		ui.Dynamic(func() { v.redraw.Get(); v.body() })
	}
	d.footer = func() {
		v.redraw.Get()
		busy := d.busy.Peek()
		if v.proposal == nil {
			d.Button(d.T("reviewRefresh"), false, busy, func() { v.run("list", nil) })
			return
		}
		disabled := len(v.selected) == 0 || busy
		d.Button(d.T("reviewRefresh"), false, disabled, func() { v.run("compare", nil) })
		d.Button(d.T("reviewDiagnostic"), false, disabled || v.comparison == nil || v.comparison.Plan == nil, func() { v.run("diagnose", nil) })
		d.Button(d.T("reviewAccept"), true, disabled || d.h.readonly || v.proposal.Task.Mode == "suggest" || v.comparison == nil || v.comparison.Digest == "", func() { v.run("accept", nil) })
	}
}

func (v *proposalView) change() {
	v.comparison = nil
	v.before = nil
	v.after = nil
	v.diagnostics = nil
	v.repairs = nil
	v.err.Set("")
	v.redraw.Set(v.redraw.Peek() + 1)
}
func (v *proposalView) run(action string, more O) {
	if v.busy.Peek() {
		return
	}
	args := O{"revision": v.rev, "groups": v.selected, "decisions": v.decisions, "scene": v.scene}
	if item := v.proposal; item != nil {
		args["id"] = item.ID
		args["digest"] = item.Digest
		if action == "discard" {
			args["groups"] = item.All()
		}
	}
	if v.comparison != nil {
		args["reviewDigest"] = v.comparison.Digest
	}
	for k, x := range more {
		args[k] = x
	}
	payload := jsonText(args)
	var result O
	rev := v.redraw.Peek()
	v.async(func() error {
		var err error
		result, err = v.api.Reviews(action, payload)
		return err
	}, func() {
		switch action {
		case "list":
			v.list, _ = result["proposals"].([]O)
			v.proposal = nil
			v.change()
			if wanted := store.Str(v.requested["proposal"]); wanted != "" {
				for _, row := range v.list {
					if row["proposal_id"] == wanted && row["digest"] == v.requested["digest"] {
						v.load(row)
						return
					}
				}
				v.requested = nil
				v.report(errors.New(v.T("navProposalChanged")))
			} else if len(v.list) > 0 {
				v.load(v.list[0])
			}
			return
		case "load":
			proposal, ok := result["proposal"].(*store.Proposal)
			if !ok {
				v.report(errors.New("REVIEW_REQUIRED"))
				return
			}
			requested := store.Str(v.requested["group"])
			if requested != "" && (!slices.Contains(proposal.All(), requested) || proposal.ID != v.requested["proposal"] || proposal.Digest != v.requested["digest"]) {
				v.requested = nil
				v.proposal = nil
				v.change()
				v.report(errors.New(v.T("navProposalChanged")))
				return
			}
			v.proposal = proposal
			v.decisions = O{}
			v.conflicts = nil
			v.selected = proposal.Reviewable()
			v.requested = nil
			if requested != "" {
				// Review only the chosen group. Show any unmet dependencies
				// and leave the decision to include them to the author.
				v.selected = []string{requested}
			}
			for _, g := range proposal.Groups {
				if requested != "" && g.ID != requested {
					continue
				}
				for _, f := range g.Changes {
					if sid, _ := navPath(f.Path); sid != "" {
						v.scene = sid
						break
					}
				}
			}
			v.selectGroups()
			return
		case "compare":
			if rev != v.redraw.Peek() {
				return
			}
			v.comparison, _ = result["review"].(*store.Comparison)
			v.before, _ = result["before"].(*store.Plan)
			v.after, _ = result["after"].(*store.Plan)
			v.conflicts, _ = result["allConflicts"].([]O)
			if v.comparison != nil && len(v.conflicts) == 0 {
				v.conflicts = v.comparison.Conflicts
			}
			v.diagnostics = nil
		case "diagnose":
			if rev != v.redraw.Peek() {
				return
			}
			v.diagnostics = store.Obj(result["diagnostics"])
		case "repairTargets":
			if rev != v.redraw.Peek() {
				return
			}
			v.repairs = normalizeData[[]O](result["references"])
			if v.repairs == nil {
				v.repairs = []O{}
			}
		case "editGroup":
			v.load(O{"proposal_id": v.proposal.ID, "digest": result["digest"]})
			return
		case "reject", "discard", "accept":
			if result["cacheWarning"] == true {
				v.notify(v.T("reviewCache"))
			}
			v.reviews.Set(0)
			v.dismiss()
			return
		}
		v.redraw.Set(v.redraw.Peek() + 1)
	})
}
func (v *proposalView) load(row O) {
	v.run("load", O{"id": row["proposal_id"], "digest": row["digest"]})
}
func (v *proposalView) body() {
	if len(v.list) == 0 {
		if !v.busy.Peek() {
			v.hint(v.T("reviewEmpty"))
			v.hint(v.T("reviewEmptyHint"))
		}
		return
	}
	p := v.proposal
	if p == nil {
		return
	}
	opts := []desktop.Choice{}
	for _, row := range v.list {
		opts = append(opts, desktop.Choice{ID: store.Str(row["proposal_id"]), Label: fmt.Sprintf("%s   ·   %v %s", cmp.Or(store.Str(row["title"]), store.Str(row["proposal_id"])), row["group_count"], v.T("reviewGroups"))})
	}
	v.Select(v.T("reviewPending"), p.ID, opts, func(id string) {
		for _, row := range v.list {
			if row["proposal_id"] == id {
				v.load(row)
				break
			}
		}
	}).Style(s.Width(s.Fill))
	v.hint(fmt.Sprintf("%s %d   →   %d    ·    %s", v.T("reviewRevision"), p.Base, v.rev, p.Task.Reason))
	ui.Row().Style(centeredRow).Children(func() {
		v.header("reviewGroups")
		v.Button(v.T("reviewChooseAll"), false, false, func() { v.selected = p.All(); v.selectGroups() })
		v.Button(v.T("reviewClear"), false, false, func() { v.selected = nil; v.selectGroups() })
		ui.Box().Style(fillRest)
		if len(v.selected) > 0 {
			v.confirmButton("reviewReject", func() { v.run("reject", nil) })
		}
		v.confirmButton("reviewDiscard", func() { v.run("discard", nil) })
	})
	ui.Column().Style(s.MaxHeight(166), s.Overflow(s.Scroll), s.NoShrink(true), s.Gap(4)).Children(func() {
		for _, g := range p.Groups {
			label := fmt.Sprintf("%s   ·   %d", cmp.Or(g.Title, g.ID), len(g.Changes))
			v.Toggle(label, slices.Contains(v.selected, g.ID), func(on bool) {
				v.selected = slices.DeleteFunc(v.selected, func(k string) bool { return k == g.ID })
				if on {
					v.selected = append(v.selected, g.ID)
				}
				v.selectGroups()
			}).Style(s.Width(s.Fill))
			for _, key := range g.Requires {
				if !slices.Contains(v.selected, key) {
					v.hint(v.T("reviewRequires") + " · " + key)
				}
			}
		}
	})
	if len(v.selected) == 0 {
		v.hint(v.T("reviewEmptyPick"))
		return
	}
	if len(v.selected) == 1 {
		v.repairControls()
	}
	if len(v.conflicts) > 0 {
		v.conflictControls()
	}
	if v.comparison != nil && v.comparison.Plan != nil {
		v.pagePreview()
		for _, warning := range v.comparison.Warnings {
			v.hint(v.T(warning.Code) + "   " + strings.Join(warning.IDs, ", "))
		}
	}
	if v.diagnostics != nil {
		report := store.Obj(v.diagnostics["layout"])
		issues := store.List(report["issues"])
		if len(issues) == 0 {
			v.hint(v.T("reviewOK"))
		} else {
			v.header("reviewIssues")
			ui.Column().Style(s.MaxHeight(135), s.NoShrink(true), s.Overflow(s.Scroll)).Children(func() {
				for _, issue := range issues {
					v.hint(v.evidenceText(store.Obj(issue)))
				}
			})
		}
	}
	v.differences()
}
func (v *proposalView) selectGroups() {
	v.conflicts = nil
	v.decisions = O{}
	v.change()
	if len(v.selected) == 0 {
		return
	}
	for _, g := range v.proposal.Groups {
		if slices.Contains(v.selected, g.ID) {
			for _, dep := range g.Requires {
				if !slices.Contains(v.selected, dep) {
					return
				}
			}
		}
	}
	v.run("compare", nil)
}
func (v *proposalView) pagePreview() {
	options := []desktop.Choice{}
	seen := map[string]bool{}
	for _, source := range []*store.Plan{v.h.doc.Read().Plan, v.comparison.Plan} {
		for _, p := range source.Book.Pages {
			if sid := p.SceneID(); !seen[sid] {
				seen[sid] = true
				options = append(options, desktop.Choice{ID: sid, Label: cmp.Or(p.Title(), p.ID())})
			}
		}
		for _, node := range store.List(source.Doc["scenes"]) {
			if sid := recID(store.Obj(node)); !seen[sid] {
				seen[sid] = true
				options = append(options, desktop.Choice{ID: sid, Label: sid})
			}
		}
	}
	ui.Row().Style(centeredRow).Children(func() {
		v.header("reviewPage")
		v.Select(v.T("reviewPage"), v.scene, options, func(sid string) { v.scene = sid; v.change(); v.run("compare", nil) }).Style(fillRest)
	})
	v.planPlayer(v.before, v.after, v.cv.Index)
}
func (v *proposalView) repairControls() {
	if v.repairs == nil {
		v.Button(v.T("reviewEditGroup"), false, false, func() { v.run("repairTargets", nil) })
		return
	}
	v.hint(v.T("reviewEditHint"))
	values := map[string]*inputValue{}
	for _, ref := range v.repairs {
		label := store.Str(ref["key"])
		if ref["missing"] == true {
			label = v.T("reviewCheckRef") + " · " + label
		}
		v.hint(label)
		values[recID(ref)] = v.listSelect("", "", store.List(ref["choices"]), "reviewKeepRef")
	}
	ui.Row().Style(centeredRow).Children(func() {
		for _, split := range []bool{false, true} {
			label := map[bool]string{true: "reviewSplit", false: "reviewRebind"}[split]
			v.Button(v.T(label), false, false, func() {
				m := O{}
				for k, f := range values {
					if f.Peek() != "" {
						m[k] = f.Peek()
					}
				}
				v.run("editGroup", O{"mapping": m, "split": split})
			})
		}
	})
}
func (v *proposalView) conflictControls() {
	v.header("reviewConflicts")
	for _, c := range v.conflicts {
		path := store.Str(c["path"])
		choice := store.Obj(v.decisions[path])
		ui.Text(path).Style(s.FontWeight(s.Bold), s.FontSize(13)).Selectable()
		for _, k := range []string{"base", "current", "proposed"} {
			label := v.T(map[string]string{"base": "reviewOriginal", "current": "reviewCurrent", "proposed": "reviewCandidate"}[k])
			v.hint(label + "   " + reviewValue(c[k]))
		}
		menu := "=reviewChoose current=reviewKeep"
		if c["deleted"] != true {
			menu += " proposed=reviewTake manual=reviewManual"
		}
		mode := v.selectEnum("", store.Str(choice["use"]), menu)
		ui.Dynamic(func() {
			k := mode.Get()
			var manual *inputValue
			if k == "manual" {
				value := c["proposed"]
				if choice["use"] == "manual" {
					value = choice["value"]
				}
				manual = v.jsonArea("reviewManual", value, 80)
			}
			v.Button(v.T("reviewChoose"), false, k == "", func() {
				action := O{"use": k}
				if k == "manual" {
					var value any
					if json.Unmarshal([]byte(manual.Peek()), &value) != nil {
						v.report(errors.New(v.T("invalid")))
						return
					}
					action["value"] = value
				}
				v.decisions[path] = action
				v.change()
				v.run("compare", nil)
			})
		})
	}
}

func reviewValue(value any) string {
	if value == nil {
		return "—"
	}
	text := []rune(valText(value))
	if len(text) > 440 {
		return string(text[:440]) + "…"
	}
	return string(text)
}
func (v *proposalView) differences() {
	v.header("reviewAll")
	search := v.field("reviewSearch", "")
	var filter, origin *inputValue
	v.pair(func() {
		filter = v.pick("reviewFilter", "reviewAll", v.choices("reviewAll", "reviewChanged", "reviewMotion", "reviewOrder", "reviewPreferred", "reviewControls"))
	}, func() {
		origin = v.selectEnum("reviewFrom", "", "=reviewAll human=semOrigin.human ai=semOrigin.ai template=semOrigin.template layout=semOrigin.layout unknown=semOrigin.unknown")
	})
	ui.Dynamic(func() {
		query := strings.ToLower(strings.TrimSpace(search.Get()))
		mode, source := filter.Get(), origin.Get()
		n := 0
		ui.Column().Style(s.MaxHeight(275), s.NoShrink(true), s.Overflow(s.Scroll), s.Gap(5)).Children(func() {
			for _, g := range v.proposal.Groups {
				if !slices.Contains(v.selected, g.ID) {
					continue
				}
				for _, diff := range g.Changes {
					if source != "" && cmp.Or(diff.PreviousOrigin, "unknown") != source {
						continue
					}
					if query != "" && !strings.Contains(strings.ToLower(g.Title+" "+diff.Path+" "+reviewValue(diff.After)+" "+reviewValue(diff.Before)), query) {
						continue
					}
					switch mode {
					case "reviewPreferred":
						if diff.Protection != "prefer" {
							continue
						}
					case "reviewOrder":
						if !strings.Contains(diff.Path, "#order") {
							continue
						}
					case "reviewMotion":
						if !strings.Contains(diff.Path, "/steps") && !strings.Contains(diff.Path, "motion") {
							continue
						}
					case "reviewControls":
						if !strings.Contains(diff.Path, "/controls") && !strings.Contains(diff.Path, "/events") {
							continue
						}
					case "reviewChanged":
						if diff.Added || diff.Removed {
							continue
						}
					}
					n++
					line := cmp.Or(g.Title, g.ID) + "  ·  " + diff.Path
					ui.Text(line).Style(s.FontWeight(s.Bold), s.FontSize(13)).Selectable()
					a, b := reviewValue(diff.Before), reviewValue(diff.After)
					if diff.Added {
						a = v.T("reviewAdded")
					}
					if diff.Removed {
						b = v.T("reviewDeleted")
					}
					v.pair(func() { v.hint(a) }, func() { v.hint(b) })
					v.hint(v.T("semOrigin."+cmp.Or(diff.PreviousOrigin, "unknown")) + " → " + v.T("semOrigin."+cmp.Or(diff.Origin, "ai")) + "   " + diff.Reason)
					ui.Divider()
				}
			}
			if n == 0 {
				v.hint(v.T("reviewNone"))
			}
		})
	})
}
