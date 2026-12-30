package app

import (
	"runtime"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type navItem struct {
	id, title string
	icon      *ui.SVG
}

var primaryNav = []navItem{
	{pageSearch, "探索", searchIcon},
	{pageSaved, "收藏夹", bookmarkIcon},
	{pageHistory, "搜索历史", historyIcon},
}

var configNav = []navItem{
	{pageSources, "搜索来源", sourcesIcon},
	{pageSettings, "Preferences", settingsIcon},
}

func (a *app) view() {
	c := ui.Current()
	a.bindThemeAndToasts(c)
	a.registerShortcuts()

	c.Root().Style(s.Background(sidebarBg))

	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		a.sidebarView(c)

		// Main elevated workspace surface
		ui.Column().Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Height(s.Fill),
			s.MinHeight(0),
			s.Background(workspaceBg),
			s.BorderWidth(0, 0, 0, 1),
			s.BorderColor(subtleBorder),
		).Children(func() {
			a.workspaceHeader(c)

			ui.Show(func() bool { return a.errText.Get() != "" }, func() {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Padding(10, 20),
					s.Gap(10),
					s.Background(dangerBg),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(s.Palette.Danger.Alpha(0.2)),
					s.Align(s.Center),
					s.NoShrink(true),
				).Children(func() {
					ui.Icon(alertIcon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Danger), s.NoShrink(true))
					ui.Text(func() string { return a.translateFor(a.lang.Get(), a.errText.Get()) }).
						Style(s.FontSize(13), s.TextColor(s.Palette.Danger), s.Grow(1), s.MinWidth(0))
					actionBtn(a.t("关闭提示"), false).Style(s.Height(28)).OnClick(func() { a.errText.Set("") })
				})
			})

			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
				ui.DynamicOn(a.page.Get, func(p string) {
					switch p {
					case pageSources:
						a.sourcesView()
					case pageHistory:
						a.historyView()
					case pageSettings:
						a.settingsView()
					case pageSaved:
						a.resultsWorkspace(pageSaved)
					default:
						a.exploreView()
					}
				})
			})
		})
	})

	// Reactive AlertDialog localized whenever language switches.
	ui.DynamicOn(a.lang.Get, func(loc string) {
		ui.AlertDialog(
			a.clearHistoryOpen,
			a.translateFor(loc, "清空搜索历史？"),
			a.translateFor(loc, "收藏夹不会受到影响。"),
			ui.AlertButton{Label: a.translateFor(loc, "取消")},
			ui.AlertButton{
				Label:       a.translateFor(loc, "清空历史"),
				Destructive: true,
				OnClick: func() {
					if a.store == nil {
						return
					}
					if err := a.store.ClearHistory(); err != nil {
						a.notice(err.Error())
					} else {
						a.history.Set(nil)
						a.notice("搜索历史已清空")
					}
				},
			},
		)
	})
}

func (a *app) bindThemeAndToasts(c *ui.Context) {
	ui.Effect(func() {
		mode := a.themeMode.Get()
		accent := a.accent.Get()
		light, dark := buildThemes(accent)
		switch mode {
		case "light":
			c.SetTheme(light)
		case "dark":
			c.SetTheme(dark)
		default:
			c.SetThemes(light, dark)
		}
	})

	ui.WatchFunc(a.toast.Get, func(ev, prev toastEvent) {
		if ev.seq == 0 || ev.seq == prev.seq || ev.msg.key == "" {
			return
		}
		c.AddToast(ui.Toast{
			ID:      "panreel-notice",
			Title:   ev.msg.text(a),
			Type:    ev.kind,
			Timeout: 4 * time.Second,
		})
	}, func(x, y toastEvent) bool { return x.seq == y.seq })
}

func (a *app) registerShortcuts() {
	ui.Shortcut(ui.Cmd, ui.KeyK, a.focusSearchPage)
	ui.Shortcut(ui.Cmd, ui.KeyComma, a.openPreferences)
	ui.Shortcut(ui.Cmd, ui.Key1, func() { a.navigate(pageSearch) })
	ui.Shortcut(ui.Cmd, ui.Key2, func() { a.navigate(pageSaved) })
	ui.Shortcut(ui.Cmd, ui.Key3, func() { a.navigate(pageHistory) })
	ui.Shortcut(ui.Cmd, ui.Key4, func() { a.navigate(pageSources) })
}

func (a *app) sidebarView(c *ui.Context) {
	bar := c.TitleBar()
	pageSel := ui.NewSelector(a.page)

	ui.Column().Style(
		s.Width(sidebarW),
		s.Height(s.Fill),
		s.NoShrink(true),
		s.Background(sidebarBg),
		s.Overflow(s.Clip),
		s.Dynamic(func() s.Attr {
			topPad := max(float32(14), bar.Get().Bottom+12)
			if runtime.GOOS != "darwin" {
				topPad = 14
			}
			return s.Padding(topPad, 10, 12, 10)
		}),
		s.Gap(12),
	).Children(func() {
		// Brand header
		ui.Row().DragWindow().Style(
			s.Width(s.Fill),
			s.Height(34),
			s.Align(s.Center),
			s.Padding(0, 8),
			s.Gap(9),
			s.NoShrink(true),
		).Children(func() {
			brandMark(24)
			ui.Text("PanReel").Style(s.FontSize(15), s.FontWeight(s.Bold), s.SingleLine(true))
		})

		// Primary Navigation Group
		ui.Column().Role(ui.RoleTabList).Label(a.t("Navigation")).Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
			ui.Text(a.t("Discover")).Style(
				s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(faintInk),
				s.Padding(2, 10, 4, 10), s.SingleLine(true),
			)
			for _, item := range primaryNav {
				a.sidebarNavButton(item, pageSel)
			}

			ui.Box().Style(s.Height(10))

			ui.Text(a.t("Workspace")).Style(
				s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(faintInk),
				s.Padding(2, 10, 4, 10), s.SingleLine(true),
			)
			for _, item := range configNav {
				a.sidebarNavButton(item, pageSel)
			}
		})

		ui.Spacer()

		// Update notification pill when app or PanSou update is available
		ui.Show(func() bool {
			return a.availableUpdate.Get() != nil || a.updateReady.Get() || a.engineAvailable.Get() != nil || a.engineUpdating.Get()
		}, func() {
			ui.ButtonBase().
				Label(a.t("Updates available")).
				Tooltip(a.t("Updates available")).
				Style(
					s.Width(s.Fill), s.Padding(8, 10), s.Radius(10),
					s.Background(s.Palette.Selection),
					s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.25)),
					s.Hover(s.Background(s.Palette.Accent.Alpha(0.2))),
					s.Cursor(s.CursorPointer),
					ui.Animate(quickColorTr),
				).
				OnClick(func() { a.openPreferencesTab(preferencesUpdates) }).
				Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Icon(updateIcon).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Accent), s.NoShrink(true))
						ui.Text(func() string {
							loc := a.lang.Get()
							if a.updateReady.Get() {
								return a.translateFor(loc, "Install and restart")
							}
							if a.engineUpdating.Get() {
								return a.translateFor(loc, "Updating PanSou…")
							}
							if a.availableUpdate.Get() != nil {
								return a.translateFor(loc, "Download update")
							}
							return a.translateFor(loc, "PanSou update available")
						}).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
					})
				})
		})

		// Live engine status card at bottom of sidebar
		a.engineStatusPill()
	})
}

func (a *app) sidebarNavButton(item navItem, pageSel *ui.Selector[string]) {
	id := item.id
	isActive := func() bool { return pageSel.Is(id) }

	navBtn := ui.ButtonBase().
		Role(ui.RoleTab).
		Label(a.t(item.title)).
		Tooltip(a.t(item.title)).
		Checked(isActive).
		Style(
			s.Width(s.Fill),
			s.Height(36),
			s.Padding(0, 10),
			s.Radius(9),
			s.Align(s.Center),
			s.Cursor(s.CursorPointer),
			s.Background(s.Transparent),
			s.TextColor(s.Palette.TextMuted),
			s.Hover(s.Background(elevatedHover), s.TextColor(s.Palette.Text)),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
			s.When(isActive,
				s.Background(s.Palette.Selection),
				s.TextColor(s.Palette.Accent),
				s.Hover(s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent)),
			),
			ui.Animate(quickColorTr),
		).
		OnClick(func() { a.navigate(id) })

	navBtn.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Icon(item.icon).Style(s.Width(16), s.Height(16), s.NoShrink(true))
			ui.Text(a.t(item.title)).Style(
				s.FontSize(13),
				s.SingleLine(true),
				s.Grow(1),
				s.MinWidth(0),
				s.Dynamic(func() s.Attr {
					if isActive() {
						return s.FontWeight(s.Semibold)
					}
					return s.FontWeight(s.Medium)
				}),
			)

			// Count / notification indicators
			if id == pageSaved {
				ui.Show(func() bool { return a.unreadWatchCount() > 0 }, func() {
					ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(s.Palette.Success), s.NoShrink(true))
				})
				ui.Show(func() bool { return len(a.saved.Get()) > 0 }, func() {
					ui.Text(func() string { return strconv.Itoa(len(a.saved.Get())) }).
						Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(faintInk), s.SingleLine(true), s.NoShrink(true))
				})
			} else if id == pageSources {
				ui.Show(func() bool {
					st := a.settingsSig.Get()
					return len(st.Channels) == 0 || len(st.EnabledDrives()) == 0
				}, func() {
					ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(s.Palette.Warning), s.NoShrink(true))
				})
			}
		})
	})
}

func (a *app) engineStatusPill() {
	stateInfo := ui.NewMemo(func() string {
		if a.starting.Get() || a.engineRestartPending.Get() {
			return "Starting engine…"
		}
		if a.online.Get() {
			st := a.settingsSig.Get()
			if len(st.Channels) == 0 {
				return "Waiting for TG channels"
			}
			if len(st.EnabledDrives()) == 0 {
				return "Waiting for drive types"
			}
			return "Engine ready"
		}
		return "Engine offline"
	})

	ui.ButtonBase().
		Role(ui.RoleStatus).
		Label(func() string { return a.translateFor(a.lang.Get(), stateInfo.Get()) }).
		Tooltip(func() string { return a.translateFor(a.lang.Get(), stateInfo.Get()) }).
		Style(
			s.Width(s.Fill),
			s.Padding(8, 10),
			s.Radius(10),
			s.Background(s.Palette.Background),
			s.BorderWidth(1),
			s.BorderColor(subtleBorder),
			s.Hover(s.BorderColor(strongBorder)),
			s.Cursor(s.CursorPointer),
			ui.Animate(quickColorTr),
		).
		OnClick(func() {
			st := a.settingsSig.Peek()
			if len(st.Channels) == 0 {
				a.configureChannels()
			} else if len(st.EnabledDrives()) == 0 {
				a.configureDrives()
			} else {
				a.openPreferencesTab(preferencesEngine)
			}
		}).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Show(func() bool { return a.starting.Get() || a.engineRestartPending.Get() }, func() {
					ui.Spinner().Style(s.Width(12), s.Height(12), s.NoShrink(true))
				}, func() {
					ui.Box().Style(
						s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true),
						s.Dynamic(func() s.Attr {
							switch stateInfo.Get() {
							case "Engine ready":
								return s.Background(s.Palette.Success)
							case "Waiting for TG channels", "Waiting for drive types":
								return s.Background(s.Palette.Warning)
							default:
								return s.Background(faintInk)
							}
						}),
					)
				})
				ui.Text(func() string {
					return a.translateFor(a.lang.Get(), stateInfo.Get())
				}).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(mutedInk), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
			})
		})
}

func (a *app) workspaceHeader(c *ui.Context) {
	if runtime.GOOS == "darwin" {
		// Subtle top drag strip on macOS so empty titlebar area remains draggable.
		ui.Box().DragWindow().Style(s.Width(s.Fill), s.Height(12), s.NoShrink(true))
		return
	}
	// Windows / Linux frameless title bar with native snap-layout window buttons.
	ui.Row().DragWindow().Style(
		s.Width(s.Fill),
		s.Height(36),
		s.Padding(0, 10, 0, 16),
		s.Align(s.Center),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(subtleBorder),
		s.NoShrink(true),
	).Children(func() {
		ui.Spacer()
		if a.window != nil {
			ui.Row().Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.ButtonBase().Label(a.t("Minimize")).Tooltip(a.t("Minimize")).
					Style(iconBtnStyle, s.Width(32), s.Height(26)).
					OnClick(a.window.Minimize).
					Children(func() { ui.Icon(minimizeIcon).Style(s.Width(13), s.Height(13)) })

				maxBtn := ui.ButtonBase().Label(a.t("Maximize")).Tooltip(a.t("Maximize")).
					MaximizeButton().
					Style(iconBtnStyle, s.Width(32), s.Height(26)).
					OnClick(func() {
						if a.window.IsMaximized() {
							a.window.Unmaximize()
						} else {
							a.window.Maximize()
						}
					})
				maxBtn.Children(func() {
					ui.Icon(maximizeIcon).Style(s.Width(13), s.Height(13))
				})

				ui.ButtonBase().Label(a.t("Close")).Tooltip(a.t("Close")).
					Style(
						s.Width(32), s.Height(26), s.Radius(6),
						s.Align(s.Center), s.Justify(s.Center),
						s.TextColor(mutedInk),
						s.Hover(s.Background(s.Palette.Danger), s.TextColor(s.Hex("#ffffff"))),
						s.Pressed(s.Background(s.Palette.Danger), s.TextColor(s.Hex("#ffffff"))),
						ui.Animate(quickColorTr),
					).
					OnClick(a.window.Close).
					Children(func() { ui.Icon(closeIcon).Style(s.Width(13), s.Height(13)) })
			})
		}
	})
}
