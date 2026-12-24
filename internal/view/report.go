package view

import (
	"context"

	"github.com/egoist/mygo/ui"

	"phillychi3/moredesk/internal/core"
)

type report struct {
	reporter core.Reporter
	info     core.Info
	loading  bool
	loaded   bool
	result   core.Report
	err      error
}

func (a *App) openReport(r *report) {
	a.page = r
	if !r.loaded {
		a.check(r)
	}
}

func (a *App) check(r *report) {
	if r.loading {
		return
	}
	r.loading = true
	go func() {
		result, err := r.reporter.Report(context.Background())
		a.dispatch(func() {
			r.loading, r.loaded = false, true
			r.result, r.err = result, err
		})
	}()
}

func (a *App) reportPage(c *ui.Context, r *report) {
	ui.Row(c).Padding(10).Gap(10).Background(paperAlt).BorderWidth(0, 0, 1, 0).BorderColor(ink).Children(func() {
		ui.Column(c).Grow(1).Gap(6).Children(func() {
			ui.Text(c, r.info.Name+" 空間檢查").FontSize(titleSize).TextColor(pink)
			ui.Text(c, r.info.Description).TextColor(inkMuted)
		})
		label := "重新檢查"
		if r.loading {
			label = "檢查中…"
		}
		button(c, label, false).Disabled(r.loading).OnClick(func() { a.check(r) })
	})
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Padding(14).Gap(14).Children(func() {
		if r.err != nil {
			ui.Text(c, "檢查失敗："+r.err.Error()).TextColor(danger)
		}
		if r.result.Summary != "" {
			ui.Text(c, r.result.Summary).LineHeight(1.6)
		}
		if len(r.result.Rows) > 0 {
			ui.Column(c).Border(1, ink).Children(func() {
				for _, row := range r.result.Rows {
					reportRow(c, row)
				}
			})
		}
		for _, advice := range r.result.Advice {
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, "★ "+advice.Text).LineHeight(1.6)
				if advice.Command != "" {
					ui.Text(c, advice.Command).Selectable().Padding(8, 10).Background(black).TextColor(lime)
				}
			})
		}
	})
}

func reportRow(c *ui.Context, row core.ReportRow) {
	ui.Row(c).Padding(10).Gap(12).BorderWidth(0, 0, 1, 0).BorderColor(face).Children(func() {
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, row.Name)
			ui.Text(c, row.Detail).SingleLine().TextColor(inkMuted).Tooltip(row.Detail)
		})
		ui.Column(c).AlignItems(ui.End).Gap(4).Children(func() {
			ui.Text(c, formatBytes(row.Bytes)).TextColor(pink)
			if row.Reclaimable >= 0 {
				ui.Text(c, "可清除 "+formatBytes(row.Reclaimable)).TextColor(inkMuted)
			}
		})
	})
}
