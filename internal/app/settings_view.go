package app

import (
	"github.com/cuikaipeng/panreel/internal/catalog"
	"github.com/cuikaipeng/panreel/internal/model"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	preferencesGeneral = iota
	preferencesAppearance
	preferencesEngine
	preferencesUpdates
)

var preferenceTabs = []string{"General", "Appearance", "Search engine", "Updates & About"}

func (a *app) settingsView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Padding(12, 24, 20, 24), s.Gap(16)).Children(func() {
		// Header + Section Tabs
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Wrap(true), s.NoShrink(true)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(a.t("Preferences")).Style(s.FontSize(22), s.FontWeight(s.Bold))
				ui.Text(a.t("Customize appearance, search engine performance, and updates")).Style(mutedTextStyle)
			})
			a.settingsTabSwitcher()
		})

		a.settingsErrorBanner()

		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(16), s.Padding(2, 2, 24, 2)).Children(func() {
				ui.DynamicOn(a.prefsTab.Get, func(tab int) {
					switch tab {
					case preferencesAppearance:
						a.appearanceSettings()
					case preferencesEngine:
						a.engineSettings()
					case preferencesUpdates:
						a.updatesAndAboutSettings()
					default:
						a.generalSettings()
					}
				})
			})
		})
	})
}

func (a *app) settingsTabSwitcher() {
	seg := ui.SegmentedBase(a.prefsTab)
	seg.Group.Label(a.t("Settings sections")).Style(
		s.Padding(3), s.Gap(2), s.Radius(10),
		s.Background(elevatedBg), s.BorderWidth(1), s.BorderColor(subtleBorder),
		s.NoShrink(true),
	).Children(func() {
		segStyle := s.Of(
			s.Height(30), s.Padding(0, 14), s.Radius(7),
			s.Align(s.Center), s.Justify(s.Center),
			s.TextColor(mutedInk), s.Cursor(s.CursorPointer),
			s.Hover(s.TextColor(s.Palette.Text)),
			s.Checked(
				s.Background(s.Palette.Background),
				s.TextColor(s.Palette.Text),
				s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: cardShadow}),
			),
			ui.Animate(quickColorTr),
		)
		for _, title := range preferenceTabs {
			name := title
			seg.Segment().Label(a.t(name)).Style(segStyle).Children(func() {
				ui.Text(a.t(name)).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.SingleLine(true))
			})
		}
	})
}

func (a *app) generalSettings() {
	langChoice := ui.NewSignal(a.prefs.Language)

	a.settingsSection("General", func() {
		a.settingsRow("Language", "Choose your preferred display language", func() {
			ui.SelectNamed(langChoice, []string{"system", "zh-Hans", "en"}, func(v string) string {
				switch v {
				case "zh-Hans":
					return "简体中文"
				case "en":
					return "English"
				default:
					return a.translateFor(a.lang.Get(), "Follow system")
				}
			}).Label(a.t("Language")).Style(selectControlStyle, s.Width(170)).OnChange(func() {
				a.prefs.Language = langChoice.Peek()
				a.savePrefs()
			})
		})

		ui.Divider()

		a.settingsRow("Check for updates on launch", "Automatically check for new PanReel versions when opening", func() {
			ui.Switch(a.checkUpdatesSig, "").Label(a.t("Check for updates on launch")).OnChange(func() {
				a.prefs.CheckUpdates = a.checkUpdatesSig.Peek()
				a.savePrefs()
			})
		})
	})

	a.settingsSection("Local data", func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
			ui.Text(a.t("Favorites, search history, encrypted settings, and runtime logs are stored locally.")).
				Style(mutedTextStyle, s.Grow(1), s.MinWidth(200))
			ui.Row().Style(s.Gap(8), s.NoShrink(true)).Children(func() {
				ui.ButtonBase().Label(a.t("打开数据目录")).Style(secondaryBtnStyle).OnClick(func() { a.openData(false) }).Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Icon(folderIcon).Style(s.Width(14), s.Height(14))
						ui.Text(a.t("打开数据目录")).Style(s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true))
					})
				})
				actionBtn(a.t("打开引擎日志"), false).OnClick(func() { a.openData(true) })
			})
		})
	})
}

func (a *app) appearanceSettings() {
	a.settingsSection("Theme", func() {
		themeOptions := []struct {
			id, label string
			icon      *ui.SVG
		}{
			{"system", "system", monitorIcon},
			{"light", "light", sunIcon},
			{"dark", "dark", moonIcon},
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			for _, opt := range themeOptions {
				o := opt
				active := func() bool { return a.themeMode.Get() == o.id }
				ui.ButtonBase().
					Label(a.t(o.label)).
					Checked(active).
					Style(
						s.Grow(1), s.Basis(0), s.Padding(14, 12), s.Radius(10),
						s.Background(elevatedBg), s.BorderWidth(1.5), s.BorderColor(subtleBorder),
						s.Hover(s.Background(elevatedHover), s.BorderColor(strongBorder)),
						s.When(active, s.Background(s.Palette.Selection), s.BorderColor(s.Palette.Accent)),
						s.Cursor(s.CursorPointer),
						ui.Animate(quickColorTr),
					).
					OnClick(func() {
						a.prefs.Theme = o.id
						a.savePrefs()
					}).
					Children(func() {
						ui.Column().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
							ui.Icon(o.icon).Style(s.Width(20), s.Height(20), s.Dynamic(func() s.Attr {
								if active() {
									return s.TextColor(s.Palette.Accent)
								}
								return s.TextColor(mutedInk)
							}))
							ui.Text(a.t(o.label)).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true))
						})
					})
			}
		})
	})

	a.settingsSection("Accent color", func() {
		c := ui.Current()
		ui.Row().Style(s.Gap(12), s.Wrap(true), s.Align(s.Center)).Children(func() {
			for _, name := range model.AccentOptions {
				accentName := name
				selected := func() bool { return a.accent.Get() == accentName }
				ui.ButtonBase().
					Label(a.t(accentName)).
					Tooltip(a.t(accentName)).
					Style(
						s.Width(34), s.Height(34), s.Radius(17),
						s.Align(s.Center), s.Justify(s.Center),
						s.Cursor(s.CursorPointer),
						s.BorderWidth(2.5),
						s.BorderColor(s.Transparent),
						s.When(selected, s.BorderColor(s.Palette.Text)),
						s.Dynamic(func() s.Attr {
							return s.Background(accentSwatchColor(accentName, c.Theme().Dark))
						}),
						ui.Animate(quickColorTr),
					).
					OnClick(func() {
						a.prefs.Accent = accentName
						a.savePrefs()
					}).
					Children(func() {
						ui.Show(selected, func() {
							ui.Icon(checkIcon).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.AccentText))
						})
					})
			}
		})
	})
}

func (a *app) engineSettings() {
	ui.Column().Disabled(a.engineUpdating).Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
		a.settingsSection("Network and search", func() {
			a.settingsRow("Network proxy", "Follow system proxy or configure a custom HTTP/SOCKS5 endpoint", func() {
				ui.SelectNamed(a.proxyModeSig, []string{model.ProxySystem, model.ProxyDirect, model.ProxyManual}, func(v string) string {
					return a.translateFor(a.lang.Get(), v)
				}).Label(a.t("Network proxy")).Style(selectControlStyle, s.Width(170)).OnChange(func() {
					a.draft.ProxyMode = a.proxyModeSig.Peek()
					a.changeSetting(settingProxy)
				})
			})

			ui.Show(func() bool { return a.proxyModeSig.Get() == model.ProxyManual }, func() {
				a.settingsField(settingProxy, "代理地址", a.proxyURLSig, "http://127.0.0.1:7890 / socks5://127.0.0.1:1080", true)
			})

			ui.Divider()

			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
					a.settingsField(settingTimeout, "搜索超时（秒）", a.timeoutText, "5–180", false)
				})
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
					a.settingsField(settingConcurrency, "最大并发数", a.concurrencyText, "1–128", false)
				})
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
					a.settingsField(settingCache, "缓存上限（MB）", a.cacheText, "20–2048", false)
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				actionBtn(a.t("重启搜索引擎"), false).
					Disabled(func() bool { return a.starting.Get() || a.engineUpdating.Get() }).
					OnClick(func() {
						if a.flushSettings() {
							a.startEngine(true)
						}
					})
				ui.Show(a.engineRestartPending, func() {
					ui.Text(a.t("Applying engine changes…")).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
				})
			})
		})

		a.settingsSection("结果关键词过滤", func() {
			a.settingsField(settingInclude, "包含任一关键词", a.includeText, "可选，例如 4K 中字（空格分隔）", false)
			a.settingsField(settingExclude, "排除关键词", a.excludeText, "可选，例如 预告 花絮（空格分隔）", false)
		})

		a.settingsSection("插件扩展参数", func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				input := ui.TextArea(a.extensionsText).
					Placeholder("{}").
					OnChange(func() { a.queueSetting(settingExtensions) }).
					Label(a.t("插件扩展参数 JSON")).
					Tooltip(a.t("Only fill this in when required by the plugin documentation.")).
					Style(inputFieldStyle, s.Width(s.Fill), s.Height(110))
				a.bindFieldError(input, settingExtensions)
			})
		})
	})
}

func (a *app) updatesAndAboutSettings() {
	a.engineUpdateCard()
	a.appUpdateCard()

	// About card
	ui.Column().Style(surfaceCardStyle, s.Width(s.Fill), s.Padding(18), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
			brandMark(42)
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("PanReel").Style(s.FontSize(18), s.FontWeight(s.Bold))
				ui.Text(a.t("Native desktop search, powered by MyGo and PanSou.")).Style(mutedTextStyle)
			})
		})
		ui.Text(func() string {
			_ = a.catalogRev.Get()
			st := a.settingsSig.Get()
			return a.translateFor(a.lang.Get(), "%d link types · %d plugins · %d enabled channels", len(catalog.Drives), len(catalog.Current().Plugins), len(st.Channels))
		}).Style(mutedTextStyle)
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			actionBtn(a.t("Project source"), false).OnClick(func() {
				_ = mygo.Shell.OpenExternal("https://github.com/cuikaipeng/panreel")
			})
			actionBtn("PanSou", false).OnClick(func() {
				_ = mygo.Shell.OpenExternal("https://github.com/fish2018/pansou")
			})
			actionBtn(a.t("Third-party licenses"), false).OnClick(func() {
				if path, err := mygo.App.Path(mygo.PathResources); err == nil {
					_ = mygo.Shell.OpenPath(path + "/licenses")
				}
			})
		})
	})
}

func (a *app) settingsSection(title string, body func()) {
	ui.Column().Style(surfaceCardStyle, s.Width(s.Fill), s.Padding(18), s.Gap(14)).Children(func() {
		ui.Text(a.t(title)).Style(s.FontSize(14), s.FontWeight(s.Semibold))
		body()
	})
}

func (a *app) settingsRow(title, subtitle string, control func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(a.t(title)).Style(s.FontSize(13.5), s.FontWeight(s.Medium))
			if subtitle != "" {
				ui.Text(a.t(subtitle)).Style(s.FontSize(12), s.TextColor(mutedInk))
			}
		})
		control()
	})
}

func (a *app) settingsField(field, label string, sig *ui.Signal[string], placeholder string, secret bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text(a.t(label)).Style(labelTextStyle)
		ti := ui.TextInput(sig).
			Placeholder(a.t(placeholder)).
			OnChange(func() { a.queueSetting(field) })
		if secret {
			ti = ti.Password(true)
		}
		el := ti.Label(a.t(label)).Style(inputFieldStyle, s.Width(s.Fill))
		a.bindFieldError(el, field)
	})
}
