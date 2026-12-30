package app

import (
	"strings"

	"github.com/cuikaipeng/panreel/internal/model"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) historyView() {
	filtered := ui.NewMemoFunc(func() []model.History {
		q := strings.ToLower(strings.TrimSpace(a.historyQuery.Get()))
		all := a.history.Get()
		if q == "" {
			return all
		}
		out := make([]model.History, 0, len(all))
		for _, h := range all {
			if strings.Contains(strings.ToLower(h.Query), q) {
				out = append(out, h)
			}
		}
		return out
	}, nil)

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Padding(12, 24, 20, 24), s.Gap(14)).Children(func() {
		// Header row
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.NoShrink(true)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text(a.t("搜索历史")).Style(s.FontSize(22), s.FontWeight(s.Bold))
				ui.Text(func() string {
					return a.translateFor(a.lang.Get(), "%d 条记录", len(a.history.Get()))
				}).Style(mutedTextStyle)
			})
			ui.Spacer()
			ui.SearchField(a.historyQuery).
				Placeholder(a.t("Filter history…")).
				Label(a.t("Filter history")).
				Style(inputFieldStyle, s.Width(240), s.Height(34))
			actionBtn(a.t("清空历史"), false).
				Disabled(func() bool { return len(a.history.Get()) == 0 }).
				Style(s.Height(34), s.TextColor(s.Palette.Danger), s.Hover(s.Background(dangerBg), s.BorderColor(s.Palette.Danger.Alpha(0.3)))).
				OnClick(func() { a.clearHistoryOpen.Set(true) })
		})

		// Empty state or list
		ui.Show(func() bool { return len(filtered.Get()) == 0 }, func() {
			ui.Column().Style(
				softCardStyle, s.Width(s.Fill), s.Grow(1),
				s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24),
			).Children(func() {
				ui.Icon(historyIcon).Style(s.Width(32), s.Height(32), s.TextColor(faintInk))
				ui.Text(func() string {
					loc := a.lang.Get()
					if len(a.history.Get()) == 0 {
						return a.translateFor(loc, "No search history yet")
					}
					return a.translateFor(loc, "No matching history")
				}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(mutedInk))
			})
		}, func() {
			ui.Column().Style(surfaceCardStyle, s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
				ui.List(filtered, func(h model.History) string { return h.Query }, func(h model.History, _ ui.ListRow) {
					item := h
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(12, 16), s.Gap(12), s.Align(s.Center),
						s.BorderWidth(0, 0, 1, 0), s.BorderColor(subtleBorder),
						s.Hover(s.Background(elevatedBg)),
						ui.Animate(quickColorTr),
					).Children(func() {
						ui.Box().Style(
							s.Width(32), s.Height(32), s.Radius(8), s.Background(elevatedBg),
							s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
						).Children(func() {
							ui.Icon(historyIcon).Style(s.Width(15), s.Height(15), s.TextColor(mutedInk))
						})

						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(item.Query).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.SingleLine(true))
							ui.Text(item.At.Format("2006/01/02 15:04")).Style(s.FontSize(11.5), s.TextColor(faintInk))
						})

						actionBtn(a.t("再次搜索"), false).
							Label(func() string { return a.translateFor(a.lang.Get(), "再次搜索：") + item.Query }).
							Style(s.Height(30), s.Padding(0, 12)).
							OnClick(func() { a.runSearch(item.Query, false) })

						ui.ButtonBase().
							Label(func() string { return a.translateFor(a.lang.Get(), "Delete history ") + item.Query }).
							Tooltip(a.t("移除")).
							Style(iconBtnStyle, s.Hover(s.Background(dangerBg), s.TextColor(s.Palette.Danger))).
							OnClick(func() { a.deleteHistoryItem(item.Query) }).
							Children(func() { ui.Icon(trashIcon).Style(s.Width(14), s.Height(14)) })
					})
				}).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
			})
		})
	})
}
