package app

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func dataPicture(v any) *ui.Bitmap {
	_, b64, ok := strings.Cut(store.Str(v), ",")
	if !ok || len(b64) > 64<<20 {
		return nil
	}
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil
	}
	img, _ := ui.DecodeBitmap(data)
	return img
}
func (d *editDialog) filePanel() {
	f := store.Obj(d.request["file"])
	token, mode := store.Str(f["token"]), store.Str(f["mode"])
	data := store.Obj(f["data"])
	d.width = 692
	d.title = d.T("fileDialog." + mode)
	send := func(q fileRequest) error {
		q.Token = token
		return d.h.fileAction("files.command", jsonText(q))
	}
	sendNow := func(q fileRequest) { d.report(send(q)) }
	d.cancel = func() {
		if p := d.h.files.panel; p != nil && p.token == token && d.h.files.cancel == nil {
			_ = send(fileRequest{Action: "close"})
		}
	}
	caption := func() {
		if name := store.Str(f["name"]); name != "" && name != "." {
			ui.Text(name).Style(s.FontWeight(s.Bold), s.SingleLine(true)).Tooltip(name)
		}
	}
	button := func(k, action string) {
		d.Button(d.T(k), false, false, func() { sendNow(fileRequest{Action: action}) })
	}
	review := ui.NewSignal[*O](nil)
	var params func() (fileRequest, error)
	check := func() {
		q, err := params()
		if err != nil {
			d.report(err)
			return
		}
		q.Token = token
		task, err := d.h.fileTask(q)
		if err != nil {
			d.report(err)
			return
		}
		var result O
		var bitmap preparedPreview
		d.async(func() error {
			out, err := d.api.reviewFileTask(task)
			if err != nil {
				return err
			}
			result = out
			if plan, ok := out["plan"].(*store.Plan); ok {
				bitmap, err = prepareDraft(plan, 0, math.Inf(1), nil)
				delete(out, "plan")
			} else if out["cover"] != nil {
				bitmap = readyPreview(dataPicture(out["cover"]))
				delete(out, "cover")
			}
			return err
		}, func() { review.Set(&result); d.previewImage.Set(bitmap.bitmap()) })
	}
	params = func() (fileRequest, error) { return fileRequest{}, nil }
	details := func() {
		ui.Dynamic(func() {
			result := review.Get()
			if result == nil {
				return
			}
			if info := (*result)["review"]; info != nil {
				d.Area(d.T("outputPreflight"), ui.NewSignal(indentJSON(info)), true, true).Style(s.Width(s.Fill), s.Height(145), s.NoShrink(true))
			}
			if report, ok := (*result)["report"].(*store.Rescue); ok && report != nil {
				d.hint(d.T("recoverable") + " · " + strings.Join(report.Recovered, ", "))
				if len(report.Removed) > 0 {
					d.hint(d.T("omittedPages") + " · " + strings.Join(report.Removed, ", "))
				}
				for _, issue := range report.Issues {
					row := issue.ID + "   " + d.T(issue.Code) + "  " + strings.Join(issue.Pages, ", ")
					if issue.Repaired {
						row = issue.ID + "   " + d.T("relinked")
					}
					ui.Row().Style(centeredRow).Children(func() {
						ui.Text(row).Style(fillRest, s.SingleLine(true)).Tooltip(row)
						if issue.Collection == "assets" {
							d.Button(d.T("locateMedia"), false, false, func() { sendNow(fileRequest{Action: "relink", ID: issue.ID}) })
						}
					})
				}
			}
		})
	}
	d.footer = func() { d.Button(d.T("fileCheck"), false, d.busy.Get(), check) }
	switch mode {
	case "library":
		d.footer = nil
		d.width = 768
		d.build = func() {
			ui.Row().Style(centeredRow, s.Wrap(true)).Children(func() {
				for _, k := range []string{"open", "fromTemplate", "fileInsert", "editTemplate", "editScene"} {
					d.Button(d.T(k), k == "open", false, func() { sendNow(fileRequest{Action: "browse", Mode: k}) })
				}
			})
			ui.Divider()
			if d.drafts.Peek() > 0 {
				d.Button(d.T("lostDraft"), false, false, d.recover)
			}
			ui.Dynamic(func() {
				if review.Get() == nil {
					return
				}
				items := store.List((*review.Peek())["items"])
				if len(items) == 0 {
					d.hint(d.T("emptyRecents"))
					return
				}
				for _, it := range items {
					v := store.Obj(it)
					name := store.Str(v["name"])
					source := ""
					switch valText(v["kind"]) {
					case dzs.Template:
						source = "editTemplate"
					case dzs.Scene:
						source = "editScene"
					}
					open := func(action string) {
						sendNow(fileRequest{Action: "recent", Index: int(store.Num(v["index"], -1)), Mode: action})
					}
					row := ui.Row().Style(centeredRow, s.Padding(5), s.Radius(7), s.Hover(s.Background(s.Palette.Border)))
					d.ContextMenu(row, nil, func() []desktop.Command {
						cmds := []desktop.Command{{Label: d.T("open"), Run: func() { open("open") }}}
						if source != "" {
							cmds = append(cmds, desktop.Command{Label: d.T(source), Run: func() { open(source) }})
						}
						return cmds
					})
					row.Children(func() {
						if img := dataPicture(v["poster"]); img != nil {
							ui.Box().Style(s.Width(99), s.Height(56), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) { p.Image(img, r, ui.Contain) })
						}
						ui.Column().Style(fillRest, s.Gap(5)).Children(func() {
							ui.Text(name).Style(s.SingleLine(true), s.FontWeight(s.Bold)).Tooltip(name)
							d.hint(d.T(valText(v["kind"])) + "  " + d.T(store.Str(v["error"])))
						})
						if source != "" {
							d.Button(d.T(source), false, false, func() { open(source) })
						}
						d.Button(d.T("open"), false, false, func() { open("open") })
					})
				}
			})
			ui.Row().Style(centeredRow).Children(func() {
				d.Button(d.T("refreshList"), false, false, check)
				d.Button(d.T("clearRecent"), false, false, func() { sendNow(fileRequest{Action: "clear"}) })
			})
			check()
		}
	case "conflict":
		d.footer = nil
		d.width = 482
		d.build = func() {
			key := "saveConflictHelp"
			if data["busy"] == true {
				key = "saveFileBusy"
			}
			d.hint(d.T(key))
			ui.Row().Style(centeredRow, s.Wrap(true)).Children(func() {
				if data["reload"] == true {
					button("reloadFile", "reload")
				}
				button("retryWrite", "retry")
				d.Button(d.T("saveAs"), true, false, func() { sendNow(fileRequest{Action: "copy"}) })
			})
		}
	case "diagnostic":
		d.footer = nil
		d.build = func() {
			caption()
			if problem := data["problem"]; problem != nil {
				if issue, ok := problem.(error); ok {
					d.hint(d.h.fileError(issue))
				} else {
					d.hint(valText(problem))
				}
			}
			if img := dataPicture(data["cover"]); img != nil {
				showBitmap(img, 150)
			}
			if info := data["info"]; info != nil {
				d.Area(d.T("inspectFile"), ui.NewSignal(indentJSON(info)), true, true).Style(s.Width(s.Fill), s.Height(122))
			}
			ui.Row().Style(centeredRow).Children(func() {
				button("inspectReadOnly", "inspect")
				if data["canRescue"] == true {
					button("rescue", "rescue")
				}
			})
		}
	case "rescue":
		d.ok = d.T("saveRescued")
		d.build = func() { caption(); d.hint(d.T("rescueHelp")); details(); check() }
		d.apply = func() error { return send(fileRequest{Action: "save"}) }
	case "insert":
		d.ok = d.T("fileInsert")
		d.build = func() {
			caption()
			options := "page=asPage child=asChild"
			if data["allowComponent"] == true {
				options = "page=asPage component=asComponent child=asChild"
			}
			placement := d.selectEnum("insertMode", "page", options)
			label := d.field("entryLabel", "")
			theme := d.flag("intoActiveTheme", false)
			params = func() (fileRequest, error) {
				return fileRequest{Mode: placement.Peek(), Label: label.Peek(), TargetTheme: theme.Peek()}, nil
			}
			if data["embedded"] != true {
				button("editScene", "source")
			}
			details()
			check()
		}
		d.apply = func() error {
			q, err := params()
			if err != nil {
				return err
			}
			q.Action = "insert"
			return send(q)
		}
	case "share":
		d.ok = d.T("apply")
		d.build = func() {
			tab := d.selectEnum("fileShare", cmp.Or(store.Str(data["tab"]), "template"), "presentation=shellPresentation template=shellTemplate scene=shellScene JSON=.deziro.json cover=fileCover")
			ui.Dynamic(func() {
				which := tab.Get()
				d.previewImage.Set(nil)
				review.Set(nil)
				d.err.Set("")
				params = func() (fileRequest, error) { return fileRequest{Tab: which}, nil }
				switch which {
				case "cover":
					keep := d.flag("embedPreviews", !d.h.prefs.NoPreviews)
					page := d.listSelect("fileCover", store.Str(data["cover"]), normalizeData[[]any](data["pages"]), "autoCover")
					d.hint(d.T("coverHelp"))
					params = func() (fileRequest, error) {
						return fileRequest{Tab: which, Disable: !keep.Peek(), Cover: page.Peek()}, nil
					}
				case "template":
					d.hint(d.T("templateHelp"))
					include := d.flag("examplePages", false)
					d.hint(d.T("templatePrivacy"))
					params = func() (fileRequest, error) { return fileRequest{Tab: which, Examples: include.Peek()}, nil }
				case "scene":
					scene := d.listSelect("extractSource", d.scene, normalizeData[[]any](data["scenes"]), "")
					use := ui.NewSignal(false)
					if len(d.selection) > 0 {
						use = d.flag("extractSelected", false)
					}
					d.hint(d.T("extractHelp"))
					resolve := d.selectEnum("externalRefs", "", "=checkDependencies expand=expandSelection detach=detachExternal")
					remap := d.area("rebindIds", "", 70, true)
					params = func() (fileRequest, error) {
						q := fileRequest{Tab: which, UseSelection: use.Peek(), Scene: scene.Peek(), Resolve: resolve.Peek()}
						if raw := strings.TrimSpace(remap.Peek()); raw != "" {
							if err := json.Unmarshal([]byte(raw), &q.Rebind); err != nil {
								return q, err
							}
						}
						return q, nil
					}
				default:
					d.hint(d.T("editableWarning"))
					d.hint(d.T("shareSourceHelp"))
				}
			})
			details()
		}
		d.apply = func() error {
			q, err := params()
			if err != nil {
				return err
			}
			q.Action = "save"
			if q.Tab != "cover" && d.h.readonly {
				return fmt.Errorf("%s", d.T("readonly"))
			}
			return send(q)
		}
	}
}
