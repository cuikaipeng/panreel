package app

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/cuikaipeng/panreel/internal/model"
	"github.com/cuikaipeng/panreel/internal/search"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const maxCachedChecks = 2048

func linkCheckKey(item model.Item) string {
	return search.CheckKey(item)
}

func (a *app) cancelLinkCheck() {
	a.checkSequence++
	if a.checkCancel != nil {
		a.checkCancel()
		a.checkCancel = nil
	}
	a.checkActive.Set("")
}

func (a *app) checkSelectedResult() {
	p := a.page.Peek()
	if p == pageSearch || p == pageSaved {
		id := a.activeSelectionSig().Peek()
		if id != "" {
			for _, item := range a.filteredItemsFor(p, false) {
				if item.ID == id {
					a.checkItem(item, false)
					return
				}
			}
		}
	}
	a.cancelLinkCheck()
}

func (a *app) cachedLinkCheck(item model.Item, reactive bool) (model.Check, bool) {
	key := linkCheckKey(item)
	var rc, mc map[string]model.Check
	if reactive {
		rc = a.resultChecks.Get()
		mc = a.checks.Get()
	} else {
		rc = a.resultChecks.Peek()
		mc = a.checks.Peek()
	}
	result, found := rc[key]
	if other, ok := mc[key]; ok && (!found || other.At.After(result.At)) {
		return other, true
	}
	return result, found
}

func (a *app) searchCheckPending(item model.Item, reactive bool) bool {
	if !search.CanCheck(item.Drive) {
		return false
	}
	var loading bool
	var rc map[string]model.Check
	var all []model.Item
	if reactive {
		loading = a.loading.Get()
		rc = a.resultChecks.Get()
		all = a.allItems.Get()
	} else {
		loading = a.loading.Peek()
		rc = a.resultChecks.Peek()
		all = a.allItems.Peek()
	}
	if !loading {
		return false
	}
	key := linkCheckKey(item)
	if _, ok := rc[key]; ok {
		return false
	}
	return slices.ContainsFunc(all, func(v model.Item) bool {
		return v.ID == item.ID && linkCheckKey(v) == key
	})
}

func (a *app) checkItem(item model.Item, force bool) {
	key := linkCheckKey(item)
	if a.checkActive.Peek() == key {
		return
	}
	a.cancelLinkCheck()
	if !search.CanCheck(item.Drive) || !a.online.Peek() || a.starting.Peek() || a.engineUpdating.Peek() {
		return
	}
	if !force && a.searchCheckPending(item, false) {
		return
	}
	if cached, ok := a.cachedLinkCheck(item, false); ok && !force && search.FreshCheck(cached) {
		return
	}
	checkFn := a.checkLink
	if checkFn == nil {
		if a.engine == nil || a.engine.Client() == nil {
			return
		}
		checkFn = a.engine.Client().Check
	}
	ctx, cancel := context.WithTimeout(a.ctx, 8*time.Second)
	a.checkCancel = cancel
	a.checkActive.Set(key)
	sequence := a.checkSequence
	go func() {
		defer cancel()
		result, err := checkFn(ctx, item)
		a.post(func() {
			if sequence != a.checkSequence {
				return
			}
			a.checkCancel = nil
			a.checkActive.Set("")
			if errors.Is(err, context.Canceled) {
				return
			}
			if err != nil {
				result = model.Check{State: "uncertain", Summary: "Link check failed. Try again later."}
				if errors.Is(err, context.DeadlineExceeded) {
					result.Summary = "Link check timed out. Try again later."
				}
			}
			result.At = time.Now()
			nextChecks := maps.Clone(a.checks.Peek())
			if nextChecks == nil {
				nextChecks = map[string]model.Check{}
			}
			if len(nextChecks) >= maxCachedChecks {
				var oldest string
				for k, v := range nextChecks {
					if oldest == "" || v.At.Before(nextChecks[oldest].At) {
						oldest = k
					}
				}
				delete(nextChecks, oldest)
			}
			nextChecks[key] = result
			a.checks.Set(nextChecks)

			rc := a.resultChecks.Peek()
			if _, ok := rc[key]; ok {
				nextRC := maps.Clone(rc)
				nextRC[key] = result
				a.resultChecks.Set(nextRC)
				if result.State != "ok" {
					a.validItems.Set(slices.DeleteFunc(slices.Clone(a.validItems.Peek()), func(v model.Item) bool {
						return linkCheckKey(v) == key
					}))
				} else {
					a.validItems.Set(search.MergeItems(a.validItems.Peek(), []model.Item{item}))
				}
				a.reconcileSelection()
			}
		})
	}()
}

func (a *app) linkCheckCard(item model.Item) {
	key := linkCheckKey(item)
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(10, 12),
		s.Radius(10),
		s.Gap(10),
		s.Align(s.Center),
		s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			if !search.CanCheck(item.Drive) {
				return s.Of(s.Background(elevatedBg), s.BorderColor(subtleBorder))
			}
			if a.checkActive.Get() == key || a.searchCheckPending(item, true) {
				return s.Of(s.Background(elevatedBg), s.BorderColor(subtleBorder))
			}
			if ck, ok := a.cachedLinkCheck(item, true); ok {
				switch ck.State {
				case "ok":
					return s.Of(s.Background(successBg), s.BorderColor(s.Palette.Success.Alpha(0.28)))
				case "bad":
					return s.Of(s.Background(dangerBg), s.BorderColor(s.Palette.Danger.Alpha(0.28)))
				case "locked":
					return s.Of(s.Background(warningBg), s.BorderColor(s.Palette.Warning.Alpha(0.28)))
				}
			}
			return s.Of(s.Background(elevatedBg), s.BorderColor(subtleBorder))
		}),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Show(func() bool {
				return search.CanCheck(item.Drive) && (a.checkActive.Get() == key || a.searchCheckPending(item, true))
			}, func() {
				ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
					ui.Spinner().Style(s.Width(14), s.Height(14))
					ui.Text(a.t("正在检测…")).Role(ui.RoleStatus).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(mutedInk))
				})
			}, func() {
				ui.Text(func() string {
					loc := a.lang.Get()
					if !search.CanCheck(item.Drive) {
						return a.translateFor(loc, "不支持自动检测")
					}
					if ck, ok := a.cachedLinkCheck(item, true); ok {
						return a.translateFor(loc, stateTitle(ck.State))
					}
					if !a.online.Get() {
						return a.translateFor(loc, "Waiting for the engine to check this link")
					}
					return a.translateFor(loc, "尚未检测")
				}).Role(ui.RoleStatus).Style(
					s.FontSize(12.5),
					s.FontWeight(s.Semibold),
					s.Dynamic(func() s.Attr {
						if ck, ok := a.cachedLinkCheck(item, true); ok {
							switch ck.State {
							case "ok":
								return s.TextColor(s.Palette.Success)
							case "bad":
								return s.TextColor(s.Palette.Danger)
							case "locked":
								return s.TextColor(s.Palette.Warning)
							}
						}
						return s.TextColor(mutedInk)
					}),
				)
				ui.Show(func() bool {
					ck, ok := a.cachedLinkCheck(item, true)
					return ok && ck.Summary != ""
				}, func() {
					ui.Text(func() string {
						ck, _ := a.cachedLinkCheck(item, true)
						return a.translateFor(a.lang.Get(), ck.Summary)
					}).Style(s.FontSize(11.5), s.TextColor(mutedInk))
				})
			})
		})
		if search.CanCheck(item.Drive) {
			ui.ButtonBase().Label(a.t("Recheck link")).Tooltip(a.t("Recheck link")).
				Disabled(func() bool {
					return !a.online.Get() || a.starting.Get() || a.engineUpdating.Get() || a.checkActive.Get() == key
				}).
				Style(iconBtnStyle).
				OnClick(func() { a.checkItem(item, true) }).
				Children(func() { ui.Icon(refreshIcon).Style(s.Width(14), s.Height(14)) })
		}
	})
}
