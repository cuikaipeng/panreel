package app

import (
	"context"
	"maps"
	"testing"
	"time"

	"github.com/cuikaipeng/panreel/internal/model"
	"github.com/cuikaipeng/panreel/internal/search"
	"github.com/egoist/mygo/ui"
)

func verificationFixture() search.VerifiedUpdate {
	items := []model.Item{
		{ID: "ok", Title: "Available result", Drive: "quark", URL: "https://pan.quark.cn/s/ok"},
		{ID: "bad", Title: "Expired result", Drive: "baidu", URL: "https://pan.baidu.com/s/bad"},
		{ID: "locked", Title: "Needs a code", Drive: "aliyun", URL: "https://www.alipan.com/s/locked"},
		{ID: "unsupported", Title: "Unsupported result", Drive: "magnet", URL: "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"},
	}
	checks := map[string]model.Check{}
	for _, item := range items {
		checks[linkCheckKey(item)] = model.Check{State: item.ID, At: time.Now()}
	}
	return search.VerifiedUpdate{
		Items: []model.Item{items[0]}, All: items, Checks: checks,
		Progress: search.VerificationProgress{Found: 4, Checked: 4, Valid: 1, Invalid: 1, Unconfirmed: 2},
	}
}

func TestVerifiedResultsDefaultAndAllResultsRemainAccessible(t *testing.T) {
	for _, lang := range []string{"zh-Hans", "en"} {
		for _, theme := range []string{"light", "dark"} {
			t.Run(lang+"/"+theme, func(t *testing.T) {
				a := newApp()
				a.prefs.Language, a.prefs.Theme = lang, theme
				a.syncPrefsSignals()
				a.online.Set(true)
				a.settings.Channels = []string{"example_channel"}
				a.restoreDraft()
				a.checkLink = func(context.Context, model.Item) (model.Check, error) {
					t.Error("selection duplicated a fresh background check")
					return model.Check{}, nil
				}
				_, id := a.beginSearch("sample")
				defer a.stopSearch()
				update := verificationFixture()
				a.applyVerifiedBatch(id, update)
				a.loading.Set(false)
				a.searchStatus.Set("Search complete")
				tt := ui.NewTesterWith(a.view, 1080, 700, ui.TesterOptions{Dark: theme == "dark"})
				t.Cleanup(tt.Close)
				if len(a.filteredItemsFor(pageSearch, false)) != 1 || !tt.HasText("Available result") || tt.HasText("Expired result") {
					t.Fatal("default list leaked unverified links")
				}
				if err := tt.Click("Available result"); err != nil {
					t.Fatal(err)
				}
				if !tt.HasText(a.tr("链接可访问")) {
					t.Fatal("detail did not reuse the verification result")
				}
				if err := tt.Click(a.tr("All results")); err != nil {
					t.Fatal(err)
				}
				if len(a.filteredItemsFor(pageSearch, false)) != 4 || !tt.HasText("Expired result") || !tt.HasText("Unsupported result") || a.selectedSearch.Peek() != "" {
					t.Fatal("All results did not expose the excluded candidates")
				}
				a.resultMode.Set(resultValid)
				a.saved.Set(update.All)
				a.navigate(pageSaved)
				tt.Frame()
				if len(a.filteredItemsFor(pageSaved, false)) != 4 {
					t.Fatal("verification filter hid saved bookmarks")
				}
				assertCleanReactive(t, tt)
			})
		}
	}
}

func TestVerifiedRefreshKeepsRowsAndStaleCallbacksCannotRestoreInvalidLinks(t *testing.T) {
	a := newApp()
	a.settings.Channels = []string{"example_channel"}
	update := verificationFixture()
	a.validItems.Set(update.Items)
	a.resultChecks.Set(update.Checks)
	a.searched.Set("sample")
	a.selectedSearch.Set("ok")
	_, id := a.beginSearch("sample")
	defer a.stopSearch()
	a.applyVerifiedBatch(id, search.VerifiedUpdate{All: update.All, Checks: map[string]model.Check{}, Progress: search.VerificationProgress{Found: 4, Searching: true}})
	if len(a.validItems.Peek()) != 1 || a.selectedSearch.Peek() != "ok" {
		t.Fatal("verification wait blanked the previous results")
	}
	a.applyVerifiedBatch(id, update)
	if a.selectedSearch.Peek() != "ok" || a.awaitingResults {
		t.Fatal("fresh results lost selection or stayed pending")
	}
	key := linkCheckKey(update.Items[0])
	c := maps.Clone(a.checks.Peek())
	c[key] = model.Check{State: "bad", At: time.Now().Add(time.Second)}
	a.checks.Set(c)
	a.applyVerifiedBatch(id, verificationFixture())
	if len(a.validItems.Peek()) != 0 || a.selectedSearch.Peek() != "" {
		t.Fatal("background snapshot undid the newer manual verdict")
	}
	a.stopSearch()
	a.applyVerifiedBatch(id, verificationFixture())
	if len(a.validItems.Peek()) != 0 || a.loading.Peek() {
		t.Fatal("late callback from a stopped search was applied")
	}
}
