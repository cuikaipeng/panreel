package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/cuikaipeng/panreel/internal/catalog"
	"github.com/cuikaipeng/panreel/internal/engine"
	"github.com/cuikaipeng/panreel/internal/model"
	"github.com/cuikaipeng/panreel/internal/storage"
	"github.com/egoist/mygo/ui"
)

func settingsTestApp(t *testing.T) *app {
	t.Helper()
	a := newApp()
	ctx, cancel := context.WithCancel(context.Background())
	a.ctx = ctx
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.store = store
	t.Cleanup(func() {
		cancel()
		a.stopSettingsSave()
		a.stopEngineApply()
		a.engineWork.Wait()
		if a.engine != nil {
			a.engine.Stop()
		}
		a.store.Close()
	})
	return a
}

func TestPreferencesAutoSaveWithoutSourcePageState(t *testing.T) {
	for _, lang := range []string{"zh-Hans", "en"} {
		t.Run(lang, func(t *testing.T) {
			a := settingsTestApp(t)
			a.prefs.Language = lang
			a.syncPrefsSignals()
			a.openPreferencesTab(preferencesEngine)
			tt := ui.NewTester(a.view, 1080, 700)
			t.Cleanup(tt.Close)
			for _, key := range []string{model.ProxySystem, model.ProxyDirect} {
				if err := tt.Click(a.tr(key)); err != nil {
					t.Fatal(key, err)
				}
			}
			stored, err := a.store.Settings()
			if err != nil || stored.EffectiveProxyMode() != model.ProxyDirect {
				t.Fatal("proxy selection did not save immediately", err)
			}
			a.timeoutText.Set("not a number")
			a.queueSetting(settingTimeout)
			a.flushSettings()
			tt.Frame()
			field, ok := tt.AccessByRole(ui.RoleTextField, a.tr("搜索超时（秒）"))
			if !ok || !field.Invalid || len(field.ErrorMessage) == 0 {
				t.Fatal("invalid input has no local error", field)
			}
			a.navigate(pageSources)
			tt.Frame()
			if tt.HasText(a.tr("请输入有效的超时秒数")) {
				t.Fatal("preference field error leaked into sources")
			}
			a.newChannels.Set("@Channel_One,channel_one，channel_two")
			a.addChannels()
			stored, err = a.store.Settings()
			if err != nil || len(stored.Channels) != 2 || stored.Timeout != 45 || stored.EffectiveProxyMode() != model.ProxyDirect {
				t.Fatal("invalid field blocked or corrupted an independent source edit", err)
			}
			assertCleanReactive(t, tt)
		})
	}
}

func TestIndependentFieldsKeepLastValidValuesAndFlushOnClose(t *testing.T) {
	a := settingsTestApp(t)
	a.proxyModeSig.Set(model.ProxyManual)
	a.proxyURLSig.Set("http://")
	a.queueSetting(settingProxy)
	a.extensionsText.Set(`{"token":`)
	a.queueSetting(settingExtensions)
	a.concurrencyText.Set("129")
	a.queueSetting(settingConcurrency)
	a.timeoutText.Set("90")
	a.queueSetting(settingTimeout)
	a.includeText.Set("4K")
	a.queueSetting(settingInclude)
	if !a.flushSettings() {
		t.Fatal("invalid text blocked automatic saves")
	}
	stored, err := a.store.Settings()
	if err != nil || stored.Timeout != 90 || stored.Include != "4K" || stored.Concurrency != 64 || stored.EffectiveProxyMode() != model.ProxySystem || len(stored.Extensions) != 0 {
		t.Fatal("invalid values replaced working settings", err, stored)
	}
	if len(a.settingErrors.Peek()) != 3 || len(a.pendingSettings) != 0 || a.proxyURLSig.Peek() != "http://" {
		t.Fatal("invalid drafts were discarded or left pending")
	}
	a.proxyURLSig.Set("http://127.0.0.1:7890")
	a.queueSetting(settingProxy)
	a.extensionsText.Set(`{"token":"value"}`)
	a.queueSetting(settingExtensions)
	a.concurrencyText.Set("96")
	a.queueSetting(settingConcurrency)
	a.flushSettings()
	stored, err = a.store.Settings()
	if err != nil || stored.Proxy != "http://127.0.0.1:7890" || stored.EffectiveProxyMode() != model.ProxyManual || stored.Concurrency != 96 || string(stored.Extensions) != `{"token":"value"}` || len(a.settingErrors.Peek()) != 0 {
		t.Fatal("corrected input did not automatically commit", err, stored)
	}
}

func TestAutoSaveFailureCanRetryWithoutApplyingUnsavedValues(t *testing.T) {
	a := settingsTestApp(t)
	dir := t.TempDir()
	a.store.Close()
	var err error
	a.store, err = storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.store.Close()
	a.engine = &engine.Manager{}
	a.proxyModeSig.Set(model.ProxyDirect)
	if a.changeSetting(settingProxy) || a.settingsSaveError.Peek() == "" || a.settings.EffectiveProxyMode() != model.ProxySystem || a.engineRestartPending.Peek() {
		t.Fatal("failed save was silently applied")
	}
	a.store, err = storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !a.flushSettings() || a.settingsSaveError.Peek() != "" || len(a.pendingSettings) != 0 || !a.engineRestartPending.Peek() {
		t.Fatal("retry lost the pending edit")
	}
	stored, err := a.store.Settings()
	if err != nil || stored.EffectiveProxyMode() != model.ProxyDirect {
		t.Fatal("retry did not persist configuration", err)
	}
}

func TestAutoSaveDebounceRejectsStaleCallbacksAndFlushesBeforeExit(t *testing.T) {
	a := settingsTestApp(t)
	queue := make(chan func(), 10)
	a.dispatch = func(fn func()) { queue <- fn }
	a.timeoutText.Set("60")
	a.queueSetting(settingTimeout)
	var stale func()
	select {
	case stale = <-queue:
	case <-time.After(2 * time.Second):
		t.Fatal("auto-save timer did not run")
	}
	a.timeoutText.Set("75")
	a.queueSetting(settingTimeout)
	stale()
	if a.settings.Timeout != 45 {
		t.Fatal("superseded timer committed a value early")
	}
	select {
	case fn := <-queue:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("latest automatic save did not run")
	}
	if a.settings.Timeout != 75 {
		t.Fatal("latest value was not automatically saved")
	}
	a.timeoutText.Set("100")
	a.queueSetting(settingTimeout)
	a.flushSettings()
	stored, err := a.store.Settings()
	if err != nil || stored.Timeout != 100 || a.settingsSaveTimer != nil {
		t.Fatal("closing lost the last keystroke", err)
	}
}

func TestRequestOnlySettingsDoNotRestartEngine(t *testing.T) {
	a := settingsTestApp(t)
	a.engine = &engine.Manager{}
	a.online.Set(true)
	a.timeoutText.Set("90")
	a.extensionsText.Set(`{"size":10}`)
	a.includeText.Set("4K")
	a.excludeText.Set("trailer")
	for _, field := range []string{settingTimeout, settingExtensions, settingInclude, settingExclude} {
		a.changeSetting(field)
	}
	if a.engineRestartPending.Peek() || !a.online.Peek() {
		t.Fatal("request-only settings restarted the engine")
	}
	a.concurrencyText.Set("96")
	a.changeSetting(settingConcurrency)
	if !a.engineRestartPending.Peek() || a.online.Peek() {
		t.Fatal("engine configuration was not queued for automatic application")
	}
}

func TestRealEngineAppliesChangesDuringStartupAndCoalescesRestarts(t *testing.T) {
	if os.Getenv("PANREEL_ENGINE_TEST") != "1" {
		t.Skip("requires prepared desktop engine")
	}
	a := settingsTestApp(t)
	resources, err := filepath.Abs("../../resources")
	if err != nil {
		t.Fatal(err)
	}
	a.engine = &engine.Manager{Resources: resources, DataDir: t.TempDir()}
	queue := make(chan func(), 20)
	a.dispatch = func(fn func()) { queue <- fn }
	a.startEngine(false)
	a.draft.Channels, a.draft.CustomChannels = []string{"test_channel"}, []string{"test_channel"}
	a.changeSetting(settingChannels)
	a.draft.Plugins = catalog.PluginIDs()[:2]
	a.changeSetting(settingPlugins)
	untilReady := func() {
		t.Helper()
		deadline := time.NewTimer(30 * time.Second)
		defer deadline.Stop()
		for a.starting.Peek() || a.engineRestartPending.Peek() || !a.online.Peek() {
			select {
			case fn := <-queue:
				fn()
				if a.errText.Peek() != "" {
					t.Fatal(a.errText.Peek())
				}
			case <-deadline.C:
				t.Fatal("latest settings were never applied")
			}
		}
	}
	untilReady()
	h, err := a.engine.Client().Health(a.ctx)
	if err != nil || !slices.Equal(h.Channels, a.settings.Channels) || len(h.Plugins) != 2 {
		t.Fatal("startup overwrote a newer edit", err)
	}
	oldClient := a.engine.Client()
	a.draft.Channels = append(a.draft.Channels, "second_channel")
	a.changeSetting(settingChannels)
	var stale func()
	select {
	case stale = <-queue:
	case <-time.After(2 * time.Second):
		t.Fatal("engine apply timer did not run")
	}
	a.draft.Channels = append(a.draft.Channels, "third_channel")
	a.changeSetting(settingChannels)
	stale()
	if a.starting.Peek() || a.engine.Client() != oldClient {
		t.Fatal("superseded timer restarted the engine")
	}
	untilReady()
	h, err = a.engine.Client().Health(a.ctx)
	if err != nil || len(h.Channels) != 3 || a.engineApplyTimer != nil {
		t.Fatal("grouped restart did not apply the latest channel list", err)
	}
}
