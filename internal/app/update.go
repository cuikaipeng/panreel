package app

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type appUpdate struct {
	version string
	prepare func(context.Context, func(int64, int64)) error
}

var (
	findAppUpdate = func(ctx context.Context) (*appUpdate, error) {
		up, err := mygo.Updater.Check(ctx)
		if err != nil || up == nil {
			return nil, err
		}
		return &appUpdate{version: up.Version, prepare: up.Install}, nil
	}
	restartApp = mygo.App.Relaunch
)

func (a *app) checkUpdatesOnLaunch() {
	if a.prefs.CheckUpdates {
		a.beginUpdateCheck(false)
	}
}

func (a *app) checkUpdates() { a.beginUpdateCheck(true) }

func (a *app) beginUpdateCheck(manual bool) {
	if a.closed {
		return
	}
	if manual {
		a.updateNotice.Set(true)
	}
	if a.updateChecking.Peek() || a.updateDownloading.Peek() || a.updateReady.Peek() {
		return
	}
	a.updateChecking.Set(true)
	a.updateStatus.Set(msg("Checking…"))
	a.updateErr.Set("")
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	a.updateCancel = cancel
	go func() {
		defer cancel()
		up, err := findAppUpdate(ctx)
		a.post(func() {
			if a.closed {
				return
			}
			a.updateChecking.Set(false)
			a.updateCancel = nil
			switch {
			case errors.Is(err, mygo.ErrUpdatesDisabled):
				a.updateStatus.Set(msg("This installation cannot update itself. Use an installed release in a writable location."))
			case errors.Is(err, context.DeadlineExceeded):
				a.updateErr.Set(err.Error())
				a.updateStatus.Set(msg("The update server could not be reached. Check your network and try again."))
			case err != nil && strings.Contains(err.Error(), "404"):
				a.updateStatus.Set(msg("No published updates yet"))
			case err != nil:
				a.updateErr.Set(err.Error())
				a.updateStatus.Set(msg("Update check failed: %s", err))
			default:
				a.availableUpdate.Set(up)
				if up == nil {
					a.updateStatus.Set(msg("Up to date"))
				} else {
					a.updateStatus.Set(msg("Version %s is available", up.version))
				}
			}
		})
	}()
}

func (a *app) downloadUpdate() {
	up := a.availableUpdate.Peek()
	if a.closed || a.updateChecking.Peek() || a.updateDownloading.Peek() || a.updateReady.Peek() || up == nil {
		return
	}
	a.updateDownloading.Set(true)
	a.updateNotice.Set(true)
	a.updateErr.Set("")
	a.updateBytes.Set(0)
	a.updateTotal.Set(0)
	a.updateStatus.Set(msg("Downloading and preparing update…"))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	a.updateCancel = cancel
	var downloaded, total atomic.Int64
	var queued atomic.Bool
	progress := func(n, size int64) {
		downloaded.Store(n)
		total.Store(size)
		if queued.CompareAndSwap(false, true) {
			a.post(func() {
				queued.Store(false)
				if !a.closed && a.updateDownloading.Peek() {
					a.updateBytes.Set(downloaded.Load())
					a.updateTotal.Set(total.Load())
				}
			})
		}
	}
	go func() {
		defer cancel()
		err := up.prepare(ctx, progress)
		a.post(func() {
			if a.closed {
				return
			}
			a.updateDownloading.Set(false)
			a.updateCancel = nil
			if err != nil {
				a.updateErr.Set(err.Error())
				a.updateStatus.Set(msg("Update download failed: %s", err))
			} else {
				a.updateReady.Set(true)
				a.updateStatus.Set(msg("Update ready. Install and restart when you are ready."))
			}
		})
	}()
}

func (a *app) installUpdate() {
	if !a.updateReady.Peek() || a.closed {
		return
	}
	if !a.flushSettings() {
		return
	}
	a.savePrefs()
	restartApp()
}

func (a *app) appUpdateActionLabel() string {
	loc := a.lang.Get()
	switch {
	case a.updateDownloading.Get():
		total := a.updateTotal.Get()
		if total > 0 {
			pct := int(min(a.updateBytes.Get(), total) * 100 / total)
			return a.translateFor(loc, "Downloading… %d%%", pct)
		}
		return a.translateFor(loc, "Downloading…")
	case a.updateReady.Get():
		return a.translateFor(loc, "Install and restart")
	case a.availableUpdate.Get() != nil:
		if a.updateStatus.Get().key == "Update download failed: %s" {
			return a.translateFor(loc, "Retry download")
		}
		return a.translateFor(loc, "Download update")
	}
	return ""
}

func (a *app) runAppUpdateAction() {
	switch {
	case a.updateDownloading.Peek():
		return
	case a.updateReady.Peek():
		a.installUpdate()
	case a.availableUpdate.Peek() != nil:
		a.downloadUpdate()
	}
}

func (a *app) appUpdateCard() {
	ui.Column().Style(surfaceCardStyle, s.Width(s.Fill), s.Padding(18), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			brandMark(28)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(a.t("PanReel application")).Style(s.FontSize(14), s.FontWeight(s.Semibold))
				ui.Text(a.t("Version %s", appVersion)).Style(mutedTextStyle)
			})
			ui.Show(func() bool { return a.availableUpdate.Get() != nil || a.updateReady.Get() }, func() {
				statusPill(func() string {
					if a.updateReady.Get() {
						return a.translateFor(a.lang.Get(), "Ready to install")
					}
					if up := a.availableUpdate.Get(); up != nil {
						return "v" + up.version
					}
					return ""
				}, s.Palette.Accent, s.Palette.Selection)
			})
		})

		ui.Show(func() bool { return a.updateStatus.Get().key != "" }, func() {
			ui.Text(func() string {
				return a.updateStatus.Get().textReactive(a)
			}).Style(mutedTextStyle)
		})

		ui.Show(func() bool { return a.updateDownloading.Get() && a.updateTotal.Get() > 0 }, func() {
			ui.ProgressBar(func() float64 {
				total := a.updateTotal.Get()
				if total <= 0 {
					return 0
				}
				return float64(min(a.updateBytes.Get(), total)) / float64(total)
			}).Style(s.Width(s.Fill), s.Height(6))
		})

		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			actionBtn(a.t("Check for updates"), false).
				Disabled(func() bool { return a.updateChecking.Get() || a.updateDownloading.Get() }).
				OnClick(a.checkUpdates)
			ui.Show(func() bool { return a.appUpdateActionLabel() != "" }, func() {
				actionBtn(a.appUpdateActionLabel, true).
					Disabled(a.updateDownloading).
					OnClick(a.runAppUpdateAction)
			})
		})
	})
}
