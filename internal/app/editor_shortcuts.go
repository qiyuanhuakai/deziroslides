package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
)

type shortcutRow struct{ keys, action string }

var shortcutGuideGroups = []struct {
	title   string
	entries []shortcutRow
}{
	{"kbDoc", []shortcutRow{{"F1", "kbDoc0"}, {"F6", "kbDoc1"}, {"F8", "kbDoc2"}, {"Ctrl+N / O / S", "kbDoc3"}, {"Ctrl+Shift+S", "kbDoc4"}, {"Ctrl+M / T", "kbDoc5"}, {"Ctrl+F / H", "kbDoc6"}, {"Ctrl+Shift+H", "kbDoc7"}, {"Ctrl+Z / Y", "kbDoc8"}}},
	{"kbCanvas", []shortcutRow{{"Tab / Shift+Tab", "kbCanvas0"}, {"Enter / F2", "kbCanvas1"}, {"Ctrl+G / Ctrl+Shift+G", "kbCanvas2"}, {"Ctrl+D", "kbCanvas3"}, {"Ctrl+Shift+C / V", "kbCanvas4"}, {"← ↑ → ↓", "kbCanvas5"}, {"Ctrl", "kbCanvas6"}, {"Shift", "kbCanvas7"}, {"Alt", "kbCanvas8"}, {"Space", "kbCanvas9"}, {"PgUp / PgDn", "kbCanvas10"}, {"Esc", "kbCanvas11"}}},
	{"kbContent", []shortcutRow{{"Ctrl+Enter", "kbContent0"}, {"Esc", "kbContent1"}, {"Tab / Enter", "kbContent2"}}},
	{"kbRail", []shortcutRow{{"← / →", "kbRail0"}, {"↑ / ↓", "kbRail1"}, {"Space", "kbRail2"}, {"Enter", "kbRail3"}, {"Ctrl+C / V", "kbRail4"}, {"Delete", "kbRail5"}, {"Esc", "kbRail6"}}},
	{"kbShow", []shortcutRow{{"F5 / Shift+F5", "kbShow0"}, {"Space / → / ←", "kbShow1"}, {"M / G", "kbShow2"}, {"Alt+1–4", "kbShow3"}, {"L / P / H", "kbShow4"}, {"Shift+E / E", "kbShow5"}, {"B / W", "kbShow6"}, {"S / N", "kbShow7"}, {"K / Esc", "kbShow8"}}},
}

func searchChord(v string) string {
	return strings.ToLower(strings.NewReplacer(" ", "", "＋", "+", "\t", "").Replace(v))
}
func (e *nativeEditor) shortcutGuide() {
	if e.dialogOpen.Peek() {
		return
	}
	d := e.newDialog("shortcutGuide", 662)
	query := ui.NewSignal("")
	d.build = func() {
		d.Field(d.title, query).Placeholder(d.T("kbPlaceholder")).Style(s.Width(s.Fill), s.NoShrink(true)).AutoFocus()
		ui.Dynamic(func() {
			q := searchChord(query.Get())
			anyMatch := false
			if q != "" && e.cv.Navigator.Current != "" {
				for _, cmd := range []struct {
					key, aliases string
					run          func()
				}{
					{"treeNav", "语义 图层 层级 objects layers semantics", func() { e.h.shell.FoldLeft.Set(false); e.h.shell.Navigation.Set("treeNav") }},
					{"linksNav", "依赖 关联 dependencies references", e.openLinks},
					{"relationEditor", "关系 跟随 连接 relations follow", func() { e.tool("relationEditor") }},
					{"motion", "动效 动画窗格 effects animations", e.h.shell.ShowAnimations},
					{"seqAuto", "自动录入关键帧 auto keyframe record changes", func() { e.h.shell.ShowMotion(); e.seq.run("seqAuto") }},
				} {
					if strings.Contains(searchChord(cmd.aliases+" "+d.T(cmd.key)), q) {
						anyMatch = true
						d.ToolAction(cmd.key, d.T(cmd.key), false, func() { d.dismiss(); cmd.run() })
					}
				}
			}
			for _, category := range shortcutGuideGroups {
				matchGroup := strings.Contains(searchChord(d.T(category.title)), q)
				heading := false
				for _, row := range category.entries {
					action := d.T(row.action)
					if !matchGroup && !strings.Contains(searchChord(action), q) && !strings.Contains(searchChord(row.keys), q) {
						continue
					}
					if !heading {
						if anyMatch {
							ui.Divider()
						}
						d.header(category.title)
						heading, anyMatch = true, true
					}
					ui.Row().Style(centeredRow, s.NoShrink(true), s.Gap(14)).Children(func() {
						ui.Text(row.keys).Style(s.Width(162), s.NoShrink(true), s.FontWeight(s.Bold), s.FontSize(13))
						ui.Text(action).Style(fillRest, s.FontSize(13), s.TextColor(s.Palette.TextMuted))
					})
				}
			}
			if !anyMatch {
				d.hint(d.T("kbEmpty"))
			}
		})
	}
	d.show()
}
