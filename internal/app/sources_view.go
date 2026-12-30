package app

import (
	"slices"
	"strconv"
	"strings"

	"github.com/cuikaipeng/panreel/internal/catalog"
	"github.com/cuikaipeng/panreel/internal/model"
	"github.com/cuikaipeng/panreel/internal/search"
	"github.com/cuikaipeng/panreel/internal/watch"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	sourceTabChannels = iota
	sourceTabDrives
	sourceTabPlugins
)

func (a *app) sourcesView() {
	ui.Column().
		Disabled(a.engineUpdating).
		Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Padding(12, 24, 20, 24), s.Gap(16)).
		Children(func() {
			// Header + Overview Metric Cards
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(a.t("搜索来源")).Style(s.FontSize(22), s.FontWeight(s.Bold))
					ui.Text(a.t("Manage Telegram channels, cloud drives, and search plugins")).Style(mutedTextStyle)
				})
				a.sourceTabSwitcher()
			})

			a.sourcesOverviewStrip()
			a.settingsErrorBanner()

			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.DynamicOn(a.sourceTab.Get, func(tab int) {
					switch tab {
					case sourceTabDrives:
						a.drivesTabView()
					case sourceTabPlugins:
						a.pluginsTabView()
					default:
						a.channelsTabView()
					}
				})
			})
		})
}

func (a *app) sourcesOverviewStrip() {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.NoShrink(true)).Children(func() {
		a.metricCard(
			a.t("Enabled TG channels"),
			func() string { return strconv.Itoa(len(a.draftSig.Get().Channels)) },
			func() bool { return len(a.draftSig.Get().Channels) == 0 },
		)
		a.metricCard(
			a.t("Enabled link types"),
			func() string {
				return strconv.Itoa(len(a.draftSig.Get().EnabledDrives())) + " / " + strconv.Itoa(len(catalog.Drives))
			},
			func() bool { return len(a.draftSig.Get().EnabledDrives()) == 0 },
		)
		a.metricCard(
			a.t("Enabled plugins"),
			func() string {
				_ = a.catalogRev.Get()
				return strconv.Itoa(len(a.draftSig.Get().Plugins)) + " / " + strconv.Itoa(len(catalog.Current().Plugins))
			},
			nil,
		)
		// TG Connectivity mini card
		ui.Column().Style(softCardStyle, s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(12, 14), s.Gap(4)).Children(func() {
			ui.Text(a.t("Telegram 连通状态")).Style(s.FontSize(11.5), s.TextColor(mutedInk), s.SingleLine(true))
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Box().Style(
					s.Width(7), s.Height(7), s.Radius(4), s.NoShrink(true),
					s.Dynamic(func() s.Attr {
						tg := a.health.Get().TG
						if tg.Age == nil {
							return s.Background(faintInk)
						}
						if tg.Reachable {
							return s.Background(s.Palette.Success)
						}
						return s.Background(s.Palette.Warning)
					}),
				)
				ui.Text(func() string {
					loc := a.lang.Get()
					tg := a.health.Get().TG
					if tg.Age == nil {
						return a.translateFor(loc, "尚未检测")
					}
					if tg.Reachable {
						return a.translateFor(loc, "可以连接")
					}
					return a.translateFor(loc, "暂不可达")
				}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.SingleLine(true))
			})
		})
	})
}

func (a *app) metricCard(label func() string, value func() string, warn func() bool) {
	ui.Column().Style(softCardStyle, s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(12, 14), s.Gap(4)).Children(func() {
		ui.Text(label).Style(s.FontSize(11.5), s.TextColor(mutedInk), s.SingleLine(true))
		ui.Text(value).Style(
			s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true),
			s.Dynamic(func() s.Attr {
				if warn != nil && warn() {
					return s.TextColor(s.Palette.Warning)
				}
				return s.TextColor(s.Palette.Accent)
			}),
		)
	})
}

func (a *app) sourceTabSwitcher() {
	seg := ui.SegmentedBase(a.sourceTab)
	seg.Group.Label(a.t("来源分类")).Style(
		s.Padding(3), s.Gap(2), s.Radius(10),
		s.Background(elevatedBg), s.BorderWidth(1), s.BorderColor(subtleBorder),
		s.NoShrink(true),
	).OnChange(func() {
		a.sourceFilter.Set("")
	}).Children(func() {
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

		seg.Segment().Label(func() string {
			return a.translateFor(a.lang.Get(), "TG 频道 · %d", len(a.draftSig.Get().Channels))
		}).Style(segStyle).Children(func() {
			ui.Text(func() string {
				return a.translateFor(a.lang.Get(), "TG 频道 · %d", len(a.draftSig.Get().Channels))
			}).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.SingleLine(true))
		})

		seg.Segment().Label(func() string {
			return a.translateFor(a.lang.Get(), "Drive types · %d", len(a.draftSig.Get().EnabledDrives()))
		}).Style(segStyle).Children(func() {
			ui.Text(func() string {
				return a.translateFor(a.lang.Get(), "Drive types · %d", len(a.draftSig.Get().EnabledDrives()))
			}).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.SingleLine(true))
		})

		seg.Segment().Label(func() string {
			_ = a.catalogRev.Get()
			return a.translateFor(a.lang.Get(), "搜索插件 · %d", len(catalog.Current().Plugins))
		}).Style(segStyle).Children(func() {
			ui.Text(func() string {
				_ = a.catalogRev.Get()
				return a.translateFor(a.lang.Get(), "搜索插件 · %d", len(catalog.Current().Plugins))
			}).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.SingleLine(true))
		})
	})
}

func (a *app) channelsTabView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(12)).Children(func() {
		// Unreachable TG notice
		ui.Show(func() bool {
			tg := a.health.Get().TG
			return tg.Age != nil && !tg.Reachable
		}, func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(10, 14), s.Radius(10), s.Gap(10), s.Align(s.Center),
				s.Background(warningBg), s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(0.3)),
			).Children(func() {
				ui.Icon(alertIcon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Warning), s.NoShrink(true))
				ui.Text(a.t("Telegram is unreachable. Search plugins are still available. Check your network or system proxy.")).
					Style(s.FontSize(12.5), s.TextColor(mutedInk), s.Grow(1), s.MinWidth(0))
			})
		})

		// Batch import card
		ui.Column().Style(surfaceCardStyle, s.Width(s.Fill), s.Padding(14, 16), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Stretch)).Children(func() {
				ui.TextArea(a.newChannels).
					Placeholder("@channel_one, @channel_two, https://t.me/channel_three").
					OnSubmit(a.addChannels).
					Label(a.t("添加 Telegram 频道")).
					Style(inputFieldStyle, s.Grow(1), s.MinWidth(0), s.MinHeight(58), s.Height(62))
				actionBtn(a.t("添加频道"), true).Style(s.Height(62), s.Padding(0, 18), s.NoShrink(true)).OnClick(a.addChannels)
			})
			ui.Text(a.t("Separate with commas, spaces or newlines.")).Style(s.FontSize(11.5), s.TextColor(faintInk))
		})

		// Search & batch select toolbar
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.SearchField(a.sourceFilter).
				Placeholder(a.t("查找频道…")).
				Label(a.t("查找频道")).
				Style(inputFieldStyle, s.Grow(1), s.Height(32))
			ui.Text(func() string {
				return a.translateFor(a.lang.Get(), "已选 %d 个", len(a.draftSig.Get().Channels))
			}).Style(mutedTextStyle, s.NoShrink(true))
			actionBtn(a.t("全选频道"), false).Style(s.Height(32)).OnClick(func() {
				a.draft.Channels = a.allChannels()
				a.changeSetting(settingChannels)
			})
			actionBtn(a.t("清空选择"), false).Style(s.Height(32)).OnClick(func() {
				a.draft.Channels = nil
				a.changeSetting(settingChannels)
			})
		})

		filteredChannels := ui.NewMemoFunc(func() []string {
			q := strings.ToLower(strings.TrimSpace(a.sourceFilter.Get()))
			all := a.allChannelsFrom(a.draftSig.Get())
			out := make([]string, 0, len(all))
			for _, id := range all {
				if q == "" || strings.Contains(strings.ToLower(id), q) {
					out = append(out, id)
				}
			}
			return out
		}, slices.Equal)

		ui.Show(func() bool { return len(filteredChannels.Get()) == 0 }, func() {
			ui.Column().Style(
				softCardStyle, s.Width(s.Fill), s.Grow(1),
				s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24),
			).Children(func() {
				ui.Text(func() string {
					loc := a.lang.Get()
					if len(a.allChannelsFrom(a.draftSig.Get())) == 0 {
						return a.translateFor(loc, "No channels configured")
					}
					return a.translateFor(loc, "No matching channels")
				}).Style(s.FontSize(14), s.FontWeight(s.Semibold))
				ui.Show(func() bool { return len(a.allChannelsFrom(a.draftSig.Get())) == 0 }, func() {
					ui.Text(a.t("Add your public channels above. At least one enabled channel is required to search.")).
						Style(mutedTextStyle, s.TextAlign(s.Center))
				})
			})
		}, func() {
			ui.Column().Style(surfaceCardStyle, s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
				ui.List(filteredChannels, func(id string) string { return id }, func(id string, _ ui.ListRow) {
					ch := id
					onSig := ui.NewSignal(slices.Contains(a.draftSig.Peek().Channels, ch))
					ui.Watch(func() bool { return slices.Contains(a.draftSig.Get().Channels, ch) }, func(v, _ bool) {
						onSig.Set(v)
					})

					ui.Row().Style(
						s.Width(s.Fill), s.Padding(10, 14), s.Gap(12), s.Align(s.Center),
						s.BorderWidth(0, 0, 1, 0), s.BorderColor(subtleBorder),
						s.Hover(s.Background(elevatedBg)),
						ui.Animate(quickColorTr),
					).Children(func() {
						ui.Checkbox(onSig, "").Label(func() string {
							return a.translateFor(a.lang.Get(), "启用频道 ") + ch
						}).OnChange(func() {
							setSelected(&a.draft.Channels, ch, onSig.Peek())
							a.changeSetting(settingChannels)
						})
						ui.Text("@"+ch).Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
						ui.Show(func() bool { return a.sourceState(ch, true, true) != "" }, func() {
							statusPill(func() string {
								return a.translateFor(a.lang.Get(), a.sourceState(ch, true, true))
							}, s.Palette.Warning, warningBg)
						})
						ui.ButtonBase().Label(func() string {
							return a.translateFor(a.lang.Get(), "打开频道 ") + ch
						}).Tooltip(a.t("打开频道")).Style(iconBtnStyle).OnClick(func() {
							_ = mygo.Shell.OpenExternal("https://t.me/" + ch)
						}).Children(func() { ui.Icon(externalIcon).Style(s.Width(14), s.Height(14)) })

						ui.ButtonBase().Label(func() string {
							return a.translateFor(a.lang.Get(), "Remove channel ") + ch
						}).Tooltip(a.t("移除")).Style(iconBtnStyle, s.Hover(s.Background(dangerBg), s.TextColor(s.Palette.Danger))).OnClick(func() {
							setSelected(&a.draft.CustomChannels, ch, false)
							setSelected(&a.draft.Channels, ch, false)
							a.changeSetting(settingChannels)
						}).Children(func() { ui.Icon(trashIcon).Style(s.Width(14), s.Height(14)) })
					})
				}).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
			})
		})
	})
}

func (a *app) drivesTabView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Text(func() string {
				return a.translateFor(a.lang.Get(), "已选 %d / %d", len(a.draftSig.Get().EnabledDrives()), len(catalog.Drives))
			}).Style(mutedTextStyle)
			ui.Spacer()
			actionBtn(a.t("Select all types"), false).Style(s.Height(30)).OnClick(func() {
				a.draft.Drives = catalog.DriveIDs()
				a.changeSetting(settingDrives)
			})
			actionBtn(a.t("清空选择"), false).Style(s.Height(30)).OnClick(func() {
				a.draft.Drives = []string{}
				a.changeSetting(settingDrives)
			})
		})

		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Box().Style(
				s.Width(s.Fill),
				s.Columns(s.Repeat(3, s.Fr(1))),
				s.Gap(10),
				s.Padding(0, 2, 8, 2),
			).Children(func() {
				for _, d := range catalog.Drives {
					drive := d
					tone := toneForDrive(drive.ID)
					onSig := ui.NewSignal(a.draftSig.Peek().AllowsDrive(drive.ID))
					ui.Watch(func() bool { return a.draftSig.Get().AllowsDrive(drive.ID) }, func(v, _ bool) {
						onSig.Set(v)
					})

					ui.Column().Style(
						surfaceCardStyle,
						s.Padding(14, 16),
						s.Gap(10),
						s.When(onSig, s.BorderColor(s.Palette.Accent.Alpha(0.35))),
						ui.Animate(quickColorTr),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Box().Style(s.Width(9), s.Height(9), s.Radius(5), s.Background(tone.dot), s.NoShrink(true))
							ui.Text(a.t(drive.Name)).Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
							ui.Checkbox(onSig, "").Label(func() string {
								loc := a.lang.Get()
								return a.translateFor(loc, "Enable type %s", a.translateFor(loc, drive.Name))
							}).OnChange(func() {
								setSelected(&a.draft.Drives, drive.ID, onSig.Peek())
								a.changeSetting(settingDrives)
							})
						})

						// Capability tags (Link Check & Watch)
						ui.Row().Style(s.Gap(5), s.Wrap(true)).Children(func() {
							if search.CanCheck(drive.ID) {
								metaTag(a.t("Link check"))
							}
							if watch.Supported(drive.ID) {
								metaTag(a.t("Watch"))
							}
							if !search.CanCheck(drive.ID) && !watch.Supported(drive.ID) {
								metaTag(a.t("Direct link"))
							}
						})
					})
				}
			})
		})
	})
}

func (a *app) pluginsTabView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true), s.NoShrink(true)).Children(func() {
			ui.SearchField(a.sourceFilter).
				Placeholder(a.t("查找搜索插件…")).
				Label(a.t("查找插件")).
				Style(inputFieldStyle, s.Grow(1), s.MinWidth(180), s.Height(32))

			ui.SelectNamed(a.pluginFilter, []string{"all", "enabled", "configurable", "issues"}, func(v string) string {
				loc := a.lang.Get()
				switch v {
				case "enabled":
					return a.translateFor(loc, "Enabled only")
				case "configurable":
					return a.translateFor(loc, "Has settings")
				case "issues":
					return a.translateFor(loc, "Recent issues")
				default:
					return a.translateFor(loc, "All plugins")
				}
			}).Label(a.t("Filter plugins")).Style(selectControlStyle, s.Height(32), s.Width(128))

			ui.Text(func() string {
				_ = a.catalogRev.Get()
				return a.translateFor(a.lang.Get(), "已选 %d / %d", len(a.draftSig.Get().Plugins), len(catalog.Current().Plugins))
			}).Style(mutedTextStyle, s.NoShrink(true))

			actionBtn(a.t("全选插件"), false).Style(s.Height(32)).OnClick(func() {
				a.draft.Plugins = catalog.PluginIDs()
				a.changeSetting(settingPlugins)
			})
			actionBtn(a.t("清空选择"), false).Style(s.Height(32)).OnClick(func() {
				a.draft.Plugins = nil
				a.changeSetting(settingPlugins)
			})
		})

		filteredPlugins := ui.NewMemoFunc(func() []catalog.Plugin {
			_ = a.catalogRev.Get()
			q := strings.ToLower(strings.TrimSpace(a.sourceFilter.Get()))
			mode := a.pluginFilter.Get()
			enabled := a.draftSig.Get().Plugins
			out := []catalog.Plugin{}
			for _, p := range catalog.Current().Plugins {
				if q != "" && !strings.Contains(strings.ToLower(p.ID), q) {
					continue
				}
				switch mode {
				case "enabled":
					if !slices.Contains(enabled, p.ID) {
						continue
					}
				case "configurable":
					if !pluginHasConfigurableEnv(p) {
						continue
					}
				case "issues":
					if a.sourceState(p.ID, false, true) == "" {
						continue
					}
				}
				out = append(out, p)
			}
			return out
		}, nil)

		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12), s.Align(s.Stretch)).Children(func() {
			// Plugin list
			ui.Column().Style(surfaceCardStyle, s.Grow(1), s.MinWidth(260), s.Height(s.Fill), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
				ui.List(filteredPlugins, func(p catalog.Plugin) string { return p.ID }, func(p catalog.Plugin, _ ui.ListRow) {
					pl := p
					onSig := ui.NewSignal(slices.Contains(a.draftSig.Peek().Plugins, pl.ID))
					ui.Watch(func() bool { return slices.Contains(a.draftSig.Get().Plugins, pl.ID) }, func(v, _ bool) {
						onSig.Set(v)
					})
					isSel := func() bool { return a.selectedPlugin.Get() == pl.ID }

					ui.Row().Style(
						s.Width(s.Fill), s.Padding(10, 14), s.Gap(10), s.Align(s.Center),
						s.BorderWidth(0, 0, 1, 0), s.BorderColor(subtleBorder),
						s.Hover(s.Background(elevatedBg)),
						s.When(isSel, s.Background(s.Palette.Selection)),
						ui.Animate(quickColorTr),
					).Children(func() {
						ui.Checkbox(onSig, "").Label(func() string {
							return a.translateFor(a.lang.Get(), "启用插件 ") + pl.ID
						}).OnChange(func() {
							setSelected(&a.draft.Plugins, pl.ID, onSig.Peek())
							a.changeSetting(settingPlugins)
						})

						ui.Text(pl.ID).Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.Grow(1), s.MinWidth(0), s.SingleLine(true))

						if pluginHasConfigurableEnv(pl) {
							metaTag("ENV")
						}
						ui.Show(func() bool { return a.sourceState(pl.ID, false, true) != "" }, func() {
							statusPill(func() string {
								return a.translateFor(a.lang.Get(), a.sourceState(pl.ID, false, true))
							}, s.Palette.Warning, warningBg)
						})
						actionBtn(a.t("配置"), false).Label(func() string {
							return a.translateFor(a.lang.Get(), "配置插件 ") + pl.ID
						}).Style(s.Height(28), s.Padding(0, 10)).OnClick(func() {
							a.selectedPlugin.Set(pl.ID)
						})
					})
				}).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
			})

			// Right plugin configuration inspector
			ui.Column().Style(surfaceCardStyle, s.Width(300), s.NoShrink(true), s.Height(s.Fill), s.MinHeight(0), s.Padding(16)).Children(func() {
				ui.DynamicOn(a.selectedPlugin.Get, func(id string) {
					a.pluginDetailInspector(id)
				})
			})
		})
	})
}

func pluginHasConfigurableEnv(p catalog.Plugin) bool {
	for _, k := range p.Env {
		if !model.ReservedEnv(k) {
			return true
		}
	}
	return false
}

func (a *app) pluginDetailInspector(id string) {
	var selected *catalog.Plugin
	for i := range catalog.Current().Plugins {
		if catalog.Current().Plugins[i].ID == id {
			selected = &catalog.Current().Plugins[i]
			break
		}
	}
	if selected == nil {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
			ui.Icon(sourcesIcon).Style(s.Width(32), s.Height(32), s.TextColor(faintInk))
			ui.Text(a.t("Select a plugin to configure")).Style(mutedTextStyle, s.TextAlign(s.Center))
		})
		return
	}
	p := *selected
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			ui.Text(p.ID).Style(s.FontSize(17), s.FontWeight(s.Bold))
			ui.Show(func() bool { return a.sourceInfo(p.ID, false, true) != nil }, func() {
				ui.Column().Style(softCardStyle, s.Width(s.Fill), s.Padding(10, 12), s.Gap(4)).Children(func() {
					ui.Text(func() string {
						info := a.sourceInfo(p.ID, false, true)
						if info == nil {
							return ""
						}
						return a.translateFor(a.lang.Get(), "最近 %d 轮 · %d 轮有结果 · %d 轮出错", info.Rounds, info.Yielded, info.Failed)
					}).Style(s.FontSize(12), s.TextColor(mutedInk))
					ui.Show(func() bool {
						info := a.sourceInfo(p.ID, false, true)
						return info != nil && info.LastError != ""
					}, func() {
						ui.Text(func() string {
							if info := a.sourceInfo(p.ID, false, true); info != nil {
								return info.LastError
							}
							return ""
						}).Style(s.FontSize(11.5), s.TextColor(s.Palette.Warning))
					})
				})
			})

			count := 0
			for _, key := range p.Env {
				if model.ReservedEnv(key) {
					continue
				}
				count++
				envKey := key
				sig := a.pluginEnvSignal(envKey)
				ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
					ui.Text(envKey).Style(labelTextStyle)
					input := ui.TextInput(sig).
						Password(true).
						Placeholder(a.t("留空使用插件默认值")).
						OnChange(func() {
							a.draft.PluginEnv[envKey] = sig.Peek()
							a.queueSetting("plugin:" + envKey)
						}).
						Label(p.ID+" "+envKey).
						Style(inputFieldStyle, s.Width(s.Fill))
					a.bindFieldError(input, "plugin:"+envKey)
				})
			}
			if count == 0 {
				ui.Text(a.t("No additional settings")).Style(mutedTextStyle)
			}
			actionBtn(a.t("查看插件文档与源码"), false).Style(s.Width(s.Fill)).OnClick(func() {
				_ = mygo.Shell.OpenExternal("https://github.com/fish2018/pansou/tree/" + catalog.Current().Revision + "/plugin/" + p.ID)
			})
		})
	})
}

func (a *app) sourceInfo(id string, tg, reactive bool) *search.LivenessItem {
	var h search.Health
	if reactive {
		h = a.health.Get()
	} else {
		h = a.health.Peek()
	}
	lists := [][]search.LivenessItem{h.Liveness.FailingPlugins, h.Liveness.ZeroPlugins, h.Liveness.DegradedPlugins}
	if tg {
		lists = [][]search.LivenessItem{h.Liveness.FailingChannels, h.Liveness.ZeroChannels}
	}
	for _, list := range lists {
		for _, info := range list {
			if info.Name == id {
				out := info
				return &out
			}
		}
	}
	return nil
}

func (a *app) sourceState(id string, tg, reactive bool) string {
	if info := a.sourceInfo(id, tg, reactive); info != nil {
		switch info.Status {
		case "failing":
			return "近期出错"
		case "zero_yield":
			return "暂未产出"
		case "degraded":
			return "部分失败"
		default:
			if info.Failed > 0 {
				return "近期出错"
			}
			return "暂未产出"
		}
	}
	return ""
}

func (a *app) allChannels() []string {
	return a.allChannelsFrom(a.draft)
}

func (a *app) allChannelsFrom(s model.Settings) []string {
	out := slices.Clone(s.CustomChannels)
	for _, id := range s.Channels {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func (a *app) addChannels() {
	raw := a.newChannels.Peek()
	items, err := model.ParseChannels(raw)
	if err != nil {
		a.notice(err.Error())
		return
	}
	if len(items) == 0 {
		a.notice("请输入公开频道用户名")
		return
	}
	if _, err = model.ParseChannels(strings.Join(append(a.allChannels(), items...), "\n")); err != nil {
		a.notice(err.Error())
		return
	}
	for _, id := range items {
		setSelected(&a.draft.CustomChannels, id, true)
		setSelected(&a.draft.Channels, id, true)
	}
	if a.changeSetting(settingChannels) {
		a.newChannels.Set("")
		a.noticef("Added %d channels", len(items))
	}
}
