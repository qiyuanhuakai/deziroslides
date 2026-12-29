package ui

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A named layout inherits a task's tools, but not later changes to its
// panels. Selection, slide, document and proposal state never go here.
type NamedWorkspace struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Base   string      `json:"base"`
	Layout PanelLayout `json:"layout"`
}

func (b WorkspaceProfiles) Equal(other WorkspaceProfiles) bool {
	return b.Active == other.Active && b.Edit == other.Edit && b.Motion == other.Motion && b.Review == other.Review && slices.Equal(b.Custom, other.Custom)
}
func (b WorkspaceProfiles) find(id string) int {
	return slices.IndexFunc(b.Custom, func(c NamedWorkspace) bool { return c.ID == id })
}
func (b WorkspaceProfiles) has(key string) bool {
	return slices.Contains(workspaceKeys, key) || b.find(key) >= 0
}
func (b WorkspaceProfiles) base() string {
	if i := b.find(b.Active); i >= 0 {
		return b.Custom[i].Base
	}
	return b.Active
}

func (p panel) shortWorkspaceTitle(title string) string {
	// Measure the label separately from its dropdown chevron. A character
	// count can let wide glyphs cover the next toolbar action.
	c := ui.Current()
	theme := p.Kit.Theme(c)
	style := s.Of(s.Font(theme.Font), s.FontSize(theme.FontSize), s.SingleLine(true))
	line := c.ShapeText(title, style, 100)
	if line.Truncated && len(line.Lines) != 0 {
		return string(line.Runes[:line.Lines[0].End]) + "…"
	}
	return title
}

func workspaceNameIssue(name, except string, others []NamedWorkspace) string {
	if name == "" || utf8.RuneCountInString(name) > 24 || strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' }) >= 0 {
		return "workspaceNameError"
	}
	for _, key := range workspaceKeys {
		for _, label := range phrases["workspace."+key] {
			if strings.EqualFold(name, label) {
				return "workspaceDuplicate"
			}
		}
	}
	for _, item := range others {
		if item.ID != except && strings.EqualFold(name, item.Name) {
			return "workspaceDuplicate"
		}
	}
	return ""
}

func cleanWorkspaces(list []NamedWorkspace) []NamedWorkspace {
	var out []NamedWorkspace
	seen := map[string]bool{}
	for _, c := range list {
		n, err := strconv.Atoi(strings.TrimPrefix(c.ID, "custom-"))
		c.Name = strings.TrimSpace(c.Name)
		if err != nil || n < 1 || c.ID != "custom-"+strconv.Itoa(n) || seen[c.ID] || !slices.Contains(workspaceKeys, c.Base) || workspaceNameIssue(c.Name, "", out) != "" {
			continue
		}
		c.Layout = normalizeLayout(c.Base, c.Layout)
		out = append(out, c)
		seen[c.ID] = true
	}
	return out
}

func (w *Shell) editWorkspace(action, raw string) string {
	b := w.LayoutSnapshot()
	i := b.find(b.Active)
	name := strings.TrimSpace(raw)
	except := ""
	if action == "renameWorkspace" {
		except = b.Active
	}
	if action != "deleteWorkspace" {
		if issue := workspaceNameIssue(name, except, b.Custom); issue != "" {
			return issue
		}
	}
	switch action {
	case "saveWorkspace":
		id := "custom-1"
		for n := 2; b.has(id); n++ {
			id = "custom-" + strconv.Itoa(n)
		}
		c := NamedWorkspace{ID: id, Name: name, Base: b.base(), Layout: *b.layout(b.Active)}
		b.Custom = append(b.Custom, c)
		b.Active = id
	case "renameWorkspace":
		if i < 0 {
			return "workspaceNameError"
		}
		b.Custom[i].Name = name
	case "deleteWorkspace":
		if i < 0 {
			return "workspaceNameError"
		}
		b.Active = b.Custom[i].Base
		b.Custom = slices.Delete(b.Custom, i, i+1)
		w.applyWorkspace(b)
		return ""
	default:
		return "workspaceNameError"
	}
	// Saving and renaming a layout should not reset a scrolled panel.
	w.profiles.Set(b)
	return ""
}

func (p panel) workspaceEditor(dialog ui.Element) {
	action := p.workspaceAction
	profiles := p.profiles.Peek()
	name := ""
	title := "workspaceSaveAsTitle"
	if action != "saveWorkspace" {
		if i := profiles.find(profiles.Active); i >= 0 {
			name = profiles.Custom[i].Name
		}
		title = "workspaceRenameTitle"
	}
	deleting := action == "deleteWorkspace"
	ok := "yes"
	if deleting {
		title = "workspaceDeleteTitle"
		ok = "delete"
	}
	value := ui.NewSignal(name)
	problem := ui.NewSignal("")
	closeDialog := func() { p.workspaceDialog.Set(false) }
	submit := func() {
		if !p.workspaceDialog.Peek() {
			return
		}
		if issue := p.editWorkspace(action, value.Peek()); issue != "" {
			problem.Set(issue)
			return
		}
		closeDialog()
	}
	m := p.Metrics()
	dialog.Label(p.T(title)).Style(s.Width(410), s.Padding(18), s.Gap(12), s.Align(s.Stretch))
	ui.Text(p.T(title)).Style(s.FontSize(17), s.FontWeight(s.Bold))
	if deleting {
		ui.Text(name).Style(s.FontSize(14), s.FontWeight(s.Bold))
		ui.Text(p.T("workspaceDeleteHint")).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	} else {
		ui.Text(p.T("workspaceLocal")).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		p.Prefs.Field(p.T("workspaceName"), value).Placeholder(p.T("workspaceName")).OnSubmit(submit).AutoFocus().Style(s.Height(m.Field))
		ui.Dynamic(func() {
			if why := problem.Get(); why != "" {
				ui.Text(p.T(why)).Style(s.FontSize(13))
			}
		})
	}
	ui.Row().Style(row, s.Justify(s.End)).Children(func() {
		p.Prefs.Button(p.T("cancel"), false, false, closeDialog).Style(s.Height(m.Control))
		p.Prefs.Button(p.T(ok), !deleting, false, submit).Style(s.Height(m.Control))
	})
}
