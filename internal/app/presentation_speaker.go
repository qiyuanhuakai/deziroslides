package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/audiocapture"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type privateControls struct {
	wallSecond, elapsedSecond                         int64
	setup, busy, mapOpen, grid, more                  *ui.Signal[bool]
	status, problem, timer, recordTime, meter, device *ui.Signal[string]
	devices                                           *ui.Signal[[]desktop.Choice]
}

func (c *privateControls) init() {
	*c = privateControls{
		setup: ui.NewSignal(false), busy: ui.NewSignal(false), mapOpen: ui.NewSignal(false), grid: ui.NewSignal(false), more: ui.NewSignal(false),
		status: ui.NewSignal(""), problem: ui.NewSignal(""), timer: ui.NewSignal("00:00"), recordTime: ui.NewSignal("00:00"),
		meter: ui.NewSignal(""), device: ui.NewSignal(""), devices: ui.NewSignalFunc([]desktop.Choice{}, func(a, b []desktop.Choice) bool { return false }),
	}
}
func elapsedTime(ms float64) string {
	n := max(0, int(math.Floor(ms/1000)))
	if n >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", n/3600, n/60%60, n%60)
	}
	return fmt.Sprintf("%02d:%02d", n/60, n%60)
}
func (a *audienceSurface) refreshClocks() {
	c, now := &a.speaker, time.Now()
	if v := now.Unix(); c.wallSecond != v {
		c.wallSecond = v
		a.clock.Set(now.Format("15:04:05"))
	}
	if v := int64(a.ink.Timer.Value / 1000); c.elapsedSecond != v {
		c.elapsedSecond = v
		c.timer.Set(elapsedTime(a.ink.Timer.Value))
	}
}

func (a *audienceSurface) updatePrivate() {
	c, s := &a.speaker, a.show
	a.refreshClocks()
	status := s.recordingStatus()
	c.status.Set(fmt.Sprint(status["phase"], status["voice"], status["issue"], s.microphone != nil))
	c.recordTime.Set(elapsedTime(store.Num(status["elapsedMs"], 0)))
	if m := s.microphone; m != nil {
		level := min(20, max(0, int((float64(m.rec.Level().PeakDB)+60)/3)))
		c.meter.Set(strings.Repeat("▰", level) + strings.Repeat("▱", 20-level))
	} else {
		c.meter.Set("")
	}
}
func (a *audienceSurface) privateCommand(cmd string) {
	c := &a.speaker
	switch cmd {
	case "map":
		c.mapOpen.Set(true)
	case "find", "grid":
		c.grid.Set(true)
	case "speaker":
		return
	default:
		a.choose(cmd)
	}
}
func (a *audienceSurface) privateMenu() []desktop.Command {
	return actionsFor(a.options(), a.privateCommand)
}
func (a *audienceSurface) privateKey(e ui.KeyEvent) bool {
	c := &a.speaker
	if c.setup.Peek() || c.grid.Peek() || c.mapOpen.Peek() {
		return false
	}
	if e.Mods == 0 {
		switch e.Key {
		case ui.KeyM:
			a.privateCommand("map")
			return true
		case ui.KeyG:
			a.privateCommand("grid")
			return true
		}
	}
	return a.key(e)
}
func (a *audienceSurface) speakerView() {
	desktop.WindowBase(func() desktop.Prefs { a.appearance.Get(); return a.prefs })
	ui.Dynamic(func() { a.appearance.Get(); a.speakerContent() })
}
func (a *audienceSurface) speakerContent() {
	p, c := a.prefs, &a.speaker
	p.NativeRoot().OnKey(a.privateKey).Children(func() {
		a.speakerTitle()
		ui.Divider()
		ui.Column().Style(fillRest, s.Gap(12), s.Padding(12, 16)).Children(func() {
			ui.Row().Style(fillRest, s.Gap(16), s.Align(s.Stretch)).Children(func() {
				left := ui.Column().Style(fillRest, s.Gap(9))
				left.Children(func() {
					a.monitor = a.screen(true)
					a.speakerTools()
					a.speakerTimer()
				})
				ui.Column().Style(s.Width(s.Percent(32)), s.MinWidth(257), s.MinHeight(0), s.Gap(8)).Children(func() {
					ui.Dynamic(func() {
						a.bar.Get()
						name := a.title(a.index() + 1)
						ui.Text(p.T("showNext") + "   ·   " + name).Style(smallLabel).Tooltip(name)
					})
					a.nextPlane = ui.Box().Label(p.T("showNext")).Style(s.Width(s.Fill), s.AspectRatio(16.0/9), s.MaxHeight(s.Percent(42)), s.Background(s.RGB(0, 0, 0)), s.Radius(8), s.Overflow(s.Clip)).Draw(func(d *ui.Painter, r ui.Rect) {
						if a.next != nil && a.nextAt == a.index() {
							a.paintPreview(d, r, a.next)
						} else if a.index() == len(a.show.public.Steps) {
							a.renderer.Label(d, r, p.T("showLast"), 14, 500, s.RGB(228, 231, 235), "center")
						}
					})
					p.ContextMenu(a.nextPlane, nil, a.privateMenu)
					ui.Row().Style(centeredRow).Children(func() {
						ui.Text(p.T("notes")).Style(fillRest, s.FontSize(15), s.FontWeight(s.Bold), s.SingleLine(true))
						p.Button("A−", false, false, func() { a.noteSize.Set(max(12, a.noteSize.Peek()-2)) }).Tooltip(p.T("showReduce"))
						p.Button("A+", false, false, func() { a.noteSize.Set(min(60, a.noteSize.Peek()+2)) }).Tooltip(p.T("showEnlarge"))
					})
					ui.Column().Style(fillRest, s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border), p.Chrome(), s.Padding(12), s.Overflow(s.Scroll)).Children(func() {
						ui.Dynamic(func() {
							a.bar.Get()
							ui.Text(a.noteText()).Selectable().Style(s.FontSize(a.noteSize.Get()))
						})
					})
				})
			})
			a.speakerFooter()
		})
		p.Dialog(c.mapOpen, func(panel ui.Element) { a.navigator(panel, c.mapOpen, true, true) })
		p.Dialog(c.grid, func(panel ui.Element) { a.navigator(panel, c.grid, false, true) })
		p.Dialog(c.setup, a.micSettings)
	})
}
func (a *audienceSurface) speakerTitle() {
	p, t := a.prefs, a.prefs.T
	ui.Row().DragWindow().Style(p.Chrome(), centeredRow, s.Height(49), s.Padding(0, 10)).Children(func() {
		p.Icon("popout", t("presenter"), false, false, func() { a.privateCommand("map") })
		ui.Dynamic(func() {
			a.bar.Get()
			title := a.title(a.index())
			ui.Text(title).Style(fillRest, s.SingleLine(true), s.FontSize(15), s.FontWeight(s.Bold)).Tooltip(title)
		})
		ui.Dynamic(func() { ui.Text(a.clock.Get()).Style(smallLabel, s.Width(74), s.FontSize(14)) })
		p.Icon("minWindow", t("minWindow"), false, false, func() {
			if w := a.show.speaker; w != nil {
				w.Minimize()
			}
		})
		ui.Dynamic(func() {
			k := "maxWindow"
			if a.maximized.Get() {
				k = "restoreWindow"
			}
			p.Icon(k, t(k), false, false, func() {
				if w := a.show.speaker; w != nil {
					w.ToggleMaximize()
				}
			}).MaximizeButton()
		})
		p.Icon("closeWindow", t("closeWindow"), false, false, func() {
			if w := a.show.speaker; w != nil {
				w.Close()
			}
		})
	})
}
func (a *audienceSurface) speakerTools() {
	p, t, c := a.prefs, a.prefs.T, &a.speaker
	ui.Row().Style(centeredRow, s.Gap(4), s.Height(35)).Children(func() {
		ui.Dynamic(func() {
			a.bar.Get()
			for _, k := range []string{"pointer", "laser", "pen", "highlighter", "eraser", "clear", "black", "white"} {
				a.icon(k)
			}
		})
		ui.Box().Style(fillRest)
		p.Icon("map", t("showMap"), false, false, func() { a.privateCommand("map") })
		p.Icon("grid", t("grid"), false, false, func() { a.privateCommand("grid") })
		ui.Dynamic(func() {
			a.marks.Get()
			p.Menu(c.more, "•••", a.options(), a.privateCommand).Label(t("more"))
		})
	})
}
func (a *audienceSurface) speakerTimer() {
	p, t, c := a.prefs, a.prefs.T, &a.speaker
	ui.Row().Style(centeredRow, s.Height(36)).Children(func() {
		ui.Dynamic(func() {
			v := c.timer.Get()
			w := 68
			if len(v) > 5 {
				w = 94
			}
			ui.Text(v).Style(s.Width(w), s.FontWeight(s.Bold), s.FontSize(18), s.SingleLine(true))
		})
		ui.Dynamic(func() {
			a.bar.Get()
			p.Button(t("up"), a.ink.Timer.Mode == "up", false, func() { a.command("up") }).Style(s.Padding(0, 7))
		})
		p.Field(t("showMinutes"), a.minutes).OnSubmit(func() { a.command("down") }).Style(s.Width(46))
		ui.Dynamic(func() {
			a.bar.Get()
			p.Button(t("down"), a.ink.Timer.Mode == "down", false, func() { a.command("down") }).Style(s.Padding(0, 7))
			k := "pause"
			if !a.ink.Timer.Running {
				k = "play"
			}
			p.Icon(k, t(k), false, false, func() { a.command("timer") })
			p.Icon("rotate", t("showResetClock"), false, false, func() { a.command("restart") })
		})
		ui.Box().Style(fillRest)
		if a.show.writableBook && !a.show.rehearse {
			ui.Dynamic(func() {
				c.status.Get()
				active := a.show.take != nil && a.show.take.capture != nil
				p.Icon("timeline", t("recordings"), active, false, func() { c.setup.Set(true) })
				if active {
					k, cmd := "pause", "pause"
					if a.show.take.paused != nil {
						k, cmd = "play", "resume"
					}
					p.Icon(k, t("rec"+strings.ToUpper(cmd[:1])+cmd[1:]), false, false, func() { a.show.recordAction(cmd, false) })
					p.Icon("exit", t("recStop"), false, false, func() { a.show.recordAction("stop", false) })
				}
			})
		}
	})
}
func (a *audienceSurface) speakerFooter() {
	p, t, c := a.prefs, a.prefs.T, &a.speaker
	ui.Divider()
	ui.Row().Style(centeredRow, s.Height(36), s.Gap(9)).Children(func() {
		p.Button(t("prev"), false, false, func() { a.command("prev") })
		ui.Dynamic(func() {
			a.bar.Get()
			p.Button(a.count(), false, false, func() { a.privateCommand("grid") })
		})
		ui.Dynamic(func() {
			a.bar.Get()
			text := a.title(a.index())
			ui.Text(text).Style(fillRest, smallLabel).Tooltip(text)
		})
		ui.Dynamic(func() {
			c.status.Get()
			if a.show.take != nil && a.show.take.capture != nil {
				key := "recLive"
				if a.show.take.paused != nil {
					key = "recPaused"
				}
				ui.Text(t(key)+"   "+c.recordTime.Get()).Style(smallLabel, s.TextColor(s.Palette.Accent))
			}
		})
		p.Button(t("menuExit"), false, false, func() { a.command("exit") })
		p.Button(t("next"), true, false, func() { a.command("next") })
	})
}
func (a *audienceSurface) micSettings(panel ui.Element) {
	p, t, c, sh := a.prefs, a.prefs.T, &a.speaker, a.show
	panel.Style(s.Width(485), s.MaxWidth(s.Percent(92)), s.MaxHeight(s.Percent(90)), s.Padding(22), s.Gap(14), s.Overflow(s.Scroll))
	ui.OnCleanup(func() {
		if sh.take == nil || sh.take.capture == nil {
			sh.stopMic()
		}
		c.busy.Set(false)
	})
	ui.Text(t("recSetup")).Style(s.FontSize(18), s.FontWeight(s.Bold))
	active := sh.take != nil && sh.take.capture != nil
	if active {
		ui.Dynamic(func() { c.status.Get(); ui.Text(t("recElapsed") + "  " + c.recordTime.Get()) })
		ui.Row().Style(centeredRow).Children(func() {
			p.Button(t("recDiscard"), false, false, func() { sh.recordAction("discard", false) })
			p.Button(t("recStopHint"), true, false, func() { sh.recordAction("stop", false) })
		})
	} else {
		ui.Text(t("recIntro")).Style(s.FontSize(13))
		if sh.take != nil && sh.take.visit != "" {
			ui.Text(t("recOne"))
		}
		ui.Row().Style(centeredRow).Children(func() {
			ui.Dynamic(func() {
				devices := append([]desktop.Choice{{ID: "", Label: t("recDefault")}}, c.devices.Get()...)
				p.Select(t("recDevice"), c.device.Peek(), devices, func(id string) { sh.stopMic(); c.busy.Set(false); c.device.Set(id) }).Style(fillRest)
			})
			p.Button(t("recDevices"), false, false, func() {
				go func() {
					devices, err := microphoneDevices()
					opts := []desktop.Choice{}
					for _, d := range devices {
						if d.Kind == audiocapture.KindMicrophone {
							opts = append(opts, desktop.Choice{ID: d.ID, Label: d.Name})
						}
					}
					mygo.RunOnMain(func() {
						if sh.host.show != sh || !c.setup.Peek() {
							return
						}
						c.devices.Set(opts)
						if err != nil || len(opts) == 0 {
							c.problem.Set(t("MIC_UNAVAILABLE"))
						}
					})
				}()
			})
		})
		ui.Dynamic(func() {
			c.status.Get()
			if c.busy.Get() {
				ui.Text(t("recPreparing")).Style(smallLabel)
				return
			}
			if sh.microphone != nil {
				p.Button(t("recDoneCheck"), false, false, func() { sh.stopMic(); a.updatePrivate() })
			} else {
				p.Button(t("recCheck"), false, false, func() { sh.startMic(c.device.Peek(), true) })
			}
		})
		ui.Dynamic(func() {
			if v := c.meter.Get(); v != "" {
				ui.Text(t("recMeter") + "   " + v).Style(smallLabel)
			}
		})
		ui.Dynamic(func() {
			busy := c.busy.Get()
			ui.Row().Style(centeredRow).Children(func() {
				p.Button(t("recStartSilent"), true, busy, func() { sh.recordAction("start", false) })
				p.Button(t("recStartMic"), false, busy, func() {
					if sh.microphone != nil {
						sh.recordAction("start", true)
					} else {
						sh.startMic(c.device.Peek(), false)
					}
				})
			})
		})
	}
	ui.Dynamic(func() {
		if msg := c.problem.Get(); msg != "" {
			ui.Text(msg).Style(s.FontSize(13))
		}
	})
	p.Button(t("close"), false, false, func() { c.setup.Set(false) })
}
