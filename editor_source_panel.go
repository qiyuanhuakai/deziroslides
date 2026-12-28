package main

import (
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

var sourceTemplates = [][2]string{
	{"sourceFraction", `\frac{a}{b}`}, {"sourceRoot", `\sqrt{x}`},
	{"sourceScript", `x_{i}^{2}`}, {"sourceWrap", `\left( x \right)`},
	{"sourceSum", `\sum_{i=1}^{n} x_i`}, {"sourceInt", `\int_{a}^{b} f(x)\,dx`},
	{"sourceMat", `\begin{pmatrix}a & b \\ c & d\end{pmatrix}`},
	{"sourcePair", `\begin{cases}x & x\geq 0 \\ -x & x<0\end{cases}`},
	{"sourceAligned", `\begin{aligned}a &= b+c \\ &= d\end{aligned}`},
}

const typstExample = "sum_(i=1)^n i = (n (n+1)) / 2"

var typstTemplates = [][2]string{
	{"sourceFraction", "(a + b) / c"}, {"sourceRoot", "sqrt(x)"},
	{"sourceScript", "x_i^2"}, {"sourceWrap", "lr((x))"},
	{"sourceSum", "sum_(i=1)^n x_i"}, {"sourceInt", "integral_a^b f(x) dif x"},
	{"sourceMat", "mat(a, b; c, d)"}, {"sourcePair", "cases(x & x >= 0, -x & x < 0)"},
	{"sourceAligned", `a &= b + c \ &= d`},
}

func (d *sourceStrip) switchSyntax(syntax string) {
	if d.area != nil && d.area.Composing() {
		d.notify(d.T("imeFinish"))
		return
	}
	if syntax == d.language.Peek() || syntax != "latex" && syntax != "typst" {
		return
	}
	// Only switch the untouched placeholder. Preserve authored source at all times.
	if !d.editing && d.original.text == defaultTeX && (d.input.Peek() == typstExample || d.input.Peek() == defaultTeX) {
		if syntax == "typst" {
			d.input.Set(typstExample)
		} else {
			d.input.Set(defaultTeX)
		}
	}
	d.language.Set(syntax)
	d.schedule()
	if d.area != nil {
		d.area.Focus()
	}
}

func (d *sourceStrip) inputMenu() {
	syntax := d.language.Get()
	templates := sourceTemplates
	history := d.sourceRecent
	if syntax == "typst" {
		templates = typstTemplates
		history = d.typstRecent
	}
	d.Select(d.T("mathSyntax"), syntax, []desktop.Choice{{ID: "latex", Label: "LaTeX"}, {ID: "typst", Label: "Typst"}}, d.switchSyntax).Style(s.Width(105), s.MinWidth(93), s.Height(29), s.NoShrink(true)).Tooltip(d.T("mathSyntaxHint"))
	var menu, symbols, recent []desktop.Choice
	for _, opt := range templates {
		menu = append(menu, desktop.Choice{ID: opt[1], Label: d.T(opt[0])})
	}
	for _, pair := range strings.Fields(`α\alpha β\beta γ\gamma Δ\Delta π\pi μ\mu σ\sigma λ\lambda Ω\Omega θ\theta ϕ\phi ∞\infty ≠\ne ≈\approx ≤\leq ≥\geq ±\pm ×\times →\to ∈\in ∂\partial ∇\nabla`) {
		symbol, command, _ := strings.Cut(pair, `\`)
		code := `\` + command
		if syntax == "typst" {
			code = command
			if v, ok := map[string]string{"infty": "oo", "ne": "!=", "approx": "approx", "leq": "<=", "geq": ">=", "pm": "plus.minus", "times": "times", "to": "->", "in": "in", "partial": "diff"}[command]; ok {
				code = v
			}
		}
		symbols = append(symbols, desktop.Choice{ID: code + " ", Label: symbol + "   " + code})
	}
	for _, f := range history {
		label := []rune(strings.Join(strings.Fields(f), " "))
		if len(label) > 32 {
			label = append(label[:32], '…')
		}
		recent = append(recent, desktop.Choice{ID: f, Label: string(label)})
	}
	insert := func(code string) {
		if d.area == nil || d.area.Composing() {
			return
		}
		a, b := d.area.TextSelection()
		d.area.ReplaceText(a, b, code)
		d.area.Focus()
	}
	d.ToolMenu(d.T("sourceTemplates"), menu, insert)
	d.ToolMenu(d.T("sourceSymbols"), symbols, insert)
	if len(recent) > 0 {
		d.ToolMenu(d.T("sourceRecent"), recent, insert)
	}
}

func (d *sourceStrip) submitSource() {
	if err := d.confirm(true); err != nil {
		d.focusProblem()
		if d.problem == nil {
			d.status.Set(err.Error())
		}
		return
	}
	d.plane.Focus()
}

func (d *sourceStrip) focusProblem() {
	if a := d.area; a != nil {
		a.Focus()
		if d.offset >= 0 {
			n := utf8.RuneCountInString(d.input.Peek())
			a.SetTextSelection(min(d.offset, n), min(n, d.offset+d.length))
		}
	}
}

func (d *sourceStrip) sourceKey(k ui.TextKey) bool {
	if d.area != nil && d.area.Composing() {
		return false
	}
	switch k.Key {
	case ui.KeyEscape:
		d.finish()
		d.plane.Focus()
		return true
	case ui.KeyEnter:
		if k.Mods&(ui.Ctrl|ui.Cmd) != 0 {
			d.submitSource()
			return true
		}
	}
	return false
}

func (d *sourceStrip) options() {
	t := d.T
	switch d.kind {
	case "equation":
		d.Toggle(t("blockMath"), d.flag.Peek(), d.flag.Set)
		d.ToolMenu(t("align"), []desktop.Choice{{ID: "left", Label: t("sourceLeft")}, {ID: "center", Label: t("sourceMiddle")}, {ID: "right", Label: t("sourceRight")}}, d.align.Set)
		ui.Dynamic(func() {
			if !d.flag.Get() {
				return
			}
			ui.Text(t("sourceNumber")).Style(s.FontSize(12), s.SingleLine(true))
			d.Field(t("sourceNumber"), d.number).Placeholder(t("sourceNumberHint")).Style(s.Width(76), s.Height(28))
		})
	case "code":
		ui.Dynamic(func() {
			label := t("codeTheme")
			choices := []desktop.Choice{}
			for _, option := range [][2]string{{"light", "codeDay"}, {"dark", "codeNight"}, {"plain", "codePlain"}} {
				selected := d.theme.Get() == option[0]
				name := t(option[1])
				if selected {
					label = name
				}
				choices = append(choices, desktop.Choice{ID: option[0], Label: name, Selected: selected})
			}
			d.ToolMenu(label, choices, d.theme.Set).Tooltip(t("codeTheme"))
		})
		ui.Text(t("language")).Style(s.FontSize(12), s.SingleLine(true))
		d.Field(t("language"), d.language).Style(s.Width(106), s.Height(28))
		d.Toggle(t("lineNumbers"), d.flag.Peek(), d.flag.Set)
		ui.Text(t("highlightLines")).Style(s.FontSize(12), s.SingleLine(true))
		d.Field(t("highlightLines"), d.lines).Placeholder("1, 3-5").Style(s.Width(94), s.Height(28))
	case "markdown":
		d.Toggle(t("sourceConvert"), d.flag.Peek(), d.flag.Set)
	}
	if d.kind == "code" || d.kind == "markdown" {
		d.Toggle(t("codeWrap"), !d.nowrap.Peek(), func(wrap bool) { d.nowrap.Set(!wrap) })
	}
}
func (d *sourceStrip) tools(label string) {
	t := d.T
	ui.Row().Style(centeredRow, s.NoShrink(true), s.Gap(4)).Children(func() {
		ui.Row().Style(centeredRow, fillRest, s.Gap(5), s.Overflow(s.ScrollX)).Children(func() {
			ui.Text(label).Style(s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Bold), s.NoShrink(true))
			if d.kind == "equation" {
				ui.Dynamic(d.inputMenu)
			}
			ui.Dynamic(func() {
				big := d.enlarged.Get()
				title := t("sourceResult")
				if big {
					title = t("sourceWrite")
				}
				d.ToolKey(title, big, func() {
					d.enlarged.Set(!big)
					if !big {
						d.refreshSource()
					} else {
						d.area.Focus()
					}
				})
			})
			d.ToolKey(t("copySource"), false, func() {
				d.ctx.Clipboard().SetData(transfer.TextData(d.input.Peek()))
				d.notify(t("sourceCopied"))
			})
		})
		ui.Dynamic(func() {
			on := d.docked.Get()
			label := t("sourceDock")
			if on {
				label = t("sourceFloat")
			}
			d.ToolIcon("pin", label, on, false, func() { d.sourceDocked = !on; d.docked.Set(!on) })
		})
		d.ToolIcon("closeWindow", t("cancel"), false, false, func() { d.finish(); d.plane.Focus() }).Tooltip(t("cancel") + "   Esc")
		d.ToolIcon("check", t("apply"), true, false, d.submitSource).Tooltip(t("apply") + "   Ctrl+Enter")
	})
}

func (e *nativeEditor) sourcePanel() {
	if e.sourceBar == nil {
		return
	}
	size := e.plane.Size()
	ui.Dynamic(func() {
		d := e.sourceBar.Get()
		if d == nil {
			return
		}
		label := d.T(map[string]string{"code": "sourceCode", "markdown": "editMarkdown", "equation": "equationSource"}[d.kind])
		attr := func() s.Attr {
			view := size.Get()
			e.display.Get()
			d.stamp.Get()
			ctl := d.Metrics().Control
			top := float32(8)
			if e.rulers.Get() {
				top += 18
			}
			bottom := e.barInset() + 8
			width := min(float32(732), max(80, view.Width-16))
			height := float32(126) + 2*ctl
			if d.kind != "equation" {
				height += 48
			}
			if d.enlarged.Get() {
				height += 150
			}
			height = min(height, max(94, view.Height-bottom-top))
			box := ui.Rect{X: view.Width * .5, Y: view.Height * .5}
			if d.shown != nil {
				box = e.transform(view.Width, view.Height).rect(d.shown.Box)
			}
			pt := placeContext(ui.Rect{W: view.Width, H: view.Height}, box, width, height, top, bottom, false)
			if pt.Y+pt.H <= box.Y || pt.Y >= box.Y+box.H {
				pt.X = max(8, min(view.Width-width-8, box.X+(box.W-width)*.5))
			}
			if d.docked.Get() {
				pt.X = (view.Width - width) * .5
				pt.Y = max(top, view.Height-height-bottom)
			}
			return s.Of(s.Left(pt.X), s.Top(pt.Y), s.Width(width), s.Height(height))
		}
		ui.Column().Label(label+" · "+d.T("sourceMore")).Style(s.Position(s.Absolute), s.Dynamic(attr), s.Padding(8), s.Gap(5), s.Align(s.Stretch), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border), d.FloatingBar(), s.Overflow(s.Clip)).Children(func() {
			d.tools(label)
			d.area = d.Area(label, d.input, false, true).OnTextKey(d.sourceKey).OnSubmit(d.submitSource)
			d.area.Style(s.Width(s.Fill), s.MinHeight(0), s.FontSize(15), s.Padding(5, 9), s.Dynamic(func() s.Attr {
				if d.enlarged.Get() && d.kind != "equation" {
					return s.Of(s.Height(0), s.Padding(0), s.BorderWidth(0))
				}
				if d.enlarged.Get() {
					return s.Height(66)
				}
				return fillRest
			}))
			d.area.TextRanges(func() []ui.TextRange {
				d.stamp.Get()
				if d.problem == nil || d.offset < 0 || d.input.Get() != d.last.text {
					return nil
				}
				n := utf8.RuneCountInString(d.last.text)
				if n == 0 {
					return nil
				}
				return []ui.TextRange{{Start: min(d.offset, n-1), End: min(n, d.offset+d.length), Background: s.RGBA(255, 75, 58, .28), BorderColor: s.Hex("#e44d48"), BorderWidth: 1, Radius: 2}}
			})
			ui.Dynamic(func() {
				if !d.enlarged.Get() {
					return
				}
				ui.Box().Label(d.T("sourcePreview")).Style(fillRest, s.Width(s.Fill), s.Radius(6), s.Overflow(s.Clip)).Draw(func(p *ui.Painter, b ui.Rect) {
					if d.shown == nil || e.frame == nil || b.W <= 20 || b.H <= 12 {
						return
					}
					bg := e.frame.Background
					p.Fill(b, s.Hex(bg), 6)
					b.X += 10
					b.Y += 6
					b.W -= 20
					b.H -= 12
					e.renderer.PaintSource(p, d.shown, b, d.zoom.Peek())
				}).Children(func() {
					if d.kind == "equation" {
						ui.Row().Style(s.Position(s.Absolute), s.Top(4), s.Right(6), s.Gap(3)).Children(func() {
							for _, key := range []string{"zoomOut", "zoomIn"} {
								dir := float32(.35)
								symbol := "+"
								if key == "zoomOut" {
									dir = -.35
									symbol = "−"
								}
								d.ToolKey(symbol, false, func() { d.zoom.Set(max(.5, min(6, d.zoom.Peek()+dir))); d.repaint() }).Tooltip(d.T(key))
							}
						})
					}
				})
			})
			ui.Row().Style(centeredRow, s.Overflow(s.ScrollX), s.NoShrink(true), s.Gap(7)).Children(d.options)
			ui.Dynamic(func() {
				if status := d.status.Get(); status != "" {
					ui.Text(status).Style(s.TextColor(s.Hex("#dc5637")), s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Bold)).Tooltip(status).OnClick(d.focusProblem)
				} else {
					hint := d.T("sourceEnter")
					if d.timed {
						hint = clockText(d.at) + " s  ·  " + d.T(d.writeMode()) + "  ·  " + d.sourceLabel + "  ·  " + hint
					}
					ui.Text(hint).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12), s.SingleLine(true), s.Width(s.Fill)).Tooltip(hint)
				}
			})
		})
		for _, input := range []*inputValue{d.input, d.language, d.lines, d.number, d.align, d.theme} {
			ui.Watch(input.Get, func(v, old string) {
				if v != old {
					d.schedule()
				}
			})
		}
		ui.Watch(d.nowrap.Get, func(v, old bool) {
			if v != old {
				d.schedule()
			}
		})
		ui.Watch(d.flag.Get, func(v, old bool) {
			if v != old {
				d.schedule()
			}
		})
		e.ctx.After(time.Millisecond, func() {
			if e.editingSource() != d {
				return
			}
			d.area.Focus()
			if !d.editing {
				d.area.SetTextSelection(0, utf8.RuneCountInString(d.input.Peek()))
			}
		})
	})
}
