package app

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/cuikaipeng/panreel/internal/model"
	"github.com/cuikaipeng/panreel/internal/watch"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var watchIntervals = []struct {
	minutes int
	key     string
	label   string
}{
	{30, "30", "Every 30 minutes"},
	{60, "60", "Every hour"},
	{180, "180", "Every 3 hours"},
	{360, "360", "Every 6 hours"},
	{720, "720", "Every 12 hours"},
	{1440, "1440", "Every day"},
}

var watchIntervalKeys = []string{"30", "60", "180", "360", "720", "1440"}

func watchIntervalLabel(key string) string {
	for _, it := range watchIntervals {
		if it.key == key {
			return it.label
		}
	}
	return "Every hour"
}

func (a *app) reloadWatches() bool {
	if a.store == nil {
		return false
	}
	watches, err := a.store.WatchSummaries()
	if err != nil {
		a.notice("Could not read update watches.")
		return false
	}
	a.watches.Set(watches)
	return true
}

func (a *app) startBookmarkWatches() {
	a.watcher = watch.NewRunner(a.store, func(event watch.Event) {
		a.post(func() { a.receiveWatchEvent(event) })
	})
	a.watchWork.Add(1)
	go func() { defer a.watchWork.Done(); a.watcher.Run(a.ctx) }()
}

func (a *app) receiveWatchEvent(event watch.Event) {
	if event.Checking {
		a.watchChecking.Set(event.Item.ID)
		return
	}
	if a.watchChecking.Peek() == event.Item.ID {
		a.watchChecking.Set("")
	}
	if event.Err != nil {
		a.notice("Could not save the update check. Will retry.")
		return
	}
	if !a.reloadWatches() {
		return
	}
	w, ok := a.watches.Peek()[event.Item.ID]
	if event.Updated && ok && w.Enabled && w.Generation == event.Watch.Generation && w.Unread() {
		a.notifyBookmarkUpdate(event.Item, w)
	}
}

func (a *app) configureWatch(item model.Item, on bool, minutes int) {
	if a.store == nil || a.closed || !a.isSaved(item.ID) || !watch.Supported(item.Drive) {
		return
	}
	if err := a.store.ConfigureWatch(item.ID, on, minutes, time.Now()); err != nil {
		a.notice("Could not save update reminders.")
		return
	}
	a.reloadWatches()
	if a.watcher != nil {
		a.watcher.Changed(item.ID)
	}
}

func (a *app) readWatch(id string) {
	if a.store == nil {
		return
	}
	if err := a.store.ReadWatch(id, time.Now()); err != nil {
		a.notice("Could not save update reminders.")
		return
	}
	a.reloadWatches()
}

func (a *app) markAllWatchesRead() {
	if a.store == nil {
		return
	}
	now := time.Now()
	for id, w := range a.watches.Peek() {
		if w.Unread() {
			_ = a.store.ReadWatch(id, now)
		}
	}
	a.reloadWatches()
	a.notice("已全部标为已读")
}

func (a *app) notifyBookmarkUpdate(item model.Item, w model.BookmarkWatch) {
	title := a.tr("Resource updated")
	body := a.tr("%s: %d new, %d changed files", item.Title, w.Result.Added, w.Result.Changed)
	runes := []rune(body)
	if len(runes) > 200 {
		body = string(runes[:197]) + "…"
	}
	notify := a.watchNotify
	if notify == nil {
		notify = func(ctx context.Context, id, title, body string) error {
			if !mygo.NotificationsSupported() {
				return errors.New("notifications unavailable")
			}
			return mygo.NewNotification(mygo.NotificationOptions{ID: id, Group: "bookmark-updates", Title: title, Body: body}).ShowContext(ctx)
		}
	}
	a.watchWork.Add(1)
	go func() {
		defer a.watchWork.Done()
		err := notify(a.ctx, "bookmark:"+item.ID, title, body)
		a.post(func() {
			if err != nil {
				a.watchNotifyErr.Set("System notifications are unavailable. Updates remain in Favorites.")
			} else {
				a.watchNotifyErr.Set("")
			}
		})
	}()
}

func (a *app) openWatchNotification(id string) {
	if !a.isSaved(id) {
		return
	}
	a.navigate(pageSaved)
	items := a.filteredItemsFor(pageSaved, false)
	if !slices.ContainsFunc(items, func(i model.Item) bool { return i.ID == id }) {
		a.savedQuery.Set("")
		a.savedOnlyUnread.Set(false)
		a.savedFilters.Set(defaultResultFilters())
	}
	a.selectedSaved.Set(id)
	a.checkSelectedResult()
	if a.window != nil {
		a.window.Show()
		a.window.Focus()
	}
}

func (a *app) bookmarkWatchCard(item model.Item) {
	if !watch.Supported(item.Drive) {
		ui.Row().Style(softCardStyle, s.Width(s.Fill), s.Padding(12), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Icon(bellIcon).Style(s.Width(15), s.Height(15), s.TextColor(faintInk), s.NoShrink(true))
			ui.Text(a.t("Update reminders are unavailable for this link type.")).Style(s.FontSize(12), s.TextColor(mutedInk), s.Grow(1), s.MinWidth(0))
		})
		return
	}

	curWatch := func() model.BookmarkWatch {
		if w, ok := a.watches.Get()[item.ID]; ok {
			return w
		}
		return model.BookmarkWatch{ItemID: item.ID, IntervalMinutes: 60}
	}

	initial := a.watches.Peek()[item.ID]
	if initial.IntervalMinutes == 0 {
		initial.IntervalMinutes = 60
	}
	enabledSig := ui.NewSignal(initial.Enabled)
	intervalSig := ui.NewSignal(strconv.Itoa(initial.IntervalMinutes))

	ui.WatchFunc(curWatch, func(w, _ model.BookmarkWatch) {
		enabledSig.Set(w.Enabled)
		if w.IntervalMinutes > 0 {
			intervalSig.Set(strconv.Itoa(w.IntervalMinutes))
		}
	}, nil)

	ui.Column().Style(softCardStyle, s.Width(s.Fill), s.Padding(14), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(bellIcon).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Accent), s.NoShrink(true))
			ui.Text(a.t("Update reminders")).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.Grow(1), s.MinWidth(0))
			ui.Switch(enabledSig, "").Label(a.t("Update reminders")).OnChange(func() {
				mins, _ := strconv.Atoi(intervalSig.Peek())
				if mins <= 0 {
					mins = 60
				}
				a.configureWatch(item, enabledSig.Peek(), mins)
			})
		})

		ui.Show(enabledSig, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
				ui.SelectNamed(intervalSig, watchIntervalKeys, func(v string) string {
					return a.translateFor(a.lang.Get(), watchIntervalLabel(v))
				}).Label(a.t("Update check frequency")).Style(selectControlStyle, s.Width(s.Fill)).OnChange(func() {
					mins, _ := strconv.Atoi(intervalSig.Peek())
					if mins > 0 {
						a.configureWatch(item, true, mins)
					}
				})

				ui.Text(func() string {
					loc := a.lang.Get()
					w := curWatch()
					switch {
					case a.watchChecking.Get() == item.ID:
						return a.translateFor(loc, "Checking share contents…")
					case w.Result.Issue != "":
						return a.translateFor(loc, watchIssueText(w.Result.Issue))
					case !w.Result.Initialized:
						return a.translateFor(loc, "Waiting for first check")
					case w.Unread():
						return a.translateFor(loc, "Resource updated")
					default:
						return a.translateFor(loc, "No unread updates")
					}
				}).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.Dynamic(func() s.Attr {
					w := curWatch()
					if w.Unread() {
						return s.TextColor(s.Palette.Success)
					}
					if w.Result.Issue != "" {
						return s.TextColor(s.Palette.Warning)
					}
					return s.TextColor(s.Palette.Text)
				}))

				ui.Show(func() bool { return !curWatch().Result.CheckedAt.IsZero() }, func() {
					ui.Text(func() string {
						at := curWatch().Result.CheckedAt
						if at.IsZero() {
							return ""
						}
						return a.translateFor(a.lang.Get(), "Last checked: %s", at.Local().Format("01/02 15:04"))
					}).Style(s.FontSize(11.5), s.TextColor(mutedInk))
				})

				ui.Show(func() bool { return curWatch().Unread() }, func() {
					ui.Column().Style(
						s.Width(s.Fill), s.Padding(10), s.Radius(8), s.Gap(4),
						s.Background(successBg), s.BorderWidth(1), s.BorderColor(s.Palette.Success.Alpha(0.25)),
					).Children(func() {
						ui.Text(func() string {
							r := curWatch().Result
							return a.translateFor(a.lang.Get(), "%d new · %d changed files", r.Added, r.Changed)
						}).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Success))
						ui.Dynamic(func() {
							names := curWatch().Result.Names
							limit := min(3, len(names))
							for i := 0; i < limit; i++ {
								ui.Text(names[i]).Style(s.FontSize(11.5), s.TextColor(mutedInk), s.SingleLine(true))
							}
						})
					})
					actionBtn(a.t("Mark as read"), true).Style(s.Width(s.Fill), s.Height(32)).OnClick(func() { a.readWatch(item.ID) })
				})

				actionBtn(a.t("Check contents now"), false).
					Disabled(func() bool {
						w := curWatch()
						return a.watchChecking.Get() == item.ID || (!w.Result.CheckedAt.IsZero() && time.Since(w.Result.CheckedAt) < time.Minute)
					}).
					Style(s.Width(s.Fill), s.Height(32)).
					OnClick(func() {
						mins, _ := strconv.Atoi(intervalSig.Peek())
						if mins <= 0 {
							mins = 60
						}
						a.configureWatch(item, true, mins)
					})

				ui.Show(func() bool { return a.watchNotifyErr.Get() != "" }, func() {
					ui.Text(func() string { return a.translateFor(a.lang.Get(), a.watchNotifyErr.Get()) }).Style(s.FontSize(11.5), s.TextColor(mutedInk))
				})
			})
		})
	})
}

func watchIssueText(issue string) string {
	switch watch.Issue(issue) {
	case watch.Password:
		return "An extraction code is missing or incorrect."
	case watch.Verification:
		return "The drive requires login or verification; contents could not be checked."
	case watch.Unavailable:
		return "The share is unavailable. Keeping the previous record."
	case watch.Incomplete:
		return "The directory could not be fully read. Will retry later."
	case watch.Protocol:
		return "The drive did not return a readable directory. Will retry later."
	case watch.Unsupported:
		return "Update reminders are unavailable for this link type."
	default:
		return "The check failed. Will retry later."
	}
}
