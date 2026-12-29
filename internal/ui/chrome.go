package ui

import (
	"fmt"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var symbols = map[string]string{
	"pointer":       "M5 3L20 13L13 14L10 21Z",
	"pen":           "M4 21L5 16L17 4Q19 2 21 5L9 19Z M14 7L18 11",
	"italic":        "M10 4H19 M5 20H14 M14.5 4L9.5 20",
	"underline":     "M6 4V10.5C6 18 18 18 18 10.5V4 M4 20H20",
	"strike":        "M17 7C17 2 6 2 6 7C6 9 8 10 12 12C16 14 18 15 18 17C18 22 6 22 6 17 M3 12H21",
	"fontUp":        "M3 19L9 5L15 19 M5 15H13 M16 8L19 5L22 8",
	"fontDown":      "M3 19L9 5L15 19 M5 15H13 M16 5L19 8L22 5",
	"paintStyle":    "M4 4H17V10H4Z M17 7H21V13H12V16 M10 16H14V21H10Z",
	"shapeTrack":    "M3 19 C3 2 21 22 21 5 M3 19 L9 3 M15 21 L21 5 M7 3 H11 M13 21 H17",
	"addMotion":     "M3 4L16 12L3 20Z M18 3V9 M15 6H21",
	"crop":          "M6 2V18H22 M2 6H18V22 M10 14L21 3",
	"ratioLock":     "M5 10H19V20H5Z M8 10V7C8 1 16 1 16 7V10 M12 14V16",
	"openLock":      "M5 10H19V20H5Z M8 10V7C8 1 16 1 16 6 M12 14V16",
	"check":         "M4 12L10 18L20 6",
	"relink":        "M2 5H15V18H2Z M2 15L7 10L12 15 M18 8L21 11L18 14 M21 11H11",
	"color":         "M5 16L12 3L19 16 M8 11H16 M3 21H21",
	"bg":            "M4 13L13 4L21 12L12 20Z M7 2L17 12 M4 13H19 M20 16L22 20Q20 22 18 20Z",
	"border":        "M3 4H21V20H3Z M6 7H18V17H6Z",
	"verticalAlign": "M4 4H20 M4 20H20 M7 10H17 M7 14H17",
	"shapeMenu":     "M3 3H13V13H3Z M16 10A6 6 0 1 0 16.1 10",
	"swap":          "M3 7H20L16 3 M21 17H4L8 21",
	"highlighter":   "M6 15L15 4L21 9L11 20Z M6 16L3 20H10 M12 8L17 13",
	"eraser":        "M3 14L14 3L21 10L10 21H8Z M8 9L15 16 M10 21H21",
	"laser":         "M4 17L11 10L14 13L7 20Z M14 4V7 M18 7L21 4 M18 11H22 M10 7L8 5 M17 15L19 17",
	"clear":         "M5 7H19 M10 4H14 M7 7L8 20H16L17 7 M10 10V16 M14 10V16",
	"black":         "M3 4H21V20H3Z M7 8H17V16H7Z M8 10H16 M8 12H16 M8 14H16",
	"white":         "M3 4H21V20H3Z",
	"pause":         "M8 5V19 M16 5V19",
	"more":          "M5 11V13 M12 11V13 M19 11V13",
	"map":           "M3 5L9 3L15 5L21 3V19L15 21L9 19L3 21Z M9 3V19 M15 5V21",
	"grid":          "M3 4H10V11H3Z M14 4H21V11H14Z M3 14H10V21H3Z M14 14H21V21H14Z",
	"fit":           "M4 10V4H10 M14 4H20V10 M20 14V20H14 M10 20H4V14 M8 9H16V15H8Z",
	"zoomOut":       "M5 12H19", "zoomIn": "M5 12H19 M12 5V19",
	"sidebar":    "M3 4H21V20H3Z M9 4V20 M5 8H7 M5 12H7 M5 16H7",
	"book":       "M2 5Q7 3 12 6Q17 3 22 5V19Q17 17 12 20Q7 17 2 19Z M12 6V20",
	"exit":       "M11 4H4V20H11 M10 12H21 M16 7L21 12L16 17",
	"popout":     "M13 4H20V11 M20 4L11 13 M9 5H4V20H19V15",
	"fullscreen": "M3 9V4H9 M15 4H21V9 M21 15V20H15 M9 20H3V15",
	"chevron":    "M6 9L12 15L18 9",
	"pin":        "M8 3H16L15 11L19 15H5L9 11Z M12 15V22",
	"collapse":   "M15 4L7 12L15 20",
	"expand":     "M9 4L17 12L9 20",
	"play":       "M6 3L20 12L6 21Z",
	"rotate":     "M20 10A8 8 0 1 0 20 16 M20 4V10H14",

	"hideInspector":     "M3 4H21V20H3Z M15 4V20 M7 9L10 12L7 15",
	"hideInspectorLeft": "M3 4H21V20H3Z M9 4V20 M17 9L14 12L17 15",
	"showInspectorLeft": "M3 4H21V20H3Z M9 4V20 M14 9L17 12L14 15",
	"showInspector":     "M3 4H21V20H3Z M15 4V20 M10 9L7 12L10 15",
	"minWindow":         "M4 12H20",
	"maxWindow":         "M5 5H19V19H5Z",
	"exitFocus":         "M3 9H9V3 M15 3V9H21 M21 15H15V21 M9 21V15H3",
	"restoreWindow":     "M5 8H16V19H5Z M8 8V5H19V16H16",
	"closeWindow":       "M5 5L19 19 M19 5L5 19",
	"fromPage":          "M3 5H21V17H3Z M12 17V21 M8 21H16 M10 8L15 11L10 14Z",
	"image":             "M3 4H21V20H3Z M3 15L9 9L17 20 M14 16L17 12L21 17 M15 8H17",
	"chart":             "M3 3V21H21 M8 16V11 M13 16V4 M18 16V8",
	"table":             "M2 4H22V20H2Z M2 10H22 M2 15H22 M9 10V20 M15 10V20",
	"equation":          "M19 8V4H5L13 12L5 20H19V16",
	"code":              "M8 6L2 12L8 18 M16 6L22 12L16 18 M14 3L10 21",
	"figure":            "M3 3H10V10H3Z M14 3H21V10H14Z M3 14H10V21H3Z M14 14H21V21H14Z",
	"citation":          "M4 6H10V13L6 18H4L7 13H4Z M14 6H20V13L16 18H14L17 13H14Z",
	"reference":         "M10 14L14 10 M9 7L7 7Q2 7 2 12Q2 17 7 17H10 M14 7H17Q22 7 22 12Q22 17 17 17H15",
	"undo":              "M9 5L3 11L9 17 M3 11H14C18 11 21 13 21 19",
	"redo":              "M15 5L21 11L15 17 M21 11H10C6 11 3 13 3 19",
	"save":              "M4 3H16L21 8V21H3V3Z M8 3V9H15V3 M7 21V14H17V21",
	"text":              "M4 8V4H20V8 M12 4V20 M8 20H16",
	"shape":             "M3 3H15V15H3Z M10 17A6 6 0 1 0 17 10",
	"edge":              "M4 19L19 4 M8 4H19V15 M3 17V21H7",
	"group":             "M3 3H7V7H3Z M17 3H21V7H17Z M3 17H7V21H3Z M17 17H21V21H17Z M7 5H17 M19 7V17 M17 19H7 M5 17V7",
	"ortho":             "M3 3H21V21H3Z M3 12H21 M12 3V21",
	"styleBrush":        "M4 3H16Q17 3 17 4V8Q17 9 16 9H4Q3 9 3 8V4Q3 3 4 3Z M17 6H20Q21 6 21 7V11Q21 12 20 12H12Q11 12 11 13V15 M9 15H13V20Q13 22 11 22Q9 22 9 20Z",
	"bold":              "M6 4H14A4 4 0 0 1 14 12H6Z M6 12H15A4 4 0 0 1 15 20H6Z",
	"alignLeft":         "M4 5H20 M4 10H14 M4 15H20 M4 20H11",
	"alignCenter":       "M4 5H20 M7 10H17 M4 15H20 M8 20H16",
	"alignRight":        "M4 5H20 M10 10H20 M4 15H20 M13 20H20",
	"show":              "M2 12Q12 -4 22 12Q12 28 2 12Z M9 12A3 3 0 1 0 15 12A3 3 0 1 0 9 12",
	"hide":              "M3 3L21 21 M9 5Q17 3 22 12L19 16 M5 8L2 12Q8 22 16 18 M10 10A3 3 0 0 0 14 14",
	"duplicate":         "M9 9H21V21H9Z M5 15H3V3H15V5",
	"ungroup":           "M3 3H10V10H3Z M14 14H21V21H14Z M15 4H20V9 M4 15V20H9",
	"preview":           "M6 3L20 12L6 21Z",
	"export":            "M4 14V20H20V14 M12 15V3 M6 9L12 3L18 9",
	"settings":          "M3 6H7 M12 6H21 M3 17H12 M17 17H21 M7 4H12V9H7Z M12 15H17V20H12Z",
	"add":               "M4 12H20 M12 4V20",
	"prev":              "M15 5L8 12L15 19",
	"next":              "M9 5L16 12L9 19",
	"delStep":           "M3 6H21 M9 6V3H15V6 M5 6L6 21H18L19 6 M10 10V17 M14 10V17",
	"notes":             "M4 3H20V16L15 21H4Z M14 21V15H20 M8 8H16 M8 12H13",
	"timeline":          "M3 6H21 M3 12H13 M3 18H18 M7 3V21",
	"motionEditor":      "M1 17L4 14L7 17L4 20Z M7 17C15 17 9 6 17 6 M17 6L20 3L23 6L20 9Z",
	"semanticObject":    "M3 3H9V9H3Z M6 9V18H13 M6 12H13 M13 10H21V14H13Z M13 17H21V21H13Z",
	"relationEditor":    "M7 9L4 12C-1 17 7 25 12 20L15 17 M9 7L12 4C17 -1 25 7 20 12L17 15 M8 16L16 8",
	"proposalEditor":    "M5 3H19V21H5Z M8 8H16 M8 12H12 M9 16L11 18L16 13",
	"timePrevious":      "M11 7L6 12L11 17 M17 8L21 12L17 16L13 12Z",
	"timeNext":          "M13 7L18 12L13 17 M7 8L3 12L7 16L11 12Z",
	"timeBack":          "M5 5V19 M18 5L11 12L18 19",
	"timeForward":       "M19 5V19 M6 5L13 12L6 19",
	"timeContent":       "M7 5H20V18H10 M8 9L3 14L8 19 M3 14H13",
	"seqStop":           "M5 5H19V19H5Z", "seqPlayBack": "M18 4L5 12L18 20Z", "seqPause": "M8 4V20M16 4V20",
	"seqFirst": "M5 5V19M19 5L9 12L19 19Z", "seqLast": "M19 5V19M5 5L15 12L5 19Z",
	"seqFilter": "M3 5H21L14 13V18L10 20V13Z", "seqFit": "M3 6V18 M21 6V18 M7 12H17 M10 9L7 12L10 15 M14 9L17 12L14 15",
	"seqAdd": "M4 12H20M12 4V20", "seqKey": "M12 3L21 12L12 21L3 12Z",
	"collapseTimeline": "M5 9L12 16L19 9",
	"expandTimeline":   "M5 15L12 8L19 15",
	"expandOp":         "M9 5L16 12L9 19",
	"collapseOp":       "M5 9L12 16L19 9",
}
var icons = map[string]*ui.SVG{}

func init() {
	for k, d := range symbols {
		v, err := ui.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24"><path d="` + d + `" stroke="#111111" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round" fill="none"/></svg>`))
		if err != nil {
			panic(err)
		}
		icons[k] = v
	}
	icons["current"] = icons["fromPage"]
	icons["up"], icons["down"] = icons["expandTimeline"], icons["collapseTimeline"]
	icons["motionBrush"], icons["replaceText"] = icons["paintStyle"], icons["swap"]
	icons["overview"], icons["entryView"], icons["stop"] = icons["grid"], icons["show"], icons["seqStop"]
	icons["expandNotes"], icons["collapseNotes"] = icons["expandTimeline"], icons["collapseTimeline"]
	icons["removeOp"], icons["delete"] = icons["delStep"], icons["delStep"]
	icons["picture"], icons["markdown"] = icons["image"], icons["text"]
}
func icon(id string) { ui.Icon(icons[id]).Style(s.Width(17), s.Height(17), s.NoShrink(true)) }
func (p panel) iconButton(id string, active, disabled bool, fn func()) ui.Element {
	return p.ToolIcon(id, p.T(id), active, disabled, fn)
}

func (p panel) action(id string, disabled bool) ui.Element {
	return p.ToolAction(id, p.T(id), disabled, p.run(id))
}

func (p panel) selectedKinds(kinds ...string) bool {
	if len(p.Selected) == 0 {
		return false
	}
	found := 0
	for _, obj := range p.Objects {
		if slices.Contains(p.Selected, str(obj["id"])) {
			if !slices.Contains(kinds, str(obj["type"])) {
				return false
			}
			found++
		}
	}
	return found == len(p.Selected)
}
func (w *Shell) panel() panel {
	return w.panelFor(w.Model.Get())
}
func (w *Shell) panelFor(m *Model) panel {
	a := m.appearance()
	return panel{w, m, a.kit, a.tokens}
}
func (w *Shell) View() {
	c := ui.Current()
	c.SetMenuPresentation(ui.PopoverMenus)
	ui.Shortcut(0, ui.KeyF1, func() { w.Do("shortcutGuide", "") })
	ui.Shortcut(0, ui.KeyF6, w.ToggleFocus)
	ui.WatchFunc(w.LayoutSnapshot, func(current, _ WorkspaceProfiles) {
		if w.LayoutChanged != nil {
			w.LayoutChanged(current)
		}
	}, WorkspaceProfiles.Equal)
	for key, name := range map[ui.Key]string{ui.KeyF: "findText", ui.KeyH: "replaceText", ui.KeyS: "save", ui.KeyO: "open", ui.KeyN: "new", ui.KeyZ: "undo", ui.KeyY: "redo", ui.KeyD: "duplicate", ui.KeyG: "group"} {
		ui.Shortcut(ui.Cmd, key, func() { w.Do(name, "") })
	}
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyG, func() { w.Do("ungroup", "") })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyH, func() { w.Do("replaceFonts", "") })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyS, func() { w.Do("saveAs", "") })
	ui.Shortcut(ui.Cmd, ui.KeyM, func() {
		if m := w.Model.Peek(); m.PageID != "" && !m.ReadOnly {
			w.Do("page.add", "")
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyT, func() { w.Do("placeText", "") })
	ui.Shortcut(0, ui.KeyF5, func() { w.Do("play", "") })
	ui.Shortcut(ui.Shift, ui.KeyF5, func() { w.Do("current", "") })
	density := ui.NewMemo(func() string { return w.Model.Get().EditorDensity() })
	language := ui.NewMemo(func() string { return w.Model.Get().Language })
	look := ui.NewMemo(func() *appearance { return w.Model.Get().appearance() })
	// The MyGo root paints behind the scoped theme. Leave it clear while
	// the compositor is active so the window tint can show the backdrop.
	backdrop := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if prefs := c.Preferences(); backdrop.Get() && !prefs.ReduceTransparency && !prefs.HighContrast {
			return s.Background(s.Transparent)
		}
		return s.Background(look.Get().kit.Theme(c).Background)
	}))
	ui.Dynamic(func() {
		// The editor, as well as the chrome, owns menus with localized labels.
		language.Get()
		look.Get().window(c).Style(fill).Children(func() {
			// Rebuild the editor at its new dimensions, while keeping the
			// settings dialog, keyboard scope and scroll position mounted.
			ui.Dynamic(func() { density.Get(); w.content() })
			w.Model.Peek().Prefs.Dialog(w.workspaceDialog, func(dialog ui.Element) { w.panelFor(w.Model.Peek()).workspaceEditor(dialog) })
			ui.Dialog(w.settings, func(dialog ui.Element) {
				p := w.Model.Peek().appearance()
				if p.recipe != "" {
					p.kit.PaintDialog(ui.Current(), dialog)
				}
				ui.Dynamic(func() { w.panel().options() })
			})
		})
	})
}

// Keep menu and toolbar ownership stable while navigating a document.
// In particular, do not remount native button animations on every page.
type menuState struct {
	Prefs
	title, available, source    string
	dirty, undo, redo, readOnly bool
}
type toolState struct {
	Prefs
	scope                          string
	page, subscene, static, base   bool
	readOnly, ortho                bool
	pair, group, ungroup, selected bool
}

func ordinary(m *Model) bool { return m != nil && m.PageID != "" && (len(m.Cards) == 1 || m.Ordinary) }

// On plain slides the count is bound independently. Keep a notes field open
// between pages, but always replace its contents when the source note changes.
func sameBottom(a, b *Model) bool {
	return a == b || ordinary(a) && ordinary(b) && a.Prefs == b.Prefs && a.ReadOnly == b.ReadOnly && a.Cards[0].ID == b.Cards[0].ID && a.Cards[0].Note == b.Cards[0].Note
}

func (p panel) tools() toolState {
	return toolState{
		Prefs: p.Prefs, scope: p.Model.Scope, page: p.PageID != "", subscene: p.Subscene,
		static: ordinary(p.Model), base: p.Index == 0, readOnly: p.ReadOnly, ortho: p.Ortho,
		pair:     len(p.Selected) == 2 && p.selectedKinds("shape", "text"),
		group:    len(p.Selected) > 1 && p.selectedKinds("shape", "text", "group"),
		ungroup:  len(p.Selected) == 1 && p.selectedKinds("group"),
		selected: len(p.Selected) > 0,
	}
}
func (w *Shell) content() {
	menu := ui.NewMemo(func() menuState {
		m := w.Model.Get()
		return menuState{m.Prefs, m.Title, m.Available, m.SourceKind, m.Dirty, m.Undo, m.Redo, m.ReadOnly}
	})
	tools := ui.NewMemo(func() toolState { return w.panel().tools() })
	size := ui.Current().Size()
	m := w.Model.Peek().Metrics()
	compact := ui.NewMemo(func() bool { return size.Get().Width < 1280 || m.Touch && size.Get().Width < 1460 })
	small := ui.NewMemo(func() bool { return size.Get().Width < 1210 || m.Touch && size.Get().Width < 1350 })
	// Inspector drags should not remount a focused note unless the layout
	// actually crosses a breakpoint.
	rail := ui.NewMemo(func() int {
		width := size.Get().Width
		if !w.inspectorHidden.Get() {
			width -= w.panelWidth.Get() + m.Splitter
		}
		if width < 680 || m.Touch && width < 750 {
			return 2
		}
		if width < 900 || m.Touch && width < 1020 {
			return 1
		}
		return 0
	})
	ui.Dynamic(func() { menu.Get(); w.panelFor(w.Model.Peek()).header(tools.Get(), compact.Get(), small.Get()) })
	ui.Dynamic(func() {
		if !w.FocusMode.Get() {
			w.panelFor(w.Model.Peek()).toolBar(tools.Get(), compact.Get(), small.Get())
		}
	})
	ui.Row().Style(flex, s.Align(s.Stretch), w.DockOrientation()).Children(func() {
		ui.Column().Style(flex, s.Dynamic(func() s.Attr { return s.Reverse(w.TimelineTop.Get()) })).Children(func() {
			w.Surface = ui.Column().Style(flex)
			if w.Content != nil {
				w.Surface.Children(w.Content)
			}
			bottom := ui.NewMemoFunc(w.Model.Get, sameBottom)
			dock := ui.NewMemo(func() bool { return w.Model.Get().ReadOnly })
			ui.Dynamic(func() {
				if w.FocusMode.Get() {
					return
				}
				ui.Divider()
				// Selecting an animation also selects its object. Rebuilding the
				// drag owner on that selection would discard pointer capture.
				if w.MotionDock != nil && w.Workspace() == MotionWorkspace && !w.compactTimeline.Get() && !w.WideDialog.Get() && !dock.Get() {
					w.MotionDock()
					return
				}
				w.panelFor(bottom.Get()).bottom(rail.Get())
			})
		})
		ui.Dynamic(func() {
			if w.FocusMode.Get() || w.inspectorHidden.Get() {
				return
			}
			w.inspectorGrip()
			ui.Column().Style(s.Dynamic(func() s.Attr { return s.Width(s.Length(w.panelWidth.Get())) }), s.NoShrink(true), s.Align(s.Stretch), w.Model.Peek().appearance().chrome(ui.Current())).Children(func() {
				page := ui.NewMemo(func() bool { return w.Model.Get().PageID != "" })
				ui.Dynamic(func() { w.panelFor(w.Model.Peek()).inspectorTabs(page.Get()) })
				inspector := ui.NewMemoFunc(func() inspectorView {
					return inspectorView{w.tab.Get(), w.Model.Get()}
				}, sameInspector)
				ui.Dynamic(func() { w.panelFor(inspector.Get().model).inspector() })
			})
		})
	})
}
func (p panel) toolDivider() {
	ui.Box().Style(s.Height(18), s.Width(1), s.Margin(0, 4), s.NoShrink(true), s.Background(s.Palette.Border))
}
func (p panel) toolMenu(name string, keys []string, pick func(string)) ui.Element {
	return p.ToolMenu(p.T(name), p.menuChoices(keys), pick)
}

func (p panel) header(state toolState, compact, small bool) {
	m := p.Metrics()
	bar := ui.Row().DragWindow().Style(row, s.Height(m.Control+2*m.Padding), s.Padding(0, m.PanelInset-4), s.Gap(2))
	bar.Children(func() {
		if p.Logo != nil && !(small && m.Touch) {
			ui.Image(p.Logo).Style(s.Width(27), s.Height(27), s.NoShrink(true))
		}
		if !compact {
			ui.Text("DeziroSlides").Style(s.FontSize(14), s.FontWeight(s.Bold), s.Padding(0, 6))
		}
		p.toolMenu("file", []string{"new", "open", "fileLibrary", "save", "saveAs", "fileShare", "export", "findText", "replaceText", "exampleReport", "example", "exampleExplore", "current", "reopen", "recordings", "rehearse", "timings", "shortcutGuide"}, func(k string) {
			p.Do(k, "")
		})
		author := func(k string) { p.Do("author", k) }
		p.toolMenu("insertMenu", []string{"image", "dateTime", "masters", "fileInsert", "table", "chart", "equation", "scienceExamples", "ruleEditor", "dynamicsEditor", "compositeEditor", "code", "markdown", "figure", "citation", "reference", "bibliography", "autoAgenda"}, func(k string) {
			if k == "fileInsert" {
				p.Do(k, "")
			} else {
				author(k)
			}
		})
		p.toolMenu("designMenu", []string{"masters", "themeEditor", "styleOrigin", "replaceFonts", "fontsAndAssets", "visualEditor", "layoutProblems", "pageSize", "batchLayout", "savedLayout", "changeTransition", "editRoutes"}, func(k string) {
			if k == "replaceFonts" {
				p.Do(k, "")
				return
			}
			author(k)
		})
		p.toolMenu("arrangeMenu", []string{"alignObjects", "frameOrder", "layoutBox", "copyStyle", "pasteStyle", "lockObject", "editGuide"}, func(k string) {
			switch k {
			case "copyStyle", "pasteStyle", "lockObject":
				p.Do(k, "")
			default:
				author(k)
			}
		})
		p.toolMenu("interactionMenu", []string{"eventsEditor", "dataBindings", "subsceneLibrary", "compareEditor", "semanticLinks", "simulateEvents"}, author)
		p.toolMenu("motionMenu", []string{"motionEditor", "termEditor", "motionTransition", "motionArrange", "motionStyle", "motionLibrary", "spaceMap", "motionAdvanced", "add", "timeEditor", "spaceMotion", "spacePlanes", "spaceTags", "spaceLayers", "spaceStyle", "pagePreview", "preview", "current"}, func(k string) {
			switch k {
			case "add", "preview", "current":
				p.Do(k, "")
			default:
				author(k)
			}
		})
		p.toolDivider()
		if !compact || !p.ReadOnly {
			p.iconButton("save", false, p.ReadOnly, p.run("save")).Tooltip(p.T("save") + "  Ctrl+S")
			p.iconButton("undo", false, p.ReadOnly || !p.Undo, p.run("undo")).Tooltip(p.T("undo") + "  Ctrl+Z")
			p.iconButton("redo", false, p.ReadOnly || !p.Redo, p.run("redo")).Tooltip(p.T("redo") + "  Ctrl+Y")
		}
		title := p.Title
		if title == "" {
			title = p.T("newTitle")
		}
		if p.Dirty {
			title += "  •"
		}
		if small && p.SourceKind != "" {
			title = p.T("source."+p.SourceKind) + " · " + title
		}
		ui.Row().Style(flex, s.Justify(s.Center), s.Padding(0, 6), s.Overflow(s.Clip)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.SingleLine(true), s.MinWidth(0), s.TextColor(s.Palette.TextMuted)).Tooltip(title)
		})
		if !small && p.SourceKind != "" {
			p.caption("source." + p.SourceKind)
		}
		if p.ReadOnly {
			p.caption("readOnlyBadge")
		}
		if !small && p.Available != "" {
			p.button(p.Available, false, func() { p.settings.Set(true) }).Tooltip(p.T("available"))
		}
		if p.FocusMode.Get() {
			// Reserve the window controls even with wide fallback fonts. Keep a
			// square touch target and a localized accessible name in compact mode.
			hint := p.T("exitFocus") + "  F6"
			if compact {
				p.iconButton("exitFocus", true, false, p.ToggleFocus).Tooltip(hint)
			} else {
				p.ToolAction("exitFocus", p.T("exitFocus"), false, p.ToggleFocus).Tooltip(hint)
			}
		}
		p.iconButton("settings", p.Available != "", false, func() { p.settings.Set(true) })
		if !small || !m.Touch {
			p.iconButton("export", false, false, p.run("export"))
		}
		p.toolDivider()
		preview, disabled, from := p.run("preview"), state.base, "current"
		if state.static {
			preview, disabled, from = func() { p.Do("author", "pagePreview") }, false, "fromPage"
		}
		if compact {
			p.iconButton("preview", false, disabled, preview)
			p.iconButton(from, false, false, p.run("current")).Tooltip(p.T(from) + "  Shift+F5")
		} else {
			p.ToolAction("preview", p.T("preview"), disabled, preview)
			p.ToolAction(from, p.T(from), false, p.run("current")).Tooltip(p.T(from) + "  Shift+F5")
		}
		p.button("play", true, p.run("play")).Style(s.FontSize(13), s.FontWeight(s.Bold)).Tooltip(p.T("playStart") + "  F5")
		if compact {
			p.ToolDropdown("", []Choice{
				{ID: "play", Label: p.T("playStart") + "    F5"},
				{ID: "current", Label: p.T(from) + "    Shift+F5"},
				{ID: "reading", Label: p.T("readingView")},
				{ID: "rehearse", Label: p.T("rehearse")},
				{ID: "reopen", Label: p.T("presenter")},
			}, func(id string) { p.Do(id, "") }).Label(p.T("playMenu")).Tooltip(p.T("playMenu")).Style(s.Width(m.Target(26)), s.Padding(0))
		}
		p.toolDivider()
		p.iconButton("minWindow", false, false, func() {
			if p.Window != nil {
				p.Window.Minimize()
			}
		})
		ui.Dynamic(func() {
			key := "maxWindow"
			if p.Maximized.Get() {
				key = "restoreWindow"
			}
			p.iconButton(key, false, false, func() {
				if p.Window != nil {
					p.Window.ToggleMaximize()
				}
			}).MaximizeButton()
		})
		p.iconButton("closeWindow", false, false, func() {
			if p.Window != nil {
				p.Window.Close()
			}
		})
	})
	ui.Divider()
}
func (p panel) toolBar(state toolState, compact, small bool) {
	m := p.Metrics()
	ui.Row().Style(row, s.Height(m.Control+2*m.Padding-4), s.Padding(0, m.PanelInset-2), s.Gap(2), p.appearance().chrome(ui.Current())).Children(func() {
		blocked := state.readOnly || state.scope == "step-only"
		// The scope selector shares this row on stepped pages. Collapse
		// arrangement labels first, then insert labels, keeping all targets.
		tool := func(id, label string, iconOnly, disabled bool, run func()) ui.Element {
			if iconOnly {
				return p.ToolIcon(id, p.T(label), false, disabled, run)
			}
			return p.ToolAction(id, p.T(label), disabled, run)
		}
		p.ToolAction("text", p.T("text"), blocked, func() { p.Do("placeText", "") }).Tooltip(p.T("placeTextHint"))
		p.ToolAction("shape", p.T("shape"), blocked, func() { p.Do("shapeLibrary", "") }).Tooltip(p.T("shapeLibrary"))
		scoped := state.page && !state.static
		if state.page {
			for _, item := range []struct{ kind, label string }{{"image", "staticImage"}, {"table", "table"}, {"chart", "staticChart"}, {"equation", "equation"}} {
				hint := p.T(item.kind)
				if state.readOnly {
					hint += " · " + p.T("readOnlyBadge")
				} else if blocked {
					hint += " · " + p.T("tempCreate")
				}
				tool(item.kind, item.label, scoped && small, blocked, func() { p.Do("author", item.kind) }).Tooltip(hint)
			}
		}
		p.toolDivider()
		iconsOnly := scoped && compact
		tool("edge", "edge", iconsOnly, blocked || !state.pair, p.run("edge")).Tooltip(p.T("edge") + " · " + p.T("pair"))
		p.toolDivider()
		if state.ungroup {
			tool("ungroup", "ungroup", iconsOnly, blocked, p.run("ungroup")).Tooltip(p.T("ungroup") + "  Ctrl+Shift+G")
		} else {
			tool("group", "group", iconsOnly, blocked || !state.group, p.run("group")).Tooltip(p.T("group") + "  Ctrl+G")
		}
		tool("alignLeft", "alignTools", iconsOnly, state.readOnly || !state.selected, func() { p.Do("author", "alignObjects") }).Tooltip(p.T("alignObjects"))
		ui.Spacer()
		if !state.static {
			ui.Column().Style(s.Width(296), s.Shrink(1), s.MinWidth(232), s.Align(s.Stretch)).Children(func() {
				p.scopeControl(state)
			})
			ui.Spacer()
		}
		p.workspaceMenu(small)
		p.toolDivider()
		if state.page {
			kind := "motionTransition"
			if state.selected || state.subscene {
				kind = "motionEditor"
			}
			run := func() { p.Do("author", kind) }
			if small && m.Touch {
				p.ToolIcon("timeline", p.T(kind), false, state.readOnly, run)
			} else {
				p.ToolAction("timeline", p.T(kind), state.readOnly, run).Tooltip(p.T(kind))
			}
		}
		p.iconButton("ortho", state.ortho, false, p.run("ortho")).Tooltip(p.T("flatHint"))
		ui.Dynamic(func() {
			hidden := p.inspectorHidden.Get()
			key := "hideInspector"
			if hidden {
				key = "showInspector"
			}
			iconID := key
			if p.NavigatorRight.Get() {
				iconID += "Left"
			}
			p.ToolIcon(iconID, p.T(key), false, false, func() { p.inspectorHidden.Set(!hidden) })
		})
	})
	ui.Divider()
}
func (p panel) bottom(rail int) {
	// Wide tools provide their own preview and controls. Temporarily reclaim
	// this area without changing the author's timeline or pending note.
	if p.WideDialog.Get() {
		p.lastIndex = -1
		return
	}
	if p.PageID != "" && (p.timelinePage == "" || (p.timelinePage != p.PageID && !ordinary(p.Model)) || p.hadSteps != (!ordinary(p.Model))) {
		p.timelinePage, p.hadSteps = p.PageID, !ordinary(p.Model)
		p.compactTimeline.Set(p.preferredCollapse(p.hadSteps))
		p.lastIndex = -1
	}
	static := ordinary(p.Model)
	compact := p.compactTimeline.Get()
	m := p.Metrics()
	height := m.Timeline
	if compact {
		height = m.Control + 2*(m.Padding+3)
	}
	card := p.Cards[p.Index]
	if static {
		card = p.Cards[0]
	}
	if p.note == nil || p.noteID != card.ID || p.noteBase != card.Note {
		p.note, p.noteID, p.noteBase = ui.NewSignal(card.Note), card.ID, card.Note
	}
	ui.Row().Style(s.Height(height), s.NoShrink(true), s.Align(s.Stretch), p.appearance().chrome(ui.Current())).Children(func() {
		ui.Column().Style(flex, s.Padding(m.Padding+3, m.PanelInset), s.Gap(m.Padding-1)).Children(func() {
			ui.Row().Style(row, s.Gap(m.Padding)).Children(func() {
				toggle := "collapseTimeline"
				if compact {
					toggle = "expandTimeline"
				}
				if static {
					toggle = "collapseNotes"
					if compact {
						toggle = "expandNotes"
					}
				}
				ui.Dynamic(func() {
					iconID := "collapseTimeline"
					if compact != p.TimelineTop.Get() {
						iconID = "expandTimeline"
					}
					p.ToolIcon(iconID, p.T(toggle), false, false, func() { p.setTimeline(!compact) })
				})
				if ordinary(p.Model) {
					p.heading("notes")
					ui.Text(func() string {
						m := p.Shell.Model.Get()
						return fmt.Sprintf("%d / %d", m.PageNumber, m.PageCount)
					}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				} else {
					if p.PageID != "" {
						p.caption(fmt.Sprintf("%s  %d / %d", p.T("page"), p.PageNumber, p.PageCount))
						p.toolDivider()
					}
					if rail < 2 || compact {
						p.heading("timeline")
					}
				}
				if !static && len(p.Cards) > 1 {
					p.caption(fmt.Sprintf("%s  %d / %d", p.T("step"), p.Index, len(p.Cards)-1))
				}
				if compact {
					title := p.stepName(p.Index)
					if static {
						title = card.Note
						if title == "" {
							title = p.T("addPageNote")
						}
						ui.ButtonBase().Style(flex, s.Align(s.Center), s.Padding(3, 8), s.Height(m.Control), s.Radius(6), s.Hover(s.Background(s.Hex(p.palette.Selected)))).Label(title).Tooltip(p.T("expandNotes")).FocusRing(true).OnClick(func() { p.setTimeline(false) }).Children(func() {
							ui.Text(title).Style(flex, s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.FontSize(13))
						})
					} else {
						ui.ButtonBase().Label(p.T("expandNotes")).Tooltip(title).FocusRing(true).Style(flex, s.Height(m.Control), s.Padding(0, 6), s.Radius(6), s.Hover(s.Background(s.Palette.Border))).OnClick(func() { p.setTimeline(false) }).Children(func() {
							ui.Text(title).Style(s.FontSize(13), s.SingleLine(true), s.MinWidth(0), s.FontWeight(s.Bold))
							if card.Note != "" {
								ui.Text("  "+card.Note).Style(flex, s.FontSize(12), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
							}
						})
					}
				} else {
					ui.Spacer()
				}
				if !static && len(p.Cards) > 1 {
					timing := func() { p.Do("author", "timeEditor") }
					if !compact && rail > 0 {
						p.ToolMenu("⋯", []Choice{
							{ID: "timeEditor", Label: p.T("timeEditor"), Disabled: p.ReadOnly},
							{ID: "delStep", Label: p.T("delStep"), Disabled: p.ReadOnly || p.Index == 0},
						}, func(k string) {
							if k == "timeEditor" {
								timing()
							} else {
								p.Do(k, "")
							}
						}).Label(p.T("timelineTools")).Tooltip(p.T("timelineTools")).Style(s.Width(m.Control), s.Padding(0))
					} else {
						p.iconButton("timeline", false, p.ReadOnly, timing).Tooltip(p.T("timeEditor"))
					}
					p.iconButton("prev", false, p.Index == 0, func() { p.Do("seek", str(p.Index-1)) })
					p.iconButton("next", false, p.Index >= len(p.Cards)-1, func() { p.Do("seek", str(p.Index+1)) })
					if compact || rail == 0 {
						p.iconButton("delStep", false, p.ReadOnly || p.Index == 0, p.run("delStep"))
					}
				}
				if p.PageID != "" {
					p.ToolMenu("＋ "+p.T("nextPose"), []Choice{
						{ID: "inheritPose", Label: p.T("inheritPose")},
						{ID: "add", Label: p.T("blankStop")},
					}, func(k string) { p.Do(k, "") }).Disabled(p.ReadOnly).Label(p.T("add")).Tooltip(p.T("nextPose"))
				} else if !static && !compact && rail > 0 {
					p.iconButton("add", false, p.ReadOnly, p.run("add"))
				} else {
					p.action("add", p.ReadOnly)
				}
			})
			if compact {
				return
			}
			if static {
				p.notesField(card)
				return
			}
			ui.Row().TrackScroll(p.timeline).ScrollbarStyle(p.Scrollbars()).Style(flex, s.Overflow(s.ScrollX), s.Gap(m.Gap+1), s.Align(s.Start)).Children(func() {
				for i, card := range p.Cards {
					cur := i == p.Index
					title := p.stepName(i)
					b := ui.ButtonBase().Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Justify(s.Center), s.Width(m.CardWidth), s.Height(m.Card), s.NoShrink(true), s.Gap(m.Padding+1), s.Padding(m.Padding, m.PanelInset-3), s.BorderWidth(1), s.Radius(p.palette.Radius), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Hex(p.palette.Selected)))).Label(title).Tooltip(title).AccessSelected(cur).FocusRing(true).OnClick(func() { p.Do("seek", strconv.Itoa(i)) })
					if p.appearance().recipe != "" {
						p.Kit.PaintCard(ui.Current(), b, func() bool { return cur }, true)
					}
					if cur {
						if p.appearance().recipe == "" {
							b.Style(s.Background(s.Hex(p.palette.Selected)), s.BorderColor(s.Palette.Accent))
						}
						b.Style(s.TextColor(s.Palette.Accent))
						if p.lastIndex != i {
							p.lastIndex = i
							b.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
						}
					}
					if i > 0 && !p.ReadOnly {
						b.Drag(i).OnDrop(func(from int, _ ui.Point) { p.Do("reorder", fmt.Sprintf("%d,%d", from, i)) })
					}
					b.Children(func() {
						ui.Row().Style(row).Children(func() {
							ui.Text(fmt.Sprintf("%02d", i)).Style(s.FontSize(12), s.FontWeight(s.Bold))
							ui.Spacer()
							if i > 0 {
								p.caption(fmt.Sprintf("%.2g s", float64(card.Duration)/1000))
							}
						})
						ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.SingleLine(true))
					})
				}
			})
		})
		if compact || static {
			return
		}
		ui.Divider()
		notesWidth := []float32{296, 240, 194}[rail]
		ui.Column().Style(s.Width(notesWidth), s.NoShrink(true), s.Gap(m.Gap), s.Padding(m.PanelInset-2, m.PanelInset)).Children(func() {
			ui.Row().Style(row, s.Height(24)).Children(func() {
				icon("notes")
				p.heading("notes")
				if rail < 2 {
					ui.Spacer()
					p.caption("Markdown")
				}
			})
			p.notesField(card)
		})
	})
}
func (p panel) notesField(card Card) {
	note := p.note
	hint := p.T("addNote")
	if p.Index == 0 && p.PageID != "" {
		hint = p.T("writePageNote")
	}
	if p.Index == 0 && p.PageID == "" {
		hint = p.T("base") + " · " + p.T("needStep")
	}
	p.appearance().inputs.TextArea(ui.Current(), note, p.T("notes")).Placeholder(hint).ReadOnly((p.Index == 0 && p.PageID == "") || p.ReadOnly).Style(flex, s.Padding(9), s.FontSize(13)).OnFocus(func(on bool) {
		if !on && p.note == note && note.Peek() != card.Note {
			if p.Index == 0 {
				p.Do("pageNote", note.Peek())
			} else {
				p.Do("note."+card.ID, note.Peek())
			}
		}
	})
}

func (p panel) stepName(i int) string {
	if i == 0 {
		return p.T("base")
	}
	if title := p.Cards[i].Title; title != "" {
		return title
	}
	return p.T("step") + " " + str(i)
}
func (p panel) options() {
	label := func(key string) {
		ui.Text(p.T(key)).Style(s.Width(86), s.NoShrink(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	}
	ui.Column().Style(s.Width(426), s.Gap(8), s.Padding(6), s.MaxHeight(576)).Children(func() {
		ui.Row().Style(row).Children(func() { p.heading("settings"); ui.Spacer(); p.caption("DeziroSlides  " + p.Version) })
		ui.ScrollView().TrackScroll(p.optionScroll).ScrollbarStyle(p.Scrollbars()).Style(s.MaxHeight(452), s.MinHeight(0), s.Padding(2, 14, 2, 2), s.Gap(6)).Children(func() {
			ui.Row().Style(row).OnKey(func(k ui.KeyEvent) bool {
				if k.Key != ui.KeyEscape {
					return false
				}
				p.settings.Set(false)
				return true
			}).Children(func() {
				label("editorDensity")
				p.densityPicker()
			})
			ui.Row().Style(row).Children(func() {
				label("material")
				p.choice("material", []string{"flat", "glass", "mica", "acrylic"}, p.Material, func(v string) { p.Do("material", v) })
			})
			ui.Row().Style(row).Children(func() {
				label("language")
				p.choice("language", []string{"简体中文", "English"}, map[bool]string{true: "English", false: "简体中文"}[p.Language == "en"], func(v string) { p.Do("language", v) })
			})
			ui.Row().Style(row).Children(func() {
				label("fontUnit")
				p.choice("fontUnit", []string{"px", "pt"}, p.SizeUnit(), func(v string) { p.Do("fontUnit", v) })
			})
			p.toggle("dark", p.Dark)
			ui.Divider()
			p.toggle("private", p.Strip)
			p.toggle("keep", p.Keep)
			p.toggle("wheelZoom", p.WheelZoom)
			if !p.WheelZoom {
				p.toggle("reverseWheel", p.ReverseWheel)
			}
			p.toggle("auto", p.Auto)
			if p.Auto {
				p.toggle("autoInstall", p.AutoInstall)
			}
			ui.Row().Style(row).Children(func() {
				p.button("check", false, p.run("check"))
				p.button("perfView", false, func() { p.settings.Set(false); p.Do("perfView", "") })
				ui.Spacer()
				if p.Update != "" {
					ui.Text(p.T(p.Update)).Style(s.FontSize(12), s.MaxWidth(205))
				}
			})
		})
		ui.Row().Style(row).Children(func() {
			if p.Available != "" {
				p.button("install", true, p.run("install"))
			}
			ui.Spacer()
			p.button("close", false, func() { p.settings.Set(false) })
		})
	})
}
