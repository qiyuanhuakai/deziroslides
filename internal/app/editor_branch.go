package app

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// A branch is a resolved view of one step. Keep it out of editMoment, so a
// document undo cannot resurrect a simulation the author already reset.
type editBranch struct {
	state        O
	stamp, label string
}

func branchStamp(v *CanvasView) string {
	meta := store.Obj(v.Plan.Doc["meta"])
	scene := store.Obj(store.Obj(meta["x-scenes"])[v.Navigator.Scene])
	return store.Digest([]any{meta["x-variables"], meta["x-links"], scene["events"], scene["controls"], scene["variables"], scene["layers"], scene["bindings"], scene["simulations"], scene["composites"], scene["views"], scene["stages"], scene["namedViews"]})
}
func (c *editClock) forgetBranch() {
	delete(c.branches, c.address)
	c.branch = nil
}
func (c *editClock) restoreBranch(v *CanvasView) {
	c.branch = c.branches[c.address]
	if c.branch == nil {
		return
	}
	if c.branch.stamp != branchStamp(v) {
		c.forgetBranch()
		return
	}
	// Step insertions can renumber a retained scene without changing its ID.
	if int(store.Num(c.branch.state["index"], -1)) != v.Index {
		b := *c.branch
		b.state = maps.Clone(b.state)
		b.state["index"] = v.Index
		b.state["local"] = store.With(store.Obj(b.state["local"]), O{"step": v.Index})
		c.branch = &b
		c.branches[c.address] = &b
	}
	c.enabled = true
}
func (e *nativeEditor) editPosition() float64 {
	if e.inTime() {
		return float64(e.clock.ms)
	}
	return math.Inf(1)
}
func (e *nativeEditor) editOptions(i int, opts O) O {
	if b := e.clock.branch; b != nil && e.cv != nil && e.cv.Index == i && e.clock.revision == e.cv.Revision {
		opts["explore"] = b.state
	}
	return opts
}

func canEditBranch(f *stage.Frame) bool {
	return f != nil && store.Obj(store.Obj(f.Preview["branch"])["state"]) != nil
}
func (e *nativeEditor) editBranchAt(f *stage.Frame, rev uint64) error {
	if !canEditBranch(f) || e.cv == nil || e.cv.Revision != rev || e.h.doc.Read().Revision != rev {
		return outputProblem("CONFLICT")
	}
	raw := store.Obj(f.Preview["branch"])
	state := store.Obj(raw["state"])
	sid := store.Str(store.Obj(state["local"])["sceneId"])
	index := int(store.Num(state["index"], -1))
	if sid == "" || sid != store.Str(f.Preview["scene_id"]) || index < 0 || !e.prepareSeek() || e.cv.Revision != rev {
		return outputProblem("CONFLICT")
	}
	if e.cv.Navigator.Scene != sid {
		if err := e.h.act("page.locate", jsonText(O{"scene": sid, "step": index})); err != nil {
			return err
		}
	} else if e.cv.Index != index {
		if err := e.h.act("seek", strconv.Itoa(index)); err != nil {
			return err
		}
	}
	if e.cv == nil || e.cv.Navigator.Scene != sid || e.cv.Index != index || e.cv.Revision != rev {
		return outputProblem("CONFLICT")
	}
	var vars []string
	for k, v := range store.Obj(f.Preview["variables"]) {
		vars = append(vars, fmt.Sprintf("%s = %v", k, v))
	}
	slices.Sort(vars)
	labels := []string{sid}
	if id := store.Str(f.Preview["stage_id"]); id != "" {
		labels = append(labels, id)
	}
	labels = append(labels, vars...)
	b := &editBranch{state: state, stamp: branchStamp(e.cv), label: strings.Join(labels, "   ·   ")}
	c := &e.clock
	prev := c.branch
	c.branch = b
	c.drawn = drawnMoment{}
	if !e.drawMoment(int(math.Round(store.Num(raw["ms"], 0)))) {
		c.branch = prev
		e.sample(math.Inf(1), nil)
		return outputProblem("PREVIEW_FAILED")
	}
	if c.branches == nil {
		c.branches = make(map[timeAddress]*editBranch)
	}
	c.branches[c.address] = b
	e.plane.Focus()
	return nil
}
func (e *nativeEditor) resetBranch() {
	if e.clock.branch == nil {
		return
	}
	if e.cv.Index == 0 {
		e.contentView()
		return
	}
	if !e.prepareSeek() {
		return
	}
	c := &e.clock
	prev := c.branch
	c.branch = nil
	c.drawn = drawnMoment{}
	if e.drawMoment(c.ms) {
		c.forgetBranch()
	} else {
		c.branch = prev
		c.signal()
	}
}
func (e *nativeEditor) branchBar() {
	branch := ui.NewMemo(func() *editBranch {
		e.clock.changed.Get()
		if e.previewing.Get() || e.sort.Get() {
			return nil
		}
		return e.clock.branch
	})
	ui.Dynamic(func() {
		b := branch.Get()
		if b == nil {
			return
		}
		p := e.h.prefs
		ui.Row().Style(centeredRow, p.Chrome(), s.NoShrink(true), s.Padding(3, 8)).Children(func() {
			ui.Text(p.T("branchTitle")).Style(s.FontWeight(s.Bold), s.FontSize(13), s.SingleLine(true))
			ui.Text(b.label).Style(fillRest, s.SingleLine(true), s.FontSize(13)).Tooltip(b.label + "\n" + p.T("branchHelp"))
			if len(store.List(store.Obj(b.state["local"])["simulationInputs"])) > 0 && !e.cv.ReadOnly {
				p.ToolAction("save", p.T("branchKeep"), false, func() {
					if b != e.clock.branch || branchStamp(e.cv) != b.stamp {
						e.notify(p.T("conflict"))
						return
					}
					r := e.h.doc.Read()
					cmds, err := store.CommitSimulationInputs(store.Find(r.Doc, "scenes", e.h.sceneID), store.List(store.Obj(b.state["local"])["simulationInputs"]))
					if err == nil {
						err = e.h.act("page.commands", jsonText(O{"revision": e.cv.Revision, "scene": e.h.sceneID, "commands": cmds}))
					}
					if err != nil {
						e.fail(err)
					} else {
						e.resetBranch()
					}
				}).Tooltip(p.T("branchKeepTip"))
			}
			p.ToolKey(p.T("branchLeave"), false, e.resetBranch).Tooltip(p.T("branchHelp"))
		})
	})
}
