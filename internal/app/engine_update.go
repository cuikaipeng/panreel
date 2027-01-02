package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync/atomic"
	"time"

	"github.com/cuikaipeng/panreel/internal/catalog"
	"github.com/cuikaipeng/panreel/internal/engine"
	"github.com/cuikaipeng/panreel/internal/engineupdate"
	"github.com/cuikaipeng/panreel/internal/model"
	"github.com/cuikaipeng/panreel/internal/search"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var newEngineUpdater = engineupdate.New

func (a *app) loadEngineVersion() {
	u := newEngineUpdater(a.engine.DataDir, a.settings)
	installed, err := u.Active()
	previous := catalog.Bundled
	selected := catalog.Bundled
	if err != nil {
		a.engineUpdateStatus.Set(msg("The installed engine is damaged. Using the bundled version."))
		_ = u.Activate(nil)
		installed = nil
	}
	if installed != nil {
		if !catalog.Bundled.BuiltAt.IsZero() && installed.Release.Revision != catalog.Bundled.Revision && !installed.Release.BuiltAt.After(catalog.Bundled.BuiltAt) {
			previous = installed.Release.Catalog
			_ = u.Activate(nil)
			installed = nil
		} else {
			a.engineInstalled = installed
			a.engine.BinaryPath = installed.Binary
			a.engine.Catalog = &installed.Release.Catalog
			previous = installed.Release.Catalog
			selected = installed.Release.Catalog
		}
	}
	catalog.SetCurrent(selected)
	a.catalogRev.Set(selected.Revision)
	a.settings = model.ReconcileEngine(a.settings, previous, selected)
	a.restoreDraft()
}

func (a *app) watchEngineUpdates() {
	if a.prefs.CheckEngineUpdates {
		a.checkEngineUpdate()
	}
	go func() {
		ticker := time.NewTicker(engineupdate.CheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-a.ctx.Done():
				return
			case <-ticker.C:
				a.post(func() {
					if a.prefs.CheckEngineUpdates {
						a.checkEngineUpdate()
					}
				})
			}
		}
	}()
}

func (a *app) checkEngineUpdate() {
	if a.closed || a.engine == nil || a.engineChecking.Peek() || a.engineUpdating.Peek() {
		return
	}
	a.engineChecking.Set(true)
	a.engineUpdateStatus.Set(msg("Checking PanSou…"))
	u := newEngineUpdater(a.engine.DataDir, a.settings)
	current := catalog.Current().Revision
	installedAt := catalog.Bundled.BuiltAt
	if a.engineInstalled != nil && a.engineInstalled.Release.BuiltAt.After(installedAt) {
		installedAt = a.engineInstalled.Release.BuiltAt
	}
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	a.engineUpdateCancel = cancel
	go func() {
		defer cancel()
		r, err := u.Check(ctx, current, installedAt)
		a.post(func() {
			a.engineChecking.Set(false)
			a.engineUpdateCancel = nil
			switch {
			case errors.Is(err, engineupdate.ErrNotPublished):
				a.engineUpdateStatus.Set(msg("The PanSou update channel is not published yet. The bundled engine remains available."))
			case err != nil:
				a.engineUpdateStatus.Set(msg("PanSou update check failed. Try again later."))
			case r == nil:
				a.engineAvailable.Set(nil)
				a.engineUpdateStatus.Set(msg("PanSou is up to date."))
			default:
				a.engineAvailable.Set(r)
				a.engineUpdateStatus.Set(msg("PanSou %s is available", r.Revision[:min(12, len(r.Revision))]))
			}
		})
	}()
}

func (a *app) installEngineUpdate() {
	avail := a.engineAvailable.Peek()
	if a.closed || a.engine == nil || avail == nil || a.engineChecking.Peek() || a.engineUpdating.Peek() || a.starting.Peek() || a.loading.Peek() {
		return
	}
	if !a.flushSettings() || a.engineRestartPending.Peek() {
		return
	}
	a.engineUpdating.Set(true)
	a.cancelLinkCheck()
	a.engineDownloaded.Set(0)
	a.engineTotal.Set(0)
	a.engineUpdateStatus.Set(msg("Downloading and checking PanSou…"))
	u := newEngineUpdater(a.engine.DataDir, a.settings)
	release := *avail
	before, previous := a.settings.Clone(), catalog.Current()
	previousInstall := a.engineInstalled
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Minute)
	a.engineUpdateCancel = cancel
	var bytes, total atomic.Int64
	var queued atomic.Bool
	progress := func(n, size int64) {
		bytes.Store(n)
		total.Store(size)
		if queued.CompareAndSwap(false, true) {
			a.post(func() {
				queued.Store(false)
				if a.engineUpdating.Peek() {
					a.engineDownloaded.Set(bytes.Load())
					a.engineTotal.Set(total.Load())
				}
			})
		}
	}
	a.engineWork.Add(1)
	go func() {
		defer a.engineWork.Done()
		defer cancel()
		installed, err := u.Prepare(ctx, release, progress)
		next := before
		if err == nil {
			next = model.ReconcileEngine(before, previous, installed.Release.Catalog)
			err = a.probeEngine(ctx, installed, next)
		}
		if err == nil {
			err = a.switchEngine(ctx, u, installed, next, previousInstall, before, previous)
		}
		health := a.healthSnapshot(ctx)
		a.post(func() {
			a.engineUpdating.Set(false)
			defer func() { a.flushSettings(); a.scheduleEngineApply(); a.checkSelectedResult() }()
			a.engineUpdateCancel = nil
			online := a.engine.Client() != nil
			a.online.Set(online)
			if err != nil {
				if online {
					a.engineUpdateStatus.Set(msg("PanSou update failed; the previous engine is still active. %s", err))
				} else {
					a.engineUpdateStatus.Set(msg("PanSou update failed. Restart the engine in Preferences. %s", err))
				}
				return
			}
			a.engineInstalled = installed
			a.engineAvailable.Set(nil)
			a.settings = next
			a.health.Set(health)
			a.draft = model.ReconcileEngine(a.draft, previous, installed.Release.Catalog)
			a.settingsSig.Set(next.Clone())
			a.draftSig.Set(a.draft.Clone())
			a.catalogRev.Set(installed.Release.Catalog.Revision)
			a.engineUpdateStatus.Set(msg("PanSou updated. No app restart required."))
		})
	}()
}

func (a *app) probeEngine(ctx context.Context, installed *engineupdate.Installed, settings model.Settings) error {
	dir, err := os.MkdirTemp(a.engine.DataDir, ".engine-check-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	probe := &engine.Manager{Resources: a.engine.Resources, DataDir: dir, BinaryPath: installed.Binary, Catalog: &installed.Release.Catalog}
	defer probe.Stop()
	return probe.Start(ctx, settings)
}

func (a *app) switchEngine(ctx context.Context, u *engineupdate.Updater, next *engineupdate.Installed, settings model.Settings, old *engineupdate.Installed, oldSettings model.Settings, oldCatalog catalog.Catalog) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	a.engine.Stop()
	a.engine.BinaryPath = next.Binary
	a.engine.Catalog = &next.Release.Catalog
	err := a.engine.Start(ctx, settings)
	if err == nil {
		catalog.SetCurrent(next.Release.Catalog)
		if a.store != nil {
			err = a.store.SaveSettings(settings)
		}
	}
	if err == nil {
		err = u.Activate(next)
	}
	if err == nil {
		return nil
	}
	a.engine.Stop()
	catalog.SetCurrent(oldCatalog)
	a.engine.Catalog = &oldCatalog
	a.engine.BinaryPath = ""
	if old != nil {
		a.engine.BinaryPath = old.Binary
	}
	var rollback error
	if a.store != nil {
		rollback = a.store.SaveSettings(oldSettings)
	}
	rollback = errors.Join(rollback, u.Activate(old))
	if a.ctx.Err() == nil {
		rollback = errors.Join(rollback, a.engine.Start(a.ctx, oldSettings))
	}
	if rollback != nil {
		return fmt.Errorf("%w; restore: %v", err, rollback)
	}
	return err
}

func (a *app) healthSnapshot(ctx context.Context) search.Health {
	if c := a.engine.Client(); c != nil {
		h, _ := c.Health(ctx)
		return h
	}
	return search.Health{}
}

func (a *app) engineUpdateCard() {
	ui.Column().Style(surfaceCardStyle, s.Width(s.Fill), s.Padding(18), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Box().Style(
				s.Width(32), s.Height(32), s.Radius(8),
				s.Background(s.Palette.Selection),
				s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			).Children(func() {
				ui.Icon(engineIcon).Style(s.Width(17), s.Height(17), s.TextColor(s.Palette.Accent))
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(a.t("PanSou search engine")).Style(s.FontSize(14), s.FontWeight(s.Semibold))
				ui.Text(func() string {
					rev := a.catalogRev.Get()
					if len(rev) > 12 {
						rev = rev[:12]
					}
					return a.translateFor(a.lang.Get(), "Current engine: %s", rev)
				}).Style(mutedTextStyle)
			})
			ui.Show(func() bool { return a.engineAvailable.Get() != nil }, func() {
				statusPill(a.t("PanSou update available"), s.Palette.Accent, s.Palette.Selection)
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(a.t("Check for PanSou updates every 30 minutes")).Style(s.FontSize(13), s.FontWeight(s.Medium))
				ui.Text(a.t("Only checks while PanReel is running. Updates require your click and replace the engine without reinstalling the app.")).Style(s.FontSize(12), s.TextColor(mutedInk))
			})
			ui.Switch(a.checkEngineUpdSig, "").Label(a.t("Check for PanSou updates every 30 minutes")).OnChange(func() {
				a.prefs.CheckEngineUpdates = a.checkEngineUpdSig.Peek()
				a.savePrefs()
				if a.prefs.CheckEngineUpdates {
					a.checkEngineUpdate()
				}
			})
		})

		ui.Show(func() bool { return a.engineUpdateStatus.Get().key != "" }, func() {
			ui.Text(func() string { return a.engineUpdateStatus.Get().textReactive(a) }).Style(mutedTextStyle)
		})

		ui.Show(func() bool { return a.engineUpdating.Get() && a.engineTotal.Get() > 0 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.ProgressBar(func() float64 {
					total := a.engineTotal.Get()
					if total <= 0 {
						return 0
					}
					return float64(min(a.engineDownloaded.Get(), total)) / float64(total)
				}).Style(s.Width(s.Fill), s.Height(6))
				ui.Text(func() string {
					total := a.engineTotal.Get()
					if total <= 0 {
						return ""
					}
					return a.translateFor(a.lang.Get(), "Downloading… %d%%", min(a.engineDownloaded.Get(), total)*100/total)
				}).Style(mutedTextStyle)
			})
		})

		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			actionBtn(a.t("Check PanSou updates"), false).
				Disabled(func() bool { return a.engineChecking.Get() || a.engineUpdating.Get() }).
				OnClick(a.checkEngineUpdate)
			ui.Show(func() bool { return a.engineAvailable.Get() != nil }, func() {
				actionBtn(a.t("Update PanSou"), true).
					Disabled(func() bool {
						return a.engineChecking.Get() || a.engineUpdating.Get() || a.starting.Get() ||
							a.loading.Get() || a.engineRestartPending.Get() || a.settingsSaveError.Get() != ""
					}).
					OnClick(a.installEngineUpdate)
			})
			ui.Show(a.engineUpdating, func() {
				actionBtn(a.t("Cancel"), false).OnClick(func() {
					if a.engineUpdateCancel != nil {
						a.engineUpdateCancel()
					}
				})
			})
		})

		ui.Show(func() bool { return a.engineAvailable.Get() != nil && a.loading.Get() }, func() {
			ui.Text(a.t("Finish searching before updating.")).Style(mutedTextStyle)
		})
	})
}
