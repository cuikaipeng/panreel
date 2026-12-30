package app

import (
	"context"
	"errors"
	"maps"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cuikaipeng/panreel/internal/model"
	"github.com/cuikaipeng/panreel/internal/search"
	"github.com/egoist/mygo/ui"
)

func linkCheckTestApp(t *testing.T) (*app, chan func()) {
	t.Helper()
	a := settingsTestApp(t)
	a.online.Set(true)
	a.searched.Set("test")
	a.settings.Channels = []string{"example_channel"}
	a.restoreDraft()
	a.validItems.Set([]model.Item{
		{ID: "first", Drive: "quark", Title: "First result", URL: "https://pan.quark.cn/s/first"},
		{ID: "second", Drive: "baidu", Title: "Second result", URL: "https://pan.baidu.com/s/second"},
		{ID: "magnet", Drive: "magnet", Title: "Magnet result", URL: "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"},
	})
	queue := make(chan func(), 20)
	a.dispatch = func(fn func()) { queue <- fn }
	t.Cleanup(a.cancelLinkCheck)
	return a, queue
}

func receiveCheck(t *testing.T, queue chan func()) {
	t.Helper()
	select {
	case fn := <-queue:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("missing link check callback")
	}
}

func TestSelectingResultChecksAutomaticallyAndCachesWithManualRetry(t *testing.T) {
	for _, lang := range []string{"zh-Hans", "en"} {
		for _, theme := range []string{"light", "dark"} {
			t.Run(lang+"/"+theme, func(t *testing.T) {
				a, queue := linkCheckTestApp(t)
				a.prefs.Language, a.prefs.Theme = lang, theme
				a.syncPrefsSignals()
				items := a.validItems.Peek()
				items[0].Description = strings.Repeat("A long description. ", 40)
				a.validItems.Set(items)
				started := make(chan struct{}, 10)
				replies := make(chan model.Check, 10)
				var calls atomic.Int32
				a.checkLink = func(ctx context.Context, item model.Item) (model.Check, error) {
					calls.Add(1)
					started <- struct{}{}
					select {
					case result := <-replies:
						return result, nil
					case <-ctx.Done():
						return model.Check{}, ctx.Err()
					}
				}
				waitStarted := func() {
					t.Helper()
					select {
					case <-started:
					case <-time.After(time.Second):
						t.Fatal("selection did not start a check")
					}
				}
				tt := ui.NewTesterWith(a.view, 1080, 700, ui.TesterOptions{Dark: theme == "dark"})
				t.Cleanup(tt.Close)
				if err := tt.Click("First result"); err != nil {
					t.Fatal(err)
				}
				waitStarted()
				tt.Frame()
				status, ok := tt.AccessByRole(ui.RoleStatus, a.tr("正在检测…"))
				if !ok || status.Offscreen || status.Bounds.Y > 360 {
					t.Fatal("automatic check status is not visible near detail title", status.Bounds)
				}
				if err := tt.Click("First result"); err != nil {
					t.Fatal(err)
				}
				if calls.Load() != 1 {
					t.Fatal("repeated selection duplicated an active request")
				}
				replies <- model.Check{State: "ok"}
				receiveCheck(t, queue)
				tt.Frame()
				if !tt.HasText(a.tr("链接可访问")) || a.checkActive.Peek() != "" {
					t.Fatal("completed check not displayed")
				}
				if err := tt.Click("Magnet result"); err != nil {
					t.Fatal(err)
				}
				if !tt.HasText(a.tr("不支持自动检测")) || calls.Load() != 1 {
					t.Fatal("unsupported type was checked or misreported")
				}
				if err := tt.Click("First result"); err != nil {
					t.Fatal(err)
				}
				if calls.Load() != 1 || !tt.HasText(a.tr("链接可访问")) {
					t.Fatal("fresh cached result not reused")
				}
				if err := tt.Click(a.tr("Recheck link")); err != nil {
					t.Fatal(err)
				}
				waitStarted()
				replies <- model.Check{State: "bad"}
				receiveCheck(t, queue)
				tt.Frame()
				if calls.Load() != 2 || !tt.HasText(a.tr("链接已失效")) {
					t.Fatal("manual retry failed to replace cached status")
				}
				assertCleanReactive(t, tt)
			})
		}
	}
}

func TestSlowPreviousCheckCannotOverwriteNewSelection(t *testing.T) {
	a, queue := linkCheckTestApp(t)
	firstDone, secondDone := make(chan struct{}), make(chan struct{})
	firstContext := make(chan context.Context, 1)
	a.checkLink = func(ctx context.Context, item model.Item) (model.Check, error) {
		if item.ID == "first" {
			firstContext <- ctx
			<-firstDone
			return model.Check{State: "ok"}, nil
		}
		<-secondDone
		return model.Check{State: "bad"}, nil
	}
	tt := ui.NewTester(a.view, 1080, 700)
	t.Cleanup(tt.Close)
	if err := tt.Click("First result"); err != nil {
		t.Fatal(err)
	}
	var ctx context.Context
	select {
	case ctx = <-firstContext:
	case <-time.After(time.Second):
		t.Fatal("first check did not start")
	}
	if err := tt.Click("Second result"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("previous selection was not cancelled")
	}
	close(secondDone)
	receiveCheck(t, queue)
	close(firstDone)
	receiveCheck(t, queue)
	tt.Frame()
	if a.selectedSearch.Peek() != "second" || !tt.HasText(a.tr("链接已失效")) || tt.HasText(a.tr("链接可访问")) || a.checkActive.Peek() != "" {
		t.Fatal("late response replaced current details")
	}
}

func TestCheckErrorsRemainUncertainAndNewPasswordOrExpiredCacheRechecks(t *testing.T) {
	a, queue := linkCheckTestApp(t)
	var calls atomic.Int32
	a.checkLink = func(ctx context.Context, item model.Item) (model.Check, error) {
		calls.Add(1)
		if item.Password == "" {
			return model.Check{}, errors.New("network unavailable")
		}
		return model.Check{State: "ok"}, nil
	}
	a.selectedSearch.Set("first")
	a.checkSelectedResult()
	receiveCheck(t, queue)
	oldKey := linkCheckKey(a.validItems.Peek()[0])
	if a.checks.Peek()[oldKey].State != "uncertain" || a.toast.Peek().seq != 0 {
		t.Fatal("network failure marked link invalid or showed a global notice")
	}
	a.checkSelectedResult()
	if calls.Load() != 1 {
		t.Fatal("uncertain result retried without a delay")
	}
	// A later batch enriches the selected item with an extraction code.
	a.loading.Set(true)
	a.searchID = 1
	newItem := a.validItems.Peek()[0]
	newItem.Password = "1234"
	a.applyVerifiedBatch(1, search.VerifiedUpdate{
		All:    []model.Item{newItem},
		Checks: map[string]model.Check{linkCheckKey(newItem): {State: "ok", At: time.Now()}},
	})
	key := linkCheckKey(a.validItems.Peek()[0])
	if key == oldKey {
		t.Fatal("new extraction code kept old check key")
	}
	cached := maps.Clone(a.checks.Peek())
	cached[key] = model.Check{State: "ok", At: time.Now().Add(-11 * time.Minute)}
	a.checks.Set(cached)
	a.resultChecks.Set(map[string]model.Check{})
	a.loading.Set(false)
	a.checkSelectedResult()
	receiveCheck(t, queue)
	if calls.Load() != 2 || a.checks.Peek()[key].State != "ok" {
		t.Fatal("expired check was not refreshed")
	}
}

func TestKeyboardSelectionAlsoChecksAndNavigationCancels(t *testing.T) {
	a, _ := linkCheckTestApp(t)
	started := make(chan string, 5)
	a.checkLink = func(ctx context.Context, item model.Item) (model.Check, error) {
		started <- item.ID
		<-ctx.Done()
		return model.Check{}, ctx.Err()
	}
	tt := ui.NewTester(a.view, 1080, 700)
	t.Cleanup(tt.Close)
	if err := tt.Click("First result"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyDown)
	seenSecond := false
	deadline := time.After(time.Second)
	for !seenSecond {
		select {
		case id := <-started:
			seenSecond = id == "second"
		case <-deadline:
			t.Fatal("keyboard selection did not start a check")
		}
	}
	a.navigate(pageSources)
	if a.checkActive.Peek() != "" || a.checkCancel != nil {
		t.Fatal("leaving the list retained an active check")
	}
}
