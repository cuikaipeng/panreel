package app

import (
	"testing"

	"github.com/cuikaipeng/panreel/internal/model"
	"github.com/egoist/mygo/ui"
)

func TestPageSwitchPreservesIndependentResultFilters(t *testing.T) {
	for _, lang := range []string{"zh-Hans", "en"} {
		t.Run(lang, func(t *testing.T) {
			a := newApp()
			a.prefs.Language = lang
			a.syncPrefsSignals()
			a.settings.Channels = []string{"example_channel"}
			a.restoreDraft()
			a.searched.Set("sample")
			items := []model.Item{
				{ID: "ali", Drive: "aliyun", Title: "Ali result", Quality: "4K", Year: "2026", Subtitle: "中文字幕"},
				{ID: "quark", Drive: "quark", Title: "Quark result", Quality: "1080P", Year: "2025", Subtitle: "中英字幕"},
			}
			a.validItems.Set(items)
			a.saved.Set(items)
			tt := ui.NewTester(a.view, 1080, 700)
			t.Cleanup(tt.Close)
			click := func(label string) {
				t.Helper()
				if err := tt.Click(a.tr(label)); err != nil {
					t.Fatalf("click %q: %v", label, err)
				}
			}
			choose := func(before, after string) {
				t.Helper()
				click(before)
				option, ok := tt.AccessByRole(ui.RoleListItem, a.tr(after))
				if !ok || option.Offscreen {
					t.Fatalf("filter option missing: %q (%+v)", after, option)
				}
				tt.ClickAt(ui.Point{X: option.Bounds.X + option.Bounds.W/2, Y: option.Bounds.Y + option.Bounds.H/2})
			}
			assertResult := func(p, id string) {
				t.Helper()
				if got := a.filteredItemsFor(p, false); len(got) != 1 || got[0].ID != id {
					t.Fatalf("%s page has wrong filtered results: %+v", p, got)
				}
			}

			choose("全部网盘", "阿里云盘")
			choose("全部画质", "4K")
			choose("全部年份", "2026")
			choose("全部字幕", "含中文字幕")
			choose("默认排序", "最新分享")
			searchFilters := a.searchFilters.Peek()
			assertResult(pageSearch, "ali")

			click("收藏夹")
			if a.savedFilters.Peek() != defaultResultFilters() || len(a.filteredItemsFor(pageSaved, false)) != 2 {
				t.Fatal("search filters leaked into favorites")
			}
			choose("全部网盘", "夸克网盘")
			choose("全部画质", "1080P")
			choose("全部年份", "2025")
			choose("全部字幕", "中英字幕")
			savedFilters := a.savedFilters.Peek()
			assertResult(pageSaved, "quark")

			click("探索")
			if a.searchFilters.Peek() != searchFilters {
				t.Fatal("returning from favorites reset search filters")
			}
			assertResult(pageSearch, "ali")

			for _, page := range []string{"搜索历史", "搜索来源"} {
				click(page)
				click("探索")
				if a.searchFilters.Peek() != searchFilters {
					t.Fatal("navigation reset search filters", page)
				}
				assertResult(pageSearch, "ali")
			}

			click("收藏夹")
			if a.savedFilters.Peek() != savedFilters {
				t.Fatal("favorites did not retain its own filters")
			}
			assertResult(pageSaved, "quark")
			choose("2025", "2026")
			click("清除筛选")
			if a.savedFilters.Peek() != defaultResultFilters() || a.searchFilters.Peek() != searchFilters {
				t.Fatal("clearing favorites filters changed search filters")
			}

			choose("全部网盘", "夸克网盘")
			_, _ = a.beginSearch("another query")
			defer a.stopSearch()
			if a.page.Peek() != pageSearch || a.searchFilters.Peek() != searchFilters || a.savedFilters.Peek().drive != "quark" {
				t.Fatal("starting a search used or overwrote favorites filters")
			}
			assertCleanReactive(t, tt)
		})
	}
}
