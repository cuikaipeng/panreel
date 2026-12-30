package app

import (
	"context"
	"testing"
	"time"

	"github.com/cuikaipeng/panreel/internal/model"
	"github.com/cuikaipeng/panreel/internal/storage"
	"github.com/cuikaipeng/panreel/internal/watch"
	"github.com/egoist/mygo/ui"
)

func TestFavoriteUpdateControlsSaveAndRemainAccessible(t *testing.T) {
	for _, lang := range []string{"zh-Hans", "en"} {
		for _, theme := range []string{"light", "dark"} {
			t.Run(lang+"/"+theme, func(t *testing.T) {
				a := newApp()
				a.prefs.Language = lang
				a.prefs.Theme = theme
				a.syncPrefsSignals()
				store, err := storage.Open(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				defer store.Close()
				a.store = store
				item := model.Item{ID: "series", Title: "Example series", Drive: "aliyun", URL: "https://www.alipan.com/s/demo", Password: "1234"}
				a.toggleSaved(item)
				a.navigate(pageSaved)
				tt := ui.NewTesterWith(a.view, 1080, 720, ui.TesterOptions{Dark: theme == "dark"})
				t.Cleanup(tt.Close)
				click := func(key string) {
					t.Helper()
					if err := tt.Click(a.tr(key)); err != nil {
						t.Fatalf("click %q: %v", key, err)
					}
				}
				click("Example series")
				tt.Scroll(ui.Point{X: 900, Y: 520}, 0, 500)
				click("Update reminders")
				if !a.watches.Peek()[item.ID].Enabled || a.watches.Peek()[item.ID].IntervalMinutes != 60 {
					t.Fatal("toggle was not saved")
				}
				tt.Scroll(ui.Point{X: 900, Y: 520}, 0, 500)
				click("Every hour")
				option, ok := tt.AccessByRole(ui.RoleListItem, a.tr("Every 3 hours"))
				if !ok || option.Offscreen {
					t.Fatal("interval option not visible", option)
				}
				tt.ClickAt(ui.Point{X: option.Bounds.X + option.Bounds.W/2, Y: option.Bounds.Y + option.Bounds.H/2})
				if a.watches.Peek()[item.ID].IntervalMinutes != 180 {
					t.Fatal("frequency was not saved")
				}
				w := a.watches.Peek()[item.ID]
				result := model.WatchResult{
					Initialized: true,
					CheckedAt:   time.Now().Add(-time.Hour),
					NextCheck:   time.Now().Add(time.Hour),
					UpdatedAt:   time.Now().Add(-time.Minute),
					Added:       2,
					Names:       []string{"Season 1/Episode 09.mkv", "Season 1/Episode 10.mkv"},
				}
				if ok, err := store.SaveWatchResult(w, result); !ok || err != nil {
					t.Fatal(ok, err)
				}
				a.reloadWatches()
				tt.Frame()
				tt.Scroll(ui.Point{X: 900, Y: 520}, 0, 500)
				for _, key := range []string{"Check contents now", "Mark as read"} {
					info, ok := tt.AccessNamed(a.tr(key))
					if !ok || info.Offscreen || info.Bounds.X+info.Bounds.W > 1081 {
						t.Fatal("clipped update action", key, info)
					}
				}
				click("Mark as read")
				if a.watches.Peek()[item.ID].Unread() {
					t.Fatal("mark as read not persisted")
				}
				// Notification reveal must clear favorites filters without disturbing search filters.
				sf := a.searchFilters.Peek()
				sf.drive = "quark"
				a.searchFilters.Set(sf)
				bf := a.savedFilters.Peek()
				bf.drive = "baidu"
				a.savedFilters.Set(bf)
				a.savedQuery.Set("hidden")
				a.openWatchNotification(item.ID)
				if a.page.Peek() != pageSaved || a.selectedSaved.Peek() != item.ID || len(a.filteredItemsFor(pageSaved, false)) != 1 || a.searchFilters.Peek().drive != "quark" {
					t.Fatal("notification did not reveal the matching favorite")
				}
				a.toggleSaved(item)
				if _, exists := a.watches.Peek()[item.ID]; exists {
					t.Fatal("unfavoriting retained subscription")
				}
				assertCleanReactive(t, tt)
			})
		}
	}
}

func TestUpdateNotificationOnlyForCurrentEnabledFavorite(t *testing.T) {
	a := newApp()
	s, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a.store = s
	item := model.Item{ID: "series", Title: "Example series", Drive: "quark", URL: "https://pan.quark.cn/s/demo"}
	a.toggleSaved(item)
	a.configureWatch(item, true, 60)
	w := a.watches.Peek()[item.ID]
	w.Result = model.WatchResult{Initialized: true, UpdatedAt: time.Now(), Added: 1}
	if ok, err := s.SaveWatchResult(w, w.Result); !ok || err != nil {
		t.Fatal(ok, err)
	}
	sent := make(chan string, 3)
	a.watchNotify = func(_ context.Context, id, title, body string) error { sent <- id; return nil }
	a.dispatch = func(func()) {}
	a.receiveWatchEvent(watch.Event{Item: item, Watch: w, Updated: true})
	a.watchWork.Wait()
	select {
	case id := <-sent:
		if id != "bookmark:series" {
			t.Fatal(id)
		}
	default:
		t.Fatal("missing system notification")
	}
	a.configureWatch(item, false, 60)
	a.receiveWatchEvent(watch.Event{Item: item, Watch: w, Updated: true})
	a.watchWork.Wait()
	if len(sent) != 0 {
		t.Fatal("late update notified after disabling")
	}
	a.toggleSaved(item)
	a.receiveWatchEvent(watch.Event{Item: item, Watch: w, Updated: true})
	a.watchWork.Wait()
	if len(sent) != 0 {
		t.Fatal("late update notified after removal")
	}
}
