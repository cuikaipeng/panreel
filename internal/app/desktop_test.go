package app

import (
	"context"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cuikaipeng/panreel/internal/model"
	"github.com/cuikaipeng/panreel/internal/search"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestMinimumWindowLayoutsAndShortcuts(t *testing.T) {
	for _, lang := range []string{"zh-Hans", "en"} {
		for _, theme := range []string{"light", "dark"} {
			t.Run(lang+"/"+theme, func(t *testing.T) {
				a := newApp()
				a.prefs.Language = lang
				a.prefs.Theme = theme
				a.syncPrefsSignals()
				a.online.Set(true)
				a.settings.Channels = []string{"example_channel"}
				a.restoreDraft()
				a.searched.Set("sample")
				a.query.Set("sample")
				a.validItems.Set([]model.Item{{
					ID: "one", Title: "Sample result", Drive: "quark",
					URL: "https://pan.quark.cn/s/example", Password: "abcd",
					Quality: "4K", Year: "2026", Sources: []string{"plugin:test"},
				}})
				tt := ui.NewTesterWith(a.view, 960, 640, ui.TesterOptions{Dark: theme == "dark"})
				t.Cleanup(tt.Close)
				visible := func(name string) {
					t.Helper()
					info, ok := tt.AccessNamed(name)
					if !ok || info.Offscreen || info.Bounds.X < 0 || info.Bounds.X+info.Bounds.W > 961 || info.Bounds.Y+info.Bounds.H > 641 {
						t.Fatalf("%q missing or clipped: %+v", name, info)
					}
				}
				for _, key := range []string{"搜索来源范围", "网盘筛选", "结果排序", "Sample result"} {
					visible(a.tr(key))
				}
				if err := tt.Click("Sample result"); err != nil {
					t.Fatal(err)
				}
				visible(a.tr("打开分享链接"))
				visible(a.tr("加入收藏"))

				// Verify keyboard shortcuts navigate cleanly.
				tt.Key(ui.Cmd, ui.Key4)
				if a.page.Peek() != pageSources {
					t.Fatal("Cmd+4 did not navigate to sources")
				}
				for _, key := range []string{"添加 Telegram 频道", "添加频道", "全选频道"} {
					visible(a.tr(key))
				}
				tt.Key(ui.Cmd, ui.KeyComma)
				if a.page.Peek() != pageSettings {
					t.Fatal("Cmd+, did not open preferences")
				}
				for tab := range preferenceTabs {
					a.prefsTab.Set(tab)
					tt.Frame()
					if tab == preferencesEngine {
						if err := tt.Click(a.tr(model.ProxySystem)); err != nil {
							t.Fatal(err)
						}
						if err := tt.Click(a.tr(model.ProxyManual)); err != nil {
							t.Fatal(err)
						}
						info, ok := tt.AccessByRole(ui.RoleTextField, a.tr("代理地址"))
						if !ok || !info.Password || info.Offscreen {
							t.Fatal("proxy field not protected or accessible")
						}
					}
				}
				tt.Key(ui.Cmd, ui.KeyK)
				if a.page.Peek() != pageSearch {
					t.Fatal("Cmd+K did not focus search page")
				}
				assertCleanReactive(t, tt)
			})
		}
	}
}

func TestLocaleSwitchKeepsSelectionsAndMessages(t *testing.T) {
	a := newApp()
	sf := a.searchFilters.Peek()
	sf.drive = "115"
	a.searchFilters.Set(sf)
	a.sourceMode.Set(sourceTG)
	a.prefs.Language = "zh-Hans"
	a.syncLocaleSignal()
	a.noticef("Added %d channels", 42)
	if a.toast.Peek().msg.text(a) != "已添加 42 个频道" {
		t.Fatal("status not translated to Chinese")
	}
	a.prefs.Language = "en"
	a.syncLocaleSignal()
	if a.toast.Peek().msg.text(a) != "Added 42 channels" {
		t.Fatal("status not translated from stored arguments")
	}
	if a.searchFilters.Peek().drive != "115" || a.sourceMode.Peek() != sourceTG {
		t.Fatal("locale changed filter values")
	}
	for key := range dictionaries["en"] {
		if dictionaries["zh-Hans"][key] == "" {
			t.Fatalf("missing Chinese translation %q", key)
		}
	}
	for key := range dictionaries["zh-Hans"] {
		if dictionaries["en"][key] == "" {
			t.Fatalf("missing English translation %q", key)
		}
	}
}

func TestUpdateCheckDownloadFailureAndShutdown(t *testing.T) {
	oldFind := findAppUpdate
	defer func() { findAppUpdate = oldFind }()
	queue := make(chan func(), 10)
	a := newApp()
	a.dispatch = func(fn func()) { queue <- fn }
	drain := func() {
		t.Helper()
		select {
		case fn := <-queue:
			fn()
		case <-time.After(3 * time.Second):
			t.Fatal("missing update callback")
		}
	}
	findAppUpdate = func(context.Context) (*appUpdate, error) {
		return &appUpdate{version: "0.4.0", prepare: func(context.Context, func(int64, int64)) error { return errors.New("signature mismatch") }}, nil
	}
	a.checkUpdates()
	drain()
	if a.availableUpdate.Peek() == nil || a.updateChecking.Peek() {
		t.Fatal("update not offered")
	}
	a.downloadUpdate()
	drain()
	if a.updateReady.Peek() || a.updateDownloading.Peek() || a.updateErr.Peek() == "" {
		t.Fatal("failed verification became installable")
	}
	a.availableUpdate.Peek().prepare = func(context.Context, func(int64, int64)) error { return nil }
	a.downloadUpdate()
	drain()
	if !a.updateReady.Peek() {
		t.Fatal("successful preparation not ready")
	}
	a.updateReady.Set(false)
	findAppUpdate = func(context.Context) (*appUpdate, error) {
		return nil, fmt.Errorf("network: %w", context.DeadlineExceeded)
	}
	a.checkUpdates()
	drain()
	if a.updateStatus.Peek().key != "The update server could not be reached. Check your network and try again." {
		t.Fatal("timeout has no actionable message")
	}
	a.updateReady.Set(false)
	a.checkUpdates()
	a.closed = true
	drain()
	if !a.updateChecking.Peek() {
		t.Fatal("late callback mutated closed UI")
	}
}

// Optional visual artifacts render real native views for design inspection.
func TestRenderDesktopArtifacts(t *testing.T) {
	dest := os.Getenv("PANREEL_UI_ARTIFACTS")
	if dest == "" {
		t.Skip("set PANREEL_UI_ARTIFACTS to save native UI renders")
	}
	if err := os.MkdirAll(dest, 0755); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 30, 10, 30, 0, 0, time.UTC)
	sampleItems := []model.Item{
		{
			ID: "1", Drive: "quark", Title: "沙丘2 Dune: Part Two (2024) 4K Remux 杜比视界 中英特效字幕",
			Description: "2160p UHD BluRay Remux HEVC TrueHD 7.1 Atmos，内封简繁中英双语字幕。",
			URL:         "https://pan.quark.cn/s/dune2demo", Password: "8848",
			Quality: "4K", Year: "2024", Subtitle: "中英字幕", Size: "68.4 GB",
			Sources: []string{"tg:pan_4k_hub", "plugin:pansearch"}, PublishedAt: now,
		},
		{
			ID: "2", Drive: "aliyun", Title: "星际穿越 Interstellar (2014) IMAX 4K HDR 60fps 收藏版",
			URL: "https://www.alipan.com/s/interstellardemo", Password: "k9x2",
			Quality: "4K", Year: "2014", Subtitle: "中文字幕", Size: "32.1 GB",
			Sources: []string{"plugin:aliso"}, PublishedAt: now.Add(-24 * time.Hour),
		},
		{
			ID: "3", Drive: "baidu", Title: "奥本海默 Oppenheimer (2023) 1080P 蓝光原盘 中英双字",
			URL: "https://pan.baidu.com/s/oppenheimer", Password: "op23",
			Quality: "1080P", Year: "2023", Subtitle: "中英字幕", Size: "18.6 GB",
			Sources: []string{"tg:bd_cinema"}, PublishedAt: now.Add(-48 * time.Hour),
		},
		{
			ID: "4", Drive: "115", Title: "银翼杀手2049 Blade Runner 2049 (2017) 4K UHD HDR10",
			URL:     "https://115.com/s/br2049",
			Quality: "4K", Year: "2017", Subtitle: "中英字幕", Size: "54.2 GB",
			Sources: []string{"plugin:libvio"}, PublishedAt: now.Add(-72 * time.Hour),
		},
		{
			ID: "5", Drive: "123", Title: "盗梦空间 Inception (2010) 4K 蓝光重制版 国英双音轨",
			URL:     "https://www.123pan.com/s/inception",
			Quality: "4K", Year: "2010", Subtitle: "中英字幕", Size: "24.8 GB",
			Sources: []string{"plugin:pansou"}, PublishedAt: now.Add(-96 * time.Hour),
		},
	}
	checks := map[string]model.Check{}
	for _, it := range sampleItems {
		checks[linkCheckKey(it)] = model.Check{State: "ok", Summary: "Share link is accessible", At: now}
	}

	save := func(name string, tt *ui.Tester) {
		t.Helper()
		tt.Advance(250 * time.Millisecond)
		f, err := os.Create(filepath.Join(dest, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			t.Fatal(err, closeErr)
		}
	}

	for _, lang := range []string{"zh-Hans", "en"} {
		for _, theme := range []string{"light", "dark"} {
			a := newApp()
			a.prefs.Language = lang
			a.prefs.Theme = theme
			a.syncPrefsSignals()
			a.online.Set(true)
			a.settings.Channels = []string{"pan_4k_hub", "bd_cinema", "quark_daily"}
			a.settings.CustomChannels = []string{"pan_4k_hub", "bd_cinema", "quark_daily"}
			a.restoreDraft()
			a.history.Set([]model.History{
				{Query: "沙丘2 4K", At: now},
				{Query: "星际穿越 IMAX", At: now.Add(-2 * time.Hour)},
				{Query: "奥本海默", At: now.Add(-6 * time.Hour)},
				{Query: "银翼杀手2049", At: now.Add(-24 * time.Hour)},
			})
			a.saved.Set(sampleItems[:2])

			tt := ui.NewTesterWith(a.view, 1200, 760, ui.TesterOptions{Dark: theme == "dark"})
			// 1. Hero home
			tt.SetTitleBar(ui.TitleBar{Height: 46, Left: 72, ControlsLeft: 18, Bottom: 30})
			save(fmt.Sprintf("hero-%s-%s", lang, theme), tt)

			// 2. Active search results with detail pane
			a.query.Set("沙丘2 4K")
			a.searched.Set("沙丘2 4K")
			a.validItems.Set(sampleItems)
			a.allItems.Set(sampleItems)
			a.resultChecks.Set(checks)
			a.verification.Set(search.VerificationProgress{Found: 12, Checked: 12, Valid: 5, Invalid: 4, Unconfirmed: 3})
			a.searchStatus.Set("Search complete")
			a.searchElapsed.Set(1400 * time.Millisecond)
			a.selectedSearch.Set("1")
			tt.Frame()
			save(fmt.Sprintf("results-%s-%s", lang, theme), tt)

			// 3. Sources (Channels & Drives)
			a.navigate(pageSources)
			a.sourceTab.Set(sourceTabChannels)
			tt.Frame()
			save(fmt.Sprintf("sources-channels-%s-%s", lang, theme), tt)

			a.sourceTab.Set(sourceTabDrives)
			tt.Frame()
			save(fmt.Sprintf("sources-drives-%s-%s", lang, theme), tt)

			// 4. Settings (General, Appearance & Engine)
			a.openPreferencesTab(preferencesGeneral)
			tt.Frame()
			save(fmt.Sprintf("settings-general-%s-%s", lang, theme), tt)

			a.openPreferencesTab(preferencesAppearance)
			tt.Frame()
			save(fmt.Sprintf("settings-appearance-%s-%s", lang, theme), tt)

			a.openPreferencesTab(preferencesEngine)
			tt.Frame()
			save(fmt.Sprintf("settings-engine-%s-%s", lang, theme), tt)

			tt.Close()
		}
	}
}

func TestWindowCloseAllowsAppQuitAndRelaunch(t *testing.T) {
	quits := 0
	userClose := &mygo.CloseEvent{Quitting: false}
	handleWindowClose(userClose, func() { quits++ })
	if !userClose.DefaultPrevented() || quits != 1 {
		t.Fatalf("user window close should route through App.Quit: prevented=%v quits=%d", userClose.DefaultPrevented(), quits)
	}

	appQuitClose := &mygo.CloseEvent{Quitting: true}
	handleWindowClose(appQuitClose, func() { quits++ })
	if appQuitClose.DefaultPrevented() || quits != 1 {
		t.Fatalf("quitting/relaunching window close must not prevent close or re-enter Quit: prevented=%v quits=%d", appQuitClose.DefaultPrevented(), quits)
	}
}
