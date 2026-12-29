package ui

import (
	"math"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Workspace settings are local application state. They contain no document
// identity, selections, proposal content or paths to user files.
type PanelLayout struct {
	Left           string  `json:"left"`
	Right          string  `json:"right"`
	LeftWidth      float32 `json:"leftWidth"`
	RightWidth     float32 `json:"rightWidth"`
	FoldLeft       bool    `json:"foldLeft,omitempty"`
	HideRight      bool    `json:"hideRight,omitempty"`
	NotesExpanded  bool    `json:"notesExpanded,omitempty"`
	StepsCollapsed bool    `json:"stepsCollapsed,omitempty"`
	NavigatorRight bool    `json:"navigatorRight,omitempty"`
	ToolsPinned    bool    `json:"toolsPinned,omitempty"`
	ToolsOff       bool    `json:"toolsOff,omitempty"`
	TimelineTop    bool    `json:"timelineTop,omitempty"`
}

type WorkspaceProfiles struct {
	Custom []NamedWorkspace `json:"custom,omitempty"`
	Active string           `json:"active"`
	Edit   PanelLayout      `json:"edit"`
	Motion PanelLayout      `json:"motion"`
	Review PanelLayout      `json:"review"`
}

const (
	EditWorkspace   = "edit"
	MotionWorkspace = "motion"
	ReviewWorkspace = "review"
)

var workspaceKeys = []string{EditWorkspace, MotionWorkspace, ReviewWorkspace}

func defaultsFor(key string) PanelLayout {
	switch key {
	case MotionWorkspace:
		return PanelLayout{Left: "treeNav", Right: "motion", LeftWidth: 237, RightWidth: 352, NotesExpanded: true}
	case ReviewWorkspace:
		return PanelLayout{Left: "reviewNav", Right: "reviewPanel", LeftWidth: 268, RightWidth: 328, StepsCollapsed: true}
	default:
		return PanelLayout{Left: "slidesNav", Right: "properties", LeftWidth: 184, RightWidth: defaultInspector}
	}
}

func (book *WorkspaceProfiles) layout(key string) *PanelLayout {
	if i := book.find(key); i >= 0 {
		return &book.Custom[i].Layout
	}
	switch key {
	case MotionWorkspace:
		return &book.Motion
	case ReviewWorkspace:
		return &book.Review
	default:
		return &book.Edit
	}
}

func normalizeLayout(key string, l PanelLayout) PanelLayout {
	d := defaultsFor(key)
	if l == (PanelLayout{}) {
		return d
	}
	// Old identifiers are translated only in local preferences. The page,
	// document and per-workspace dock state are intentionally untouched.
	switch l.Left {
	case "semantic", "semanticNav", "layers", "objects":
		l.Left = "treeNav"
	}
	switch l.Right {
	case "layers":
		l.Left, l.Right = "treeNav", "properties"
	case "effects", "animation":
		l.Right = "motion"
	}
	if !slices.Contains([]string{"slidesNav", "treeNav"}, l.Left) && !(key == ReviewWorkspace && l.Left == "reviewNav") {
		l.Left = d.Left
	}
	if !slices.Contains([]string{"properties", "motion"}, l.Right) && !(key == ReviewWorkspace && l.Right == "reviewPanel") {
		l.Right = d.Right
	}
	clamp := func(x, lo, hi, fallback float32) float32 {
		if x <= 0 || math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return fallback
		}
		return max(lo, min(hi, x))
	}
	l.LeftWidth = clamp(l.LeftWidth, 136, 380, d.LeftWidth)
	l.RightWidth = clamp(l.RightWidth, 284, 480, d.RightWidth)
	return l
}

type workspaceState struct {
	profiles                      *ui.Signal[WorkspaceProfiles]
	workspaceDialog               *ui.Signal[bool]
	workspaceAction               string
	Navigation                    *ui.Signal[string]
	LeftWidth                     *ui.Signal[float32]
	ToolsPinned, ToolsOff         *ui.Signal[bool]
	FoldLeft, FocusMode           *ui.Signal[bool]
	NavigatorRight, TimelineTop   *ui.Signal[bool]
	notesExpanded, stepsCollapsed *ui.Signal[bool]
	LayoutChanged                 func(WorkspaceProfiles)
	OnWorkspace                   func()
	BeforeWorkspace               func() bool
}

func newWorkspaceState() workspaceState {
	d := defaultsFor(EditWorkspace)
	return workspaceState{
		profiles:    ui.NewSignalFunc(WorkspaceProfiles{Active: EditWorkspace, Edit: d, Motion: defaultsFor(MotionWorkspace), Review: defaultsFor(ReviewWorkspace)}, WorkspaceProfiles.Equal),
		ToolsPinned: ui.NewSignal(false), ToolsOff: ui.NewSignal(false), workspaceDialog: ui.NewSignal(false), Navigation: ui.NewSignal(d.Left), LeftWidth: ui.NewSignal(d.LeftWidth),
		NavigatorRight: ui.NewSignal(false), TimelineTop: ui.NewSignal(false), FoldLeft: ui.NewSignal(false), FocusMode: ui.NewSignal(false), notesExpanded: ui.NewSignal(false), stepsCollapsed: ui.NewSignal(false),
	}
}

func (w *Shell) Workspace() string { return w.profiles.Get().base() }

func (w *Shell) LayoutSnapshot() WorkspaceProfiles {
	b := w.profiles.Get()
	// Keep previous snapshots immutable for change detection and the disk writer.
	b.Custom = slices.Clone(b.Custom)
	l := PanelLayout{
		ToolsPinned: w.ToolsPinned.Get(), ToolsOff: w.ToolsOff.Get(), Left: w.Navigation.Get(), Right: w.tab.Get(), LeftWidth: w.LeftWidth.Get(), RightWidth: w.panelWidth.Get(),
		NavigatorRight: w.NavigatorRight.Get(), TimelineTop: w.TimelineTop.Get(), FoldLeft: w.FoldLeft.Get(), HideRight: w.inspectorHidden.Get(), NotesExpanded: w.notesExpanded.Get(), StepsCollapsed: w.stepsCollapsed.Get(),
	}
	*b.layout(b.Active) = normalizeLayout(b.base(), l)
	return b
}

func (w *Shell) RestoreWorkspaces(b WorkspaceProfiles) {
	b.Custom = cleanWorkspaces(b.Custom)
	if !b.has(b.Active) {
		b.Active = EditWorkspace
	}
	for _, key := range workspaceKeys {
		*b.layout(key) = normalizeLayout(key, *b.layout(key))
	}
	w.applyWorkspace(b)
}

func (w *Shell) applyWorkspace(b WorkspaceProfiles) {
	if w.BeforeWorkspace != nil && !w.BeforeWorkspace() {
		return
	}
	w.profiles.Set(b)
	l := *b.layout(b.Active)
	w.ToolsPinned.Set(l.ToolsPinned)
	w.ToolsOff.Set(l.ToolsOff)
	w.FocusMode.Set(false)
	w.Navigation.Set(l.Left)
	w.LeftWidth.Set(l.LeftWidth)
	w.FoldLeft.Set(l.FoldLeft)
	w.NavigatorRight.Set(l.NavigatorRight)
	w.TimelineTop.Set(l.TimelineTop)
	w.inspectorHidden.Set(l.HideRight)
	w.panelWidth.Set(l.RightWidth)
	w.tab.Set(l.Right)
	w.notesExpanded.Set(l.NotesExpanded)
	w.stepsCollapsed.Set(l.StepsCollapsed)
	w.compactTimeline.Set(w.preferredCollapse(!ordinary(w.Model.Peek())))
	w.inspectorScroll.ScrollTo(0, 0)
	w.lastIndex = -1
	if w.OnWorkspace != nil {
		w.OnWorkspace()
	}
}

func (w *Shell) SwitchWorkspace(key string) {
	if !w.profiles.Peek().has(key) {
		return
	}
	b := w.LayoutSnapshot()
	b.Active = key
	w.applyWorkspace(b)
}

// Mirror the layout without unmounting the canvas, notes or inspectors.
// The splitter always follows the pointer in screen coordinates.
func (w *Shell) PaneDelta(dx float32) float32 {
	if w.NavigatorRight.Peek() {
		return -dx
	}
	return dx
}
func (w *Shell) DockOrientation() s.Attr {
	return s.Dynamic(func() s.Attr { return s.Reverse(w.NavigatorRight.Get()) })
}

func (w *Shell) ResetNavigationWidth() {
	w.LeftWidth.Set(defaultsFor(w.profiles.Peek().base()).LeftWidth)
	w.FoldLeft.Set(false)
}

func (w *Shell) ResetWorkspace() {
	b := w.LayoutSnapshot()
	*b.layout(b.Active) = defaultsFor(b.base())
	w.applyWorkspace(b)
}

func (w *Shell) preferredCollapse(steps bool) bool {
	if steps {
		return w.stepsCollapsed.Peek()
	}
	return !w.notesExpanded.Peek()
}
func (w *Shell) setTimeline(collapsed bool) {
	if collapsed && w.BeforeWorkspace != nil && !w.BeforeWorkspace() {
		return
	}
	if ordinary(w.Model.Peek()) {
		w.notesExpanded.Set(!collapsed)
	} else {
		w.stepsCollapsed.Set(collapsed)
	}
	w.compactTimeline.Set(collapsed)
	w.lastIndex = -1
}

func (w *Shell) ToggleFocus() {
	if w.BeforeWorkspace != nil && !w.BeforeWorkspace() {
		return
	}
	w.FocusMode.Set(!w.FocusMode.Peek())
	if w.FocusMode.Peek() && w.OnWorkspace != nil {
		w.OnWorkspace()
	}
}

func (p panel) workspaceMenu(small bool) {
	b := p.profiles.Get()
	key := b.Active
	active := p.T("workspace." + b.base())
	custom := b.find(key)
	if custom >= 0 {
		active = b.Custom[custom].Name
	}
	title := active
	if small {
		title = p.T("workspaceMenu")
	} else if custom >= 0 {
		title = p.shortWorkspaceTitle(active)
	}
	actions := make([]Choice, 0, 10+len(b.Custom))
	for _, v := range workspaceKeys {
		actions = append(actions, Choice{ID: v, Label: p.T("workspace." + v), Selected: v == key})
	}
	for _, v := range b.Custom {
		actions = append(actions, Choice{ID: v.ID, Label: v.Name, Selected: v.ID == key})
	}
	side, timeline := "dockRight", "dockAbove"
	if p.NavigatorRight.Get() {
		side = "dockLeft"
	}
	if p.TimelineTop.Get() {
		timeline = "dockBelow"
	}
	actions = append(actions, Choice{ID: "dock", Label: p.T(side)}, Choice{ID: "timeline", Label: p.T(timeline)})
	focus := "enterFocus"
	if p.FocusMode.Get() {
		focus = "exitFocus"
	}
	actions = append(actions, Choice{ID: "focus", Label: p.T(focus) + "    F6"}, Choice{ID: "reset", Label: p.T("resetWorkspace")})
	actions = append(actions, Choice{ID: "saveWorkspace", Label: p.T("saveWorkspace")})
	if custom >= 0 {
		actions = append(actions, Choice{ID: "renameWorkspace", Label: p.T("renameWorkspace")}, Choice{ID: "deleteWorkspace", Label: p.T("deleteWorkspace")})
	}
	p.ToolDropdown(title, actions, func(k string) {
		switch k {
		case "saveWorkspace", "renameWorkspace", "deleteWorkspace":
			p.workspaceAction = k
			p.workspaceDialog.Set(true)
		case "dock":
			p.NavigatorRight.Set(!p.NavigatorRight.Peek())
		case "timeline":
			p.TimelineTop.Set(!p.TimelineTop.Peek())
		case "focus":
			p.ToggleFocus()
		case "reset":
			p.ResetWorkspace()
		default:
			p.SwitchWorkspace(k)
		}
	}).Label(p.T("workspaceMenu")).Tooltip(p.T("workspaceMenu") + " · " + active)
}

// Time and layout tools launch the existing local editors. Changing
// workspaces itself must not add a step, change selection or start playback.
func (p panel) workspaceTools() {
	if p.PageID == "" {
		return
	}
	switch p.Workspace() {
	case MotionWorkspace:
		p.heading("workspace.motion")
		ui.Row().Style(row, s.Gap(4)).Children(func() {
			p.ToolAction("timeline", p.T("trackTools"), p.ReadOnly, func() { p.Do("author", "timeEditor") }).Tooltip(p.T("timeEditor"))
			p.ToolAction("motionEditor", p.T("keyframeTools"), p.ReadOnly, func() { p.Do("author", "motionAdvanced") }).Tooltip(p.T("motionAdvanced"))
		})
		ui.Divider()
	case ReviewWorkspace:
		p.button("proposalEditor", true, func() { p.Do("author", "proposalEditor") }).Disabled(p.ReadOnly)
		p.button("layoutProblems", false, func() { p.Do("author", "layoutProblems") }).Disabled(p.ReadOnly)
		ui.Divider()
	}
}

func (w *Shell) MotionOpen() bool {
	return w.profiles.Peek().base() == MotionWorkspace && !w.compactTimeline.Peek() && !w.FocusMode.Peek() && !w.Model.Peek().ReadOnly
}

// ShowAnimations opens the inspector without changing the canvas workspace.
func (w *Shell) AnimationsOpen() bool {
	return w.tab.Peek() == "motion" && !w.inspectorHidden.Peek() && !w.FocusMode.Peek()
}
func (w *Shell) ShowAnimations() {
	w.inspectorHidden.Set(false)
	w.tab.Set("motion")
}
func (w *Shell) ShowMotion() {
	if w.profiles.Peek().base() != MotionWorkspace {
		w.SwitchWorkspace(MotionWorkspace)
	}
	if w.profiles.Peek().base() != MotionWorkspace {
		return
	}
	w.setTimeline(false)
	if w.OnWorkspace != nil {
		w.OnWorkspace()
	}
}
func (w *Shell) CollapseMotion() { w.setTimeline(true) }
