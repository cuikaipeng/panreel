package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/cuikaipeng/panreel/internal/model"
	"github.com/cuikaipeng/panreel/internal/search"
	"github.com/egoist/mygo/ui"
)

func TestRepeatSearchKeepsVisibleRowsAndSelection(t *testing.T) {
	for _, lang := range []string{"zh-Hans", "en"} {
		for _, theme := range []string{"light", "dark"} {
			t.Run(lang+"/"+theme, func(t *testing.T) {
				a := newApp()
				a.prefs.Language, a.prefs.Theme = lang, theme
				a.syncPrefsSignals()
				a.settings.Channels = []string{"example"}
				a.restoreDraft()
				a.online.Set(true)
				a.query.Set("test")
				a.searched.Set("test")
				var items []model.Item
				checks := map[string]model.Check{}
				for i := range 20 {
					it := model.Item{ID: fmt.Sprint(i), Title: fmt.Sprintf("Result %d", i), Drive: "quark", URL: fmt.Sprintf("https://pan.quark.cn/s/%d", i)}
					items = append(items, it)
					checks[linkCheckKey(it)] = model.Check{State: "ok", At: time.Now()}
				}
				a.validItems.Set(items)
				a.allItems.Set(items)
				a.resultChecks.Set(checks)
				tt := ui.NewTesterWith(a.view, 1080, 700, ui.TesterOptions{Dark: theme == "dark"})
				t.Cleanup(tt.Close)
				if err := tt.Click("Result 2"); err != nil {
					t.Fatal(err)
				}
				if a.selectedSearch.Peek() != "2" {
					t.Fatal("row not selected")
				}
				_, id := a.beginSearch("test")
				defer a.stopSearch()
				tt.Frame()
				// Empty intermediate batch keeps current results visible.
				a.applyVerifiedBatch(id, search.VerifiedUpdate{Progress: search.VerificationProgress{Searching: true}})
				tt.Frame()
				if a.selectedSearch.Peek() != "2" || len(a.validItems.Peek()) != 20 {
					t.Fatal("empty batch cleared results or selection")
				}
				late := model.Item{ID: "late", Title: "Late result", Drive: "quark", URL: "https://pan.quark.cn/s/late"}
				freshAll := append(slices.Clone(items), late)
				checks[linkCheckKey(late)] = model.Check{State: "ok", At: time.Now()}
				a.applyVerifiedBatch(id, search.VerifiedUpdate{
					All: freshAll, Checks: checks,
					Progress: search.VerificationProgress{Found: len(freshAll), Checked: len(freshAll), Valid: len(freshAll)},
				})
				tt.Frame()
				if len(a.validItems.Peek()) != 21 || a.selectedSearch.Peek() != "2" {
					t.Fatal("refresh did not append new results or lost selection")
				}
				assertCleanReactive(t, tt)
			})
		}
	}
}

func TestRefreshWithoutNewResultsFinishesEmptyOrKeepsPreviousOnFailure(t *testing.T) {
	for _, outcome := range []string{"complete", "timeout", "error", "cancel", "superseded"} {
		t.Run(outcome, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				switch outcome {
				case "timeout":
					<-r.Context().Done()
				case "error":
					w.WriteHeader(http.StatusServiceUnavailable)
				default:
					fmt.Fprint(w, `{"data":{"pending":false,"total":0}}`)
				}
			}))
			defer server.Close()
			a := newApp()
			a.settings.Channels = []string{"example"}
			a.validItems.Set([]model.Item{{ID: "old", Drive: "quark", Title: "Previous result"}})
			ctx, id := a.beginSearch("test")
			defer a.stopSearch()
			switch outcome {
			case "cancel":
				a.stopSearch()
			case "superseded":
				a.beginSearch("new query")
			case "timeout":
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 50*time.Millisecond)
				defer cancel()
			}
			a.collectSearch(ctx, id, search.NewClient(server.URL, "secret"), "test", a.settings, false, nil)
			if outcome == "complete" {
				if len(a.validItems.Peek()) != 0 || a.loading.Peek() || a.awaitingResults {
					t.Fatal("completed empty search left stale results")
				}
			} else if len(a.validItems.Peek()) != 1 || a.validItems.Peek()[0].ID != "old" || a.loading.Peek() != (outcome == "superseded") {
				t.Fatal("failed/cancelled refresh dropped results or old completion stopped the new search")
			}
		})
	}
}

func TestSearchCollectorFinishesOrTimesOutWithoutDroppingResults(t *testing.T) {
	for _, outcome := range []string{"complete", "timeout", "error", "superseded"} {
		t.Run(outcome, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				if r.URL.Path == "/api/check/links" {
					fmt.Fprint(w, `{"results":[{"state":"ok"}]}`)
					return
				}
				if r.URL.Path == "/api/search" {
					fmt.Fprint(w, `{"data":{"merged_by_type":{"quark":[{"url":"https://pan.quark.cn/s/first"}]}}}`)
					return
				}
				switch outcome {
				case "timeout":
					<-r.Context().Done()
				case "error":
					w.WriteHeader(http.StatusServiceUnavailable)
				default:
					fmt.Fprint(w, `{"data":{"pending":false,"total":0}}`)
				}
			}))
			defer server.Close()
			a := newApp()
			a.settings.Channels = []string{"example"}
			a.loading.Set(true)
			a.searchID = 1
			if outcome == "superseded" {
				a.searchID = 2
				a.searchStatus.Set("Searching…")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			a.collectSearch(ctx, 1, search.NewClient(server.URL, "secret"), "test", a.settings, false, nil)
			if outcome == "superseded" {
				if !a.loading.Peek() || len(a.validItems.Peek()) != 0 || a.searchStatus.Peek() != "Searching…" {
					t.Fatal("old completion overwrote new search")
				}
				return
			}
			want := map[string]string{"complete": "Search complete", "timeout": "Search timed out", "error": "Search interrupted"}[outcome]
			if a.loading.Peek() || len(a.validItems.Peek()) != 1 || a.searchStatus.Peek() != want {
				t.Fatal("incorrect terminal state", a.loading.Peek(), a.validItems.Peek(), a.searchStatus.Peek())
			}
		})
	}
}
