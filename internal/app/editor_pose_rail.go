package app

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A draft track never acquires a UID. Commit creates IDs once, previewing
// and navigating the draft cannot replace a selected action or add history.
type draftTrack struct {
	id, label string
	discrete  bool
}

func (t *motionTimeline) draftTracks() ([]draftTrack, error) {
	if !t.isNextPose() {
		return nil, nil
	}
	n := t.pose.next
	keys, err := t.nextChanges()
	if err != nil {
		return nil, err
	}
	var tracks []draftTrack
	visibility := func(id string, show bool) {
		label, mode := "poseExit", n.exit
		if show {
			label, mode = "poseEnter", n.entrance
		}
		for _, v := range poseEffects {
			if v[0] == mode {
				tracks = append(tracks, draftTrack{id, t.msg(label) + " · " + t.msg(v[1]), mode == "cut"})
			}
		}
	}
	for _, id := range n.added {
		if t.pose.finish[id]["visible"] != false {
			visibility(id, true)
		}
	}
	for _, c := range keys {
		if c.prop == "visible" {
			visibility(c.id, c.to != false)
			continue
		}
		lane := seqLane{kind: "keyframes", raw: O{"property": c.prop}}
		tracks = append(tracks, draftTrack{c.id, lane.visualName(t), false})
	}
	for _, id := range slices.Sorted(maps.Keys(t.pose.finish)) {
		if n.pending[id] != nil {
			continue
		}
		change, err := t.poseDiscrete(id)
		if err != nil {
			return nil, err
		}
		if len(change) > 0 {
			tracks = append(tracks, draftTrack{id, t.msg("poseTextChanged"), true})
		}
	}
	return tracks, nil
}

func (t *motionTimeline) poseRailTools() {
	p, n := t.h.prefs, t.pose.next
	ui.Row().Style(centeredRow, s.NoShrink(true), s.Gap(5), s.Overflow(s.ScrollX)).Children(func() {
		ui.Text(fmt.Sprintf(t.msg("poseEditing"), t.idx+1)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.SingleLine(true))
		p.ToolAction("preview", t.msg("posePreview"), !t.pose.pendingChanges(), t.previewNextPose)
		p.ToolAction("check", t.msg("seqPoseApply"), !t.pose.pendingChanges(), t.commitNextPose)
		p.ToolKey(t.msg("cancel")+"  Esc", false, t.cancelNextPose)
		ui.Spacer()
		ui.Text(t.notice.Get).Style(s.SingleLine(true), s.FontSize(12)).Tooltip(t.notice.Get)
		ui.Text(func() string { return strings.TrimSpace(n.duration.Get()) + " ms" }).Style(s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Bold))
	})
}

func (t *motionTimeline) poseRail() {
	ui.Column().Style(fillRest, s.Width(s.Fill), s.Gap(2), s.Overflow(s.Scroll), s.Align(s.Stretch)).Children(func() {
		ui.Dynamic(func() {
			t.change.Get()
			if !t.isNextPose() {
				return
			}
			n := t.pose.next
			rows, err := t.draftTracks()
			if err != nil {
				t.navHint(err.Error())
				return
			}
			if len(rows) == 0 {
				t.navHint(t.msg("poseDetails"))
				return
			}
			duration, err := strconv.Atoi(strings.TrimSpace(n.duration.Get()))
			if err != nil || duration < 1 || duration > 600000-n.ms {
				t.navHint(t.msg("MOTION_TIME"))
				return
			}
			accent, line := s.Hex(t.cv.Theme.Accent), s.Hex(t.cv.Theme.Border)
			for _, row := range rows {
				title := t.label(row.id)
				on := slices.Contains(t.selection, row.id)
				timeLabel := fmt.Sprintf("0 – %d ms", duration)
				if row.discrete {
					timeLabel = fmt.Sprintf("%d ms  ·  %d%%", (duration*n.switchAt+50)/100, n.switchAt)
				}
				hint := strings.Join([]string{title, row.label, timeLabel}, "   ·   ")
				button := ui.ButtonBase().Label(hint).Tooltip(hint).FocusRing(true).AccessSelected(on).Style(centeredRow, s.Width(s.Fill), s.NoShrink(true), s.Height(29), s.Radius(5), s.Padding(2, 8), s.Gap(7), s.Hover(s.Background(s.Palette.Border)))
				if on {
					button.Style(s.Background(seqTint(accent, 31)))
				}
				button.OnClick(func() {
					if t.isNextPose() {
						t.choose([]string{row.id})
					}
				}).Children(func() {
					ui.Text(title).Style(s.Width(s.Percent(23)), s.MaxWidth(219), s.MinWidth(0), s.SingleLine(true), s.FontSize(12), s.FontWeight(580))
					ui.Text(row.label).Style(s.Width(s.Percent(23)), s.MaxWidth(203), s.MinWidth(0), s.SingleLine(true), s.FontSize(12))
					ui.Box().Style(fillRest, s.Height(16)).Draw(func(p *ui.Painter, b ui.Rect) {
						if b.W < 12 {
							return
						}
						p.Fill(ui.Rect{X: b.X + 4, Y: b.Y + 6, W: b.W - 8, H: 4}, line, 2)
						mark := func(at float32) { p.Fill(ui.Rect{X: b.X + at*(b.W-9), Y: b.Y + 1, W: 9, H: 14}, accent, 3) }
						if row.discrete {
							mark(float32(n.switchAt) / 100)
						} else {
							p.Fill(ui.Rect{X: b.X + 3, Y: b.Y + 3, W: b.W - 6, H: 10}, seqTint(accent, 96), 4)
							mark(0)
							mark(1)
						}
					})
					ui.Text(timeLabel).Style(s.Width(122), s.FontSize(12), s.SingleLine(true))
				})
			}
		})
	})
}
