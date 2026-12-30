package app

import (
	"fmt"
	"slices"

	"github.com/cuikaipeng/panreel/internal/catalog"
	"github.com/cuikaipeng/panreel/internal/model"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) exploreView() {
	showHome := ui.NewMemo(func() bool {
		st := a.settingsSig.Get()
		if len(st.Channels) == 0 || len(st.EnabledDrives()) == 0 {
			return true
		}
		return a.searched.Get() == "" && !a.loading.Get()
	})
	ui.Show(showHome, a.discoverHeroView, func() {
		a.resultsWorkspace(pageSearch)
	})
}

func (a *app) discoverHeroView() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.MinHeight(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(32, 32, 48, 32),
		).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.MaxWidth(680),
				s.Align(s.Center),
				s.Gap(24),
			).Children(func() {
				// Hero Brand Header
				ui.Column().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					brandMark(54)
					ui.Text("PanReel").Style(s.FontSize(28), s.FontWeight(s.Bold))
					ui.Text(a.t("Fast multi-drive cloud resource discovery")).
						Style(s.FontSize(14), s.TextColor(mutedInk), s.TextAlign(s.Center))
				})

				// Hero Search Bar
				a.searchForm(true)

				// Setup guide card if channels or drives are missing
				ui.Show(func() bool {
					st := a.settingsSig.Get()
					return len(st.Channels) == 0 || len(st.EnabledDrives()) == 0
				}, func() {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(16, 18),
						s.Radius(12),
						s.Background(warningBg),
						s.BorderWidth(1),
						s.BorderColor(s.Palette.Warning.Alpha(0.32)),
						s.Align(s.Center),
						s.Gap(14),
					).Children(func() {
						ui.Icon(alertIcon).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.Warning), s.NoShrink(true))
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
							ui.Text(func() string {
								loc := a.lang.Get()
								if len(a.settingsSig.Get().Channels) == 0 {
									return a.translateFor(loc, "Configure TG channels to start searching")
								}
								return a.translateFor(loc, "Select at least one link type")
							}).Style(s.FontSize(13.5), s.FontWeight(s.Semibold))
							ui.Text(func() string {
								loc := a.lang.Get()
								if len(a.settingsSig.Get().Channels) == 0 {
									return a.translateFor(loc, "Add your public channels above. At least one enabled channel is required to search.")
								}
								return a.translateFor(loc, "请先在「搜索来源 → 网盘类型」勾选至少一种类型")
							}).Style(s.FontSize(12), s.TextColor(mutedInk))
						})
						actionBtn(func() string {
							loc := a.lang.Get()
							if len(a.settingsSig.Get().Channels) == 0 {
								return a.translateFor(loc, "Configure TG channels")
							}
							return a.translateFor(loc, "Configure drive types")
						}, true).Style(s.NoShrink(true)).OnClick(func() {
							if len(a.settingsSig.Peek().Channels) == 0 {
								a.configureChannels()
							} else {
								a.configureDrives()
							}
						})
					})
				}, func() {
					// Compact search scope summary pills
					ui.Row().Style(s.Gap(16), s.Align(s.Center), s.Wrap(true), s.Justify(s.Center)).Children(func() {
						a.heroStatPill(func() string {
							return a.translateFor(a.lang.Get(), "%d TG channels", len(a.settingsSig.Get().Channels))
						}, a.configureChannels)
						a.heroStatPill(func() string {
							return a.translateFor(a.lang.Get(), "%d plugins", len(a.settingsSig.Get().Plugins))
						}, func() {
							a.sourceTab.Set(sourceTabPlugins)
							a.navigate(pageSources)
						})
						a.heroStatPill(func() string {
							return a.translateFor(a.lang.Get(), "%d link types", len(a.settingsSig.Get().EnabledDrives()))
						}, a.configureDrives)
					})
				})

				// Recent search quick chips
				recent := ui.NewMemoFunc(func() []model.History {
					h := a.history.Get()
					if len(h) > 8 {
						return h[:8]
					}
					return h
				}, nil)

				ui.Show(func() bool { return len(recent.Get()) > 0 }, func() {
					ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(6, 0, 0, 0)).Children(func() {
						ui.Text(a.t("Recent searches")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(faintInk))
						ui.Row().Style(s.Wrap(true), s.Gap(8), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
							ui.For(recent, func(h model.History) string { return h.Query }, func(h model.History) {
								q := h.Query
								ui.ButtonBase().Label(q).Style(chipBtnStyle).OnClick(func() {
									a.runSearch(q, false)
								}).Children(func() {
									ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
										ui.Icon(historyIcon).Style(s.Width(12), s.Height(12), s.TextColor(faintInk))
										ui.Text(q).Style(s.FontSize(12), s.SingleLine(true), s.MaxWidth(180))
									})
								})
							})
						})
					})
				})
			})
		})
	})
}

func (a *app) heroStatPill(label func() string, onClick func()) {
	ui.ButtonBase().Label(label).Style(
		s.Padding(4, 10), s.Radius(999),
		s.Background(s.Transparent),
		s.Hover(s.Background(elevatedBg)),
		s.Cursor(s.CursorPointer),
		ui.Animate(quickColorTr),
	).OnClick(onClick).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.Background(s.Palette.Accent))
			ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(mutedInk), s.SingleLine(true))
		})
	})
}

func (a *app) searchForm(hero bool) {
	var inputEl ui.Element
	ui.Watch(a.focusSearchTick.Get, func(v, prev uint64) {
		if v != prev && v > 0 {
			inputEl.Focus()
		}
	})

	barHeight := float32(38)
	barRadius := float32(10)
	if hero {
		barHeight = 48
		barRadius = 14
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		barStyle := s.Of(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Gap(8),
			s.Padding(4, 6, 4, 12),
			s.Radius(barRadius),
			s.Background(s.Palette.Background),
			s.BorderWidth(1.5),
			s.BorderColor(subtleBorder),
			s.FocusWithin(s.BorderColor(s.Palette.Accent)),
			s.When(func() bool { return a.queryError.Get() != "" }, s.BorderColor(s.Palette.Danger)),
			ui.Animate(hoverCardTr),
		)
		if hero {
			barStyle = s.Of(barStyle, s.Padding(6, 6, 6, 16), s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: heroShadow}))
		}

		ui.Row().Style(barStyle).Children(func() {
			ui.Icon(searchIcon).Style(s.Width(17), s.Height(17), s.TextColor(faintInk), s.NoShrink(true))

			input := ui.TextInput(a.query).
				Search().
				Placeholder(a.t("Film title or keyword…")).
				OnSubmit(func() { a.runSearch(a.query.Peek(), false) }).
				OnChange(func() {
					if a.queryError.Peek() != "" {
						a.queryError.Set(searchQueryError(a.query.Peek()))
					}
				})

			inputFontSize := float32(13.5)
			if hero {
				inputFontSize = 15.5
			}
			inputEl = input.
				Label(a.t("搜索片名或关键词")).
				Invalid(func() bool { return a.queryError.Get() != "" }).
				Style(
					s.Grow(1),
					s.MinWidth(0),
					s.Height(barHeight-10),
					s.Background(s.Transparent),
					s.BorderWidth(0),
					s.FontSize(inputFontSize),
					s.Padding(0, 4),
				).
				FocusRing(false).
				Ref(&inputEl)

			ui.Show(func() bool { return a.query.Get() != "" }, func() {
				ui.ButtonBase().Label(a.t("Clear")).Tooltip(a.t("Clear")).
					Style(iconBtnStyle, s.Width(26), s.Height(26), s.Radius(999)).
					OnClick(func() {
						a.query.Set("")
						a.queryError.Set("")
						inputEl.Focus()
					}).
					Children(func() { ui.Icon(closeIcon).Style(s.Width(13), s.Height(13)) })
			})

			ui.Box().Style(s.Width(1), s.Height(20), s.Background(subtleBorder), s.NoShrink(true))

			// Source scope selector
			ui.SelectNamed(a.sourceMode, []string{sourceAll, sourcePlugin, sourceTG}, func(v string) string {
				loc := a.lang.Get()
				switch v {
				case sourcePlugin:
					return a.translateFor(loc, "仅搜索插件")
				case sourceTG:
					return a.translateFor(loc, "仅 Telegram")
				default:
					return a.translateFor(loc, "全部来源")
				}
			}).Label(a.t("搜索来源范围")).Style(
				s.Height(barHeight-12),
				s.Width(116),
				s.Radius(7),
				s.Background(s.Transparent),
				s.BorderWidth(0),
				s.Hover(s.Background(elevatedHover)),
				s.NoShrink(true),
			)

			// Search / Stop action button
			btnH := barHeight - 8
			ui.Show(a.loading, func() {
				ui.ButtonBase().Label(a.t("停止搜索")).Style(
					secondaryBtnStyle,
					s.Height(btnH), s.Padding(0, 14), s.Radius(barRadius-4), s.NoShrink(true),
					s.BorderColor(s.Palette.Danger.Alpha(0.35)),
					s.TextColor(s.Palette.Danger),
					s.Hover(s.Background(dangerBg)),
				).OnClick(a.stopSearch).Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Icon(stopIcon).Style(s.Width(13), s.Height(13))
						ui.Text(a.t("停止搜索")).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true))
					})
				})
			}, func() {
				actionBtn(a.t("搜索"), true).
					Disabled(func() bool {
						st := a.settingsSig.Get()
						return !a.online.Get() || a.engineUpdating.Get() || len(st.Channels) == 0 || len(st.EnabledDrives()) == 0
					}).
					Style(s.Height(btnH), s.Padding(0, 18), s.Radius(barRadius-4), s.NoShrink(true)).
					OnClick(func() { a.runSearch(a.query.Peek(), false) })
			})

			if !hero {
				ui.ButtonBase().Label(a.t("重新抓取")).Tooltip(a.t("重新抓取")).
					Disabled(func() bool {
						st := a.settingsSig.Get()
						return a.loading.Get() || !a.online.Get() || a.engineUpdating.Get() || len(st.Channels) == 0 || len(st.EnabledDrives()) == 0
					}).
					Style(iconBtnStyle, s.Width(btnH), s.Height(btnH), s.Radius(8), s.NoShrink(true)).
					OnClick(func() { a.runSearch(a.searched.Peek(), true) }).
					Children(func() { ui.Icon(refreshIcon).Style(s.Width(15), s.Height(15)) })
			}
		})

		// Inline validation error message linked to input
		errEl := ui.Row().Style(
			s.Width(s.Fill),
			s.Gap(7),
			s.Align(s.Center),
			s.Radius(8),
			s.Background(dangerBg),
			s.Dynamic(func() s.Attr {
				if a.queryError.Get() == "" {
					return s.Of(s.Height(0), s.Padding(0), s.Overflow(s.Clip))
				}
				return s.Padding(7, 12)
			}),
		).Children(func() {
			ui.Show(func() bool { return a.queryError.Get() != "" }, func() {
				ui.Icon(alertIcon).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Danger), s.NoShrink(true))
				msgText := ui.Text(func() string {
					return a.translateFor(a.lang.Get(), a.queryError.Get())
				}).Role(ui.RoleAlert).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(s.Palette.Danger), s.Grow(1))
				inputEl.ErrorMessage(msgText)
			})
		})
		_ = errEl
	})
}

func (a *app) resultsWorkspace(p string) {
	isSaved := p == pageSaved
	selSig := a.selectedSearch
	if isSaved {
		selSig = a.selectedSaved
	}

	itemsMemo := ui.NewMemoFunc(func() []model.Item {
		return a.filteredItemsFor(p, true)
	}, nil)

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		// Top controls header (search bar + verification progress + filters)
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(8, 20, 12, 20),
			s.Gap(10),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(subtleBorder),
			s.NoShrink(true),
		).Children(func() {
			if isSaved {
				a.savedHeaderBar()
			} else {
				a.searchForm(false)
			}
			a.filterToolbar(p, itemsMemo)

			if !isSaved {
				ui.Show(func() bool { return a.loading.Get() }, func() {
					ui.ProgressBar(func() float64 {
						pr := a.verification.Get()
						if pr.Found == 0 {
							return 0.12
						}
						frac := float64(pr.Checked) / float64(pr.Found)
						if pr.Searching && frac > 0.9 {
							return 0.9
						}
						return max(0.08, min(1, frac))
					}).Style(s.Width(s.Fill), s.Height(3), s.Radius(2))
				})
			}
		})

		// Main results body: empty/loading OR resizable split list + detail
		ui.Show(func() bool {
			return !isSaved && a.loading.Get() && len(itemsMemo.Get()) == 0
		}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(14)).Children(func() {
				ui.Spinner().Style(s.Width(28), s.Height(28))
				ui.Text(a.searchStatusLabelReactive).Role(ui.RoleStatus).Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(mutedInk))
				ui.Show(func() bool { return a.resultMode.Get() == resultValid && len(a.allItems.Get()) > 0 }, func() {
					actionBtn(func() string {
						return a.translateFor(a.lang.Get(), "Show all %d found links", len(a.allItems.Get()))
					}, false).OnClick(func() {
						a.resultMode.Set(resultAll)
						a.selectedSearch.Set("")
					})
				})
			})
		}, func() {
			ui.Show(func() bool { return len(itemsMemo.Get()) == 0 }, func() {
				a.emptyResultsView(isSaved)
			}, func() {
				ui.Split(
					a.detailW,
					func() { a.resultsListPane(p, itemsMemo, selSig) },
					func() { a.detailPane(p, itemsMemo, selSig) },
				).Second().
					Reset(352).
					Gap(1).
					Handle(10).
					Limits(ui.SplitLimits{FirstMin: 340, SecondMin: 280, SecondMax: 480}).
					Label(a.t("Detail panel width")).
					Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
			})
		})
	})
}

func (a *app) savedHeaderBar() {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Text(a.t("收藏夹")).Style(s.FontSize(20), s.FontWeight(s.Bold), s.NoShrink(true))
		ui.Box().Style(s.Width(6))
		ui.SearchField(a.savedQuery).
			Placeholder(a.t("在收藏中查找…")).
			OnChange(func() { a.selectedSaved.Set("") }).
			Label(a.t("搜索收藏")).
			Style(inputFieldStyle, s.Grow(1), s.MaxWidth(360), s.Height(34))

		ui.Spacer()

		// Toggle unread updates only
		ui.Show(func() bool { return a.unreadWatchCount() > 0 }, func() {
			onlyUnread := a.savedOnlyUnread
			ui.ButtonBase().Label(a.t("Only updated")).
				Style(
					chipBtnStyle, s.Height(30),
					s.When(onlyUnread,
						s.Background(successBg),
						s.BorderColor(s.Palette.Success.Alpha(0.4)),
						s.TextColor(s.Palette.Success),
					),
				).
				OnClick(func() { onlyUnread.Set(!onlyUnread.Peek()); a.selectedSaved.Set("") }).
				Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Success))
						ui.Text(func() string {
							return a.translateFor(a.lang.Get(), "Updated (%d)", a.unreadWatchCount())
						}).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true))
					})
				})

			actionBtn(a.t("Mark all read"), false).Style(s.Height(30), s.Padding(0, 10)).OnClick(a.markAllWatchesRead)
		})
	})
}

func (a *app) filterToolbar(p string, itemsMemo *ui.Memo[[]model.Item]) {
	isSaved := p == pageSaved
	filtersSig := a.searchFilters
	if isSaved {
		filtersSig = a.savedFilters
	}

	// Sync per-filter string signals cleanly with the filters struct signal.
	curF := filtersSig.Peek()
	driveSig := ui.NewSignal(curF.drive)
	qualitySig := ui.NewSignal(curF.quality)
	yearSig := ui.NewSignal(curF.year)
	subSig := ui.NewSignal(curF.subtitle)
	sortSig := ui.NewSignal(curF.sort)

	ui.Watch(filtersSig.Get, func(f, _ resultFilters) {
		driveSig.Set(f.drive)
		qualitySig.Set(f.quality)
		yearSig.Set(f.year)
		subSig.Set(f.subtitle)
		sortSig.Set(f.sort)
	})

	updateFilter := func(mutate func(*resultFilters)) {
		f := filtersSig.Peek()
		mutate(&f)
		filtersSig.Set(f)
		if isSaved {
			a.selectedSaved.Set("")
		} else {
			a.selectedSearch.Set("")
		}
		a.cancelLinkCheck()
	}

	driveOpts := ui.NewMemoFunc(func() []string {
		opts := []string{filterAll}
		st := a.settingsSig.Get()
		for _, d := range catalog.Drives {
			if isSaved || st.AllowsDrive(d.ID) {
				opts = append(opts, d.ID)
			}
		}
		return opts
	}, slices.Equal)

	yearOpts := ui.NewMemoFunc(func() []string {
		var source []model.Item
		if isSaved {
			source = a.saved.Get()
		} else if a.resultMode.Get() == resultAll {
			source = a.allItems.Get()
		} else {
			source = a.validItems.Get()
		}
		years := []string{}
		for _, it := range source {
			if it.Year != "" && !slices.Contains(years, it.Year) {
				years = append(years, it.Year)
			}
		}
		slices.Sort(years)
		slices.Reverse(years)
		out := make([]string, 0, len(years)+2)
		out = append(out, filterAll)
		out = append(out, years...)
		out = append(out, yearUnknown)
		return out
	}, slices.Equal)

	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		// Row 1: Valid/All segmented switch + result count + live verification status + clear filters
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
			if !isSaved {
				a.resultModeSwitch()
			}
			ui.Text(func() string {
				return a.translateFor(a.lang.Get(), "%d 条结果", len(itemsMemo.Get()))
			}).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.NoShrink(true))

			if !isSaved {
				ui.Show(a.loading, func() {
					ui.Spinner().Style(s.Width(13), s.Height(13), s.NoShrink(true))
				})
				ui.Show(func() bool { return a.searchStatusLabelReactive() != "" }, func() {
					ui.Text(a.searchStatusLabelReactive).Role(ui.RoleStatus).Style(
						s.FontSize(12),
						s.SingleLine(true),
						s.MinWidth(0),
						s.Dynamic(func() s.Attr {
							if a.loading.Get() {
								return s.TextColor(s.Palette.Accent)
							}
							return s.TextColor(mutedInk)
						}),
					)
				})
			}

			ui.Spacer()

			ui.Show(func() bool { return filtersSig.Get().hasActive() }, func() {
				ui.ButtonBase().Label(a.t("清除筛选")).Style(ghostBtnStyle, s.Height(26), s.Padding(0, 8)).
					OnClick(func() { a.resetFilters(p) }).
					Children(func() {
						ui.Text(a.t("清除筛选")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Palette.Accent))
					})
			})
		})

		// Row 2: Structured filter bar (filters on left, sort on right)
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.SelectNamed(driveSig, driveOpts, func(v string) string {
				if v == filterAll {
					return a.translateFor(a.lang.Get(), "全部网盘")
				}
				return a.translateFor(a.lang.Get(), catalog.DriveName(v))
			}).Label(a.t("网盘筛选")).Style(selectControlStyle, s.Height(29), s.Width(124)).OnChange(func() {
				updateFilter(func(f *resultFilters) { f.drive = driveSig.Peek() })
			})

			ui.SelectNamed(qualitySig, []string{filterAll, "4K", "1080P", "720P"}, func(v string) string {
				if v == filterAll {
					return a.translateFor(a.lang.Get(), "全部画质")
				}
				return v
			}).Label(a.t("画质筛选")).Style(selectControlStyle, s.Height(29), s.Width(114)).OnChange(func() {
				updateFilter(func(f *resultFilters) { f.quality = qualitySig.Peek() })
			})

			ui.SelectNamed(yearSig, yearOpts, func(v string) string {
				loc := a.lang.Get()
				switch v {
				case filterAll:
					return a.translateFor(loc, "全部年份")
				case yearUnknown:
					return a.translateFor(loc, "年份未标注")
				default:
					return v
				}
			}).Label(a.t("年份筛选")).Style(selectControlStyle, s.Height(29), s.Width(108)).OnChange(func() {
				updateFilter(func(f *resultFilters) { f.year = yearSig.Peek() })
			})

			ui.SelectNamed(subSig, []string{filterAll, subChinese, subBilingual, subUnknown}, func(v string) string {
				loc := a.lang.Get()
				switch v {
				case subChinese:
					return a.translateFor(loc, "含中文字幕")
				case subBilingual:
					return a.translateFor(loc, "中英字幕")
				case subUnknown:
					return a.translateFor(loc, "字幕未标注")
				default:
					return a.translateFor(loc, "全部字幕")
				}
			}).Label(a.t("字幕筛选")).Style(selectControlStyle, s.Height(29), s.Width(128)).OnChange(func() {
				updateFilter(func(f *resultFilters) { f.subtitle = subSig.Peek() })
			})

			ui.Spacer()

			ui.SelectNamed(sortSig, []string{sortDefault, sortNewest}, func(v string) string {
				loc := a.lang.Get()
				if v == sortNewest {
					return a.translateFor(loc, "最新分享")
				}
				return a.translateFor(loc, "默认排序")
			}).Label(a.t("结果排序")).Style(selectControlStyle, s.Height(29), s.Width(126)).OnChange(func() {
				updateFilter(func(f *resultFilters) { f.sort = sortSig.Peek() })
			})
		})
	})
}

func (a *app) resultModeSwitch() {
	initIdx := 0
	if a.resultMode.Peek() == resultAll {
		initIdx = 1
	}
	modeIdx := ui.NewSignal(initIdx)
	ui.Watch(a.resultMode.Get, func(m, _ string) {
		if m == resultAll {
			modeIdx.Set(1)
		} else {
			modeIdx.Set(0)
		}
	})

	seg := ui.SegmentedBase(modeIdx)
	seg.Group.Label(a.t("Link status filter")).Style(
		s.Padding(3),
		s.Gap(2),
		s.Radius(8),
		s.Background(elevatedBg),
		s.BorderWidth(1),
		s.BorderColor(subtleBorder),
		s.NoShrink(true),
	).OnChange(func() {
		if modeIdx.Peek() == 1 {
			a.resultMode.Set(resultAll)
		} else {
			a.resultMode.Set(resultValid)
		}
		a.selectedSearch.Set("")
		a.cancelLinkCheck()
	}).Children(func() {
		segBtnStyle := s.Of(
			s.Height(24),
			s.Padding(0, 10),
			s.Radius(6),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.TextColor(mutedInk),
			s.Cursor(s.CursorPointer),
			s.Hover(s.TextColor(s.Palette.Text)),
			s.Checked(
				s.Background(s.Palette.Background),
				s.TextColor(s.Palette.Text),
				s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: cardShadow}),
			),
			ui.Animate(quickColorTr),
		)

		seg.Segment().Label(a.t("Valid only")).Style(segBtnStyle).Children(func() {
			ui.Text(func() string {
				base := a.translateFor(a.lang.Get(), "Valid only")
				if n := len(a.validItems.Get()); n > 0 {
					return fmt.Sprintf("%s (%d)", base, n)
				}
				return base
			}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true))
		})

		seg.Segment().Label(a.t("All results")).Style(segBtnStyle).Children(func() {
			ui.Text(func() string {
				base := a.translateFor(a.lang.Get(), "All results")
				if n := len(a.allItems.Get()); n > 0 {
					return fmt.Sprintf("%s (%d)", base, n)
				}
				return base
			}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true))
		})
	})
}

func (a *app) emptyResultsView(isSaved bool) {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Grow(1),
		s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(24),
	).Children(func() {
		icon := searchIcon
		if isSaved {
			icon = bookmarkIcon
		}
		ui.Box().Style(
			s.Width(52), s.Height(52), s.Radius(14),
			s.Background(elevatedBg), s.BorderWidth(1), s.BorderColor(subtleBorder),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Icon(icon).Style(s.Width(24), s.Height(24), s.TextColor(faintInk))
		})

		showAllHint := func() bool {
			return !isSaved && a.resultMode.Get() == resultValid && len(a.validItems.Get()) == 0 && len(a.allItems.Get()) > 0
		}

		ui.Text(func() string {
			loc := a.lang.Get()
			if isSaved {
				return a.translateFor(loc, "收藏夹里的故事，从这里开始")
			}
			if showAllHint() {
				return a.translateFor(loc, "No verified links found")
			}
			return a.translateFor(loc, "这次还没有找到")
		}).Style(s.FontSize(16), s.FontWeight(s.Semibold))

		ui.Text(func() string {
			loc := a.lang.Get()
			if showAllHint() {
				return a.translateFor(loc, "Expired and unconfirmed links are available under All results.")
			}
			return a.translateFor(loc, "可以调整关键词、放宽筛选，或检查搜索来源是否已启用。")
		}).Style(s.FontSize(13), s.TextColor(mutedInk), s.TextAlign(s.Center), s.MaxWidth(380))

		ui.Show(showAllHint, func() {
			actionBtn(a.t("Show all results"), true).OnClick(func() {
				a.resultMode.Set(resultAll)
				a.selectedSearch.Set("")
			})
		}, func() {
			ui.Show(func() bool {
				if isSaved {
					return a.savedFilters.Get().hasActive() || a.savedQuery.Get() != "" || a.savedOnlyUnread.Get()
				}
				return a.searchFilters.Get().hasActive()
			}, func() {
				actionBtn(a.t("清除筛选"), false).OnClick(func() {
					if isSaved {
						a.savedQuery.Set("")
						a.resetFilters(pageSaved)
					} else {
						a.resetFilters(pageSearch)
					}
				})
			})
		})
	})
}

func (a *app) resultsListPane(p string, itemsMemo *ui.Memo[[]model.Item], selSig *ui.Signal[string]) {
	isSaved := p == pageSaved

	ui.Watch(selSig.Get, func(id, prev string) {
		if id != prev {
			a.checkSelectedResult()
		}
	})

	rowHoverActions := s.Of(
		s.Opacity(0),
		s.GroupHover(s.Opacity(1)),
		s.GroupFocusWithin(s.Opacity(1)),
		ui.Animate(quickColorTr),
	)

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		ui.List(itemsMemo, func(it model.Item) string { return it.ID }, func(it model.Item, r ui.ListRow) {
			item := it
			r.Element().Group()

			ui.Box().Style(
				s.Width(s.Fill),
				s.Padding(12, 16, 12, 18),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(subtleBorder),
				s.Background(s.Palette.Background),
				s.Hover(s.Background(elevatedBg)),
				s.When(r.Selected,
					s.Background(s.Palette.Selection),
					s.Hover(s.Background(s.Palette.Selection)),
				),
				ui.Animate(quickColorTr),
			).Children(func() {
				// Crisp accent selection rail on left edge
				ui.Show(r.Selected, func() {
					ui.Box().Style(
						s.Position(s.Absolute), s.Left(0), s.Top(6), s.Bottom(6),
						s.Width(3), s.Radius(2), s.Background(s.Palette.Accent),
					)
				})

				ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
					// Top row: drive badge + check state + saved indicator + quick hover actions
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
						drivePill(item.Drive, a.t(catalog.DriveName(item.Drive)))

						if !isSaved {
							ui.Show(func() bool {
								if a.resultMode.Get() != resultAll {
									return false
								}
								_, ok := a.cachedLinkCheck(item, true)
								return ok
							}, func() {
								ui.Dynamic(func() {
									ck, ok := a.cachedLinkCheck(item, true)
									if !ok {
										return
									}
									fg, bg := mutedInk, elevatedBg
									switch ck.State {
									case "ok":
										fg, bg = s.Palette.Success, successBg
									case "bad":
										fg, bg = s.Palette.Danger, dangerBg
									case "locked":
										fg, bg = s.Palette.Warning, warningBg
									}
									statusPill(a.t(stateTitle(ck.State)), fg, bg)
								})
							})
						}

						if item.Password != "" {
							ui.Row().Style(
								s.Padding(2, 6), s.Radius(5), s.Background(codeBg),
								s.Gap(4), s.Align(s.Center), s.NoShrink(true),
							).Children(func() {
								ui.Icon(keyIcon).Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.Accent))
								ui.Text(item.Password).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent), s.SingleLine(true))
							})
						}

						ui.Show(func() bool { return a.watches.Get()[item.ID].Unread() }, func() {
							statusPill(a.t("Resource updated"), s.Palette.Success, successBg)
						})

						ui.Spacer()

						// Quick hover actions (Copy, Open, Bookmark)
						ui.Row().Style(rowHoverActions, s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
							ui.ButtonBase().Label(a.t("复制链接")).Tooltip(a.t("复制链接")).
								Style(rowActionBtnStyle).
								OnClick(func() { a.copyItem(item) }).
								Children(func() { ui.Icon(copyIcon).Style(s.Width(13), s.Height(13)) })

							ui.ButtonBase().Label(a.t("打开分享链接")).Tooltip(a.t("打开分享链接")).
								Style(rowActionBtnStyle).
								OnClick(func() { a.openItem(item) }).
								Children(func() { ui.Icon(externalIcon).Style(s.Width(13), s.Height(13)) })

							ui.ButtonBase().Label(func() string {
								if a.isSavedReactive(item.ID) {
									return a.translateFor(a.lang.Get(), "取消收藏")
								}
								return a.translateFor(a.lang.Get(), "加入收藏")
							}).Tooltip(func() string {
								if a.isSavedReactive(item.ID) {
									return a.translateFor(a.lang.Get(), "取消收藏")
								}
								return a.translateFor(a.lang.Get(), "加入收藏")
							}).Style(rowActionBtnStyle, s.When(func() bool { return a.isSavedReactive(item.ID) }, s.TextColor(s.Palette.Accent))).
								OnClick(func() { a.toggleSaved(item) }).
								Children(func() { ui.Icon(bookmarkIcon).Style(s.Width(13), s.Height(13)) })
						})

						ui.Show(func() bool { return a.isSavedReactive(item.ID) }, func() {
							ui.Icon(bookmarkIcon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent), s.NoShrink(true))
						})
					})

					// Title
					ui.Text(item.Title).Style(
						s.FontSize(14),
						s.FontWeight(s.Semibold),
						s.TextColor(s.Palette.Text),
						s.MaxLines(2),
					)

					// Metadata chips & source line
					ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
						if item.Quality != "" {
							if item.Quality == "4K" {
								statusPill("4K", s.Palette.Accent, s.Palette.Selection)
							} else {
								metaTag(item.Quality)
							}
						}
						if item.Year != "" {
							metaTag(item.Year)
						}
						if item.Subtitle != "" {
							metaTag(a.t(item.Subtitle))
						}
						if item.Size != "" {
							metaTag(item.Size)
						}
						if len(item.Sources) > 0 {
							ui.Text(func() string {
								src := a.sourceTitleFor(a.lang.Get(), item.Sources[0])
								if len(item.Sources) > 1 {
									src += fmt.Sprintf(" +%d", len(item.Sources)-1)
								}
								return src
							}).Style(s.FontSize(11.5), s.TextColor(faintInk), s.SingleLine(true))
						}
						if !item.PublishedAt.IsZero() {
							ui.Text(item.PublishedAt.Local().Format("2006/01/02")).
								Style(s.FontSize(11.5), s.TextColor(faintInk), s.Margin(0, 0, 0, s.AutoMargin), s.SingleLine(true))
						}
					})
				})
			})
		}).
			Select(selSig).
			SelectionColor(s.Transparent).
			SelectionTextColor(s.Palette.Text).
			RowLabel(func(it model.Item) string { return it.Title }).
			OnActivate(func(it model.Item) { a.openItem(it) }).
			Label(a.t("Search results")).
			Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	})
}

func (a *app) detailPane(p string, itemsMemo *ui.Memo[[]model.Item], selSig *ui.Signal[string]) {
	selectedItem := ui.NewMemoFunc(func() *model.Item {
		id := selSig.Get()
		if id == "" {
			return nil
		}
		for _, it := range itemsMemo.Get() {
			if it.ID == id {
				copyItem := it
				return &copyItem
			}
		}
		return nil
	}, nil)

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.MinWidth(0),
		s.MinHeight(0),
		s.Background(workspaceBg),
	).Children(func() {
		ui.DynamicOn(selSig.Get, func(id string) {
			if id == "" {
				a.emptyDetailPlaceholder()
				return
			}
			// Lookup latest snapshot reactively so late metadata/password enrichment updates in place.
			ui.Dynamic(func() {
				itemPtr := selectedItem.Get()
				if itemPtr == nil {
					a.emptyDetailPlaceholder()
					return
				}
				a.itemDetailContent(*itemPtr)
			})
		})
	})
}

func (a *app) emptyDetailPlaceholder() {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Grow(1),
		s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(24),
	).Children(func() {
		brandMark(44)
		ui.Text(a.t("选中一条结果，查看分享详情")).Style(s.FontSize(13), s.TextColor(mutedInk), s.TextAlign(s.Center))
		ui.Text(a.t("Double-click any row to open immediately")).Style(s.FontSize(11.5), s.TextColor(faintInk), s.TextAlign(s.Center))
	})
}

func (a *app) itemDetailContent(item model.Item) {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(18, 20, 24, 20), s.Gap(14)).Children(func() {
			// Header: drive badge + close button
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				drivePill(item.Drive, a.t(catalog.DriveName(item.Drive)))
				ui.Spacer()
				if !item.PublishedAt.IsZero() {
					ui.Text(item.PublishedAt.Local().Format("2006/01/02")).Style(s.FontSize(11.5), s.TextColor(faintInk))
				}
			})

			// Title
			ui.Text(item.Title).Style(s.FontSize(16), s.FontWeight(s.Bold))

			// Link check status card
			a.linkCheckCard(item)

			// Extraction code highlight box (if available)
			if item.Password != "" {
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(10, 12), s.Radius(10),
					s.Background(codeBg), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.28)),
					s.Align(s.Center), s.Gap(10),
				).Children(func() {
					ui.Icon(keyIcon).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Accent), s.NoShrink(true))
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
						ui.Text(a.t("Extraction code")).Style(s.FontSize(11), s.TextColor(mutedInk))
						ui.Text(item.Password).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
					})
					actionBtn(a.t("Copy code"), false).Style(s.Height(28), s.Padding(0, 10)).OnClick(func() {
						a.copyPassword(item.Password)
					})
				})
			}

			// Primary Actions
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.ButtonBase().Label(a.t("打开分享链接")).Style(primaryBtnStyle, s.Width(s.Fill), s.Height(38)).
					OnClick(func() { a.openItem(item) }).
					Children(func() {
						ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
							ui.Icon(externalIcon).Style(s.Width(15), s.Height(15))
							ui.Text(a.t("打开分享链接")).Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.SingleLine(true))
						})
					})

				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.ButtonBase().Label(a.t("复制链接")).Style(secondaryBtnStyle, s.Grow(1), s.Height(34)).
						OnClick(func() { a.copyItem(item) }).
						Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								ui.Icon(copyIcon).Style(s.Width(14), s.Height(14))
								ui.Text(a.t("复制链接")).Style(s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true))
							})
						})

					ui.ButtonBase().Label(func() string {
						if a.isSavedReactive(item.ID) {
							return a.translateFor(a.lang.Get(), "取消收藏")
						}
						return a.translateFor(a.lang.Get(), "加入收藏")
					}).Style(
						secondaryBtnStyle, s.Grow(1), s.Height(34),
						s.When(func() bool { return a.isSavedReactive(item.ID) },
							s.Background(s.Palette.Selection),
							s.BorderColor(s.Palette.Accent.Alpha(0.35)),
							s.TextColor(s.Palette.Accent),
						),
					).OnClick(func() { a.toggleSaved(item) }).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Icon(bookmarkIcon).Style(s.Width(14), s.Height(14))
							ui.Text(func() string {
								if a.isSavedReactive(item.ID) {
									return a.translateFor(a.lang.Get(), "取消收藏")
								}
								return a.translateFor(a.lang.Get(), "加入收藏")
							}).Style(s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true))
						})
					})
				})
			})

			// Metadata grid card
			hasMeta := item.Quality != "" || item.Year != "" || item.Subtitle != "" || item.Size != ""
			if hasMeta {
				ui.Column().Style(softCardStyle, s.Width(s.Fill), s.Padding(12, 14), s.Gap(8)).Children(func() {
					for _, entry := range []struct{ label, value string }{
						{"画质", item.Quality},
						{"年份", item.Year},
						{"字幕", item.Subtitle},
						{"体积", item.Size},
					} {
						if entry.value == "" {
							continue
						}
						lbl, val := entry.label, entry.value
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
							ui.Text(a.t(lbl)).Style(s.FontSize(12.5), s.TextColor(mutedInk))
							ui.Spacer()
							ui.Text(a.t(val)).Style(s.FontSize(12.5), s.FontWeight(s.Medium))
						})
					}
				})
			}

			// Description
			if item.Description != "" && item.Description != item.Title {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					ui.Text(a.t("Description")).Style(labelTextStyle)
					ui.Text(item.Description).Style(s.FontSize(12.5), s.TextColor(mutedInk))
				})
			}

			// Sources
			if len(item.Sources) > 0 {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(a.t("分享来源")).Style(labelTextStyle)
					ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
						for _, src := range item.Sources {
							src := src
							ui.Box().Style(
								s.Padding(3, 8), s.Radius(6),
								s.Background(elevatedBg), s.BorderWidth(1), s.BorderColor(subtleBorder),
							).Children(func() {
								ui.Text(func() string {
									return a.sourceTitleFor(a.lang.Get(), src)
								}).Style(s.FontSize(11.5), s.TextColor(mutedInk), s.SingleLine(true))
							})
						}
					})
				})
			}

			// Update watch card for bookmarked items
			ui.Show(func() bool { return a.isSavedReactive(item.ID) }, func() {
				a.bookmarkWatchCard(item)
			})
		})
	})
}
