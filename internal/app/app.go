package app

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/cuikaipeng/panreel/internal/catalog"
	"github.com/cuikaipeng/panreel/internal/engine"
	"github.com/cuikaipeng/panreel/internal/engineupdate"
	"github.com/cuikaipeng/panreel/internal/model"
	"github.com/cuikaipeng/panreel/internal/search"
	"github.com/cuikaipeng/panreel/internal/storage"
	"github.com/cuikaipeng/panreel/internal/watch"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const appVersion = "0.3.2"

// Stable internal filter & mode identifiers (never translated values).
const (
	pageSearch   = "search"
	pageSaved    = "saved"
	pageHistory  = "history"
	pageSources  = "sources"
	pageSettings = "settings"

	filterAll   = ""
	yearUnknown = "unknown"

	subChinese   = "zh"
	subBilingual = "zh-en"
	subUnknown   = "unknown"

	sortDefault = "default"
	sortNewest  = "newest"

	resultValid = "valid"
	resultAll   = "all"

	sourceAll    = "all"
	sourcePlugin = "plugin"
	sourceTG     = "tg"
)

type resultFilters struct {
	drive    string
	quality  string
	year     string
	subtitle string
	sort     string
}

func defaultResultFilters() resultFilters {
	return resultFilters{sort: sortDefault}
}

func (f resultFilters) hasActive() bool {
	return f.drive != filterAll || f.quality != filterAll || f.year != filterAll || f.subtitle != filterAll || f.sort != sortDefault
}

type toastEvent struct {
	seq  uint64
	msg  message
	kind string
}

type app struct {
	// Lifecycle & platform services
	ctx      context.Context
	window   *mygo.Window
	store    *storage.Store
	engine   *engine.Manager
	dispatch func(func()) // Serialized UI queue for headless tests.
	closed   bool

	// Core reactive state
	lang      *ui.Signal[string]
	themeMode *ui.Signal[string]
	accent    *ui.Signal[string]
	page      *ui.Signal[string]
	prefsTab  *ui.Signal[int]
	detailW   *ui.Signal[float32]
	errText   *ui.Signal[string]
	toast     *ui.Signal[toastEvent]
	toastSeq  uint64

	// Search & verification state
	query           *ui.Signal[string]
	searched        *ui.Signal[string]
	sourceMode      *ui.Signal[string]
	resultMode      *ui.Signal[string]
	queryError      *ui.Signal[string]
	loading         *ui.Signal[bool]
	searchStatus    *ui.Signal[string]
	searchElapsed   *ui.Signal[time.Duration]
	searchStartedAt time.Time
	verification    *ui.Signal[search.VerificationProgress]
	validItems      *ui.Signal[[]model.Item]
	allItems        *ui.Signal[[]model.Item]
	resultChecks    *ui.Signal[map[string]model.Check]
	selectedSearch  *ui.Signal[string]
	selectedSaved   *ui.Signal[string]
	searchFilters   *ui.Signal[resultFilters]
	savedFilters    *ui.Signal[resultFilters]
	savedQuery      *ui.Signal[string]
	savedOnlyUnread *ui.Signal[bool]
	focusSearchTick *ui.Signal[uint64]
	searchCancel    context.CancelFunc
	searchID        uint64
	awaitingResults bool
	resetSearchPos  bool

	// Bookmarks, history & update watches
	saved            *ui.Signal[[]model.Item]
	history          *ui.Signal[[]model.History]
	historyQuery     *ui.Signal[string]
	clearHistoryOpen *ui.Signal[bool]
	watches          *ui.Signal[map[string]model.BookmarkWatch]
	watchChecking    *ui.Signal[string]
	watchNotifyErr   *ui.Signal[string]
	watcher          *watch.Runner
	watchWork        sync.WaitGroup
	pendingWatchID   string
	watchNotify      func(context.Context, string, string, string) error

	// Link check state
	checks        *ui.Signal[map[string]model.Check]
	checkActive   *ui.Signal[string]
	checkLink     func(context.Context, model.Item) (model.Check, error)
	checkCancel   context.CancelFunc
	checkSequence uint64

	// Sources & settings state
	settings             model.Settings
	draft                model.Settings
	prefs                model.Preferences
	settingsSig          *ui.Signal[model.Settings]
	draftSig             *ui.Signal[model.Settings]
	checkUpdatesSig      *ui.Signal[bool]
	checkEngineUpdSig    *ui.Signal[bool]
	proxyModeSig         *ui.Signal[string]
	proxyURLSig          *ui.Signal[string]
	timeoutText          *ui.Signal[string]
	concurrencyText      *ui.Signal[string]
	cacheText            *ui.Signal[string]
	includeText          *ui.Signal[string]
	excludeText          *ui.Signal[string]
	extensionsText       *ui.Signal[string]
	sourceTab            *ui.Signal[int]
	sourceFilter         *ui.Signal[string]
	pluginFilter         *ui.Signal[string] // all | enabled | configurable | issues
	selectedPlugin       *ui.Signal[string]
	newChannels          *ui.Signal[string]
	pluginEnvSignals     map[string]*ui.Signal[string]
	settingsSaveTimer    *time.Timer
	engineApplyTimer     *time.Timer
	settingsSaveVersion  uint64
	engineApplyVersion   uint64
	pendingSettings      map[string]bool
	settingErrors        *ui.Signal[map[string]string]
	settingsSaveError    *ui.Signal[string]
	settingsNeedWrite    bool
	engineRestartPending *ui.Signal[bool]

	// Engine runtime & update channels
	starting           *ui.Signal[bool]
	online             *ui.Signal[bool]
	health             *ui.Signal[search.Health]
	engineChecking     *ui.Signal[bool]
	engineUpdating     *ui.Signal[bool]
	engineUpdateStatus *ui.Signal[message]
	engineAvailable    *ui.Signal[*engineupdate.Release]
	engineInstalled    *engineupdate.Installed
	engineDownloaded   *ui.Signal[int64]
	engineTotal        *ui.Signal[int64]
	engineUpdateCancel context.CancelFunc
	engineWork         sync.WaitGroup

	// App updater state
	updateChecking    *ui.Signal[bool]
	updateDownloading *ui.Signal[bool]
	updateReady       *ui.Signal[bool]
	updateNotice      *ui.Signal[bool]
	updateStatus      *ui.Signal[message]
	updateErr         *ui.Signal[string]
	availableUpdate   *ui.Signal[*appUpdate]
	updateBytes       *ui.Signal[int64]
	updateTotal       *ui.Signal[int64]
	updateCancel      context.CancelFunc

	// Catalog version signal for reactive catalog refresh after engine update
	catalogRev *ui.Signal[string]
}

func newApp() *app {
	def := model.Defaults()
	prefs := model.DefaultPreferences()
	a := &app{
		ctx:                  context.Background(),
		settings:             def,
		draft:                def.Clone(),
		prefs:                prefs,
		lang:                 ui.NewSignal("zh-Hans"),
		themeMode:            ui.NewSignal(prefs.Theme),
		accent:               ui.NewSignal(prefs.Accent),
		page:                 ui.NewSignal(pageSearch),
		prefsTab:             ui.NewSignal(preferencesGeneral),
		detailW:              ui.NewSignal[float32](352),
		errText:              ui.NewSignal(""),
		toast:                ui.NewSignalFunc(toastEvent{}, nil),
		query:                ui.NewSignal(""),
		searched:             ui.NewSignal(""),
		sourceMode:           ui.NewSignal(sourceAll),
		resultMode:           ui.NewSignal(resultValid),
		queryError:           ui.NewSignal(""),
		loading:              ui.NewSignal(false),
		searchStatus:         ui.NewSignal(""),
		searchElapsed:        ui.NewSignal(time.Duration(0)),
		verification:         ui.NewSignal(search.VerificationProgress{}),
		validItems:           ui.NewSignalFunc([]model.Item(nil), nil),
		allItems:             ui.NewSignalFunc([]model.Item(nil), nil),
		resultChecks:         ui.NewSignalFunc(map[string]model.Check{}, nil),
		selectedSearch:       ui.NewSignal(""),
		selectedSaved:        ui.NewSignal(""),
		searchFilters:        ui.NewSignal(defaultResultFilters()),
		savedFilters:         ui.NewSignal(defaultResultFilters()),
		savedQuery:           ui.NewSignal(""),
		savedOnlyUnread:      ui.NewSignal(false),
		focusSearchTick:      ui.NewSignal[uint64](0),
		saved:                ui.NewSignalFunc([]model.Item(nil), nil),
		history:              ui.NewSignalFunc([]model.History(nil), nil),
		historyQuery:         ui.NewSignal(""),
		clearHistoryOpen:     ui.NewSignal(false),
		watches:              ui.NewSignalFunc(map[string]model.BookmarkWatch{}, nil),
		watchChecking:        ui.NewSignal(""),
		watchNotifyErr:       ui.NewSignal(""),
		checks:               ui.NewSignalFunc(map[string]model.Check{}, nil),
		checkActive:          ui.NewSignal(""),
		settingsSig:          ui.NewSignalFunc(def, nil),
		draftSig:             ui.NewSignalFunc(def.Clone(), nil),
		checkUpdatesSig:      ui.NewSignal(prefs.CheckUpdates),
		checkEngineUpdSig:    ui.NewSignal(prefs.CheckEngineUpdates),
		proxyModeSig:         ui.NewSignal(def.EffectiveProxyMode()),
		proxyURLSig:          ui.NewSignal(def.Proxy),
		timeoutText:          ui.NewSignal(strconv.Itoa(def.Timeout)),
		concurrencyText:      ui.NewSignal(strconv.Itoa(def.Concurrency)),
		cacheText:            ui.NewSignal(strconv.Itoa(def.CacheMB)),
		includeText:          ui.NewSignal(def.Include),
		excludeText:          ui.NewSignal(def.Exclude),
		extensionsText:       ui.NewSignal(string(def.Extensions)),
		sourceTab:            ui.NewSignal(sourceTabChannels),
		sourceFilter:         ui.NewSignal(""),
		pluginFilter:         ui.NewSignal("all"),
		selectedPlugin:       ui.NewSignal(""),
		newChannels:          ui.NewSignal(""),
		pluginEnvSignals:     map[string]*ui.Signal[string]{},
		pendingSettings:      map[string]bool{},
		settingErrors:        ui.NewSignalFunc(map[string]string{}, nil),
		settingsSaveError:    ui.NewSignal(""),
		engineRestartPending: ui.NewSignal(false),
		starting:             ui.NewSignal(false),
		online:               ui.NewSignal(false),
		health:               ui.NewSignalFunc(search.Health{}, nil),
		engineChecking:       ui.NewSignal(false),
		engineUpdating:       ui.NewSignal(false),
		engineUpdateStatus:   ui.NewSignalFunc(message{}, nil),
		engineAvailable:      ui.NewSignal[*engineupdate.Release](nil),
		engineDownloaded:     ui.NewSignal[int64](0),
		engineTotal:          ui.NewSignal[int64](0),
		updateChecking:       ui.NewSignal(false),
		updateDownloading:    ui.NewSignal(false),
		updateReady:          ui.NewSignal(false),
		updateNotice:         ui.NewSignal(false),
		updateStatus:         ui.NewSignalFunc(message{}, nil),
		updateErr:            ui.NewSignal(""),
		availableUpdate:      ui.NewSignal[*appUpdate](nil),
		updateBytes:          ui.NewSignal[int64](0),
		updateTotal:          ui.NewSignal[int64](0),
		catalogRev:           ui.NewSignal(catalog.Current().Revision),
	}
	a.restoreDraft()
	return a
}

func framed(o mygo.WindowOptions) mygo.WindowOptions {
	o.TitleBarHeight = topBarH
	if runtime.GOOS == "darwin" {
		o.TitleBarStyle = mygo.TitleBarHiddenInset
		o.TrafficLightPosition = &mygo.Point{X: 18, Y: topBarH/2 - 7}
	} else {
		o.TitleBarStyle = mygo.TitleBarHidden
		o.HideWindowButtons = true
		o.AutoHideMenuBar = true
	}
	return o
}

func Run() error {
	mygo.App.SetName("PanReel")
	mygo.App.SetVersion(appVersion)
	initializeLanguages()
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	a := newApp()
	ctx, cancel := context.WithCancel(context.Background())
	a.ctx = ctx
	defer cancel()

	mygo.App.OnSecondInstance(func([]string, string) {
		if a.window != nil {
			a.window.Show()
			a.window.Focus()
		}
	})
	mygo.App.OnWindowAllClosed(func() { mygo.App.Quit() })
	mygo.App.OnNotificationClick(func(id string) {
		if target, ok := strings.CutPrefix(id, "bookmark:"); ok {
			if a.window == nil {
				a.pendingWatchID = target
			} else {
				a.openWatchNotification(target)
			}
		}
	})
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if !a.flushSettings() {
			e.PreventDefault()
			a.openPreferencesTab(preferencesEngine)
			return
		}
		if a.updateCancel != nil {
			a.updateCancel()
		}
		if a.engineUpdateCancel != nil {
			a.engineUpdateCancel()
		}
		a.closed = true
		a.cancelLinkCheck()
		a.stopSettingsSave()
		a.stopEngineApply()
		a.flushPrefs()
		cancel()
		if a.searchCancel != nil {
			a.searchCancel()
		}
	})

	mygo.App.WhenReady(func() {
		dir, err := mygo.App.Path(mygo.PathUserData)
		if override := os.Getenv("PANREEL_DATA_DIR"); override != "" {
			dir = override
		}
		if err == nil {
			a.store, err = storage.Open(dir)
		}
		if err == nil {
			a.settings, err = a.store.Settings()
		}
		if err == nil {
			a.prefs, err = a.store.Preferences(a.settings.Theme)
		}
		var bookmarks []model.Item
		if err == nil {
			bookmarks, err = a.store.Bookmarks()
		}
		var watches map[string]model.BookmarkWatch
		if err == nil {
			watches, err = a.store.WatchSummaries()
		}
		var hist []model.History
		if err == nil {
			hist, err = a.store.History()
		}
		if err != nil {
			a.errText.Set("本地数据无法读取：" + err.Error())
		}
		a.saved.Set(bookmarks)
		if watches != nil {
			a.watches.Set(watches)
		}
		a.history.Set(hist)
		a.syncPrefsSignals()
		a.restoreDraft()

		resources, _ := mygo.App.Path(mygo.PathResources)
		a.engine = &engine.Manager{Resources: resources, DataDir: dir}
		a.loadEngineVersion()
		a.setLocale()
		a.syncLocaleSignal()

		a.window = mygo.NewWindow(framed(mygo.WindowOptions{
			Title:           "PanReel",
			Width:           1220,
			Height:          780,
			MinWidth:        960,
			MinHeight:       640,
			StateKey:        "main",
			BackgroundColor: windowBackground,
			Content:         ui.View(a.view),
		}))
		mygo.App.OnLocaleChanged(func(string) { a.applyLocale() })
		a.window.OnClose(func(e *mygo.CloseEvent) {
			handleWindowClose(e, mygo.App.Quit)
		})
		a.applyAppearance()
		a.applyLocale()
		a.checkUpdatesOnLaunch()

		if a.errText.Peek() == "" {
			a.startEngine(false)
		}
		go a.watchHealth()
		a.watchEngineUpdates()
		if a.store != nil && a.errText.Peek() == "" {
			a.startBookmarkWatches()
		}
		if a.pendingWatchID != "" {
			a.openWatchNotification(a.pendingWatchID)
			a.pendingWatchID = ""
		}
	})

	err := mygo.App.Run()
	cancel()
	a.engineWork.Wait()
	a.watchWork.Wait()
	if a.engine != nil {
		a.engine.Stop()
	}
	if a.store != nil {
		_ = a.store.Close()
	}
	return err
}

func handleWindowClose(e *mygo.CloseEvent, quit func()) {
	if e == nil || e.Quitting {
		return
	}
	e.PreventDefault()
	quit()
}

func (a *app) post(fn func()) {
	if a.ctx.Err() != nil {
		return
	}
	apply := func() {
		if a.ctx.Err() != nil || a.closed {
			return
		}
		fn()
	}
	if a.dispatch != nil {
		a.dispatch(apply)
	} else if a.window != nil {
		a.window.Update(apply)
	} else {
		apply()
	}
}

func (a *app) notice(text string) { a.noticef(text) }
func (a *app) noticef(key string, args ...any) {
	a.toastSeq++
	a.toast.Set(toastEvent{seq: a.toastSeq, msg: msg(key, args...)})
}

func (a *app) syncPrefsSignals() {
	a.themeMode.Set(a.prefs.Theme)
	a.accent.Set(a.prefs.Accent)
	a.checkUpdatesSig.Set(a.prefs.CheckUpdates)
	a.checkEngineUpdSig.Set(a.prefs.CheckEngineUpdates)
	a.syncLocaleSignal()
}

func (a *app) applyAppearance() {
	a.themeMode.Set(a.prefs.Theme)
	a.accent.Set(a.prefs.Accent)
	if a.window == nil {
		return
	}
	source := mygo.ThemeSource(a.prefs.Theme)
	if mygo.Theme.Source() != source {
		mygo.Theme.SetSource(source)
	}
}

func (a *app) savePrefs() {
	a.prefs.Normalize()
	a.flushPrefs()
	a.syncPrefsSignals()
	a.applyAppearance()
	a.applyLocale()
}

func (a *app) flushPrefs() {
	if a.store != nil {
		if err := a.store.SavePreferences(a.prefs); err != nil {
			a.noticef("Could not save preferences: %s", err)
		}
	}
}

func (a *app) restoreDraft() {
	a.draft = a.settings.Clone()
	a.draft.Drives = slices.Clone(a.settings.EnabledDrives())
	a.draft.ProxyMode = a.settings.EffectiveProxyMode()
	if a.draft.PluginEnv == nil {
		a.draft.PluginEnv = map[string]string{}
	}
	a.settingsSig.Set(a.settings.Clone())
	a.draftSig.Set(a.draft.Clone())
	a.proxyModeSig.Set(a.draft.ProxyMode)
	a.proxyURLSig.Set(a.draft.Proxy)
	a.timeoutText.Set(strconv.Itoa(a.draft.Timeout))
	a.concurrencyText.Set(strconv.Itoa(a.draft.Concurrency))
	a.cacheText.Set(strconv.Itoa(a.draft.CacheMB))
	a.includeText.Set(a.draft.Include)
	a.excludeText.Set(a.draft.Exclude)
	a.extensionsText.Set(string(a.draft.Extensions))
	src := a.settings.Source
	if src == "" {
		src = sourceAll
	}
	a.sourceMode.Set(src)
	for key, sig := range a.pluginEnvSignals {
		sig.Set(a.draft.PluginEnv[key])
	}
}

func (a *app) pluginEnvSignal(key string) *ui.Signal[string] {
	if sig, ok := a.pluginEnvSignals[key]; ok {
		return sig
	}
	sig := ui.NewSignal(a.draft.PluginEnv[key])
	a.pluginEnvSignals[key] = sig
	return sig
}

func (a *app) startEngine(restart bool) {
	if a.starting.Peek() || a.engineUpdating.Peek() || a.engine == nil {
		return
	}
	a.stopEngineApply()
	a.engineRestartPending.Set(false)
	a.starting.Set(true)
	a.cancelLinkCheck()
	a.online.Set(false)
	a.errText.Set("")
	if a.searchCancel != nil {
		a.searchCancel()
		a.searchCancel = nil
		a.searchID++
		a.loading.Set(false)
		a.awaitingResults = false
		a.searchStatus.Set("Search stopped")
	}
	s := a.settings.Clone()
	previousCatalog := catalog.Current()
	a.engineWork.Add(1)
	go func() {
		defer a.engineWork.Done()
		if restart {
			a.engine.Stop()
		}
		err := a.engine.Start(a.ctx, s)
		fallback := false
		if err != nil && a.engine.BinaryPath != "" && a.ctx.Err() == nil {
			a.engine.Stop()
			a.engine.BinaryPath = ""
			a.engine.Catalog = &catalog.Bundled
			catalog.SetCurrent(catalog.Bundled)
			s = model.ReconcileEngine(s, previousCatalog, catalog.Bundled)
			err = a.engine.Start(a.ctx, s)
			if err == nil {
				fallback = true
				_ = engineupdate.New(a.engine.DataDir, s).Activate(nil)
			}
		}
		var h search.Health
		if err == nil {
			h, err = a.engine.Client().Health(a.ctx)
		}
		a.post(func() {
			if fallback {
				next := model.ReconcileEngine(a.settings, previousCatalog, catalog.Bundled)
				a.draft = model.ReconcileEngine(a.draft, previousCatalog, catalog.Bundled)
				if a.store != nil {
					if saveErr := a.store.SaveSettings(next); saveErr != nil {
						a.settingsSaveError.Set(saveErr.Error())
						a.settingsNeedWrite = true
					}
				}
				a.settings = next
				a.settingsSig.Set(next.Clone())
				a.draftSig.Set(a.draft.Clone())
				a.catalogRev.Set(catalog.Current().Revision)
				a.engineRestartPending.Set(a.engineRestartPending.Peek() || engineSettingsChanged(s, next))
				a.engineInstalled = nil
				a.engineUpdateStatus.Set(msg("The installed engine could not start. Restored the bundled version."))
			}
			a.starting.Set(false)
			if err != nil {
				a.errText.Set(err.Error())
				a.online.Set(false)
			} else {
				a.health.Set(h)
				a.online.Set(!a.engineRestartPending.Peek())
			}
			a.scheduleEngineApply()
			a.checkSelectedResult()
		})
	}()
}

func (a *app) watchHealth() {
	ticker := time.NewTicker(8 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			if a.engine == nil {
				continue
			}
			client := a.engine.Client()
			if client == nil {
				continue
			}
			h, err := client.Health(a.ctx)
			a.post(func() {
				if client != a.engine.Client() {
					return
				}
				wasOnline := a.online.Peek()
				nowOnline := err == nil && !a.starting.Peek() && !a.engineRestartPending.Peek()
				a.online.Set(nowOnline)
				if err == nil {
					a.health.Set(h)
				}
				if !wasOnline && nowOnline {
					a.checkSelectedResult()
				}
			})
		}
	}
}

func (a *app) runSearch(rawQuery string, force bool) {
	query := strings.TrimSpace(rawQuery)
	qErr := searchQueryError(query)
	a.queryError.Set(qErr)
	if qErr != "" {
		a.requestSearchFocus()
		return
	}
	if a.engineUpdating.Peek() {
		a.notice("PanSou is updating. Search will be available shortly.")
		return
	}
	if !a.flushSettings() {
		return
	}
	settings := a.settings.Clone()
	settings.Source = a.sourceMode.Peek()
	if settings.Source == "" {
		settings.Source = sourceAll
	}
	if _, err := settings.EffectiveSource(); err != nil {
		if len(settings.Channels) == 0 {
			a.configureChannels()
		} else if len(settings.EnabledDrives()) == 0 {
			a.configureDrives()
		}
		a.notice(err.Error())
		return
	}
	if !a.online.Peek() || a.engine == nil || a.engine.Client() == nil {
		a.notice("搜索引擎尚未就绪，请稍候或在设置中重启")
		return
	}
	ctx, id := a.beginSearch(query)
	if a.store != nil {
		if err := a.store.Record(query); err != nil {
			a.notice("搜索记录保存失败")
		}
		if hist, err := a.store.History(); err == nil {
			a.history.Set(hist)
		}
	}
	client := a.engine.Client()
	cached := maps.Clone(a.resultChecks.Peek())
	if cached == nil {
		cached = map[string]model.Check{}
	}
	for key, value := range a.checks.Peek() {
		if value.At.After(cached[key].At) {
			cached[key] = value
		}
	}
	go a.collectSearch(ctx, id, client, query, settings, force, cached)
}

func (a *app) beginSearch(query string) (context.Context, uint64) {
	if a.searchCancel != nil {
		a.searchCancel()
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.searchCancel = cancel
	a.searchID++
	prevPage := a.page.Peek()
	prevSearched := a.searched.Peek()
	a.resetSearchPos = prevPage != pageSearch || query != prevSearched
	if prevPage != pageSearch {
		a.selectedSearch.Set("")
	}
	a.page.Set(pageSearch)
	a.query.Set(query)
	a.searched.Set(query)
	a.loading.Set(true)
	a.awaitingResults = true
	a.searchStartedAt = time.Now()
	a.searchElapsed.Set(0)
	a.verification.Set(search.VerificationProgress{Searching: true})
	a.searchStatus.Set("Searching…")
	a.errText.Set("")
	return ctx, a.searchID
}

func (a *app) collectSearch(ctx context.Context, id uint64, client *search.Client, query string, settings model.Settings, force bool, cached map[string]model.Check) {
	err := client.SearchVerifiedUpdates(ctx, query, settings, force, cached, func(update search.VerifiedUpdate) {
		a.post(func() { a.applyVerifiedBatch(id, update) })
	})
	a.post(func() {
		if id != a.searchID {
			return
		}
		if err == nil && a.awaitingResults {
			a.validItems.Set(nil)
			if a.page.Peek() == pageSearch && a.resultMode.Peek() == resultValid {
				a.clearSelection()
			}
		}
		if err == nil && a.verification.Peek().Found == 0 {
			a.allItems.Set(nil)
			a.resultChecks.Set(map[string]model.Check{})
		}
		a.awaitingResults = false
		a.loading.Set(false)
		if !a.searchStartedAt.IsZero() {
			a.searchElapsed.Set(time.Since(a.searchStartedAt))
		}
		if a.searchCancel != nil {
			a.searchCancel()
			a.searchCancel = nil
		}
		switch {
		case errors.Is(err, context.Canceled):
			a.searchStatus.Set("Search stopped")
		case errors.Is(err, context.DeadlineExceeded):
			a.searchStatus.Set("Search timed out")
		case err != nil:
			a.searchStatus.Set("Search interrupted")
			a.errText.Set(err.Error())
		default:
			a.searchStatus.Set("Search complete")
		}
		if len(a.allItems.Peek()) >= 10000 {
			a.notice("结果较多，当前展示前 10000 条。请细化关键词缩小范围。")
		}
	})
}

func (a *app) applyVerifiedBatch(id uint64, update search.VerifiedUpdate) {
	if id != a.searchID || !a.loading.Peek() {
		return
	}
	if !a.searchStartedAt.IsZero() {
		a.searchElapsed.Set(time.Since(a.searchStartedAt))
	}
	a.verification.Set(update.Progress)
	if len(update.All) == 0 && a.awaitingResults {
		return
	}
	// Preserve fresher manual recheck verdicts over background collector snapshots.
	mergedChecks := maps.Clone(update.Checks)
	if mergedChecks == nil {
		mergedChecks = map[string]model.Check{}
	}
	for key, value := range a.checks.Peek() {
		if previous, ok := mergedChecks[key]; !ok || value.At.After(previous.At) {
			if ok {
				mergedChecks[key] = value
			}
		}
	}

	var valid []model.Item
	validIDs := make(map[string]bool, len(update.All))
	progress := search.VerificationProgress{Found: len(update.All), Searching: update.Progress.Searching}
	for _, item := range update.All {
		if result, ok := mergedChecks[search.CheckKey(item)]; ok {
			progress.Checked++
			switch result.State {
			case "ok":
				progress.Valid++
				valid = append(valid, item)
				validIDs[item.ID] = true
			case "bad":
				progress.Invalid++
			default:
				progress.Unconfirmed++
			}
		}
	}
	a.verification.Set(progress)
	a.resultChecks.Set(mergedChecks)
	a.allItems.Set(update.All)

	if len(valid) > 0 || !a.awaitingResults {
		var nextValid []model.Item
		if a.awaitingResults {
			a.awaitingResults = false
			if a.resetSearchPos && a.page.Peek() == pageSearch {
				a.selectedSearch.Set("")
			}
			nextValid = search.MergeItems(nil, valid)
		} else {
			nextValid = search.MergeItems(a.validItems.Peek(), valid)
			nextValid = slices.DeleteFunc(nextValid, func(item model.Item) bool { return !validIDs[item.ID] })
		}
		a.validItems.Set(nextValid)
	}
	a.reconcileSelection()
	a.checkSelectedResult()
}

func (a *app) stopSearch() {
	if a.searchCancel != nil {
		a.searchCancel()
		a.searchCancel = nil
	}
	a.searchID++
	a.loading.Set(false)
	a.awaitingResults = false
	a.searchStatus.Set("Search stopped")
}

func searchQueryError(query string) string {
	query = strings.TrimSpace(query)
	if query == "" {
		return "请输入片名或关键词"
	}
	if utf8.RuneCountInString(query) > 100 {
		return "搜索关键词最多 100 字"
	}
	return ""
}

func (a *app) requestSearchFocus() {
	a.focusSearchTick.Set(a.focusSearchTick.Peek() + 1)
}

func (a *app) focusSearchPage() {
	a.navigate(pageSearch)
	a.requestSearchFocus()
}

func (a *app) navigate(page string) {
	a.page.Set(page)
	if page != pageSearch && page != pageSaved {
		a.cancelLinkCheck()
	} else {
		a.checkSelectedResult()
	}
}

func (a *app) openPreferences() {
	a.navigate(pageSettings)
}

func (a *app) openPreferencesTab(tab int) {
	a.prefsTab.Set(tab)
	a.navigate(pageSettings)
}

func (a *app) configureChannels() {
	a.sourceTab.Set(sourceTabChannels)
	a.sourceFilter.Set("")
	a.navigate(pageSources)
}

func (a *app) configureDrives() {
	a.sourceTab.Set(sourceTabDrives)
	a.navigate(pageSources)
}

func (a *app) isSaved(id string) bool {
	return slices.ContainsFunc(a.saved.Peek(), func(i model.Item) bool { return i.ID == id })
}

func (a *app) isSavedReactive(id string) bool {
	return slices.ContainsFunc(a.saved.Get(), func(i model.Item) bool { return i.ID == id })
}

func (a *app) toggleSaved(item model.Item) {
	if a.store == nil {
		return
	}
	on := !a.isSaved(item.ID)
	if err := a.store.Bookmark(item, on); err != nil {
		a.noticef("收藏保存失败：%s", err)
		return
	}
	if bookmarks, err := a.store.Bookmarks(); err == nil {
		a.saved.Set(bookmarks)
	}
	if !on {
		w := maps.Clone(a.watches.Peek())
		delete(w, item.ID)
		a.watches.Set(w)
		if a.watcher != nil {
			a.watcher.Changed(item.ID)
		}
		if a.selectedSaved.Peek() == item.ID {
			a.selectedSaved.Set("")
		}
		a.notice("已移出收藏夹")
	} else {
		a.notice("已加入收藏夹")
	}
}

func (a *app) deleteHistoryItem(query string) {
	if a.store == nil {
		return
	}
	if err := a.store.DeleteHistory(query); err != nil {
		a.notice(err.Error())
		return
	}
	if hist, err := a.store.History(); err == nil {
		a.history.Set(hist)
	}
}

func (a *app) copyItem(item model.Item) {
	text := item.Title + "\n" + item.URL
	if item.Password != "" {
		text += "\n提取码：" + item.Password
	}
	mygo.Clipboard.WriteText(text)
	a.notice("分享链接与已有提取码已复制")
}

func (a *app) copyPassword(code string) {
	if code == "" {
		return
	}
	mygo.Clipboard.WriteText(code)
	a.notice("提取码已复制")
}

func (a *app) openItem(item model.Item) {
	link, _, _, err := search.NormalizeLink(item.URL, item.Drive)
	if err != nil {
		a.notice(err.Error())
		return
	}
	if err = mygo.Shell.OpenExternal(link); err != nil {
		a.notice("无法打开链接，可复制后使用浏览器或下载工具")
	}
}

func (a *app) openData(logs bool) {
	if a.store == nil {
		return
	}
	path := a.store.Dir
	if logs {
		path = filepath.Join(path, "logs")
	}
	if err := mygo.Shell.OpenPath(path); err != nil {
		a.noticef("无法打开目录：%s", err)
	}
}

func (a *app) activeSelectionSig() *ui.Signal[string] {
	if a.page.Peek() == pageSaved {
		return a.selectedSaved
	}
	return a.selectedSearch
}

func (a *app) clearSelection() {
	a.activeSelectionSig().Set("")
	a.cancelLinkCheck()
}

func (a *app) reconcileSelection() {
	p := a.page.Peek()
	if p != pageSearch && p != pageSaved {
		return
	}
	selSig := a.activeSelectionSig()
	id := selSig.Peek()
	if id == "" {
		return
	}
	items := a.filteredItemsFor(p, false)
	if !slices.ContainsFunc(items, func(it model.Item) bool { return it.ID == id }) {
		selSig.Set("")
	}
}

func (a *app) filteredItemsFor(p string, reactive bool) []model.Item {
	var (
		source     []model.Item
		filters    resultFilters
		savedQ     string
		onlyUnread bool
		settings   model.Settings
		watchesMap map[string]model.BookmarkWatch
		resMode    string
	)
	if reactive {
		settings = a.settingsSig.Get()
		if p == pageSaved {
			source = a.saved.Get()
			filters = a.savedFilters.Get()
			savedQ = a.savedQuery.Get()
			onlyUnread = a.savedOnlyUnread.Get()
			watchesMap = a.watches.Get()
		} else {
			resMode = a.resultMode.Get()
			if resMode == resultAll {
				source = a.allItems.Get()
			} else {
				source = a.validItems.Get()
			}
			filters = a.searchFilters.Get()
		}
	} else {
		settings = a.settings
		if p == pageSaved {
			source = a.saved.Peek()
			filters = a.savedFilters.Peek()
			savedQ = a.savedQuery.Peek()
			onlyUnread = a.savedOnlyUnread.Peek()
			watchesMap = a.watches.Peek()
		} else {
			resMode = a.resultMode.Peek()
			if resMode == resultAll {
				source = a.allItems.Peek()
			} else {
				source = a.validItems.Peek()
			}
			filters = a.searchFilters.Peek()
		}
	}

	out := make([]model.Item, 0, len(source))
	lowerQ := strings.ToLower(strings.TrimSpace(savedQ))
	for _, item := range source {
		if p != pageSaved && !settings.AllowsDrive(item.Drive) {
			continue
		}
		if p == pageSaved {
			if lowerQ != "" && !strings.Contains(strings.ToLower(item.Title), lowerQ) {
				continue
			}
			if onlyUnread && !watchesMap[item.ID].Unread() {
				continue
			}
		}
		if filters.drive != filterAll && item.Drive != filters.drive {
			continue
		}
		if filters.quality != filterAll && item.Quality != filters.quality {
			continue
		}
		if filters.year != filterAll {
			if filters.year == yearUnknown && item.Year != "" {
				continue
			}
			if filters.year != yearUnknown && item.Year != filters.year {
				continue
			}
		}
		switch filters.subtitle {
		case subChinese:
			if item.Subtitle == "" {
				continue
			}
		case subBilingual:
			if item.Subtitle != "中英字幕" {
				continue
			}
		case subUnknown:
			if item.Subtitle != "" {
				continue
			}
		}
		out = append(out, item)
	}
	if filters.sort == sortNewest {
		slices.SortStableFunc(out, func(x, y model.Item) int { return y.PublishedAt.Compare(x.PublishedAt) })
	}
	return out
}

func (a *app) resetFilters(p string) {
	if p == pageSaved {
		a.savedFilters.Set(defaultResultFilters())
		a.savedOnlyUnread.Set(false)
		a.selectedSaved.Set("")
	} else {
		a.searchFilters.Set(defaultResultFilters())
		a.selectedSearch.Set("")
	}
	a.cancelLinkCheck()
}

func (a *app) unreadWatchCount() int {
	n := 0
	for _, w := range a.watches.Get() {
		if w.Unread() {
			n++
		}
	}
	return n
}

func (a *app) searchStatusLabelReactive() string {
	loc := a.lang.Get()
	p := a.verification.Get()
	loading := a.loading.Get()
	status := a.searchStatus.Get()
	elapsed := a.searchElapsed.Get()
	if p.Found == 0 {
		if status == "" {
			return ""
		}
		return a.translateFor(loc, status)
	}
	if loading {
		if p.Searching {
			return a.translateFor(loc, "Searching · checked %d/%d", p.Checked, p.Found)
		}
		return a.translateFor(loc, "Checking links · %d/%d", p.Checked, p.Found)
	}
	if status == "Search complete" {
		if p.Invalid > 0 || p.Unconfirmed > 0 {
			base := a.translateFor(loc, "Complete · %d expired · %d unconfirmed", p.Invalid, p.Unconfirmed)
			if elapsed >= 100*time.Millisecond {
				return base + " · " + formatElapsed(elapsed)
			}
			return base
		}
		if elapsed >= 100*time.Millisecond {
			return a.translateFor(loc, "Search complete") + " · " + formatElapsed(elapsed)
		}
	}
	return a.translateFor(loc, status)
}

func formatElapsed(d time.Duration) string {
	secs := d.Seconds()
	if secs < 10 {
		return strconv.FormatFloat(secs, 'f', 1, 64) + "s"
	}
	return strconv.Itoa(int(secs+0.5)) + "s"
}

func (a *app) sourceTitle(source string) string {
	return a.sourceTitleFor(a.lang.Peek(), source)
}

func (a *app) sourceTitleFor(loc, source string) string {
	if strings.HasPrefix(source, "plugin:") {
		return a.translateFor(loc, "Plugin · %s", strings.TrimPrefix(source, "plugin:"))
	}
	if strings.HasPrefix(source, "tg:") {
		return "TG · " + strings.TrimPrefix(source, "tg:")
	}
	return source
}

func stateTitle(s string) string {
	switch s {
	case "ok":
		return "链接可访问"
	case "bad":
		return "链接已失效"
	case "locked":
		return "需要提取码"
	case "unsupported":
		return "不支持自动检测"
	case "uncertain":
		return "暂时无法确认"
	}
	return "尚未检测"
}

func setSelected(values *[]string, id string, on bool) {
	if on && !slices.Contains(*values, id) {
		*values = append(*values, id)
	} else if !on {
		*values = slices.DeleteFunc(*values, func(v string) bool { return v == id })
	}
}
