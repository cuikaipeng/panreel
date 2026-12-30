package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cuikaipeng/panreel/internal/model"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	settingProxy       = "proxy"
	settingTimeout     = "timeout"
	settingConcurrency = "concurrency"
	settingCache       = "cache"
	settingInclude     = "include"
	settingExclude     = "exclude"
	settingExtensions  = "extensions"
	settingChannels    = "channels"
	settingPlugins     = "plugins"
	settingDrives      = "drives"
	settingsSaveDelay  = 400 * time.Millisecond
	engineApplyDelay   = 600 * time.Millisecond
)

func (a *app) queueSetting(field string) {
	a.markSetting(field)
	a.stopSettingsSave()
	if a.window == nil && a.dispatch == nil {
		return
	}
	version := a.settingsSaveVersion
	a.settingsSaveTimer = time.AfterFunc(settingsSaveDelay, func() {
		a.post(func() {
			if version == a.settingsSaveVersion {
				a.flushSettings()
			}
		})
	})
}

func (a *app) markSetting(field string) {
	if a.pendingSettings == nil {
		a.pendingSettings = map[string]bool{}
	}
	a.pendingSettings[field] = true
	errs := maps.Clone(a.settingErrors.Peek())
	if _, existed := errs[field]; existed {
		delete(errs, field)
		a.settingErrors.Set(errs)
	}
}

func (a *app) changeSetting(field string) bool {
	a.markSetting(field)
	return a.flushSettings()
}

func (a *app) stopSettingsSave() {
	a.settingsSaveVersion++
	if a.settingsSaveTimer != nil {
		a.settingsSaveTimer.Stop()
		a.settingsSaveTimer = nil
	}
}

func (a *app) settingValue(cur model.Settings, field string) (model.Settings, error) {
	cur = cur.Clone()
	var err error
	switch field {
	case settingProxy:
		a.draft.ProxyMode = a.proxyModeSig.Peek()
		a.draft.Proxy = a.proxyURLSig.Peek()
		cur.ProxyMode, cur.Proxy = a.draft.ProxyMode, strings.TrimSpace(a.draft.Proxy)
	case settingTimeout:
		cur.Timeout, err = strconv.Atoi(strings.TrimSpace(a.timeoutText.Peek()))
		if err != nil {
			return cur, fmt.Errorf("请输入有效的超时秒数")
		}
	case settingConcurrency:
		cur.Concurrency, err = strconv.Atoi(strings.TrimSpace(a.concurrencyText.Peek()))
		if err != nil {
			return cur, fmt.Errorf("请输入有效的并发数")
		}
	case settingCache:
		cur.CacheMB, err = strconv.Atoi(strings.TrimSpace(a.cacheText.Peek()))
		if err != nil {
			return cur, fmt.Errorf("请输入有效的缓存上限")
		}
	case settingInclude:
		a.draft.Include = a.includeText.Peek()
		cur.Include = a.draft.Include
	case settingExclude:
		a.draft.Exclude = a.excludeText.Peek()
		cur.Exclude = a.draft.Exclude
	case settingExtensions:
		cur.Extensions = json.RawMessage(strings.TrimSpace(a.extensionsText.Peek()))
	case settingChannels:
		cur.Channels = slices.Clone(a.draft.Channels)
		cur.CustomChannels = slices.Clone(a.draft.CustomChannels)
	case settingPlugins:
		cur.Plugins = slices.Clone(a.draft.Plugins)
	case settingDrives:
		cur.Drives = slices.Clone(a.draft.EnabledDrives())
	default:
		key, ok := strings.CutPrefix(field, "plugin:")
		if !ok {
			return cur, fmt.Errorf("unknown setting")
		}
		if cur.PluginEnv == nil {
			cur.PluginEnv = map[string]string{}
		}
		if sig, exists := a.pluginEnvSignals[key]; exists {
			a.draft.PluginEnv[key] = sig.Peek()
		}
		cur.PluginEnv[key] = a.draft.PluginEnv[key]
	}
	return cur, cur.Validate()
}

// flushSettings commits all valid pending edits without blocking on invalid fields.
func (a *app) flushSettings() bool {
	a.stopSettingsSave()
	if a.engineUpdating.Peek() {
		return len(a.pendingSettings) == 0
	}
	next := a.settings.Clone()
	errs := maps.Clone(a.settingErrors.Peek())
	if errs == nil {
		errs = map[string]string{}
	}
	var valid []string
	for _, field := range slices.Sorted(maps.Keys(a.pendingSettings)) {
		candidate, err := a.settingValue(next, field)
		if err != nil {
			errs[field] = err.Error()
			delete(a.pendingSettings, field)
			continue
		}
		delete(errs, field)
		valid = append(valid, field)
		next = candidate
	}
	a.settingErrors.Set(errs)
	if (!reflect.DeepEqual(next, a.settings) || a.settingsNeedWrite) && a.store != nil {
		if err := a.store.SaveSettings(next); err != nil {
			a.settingsSaveError.Set(err.Error())
			return false
		}
	}
	for _, field := range valid {
		delete(a.pendingSettings, field)
	}
	a.settingsSaveError.Set("")
	a.settingsNeedWrite = false
	restart := engineSettingsChanged(a.settings, next)
	if !slices.Equal(a.settings.EnabledDrives(), next.EnabledDrives()) && a.page.Peek() != pageSaved {
		if a.loading.Peek() {
			a.stopSearch()
		}
		f := a.searchFilters.Peek()
		f.drive = filterAll
		a.searchFilters.Set(f)
		a.selectedSearch.Set("")
		a.cancelLinkCheck()
	}
	a.settings = next
	a.settingsSig.Set(next.Clone())
	a.draftSig.Set(a.draft.Clone())
	if restart && a.engine != nil {
		a.engineRestartPending.Set(true)
		a.online.Set(false)
		a.scheduleEngineApply()
	}
	return true
}

func engineSettingsChanged(before, after model.Settings) bool {
	return before.EffectiveProxyMode() != after.EffectiveProxyMode() ||
		(after.EffectiveProxyMode() == model.ProxyManual && before.Proxy != after.Proxy) ||
		before.Concurrency != after.Concurrency || before.CacheMB != after.CacheMB ||
		!slices.Equal(before.Channels, after.Channels) || !slices.Equal(before.Plugins, after.Plugins) ||
		!maps.Equal(before.PluginEnv, after.PluginEnv)
}

func (a *app) stopEngineApply() {
	a.engineApplyVersion++
	if a.engineApplyTimer != nil {
		a.engineApplyTimer.Stop()
		a.engineApplyTimer = nil
	}
}

func (a *app) scheduleEngineApply() {
	a.stopEngineApply()
	if a.closed || !a.engineRestartPending.Peek() || a.engine == nil || a.starting.Peek() || a.engineUpdating.Peek() {
		return
	}
	if a.window == nil && a.dispatch == nil {
		return
	}
	version := a.engineApplyVersion
	a.engineApplyTimer = time.AfterFunc(engineApplyDelay, func() {
		a.post(func() {
			if version == a.engineApplyVersion && a.engineRestartPending.Peek() {
				a.startEngine(true)
			}
		})
	})
}

func (a *app) settingsErrorBanner() {
	ui.Show(func() bool { return a.settingsSaveError.Get() != "" }, func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(10, 14),
			s.Gap(10),
			s.Radius(10),
			s.Background(dangerBg),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Danger.Alpha(0.25)),
			s.Align(s.Center),
		).Children(func() {
			ui.Icon(alertIcon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Danger), s.NoShrink(true))
			ui.Text(func() string {
				return a.translateFor(a.lang.Get(), "设置保存失败：%s", a.settingsSaveError.Get())
			}).Role(ui.RoleAlert).Style(s.FontSize(12.5), s.TextColor(s.Palette.Danger), s.Grow(1), s.MinWidth(0))
			actionBtn(a.t("Retry"), false).Style(s.Height(28)).OnClick(func() { a.flushSettings() })
		})
	})
}

func (a *app) bindFieldError(input ui.Element, field string) {
	input.Invalid(func() bool { return a.settingErrors.Get()[field] != "" })
	msgEl := ui.Text(func() string {
		if key := a.settingErrors.Get()[field]; key != "" {
			return a.translateFor(a.lang.Get(), key)
		}
		return ""
	}).Role(ui.RoleAlert).Style(
		s.FontSize(12),
		s.TextColor(s.Palette.Danger),
		s.Dynamic(func() s.Attr {
			if a.settingErrors.Get()[field] == "" {
				return s.Of(s.Height(0), s.Overflow(s.Clip))
			}
			return s.Attr{}
		}),
	)
	input.ErrorMessage(msgEl)
}
