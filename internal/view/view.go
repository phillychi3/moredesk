package view

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"phillychi3/moredesk/internal/core"
)

const (
	authorURL = "https://github.com/phillychi3"
	mygoURL   = "https://github.com/egoist/mygo"
)

func (a *App) View(c *ui.Context) {
	c.SetTheme(retroTheme)
	if a.pendingNote != "" {
		c.Toast(a.pendingNote)
		a.pendingNote = ""
	}
	a.windowFrame(c, func() {
		ui.Column(c).Grow(1).Basis(0).MinHeight(0).Background(ui.Hex("#181040")).Draw(starfield).Children(func() { a.content(c) })
	})
	a.confirmDialog(c)
}

func (a *App) content(c *ui.Context) {
	a.banner(c)
	marquee(c, a.news())
	ui.Row(c).Grow(1).Basis(0).MinHeight(0).AlignItems(ui.Stretch).Gap(12).Padding(12).Children(func() {
		a.sidebar(c)
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Background(paper).Border(2, ink).Children(func() {
			if a.page != nil {
				a.reportPage(c, a.page)
				return
			}
			a.folders(c)
			a.selectionBar(c)
			a.results(c)
			a.footer(c)
		})
	})
}

func (a *App) banner(c *ui.Context) {
	ui.Row(c).Padding(8, 16).Gap(12).Children(func() {
		ui.Image(c, canImage).Size(64, 64)
		ui.Column(c).Grow(1).Gap(6).Children(func() {
			ui.Text(c, "MoreDesk 磁碟大掃除").FontSize(titleSize).TextColor(yellow).TextShadow(2, 2, 0, pink)
			ui.Text(c, "把電腦裡陳年的垃圾清乾淨").TextColor(lightHi)
		})
		if a.size > 0 {
			counter(c, "系統磁碟可用空間", formatBytes(int64(a.free)))
		}
	})
}

func (a *App) news() string {
	switch {
	case a.phase == scanning:
		return "正在翻箱倒櫃… 掃描只會讀取，不會刪除任何檔案"
	case a.phase == cleaning:
		return "清理中，請先不要編譯或安裝套件"
	case len(a.entries) > 0:
		return fmt.Sprintf("找到 %d 個項目，全部清掉可釋放 %s ★ 共用的檔案只會計算一次 ★ 標示「需留意」的請先打開看看",
			len(a.entries), formatBytes(a.freeable[""].Bytes()))
	default:
		return "歡迎光臨！按下「開始掃描」看看電腦裡堆了多少東西 ★ 掃描不會刪除任何檔案"
	}
}

func (a *App) sidebar(c *ui.Context) {
	ui.Column(c).Width(196).Shrink(0).MinHeight(0).Gap(12).Children(func() {
		label := "開始掃描"
		if a.scanned {
			label = "重新掃描"
		}
		if a.phase == scanning {
			// 停止按鈕出現在開始按鈕的位置，稍後才能按，以免連按兩下就停掉。
			wait := a.stoppableAt.Sub(c.Now())
			if wait > 0 {
				c.After(wait)
			}
			button(c.Key("stop-scan"), "停止掃描", false).Disabled(wait > 0).OnClick(a.stop)
		} else {
			button(c.Key("start-scan"), label, len(a.entries) == 0).Disabled(a.phase != idle).OnClick(func() {
				a.stoppableAt = c.Now().Add(600 * time.Millisecond)
				a.scan()
			})
		}
		panel(c, "分類", func() {
			ui.Scroll(c).Shrink(1).MinHeight(0).Background(sky).Padding(4, 8, 4, 4).Children(func() {
				a.category(c, "", "全部")
				group := ""
				for _, p := range a.plugins {
					if p.Group != group {
						group = p.Group
						groupTitle(c, group)
					}
					a.category(c, p.ID, p.Name)
				}
				for i, r := range a.reports {
					if i == 0 {
						groupTitle(c, r.info.Group)
					}
					navItem(c, "report:"+r.info.ID, r.info.Name, r.result.Total, a.page == r).OnClick(func() { a.openReport(r) })
				}
			})
		}).Shrink(1).MinHeight(0)
		ui.Row(c).Shrink(0).Gap(6).Wrap().Justify(ui.Center).Children(func() {
			sticker(c, "MyGo 製造", black, lime)
			sticker(c, "拒絕垃圾", yellow, ink)
		})
		ui.Row(c).Shrink(0).Padding(4, 8).Justify(ui.SpaceBetween).Background(paper).Border(2, ink).Children(func() {
			link(c, "作者 GitHub").Tooltip(authorURL).OnClick(func() { a.openURL(authorURL) })
			link(c, "MyGo GitHub").Tooltip(mygoURL).OnClick(func() { a.openURL(mygoURL) })
		})
	})
}

func groupTitle(c *ui.Context, text string) {
	ui.Text(c, text).TextColor(inkMuted).Padding(8, 6, 2, 6)
}

func (a *App) showing(pluginID string) bool { return a.page == nil && a.filter == pluginID }

func (a *App) category(c *ui.Context, id, name string) {
	navItem(c, "plugin:"+id, name, a.freeable[id].Bytes(), a.showing(id)).OnClick(func() { a.setFilter(id) })
}

func navItem(c *ui.Context, key, name string, bytes int64, current bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(name).Selected(current)
	color, bg := linkBlue, ui.Transparent
	switch {
	case current:
		color, bg = ink, yellow
	case b.Hovered():
		color, bg = pink, paper
	}
	return b.Padding(4, 6).Gap(6).Background(bg).TextColor(color).Children(func() {
		t := ui.Text(c, name).SingleLine().Grow(1).Basis(0).MinWidth(0)
		if !current {
			t.Underline()
		}
		if bytes > 0 {
			ui.Text(c, formatBytes(bytes)).TextColor(ink)
		}
	})
}

func (a *App) folders(c *ui.Context) {
	ui.Row(c).Padding(8, 10).Gap(8).Wrap().Background(paperAlt).BorderWidth(0, 0, 1, 0).BorderColor(ink).Children(func() {
		ui.Text(c, "尋找專案的位置")
		for _, root := range a.roots {
			ui.Row(c.Key(root)).Gap(4).Padding(2, 2, 2, 8).Background(paper).Border(1, ink).Children(func() {
				ui.Text(c, shortPath(root, a.deps.Home)).SingleLine().MaxWidth(280)
				ui.ButtonBase(c).Label("移除 "+root).Tooltip("不再掃描這個位置").Padding(3, 6).
					Disabled(a.phase != idle).OnClick(func() { a.removeRoot(root) }).
					Children(func() { ui.Text(c, "×").TextColor(danger) })
			})
		}
		link(c, "加入資料夾…").Disabled(a.phase != idle).OnClick(a.addFolders)
	})
}

func (a *App) groupCheck(c *ui.Context, entries []*entry, text, label string) {
	n := 0
	for _, e := range entries {
		if e.selected {
			n++
		}
	}
	state := ui.CheckOff
	switch {
	case n > 0 && n == len(entries):
		state = ui.CheckOn
	case n > 0:
		state = ui.CheckMixed
	}
	if ui.CheckboxState(c, &state, text).Label(label).Disabled(a.phase != idle).Changed() {
		for _, e := range entries {
			e.selected = state == ui.CheckOn
		}
	}
}

func (a *App) selectionBar(c *ui.Context) {
	shown := a.visible()
	if len(shown) == 0 {
		return
	}
	selectRisk := func(limit core.Risk) func() {
		return func() {
			for _, e := range shown {
				e.selected = e.Risk <= limit
			}
		}
	}
	ui.Row(c).Padding(8, 10).Gap(14).BorderWidth(0, 0, 1, 0).BorderColor(ink).Children(func() {
		a.groupCheck(c, shown, "全選", "全選")
		link(c, "只選可重新產生的").Tooltip("不需要網路就能重建的項目").Disabled(a.phase != idle).OnClick(selectRisk(core.RiskSafe))
		link(c, "連同需重新下載的").Tooltip("不含標示為需留意的項目").Disabled(a.phase != idle).OnClick(selectRisk(core.RiskDownload))
		ui.Spacer(c)
		ui.Text(c, fmt.Sprintf("%d 個，可釋放 %s", len(shown), formatBytes(a.freeable[a.filter].Bytes()))).TextColor(inkMuted)
	})
}

func (a *App) results(c *ui.Context) {
	if len(a.rows) == 0 {
		a.empty(c)
		return
	}
	ui.List(c, &a.list, len(a.rows), func(i int) {
		r := a.rows[i]
		if r.item != nil {
			a.itemRow(c, r.item)
			return
		}
		entries := a.of(r.plugin.ID)
		ui.Row(c).Padding(6, 10).Gap(10).Background(pinkSoft).BorderWidth(0, 0, 1, 0).BorderColor(pink).Children(func() {
			a.groupCheck(c, entries, "", "選取全部 "+r.plugin.Name)
			ui.Text(c, "★ "+r.plugin.Name).TextColor(pink)
			ui.Text(c, r.plugin.Description).SingleLine().TextColor(inkMuted).Grow(1).Basis(0).MinWidth(0)
			ui.Text(c, formatBytes(a.freeable[r.plugin.ID].Bytes()))
		})
	}).Grow(1).Basis(0).MinHeight(0)
}

func (a *App) empty(c *ui.Context) {
	title, detail := "還沒掃描", "按左邊的「開始掃描」，找出各種語言留下的編譯產物與快取。"
	switch {
	case a.phase == scanning:
		title, detail = "尋找中…", "找到的項目會陸續出現在這裡。"
	case a.filter != "":
		title, detail = "這個分類很乾淨", "沒有找到大於 1 MB 的項目。"
	case a.scanned && len(a.roots) == 0:
		title, detail = "沒有找到可清理的項目", "還沒有指定尋找專案的位置，請先加入資料夾。"
	case a.scanned:
		title, detail = "沒有可清理的項目", "可以加入其他存放專案的資料夾再掃描一次。"
	}
	ui.Column(c).Grow(1).Center().Gap(12).Padding(24).Children(func() {
		ui.Image(c, canImage).Size(96, 96)
		ui.Text(c, title).FontSize(titleSize).TextColor(pink)
		ui.Text(c, detail).TextAlign(ui.Center)
	})
}

func (a *App) itemRow(c *ui.Context, e *entry) {
	bg := paper
	if e.selected {
		bg = ui.Hex("#fff3a8")
	}
	ui.Row(c).Padding(8, 10).Gap(10).Background(bg).BorderWidth(0, 0, 1, 0).BorderColor(face).Children(func() {
		ui.Checkbox(c, &e.selected, "").Label("選取 " + e.Title + " " + e.Path).Disabled(a.phase != idle)
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, e.Title).SingleLine().Shrink(1)
				switch e.Risk {
				case core.RiskDownload:
					tag(c, "需重新下載", sky, linkBlue)
				case core.RiskCaution:
					tag(c, "需留意", yellow, warning)
				}
			})
			ui.Text(c, shortPath(e.Path, a.deps.Home)).SingleLine().TextColor(inkMuted).Tooltip(e.Path)
			note, color := e.Note, inkMuted
			if e.err != nil {
				note, color = "清理失敗："+e.err.Error(), danger
			}
			ui.Text(c, note).TextColor(color)
		})
		ui.Column(c).AlignItems(ui.End).Gap(4).Children(func() {
			ui.Text(c, formatBytes(e.bytes)).TextColor(pink)
			if e.bytes-e.alone >= 1<<20 {
				ui.Text(c, "單獨清理釋放 "+formatBytes(e.alone)).TextColor(warning).Tooltip("其餘的檔案還有別的地方在共用")
			}
			ui.Text(c, formatAge(e.Usage.Modified, c.Now())).TextColor(inkMuted)
		})
		link(c, "開啟位置").OnClick(func() { a.deps.Shell.Reveal(e.Path) })
	})
}

func tag(c *ui.Context, text string, bg, fg ui.Color) {
	ui.Text(c, text).SingleLine().Shrink(0).Padding(1, 4).Background(bg).TextColor(fg).Border(1, fg)
}

func (a *App) footer(c *ui.Context) {
	ui.Row(c).Padding(8, 10).Gap(10).MinHeight(50).Background(paperAlt).BorderWidth(1, 0, 0, 0).BorderColor(ink).Children(func() {
		switch a.phase {
		case scanning:
			ui.Spinner(c).Label("掃描中")
			ui.Text(c, shortPath(a.status, a.deps.Home)).SingleLine().TextColor(inkMuted).Grow(1).Basis(0).MinWidth(0)
			return
		case cleaning:
			ui.Text(c, fmt.Sprintf("正在清理 %d / %d", min(a.done+1, a.total), a.total))
			ui.Progress(c, float64(a.done)/float64(max(a.total, 1))).Label("清理進度").Grow(1)
			button(c.Key("stop-clean"), "停止", false).Tooltip("完成目前的項目後停止").OnClick(a.stop)
			return
		}
		chosen, bytes := a.selected()
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
			if len(chosen) > 0 {
				ui.Text(c, fmt.Sprintf("已選 %d 個，可釋放 %s", len(chosen), formatBytes(bytes)))
			} else {
				ui.Text(c, "尚未選取項目")
			}
			if s := a.omitted(); s != "" {
				ui.Text(c, s).SingleLine().TextColor(inkMuted)
			}
		})
		names := make([]string, len(a.removers))
		for i, r := range a.removers {
			names[i] = r.Name
		}
		if ui.Select(c, &a.removerName, names).Label("刪除方式").Changed() {
			a.save()
		}
		button(c.Key("clean"), "清理所選項目", true).Disabled(len(chosen) == 0).OnClick(func() { a.confirming = true })
	})
}

func (a *App) omitted() string {
	switch {
	case a.tooSmall > 0 && a.skipped > 0:
		return fmt.Sprintf("未列出：%d 個小於 1 MB、%d 個無法讀取", a.tooSmall, a.skipped)
	case a.tooSmall > 0:
		return fmt.Sprintf("未列出：%d 個小於 1 MB", a.tooSmall)
	case a.skipped > 0:
		return fmt.Sprintf("未列出：%d 個無法讀取", a.skipped)
	}
	return ""
}

func (a *App) confirmDialog(c *ui.Context) {
	if !a.confirming {
		return
	}
	chosen, bytes := a.selected()
	var download, caution int
	for _, e := range chosen {
		switch e.Risk {
		case core.RiskDownload:
			download++
		case core.RiskCaution:
			caution++
		}
	}
	remover := a.remover()
	title := fmt.Sprintf("將 %d 個項目%s？", len(chosen), remover.Name)
	message := fmt.Sprintf("可釋放 %s。", formatBytes(bytes))
	if remover.Permanent {
		message += "刪除後無法復原。"
	} else {
		message += "清空資源回收筒後才會釋放空間。"
	}
	if download > 0 {
		message += fmt.Sprintf("其中 %d 個之後需要網路重新下載。", download)
	}
	if caution > 0 {
		message += fmt.Sprintf("有 %d 個標示為需留意，請先確認內容。", caution)
	}
	if ui.AlertDialogWith(c, &a.confirming, title, message,
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: remover.Name, Destructive: remover.Permanent}) == 1 {
		a.clean()
	}
}
