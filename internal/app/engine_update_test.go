package app

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/cuikaipeng/panreel/internal/catalog"
	"github.com/cuikaipeng/panreel/internal/engine"
	"github.com/cuikaipeng/panreel/internal/engineupdate"
	"github.com/cuikaipeng/panreel/internal/model"
	"github.com/cuikaipeng/panreel/internal/storage"
)

func TestRealEngineUpdateAndRollback(t *testing.T) {
	if os.Getenv("PANREEL_ENGINE_TEST") != "1" {
		t.Skip("requires prepared desktop engine")
	}
	defer catalog.SetCurrent(catalog.Bundled)
	a := newApp()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	a.ctx = ctx
	dir := t.TempDir()
	resources, err := filepath.Abs("../../resources")
	if err != nil {
		t.Fatal(err)
	}
	a.store, err = storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.store.Close()
	a.settings.Channels = []string{"kept_channel"}
	a.settings.CustomChannels = []string{"kept_channel", "disabled_channel"}
	a.restoreDraft()
	a.engine = &engine.Manager{Resources: resources, DataDir: dir}
	defer a.engine.Stop()
	if err = a.engine.Start(ctx, a.settings); err != nil {
		t.Fatal(err)
	}
	if err = a.store.SaveSettings(a.settings); err != nil {
		t.Fatal(err)
	}
	if err = a.store.Bookmark(model.Item{ID: "preserved", Title: "Preserved favorite"}, true); err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(a.engine.Binary())
	if err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	tw := tar.NewWriter(gz)
	name := "pansou"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	for filename, data := range map[string][]byte{name: binary, "licenses/PanSou-LICENSE.txt": []byte("MIT test fixture")} {
		if err = tw.WriteHeader(&tar.Header{Name: filename, Size: int64(len(data)), Mode: 0700, Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err = tw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err = tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err = gz.Close(); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(archive.Bytes()) }))
	defer server.Close()
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	u := engineupdate.New(dir, model.Defaults())
	u.HTTP = server.Client()
	u.Key = pub
	u.Base = server.URL + "/"
	sum := func(data []byte) string { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }
	r := engineupdate.Release{
		Protocol: 1, Revision: catalog.Bundled.Revision, Catalog: catalog.Bundled, BuiltAt: time.Now(),
		Assets: map[string]engineupdate.Asset{u.Target: {URL: u.Base + "engine.tar.gz", Size: int64(archive.Len()), SHA256: sum(archive.Bytes()), BinarySHA256: sum(binary)}},
	}
	signed, err := engineupdate.Sign(r, key)
	if err != nil {
		t.Fatal(err)
	}
	r, err = u.Verify(signed)
	if err != nil {
		t.Fatal(err)
	}
	oldFactory := newEngineUpdater
	defer func() { newEngineUpdater = oldFactory }()
	newEngineUpdater = func(string, model.Settings) *engineupdate.Updater { return u }
	queue := make(chan func(), 8)
	a.dispatch = func(fn func()) { queue <- fn }
	a.engineAvailable.Set(&r)
	a.online.Set(true)
	a.installEngineUpdate()
	for a.engineUpdating.Peek() {
		select {
		case fn := <-queue:
			fn()
		case <-ctx.Done():
			t.Fatal("engine update timed out")
		}
	}
	a.engineWork.Wait()
	if a.engineInstalled == nil || a.engineUpdateStatus.Peek().key != "PanSou updated. No app restart required." {
		t.Fatal(a.engineUpdateStatus.Peek())
	}
	active, err := u.Active()
	if err != nil || active == nil {
		t.Fatal("updated engine did not persist", err)
	}
	health, err := a.engine.Client().Health(ctx)
	if err != nil || len(health.Channels) != 1 || health.Channels[0] != "kept_channel" {
		t.Fatal("channels changed", err)
	}
	loaded, err := a.store.Settings()
	if err != nil || len(loaded.CustomChannels) != 2 {
		t.Fatal("disabled channel lost", err)
	}
	saved, err := a.store.Bookmarks()
	if err != nil || len(saved) != 1 {
		t.Fatal("favorites changed", err)
	}
	broken := *active
	broken.Binary = filepath.Join(dir, "does-not-exist")
	err = a.switchEngine(ctx, u, &broken, a.settings, active, a.settings, catalog.Current())
	if err == nil {
		t.Fatal("broken engine accepted")
	}
	if _, err = a.engine.Client().Health(ctx); err != nil {
		t.Fatal("rollback left engine offline", err)
	}
	after, err := u.Active()
	if err != nil || after.ID != active.ID {
		t.Fatal("rollback lost active version", err)
	}
	updated := active.Release
	updated.Catalog.Plugins = append(append([]catalog.Plugin{}, updated.Catalog.Plugins...), catalog.Plugin{ID: "new_plugin"})
	signed, err = engineupdate.Sign(updated, key)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(filepath.Dir(active.Binary), "release.json"), signed, 0600); err != nil {
		t.Fatal(err)
	}
	reopened := newApp()
	reopened.settings = a.settings.Clone()
	reopened.engine = &engine.Manager{Resources: resources, DataDir: dir}
	reopened.loadEngineVersion()
	if len(reopened.settings.Plugins) != len(catalog.Bundled.Plugins) || len(catalog.Current().Plugins) != len(catalog.Bundled.Plugins)+1 {
		t.Fatal("restart re-enabled a disabled new plugin")
	}
	if err = u.Activate(nil); err != nil {
		t.Fatal(err)
	}
	reopened = newApp()
	reopened.engine = &engine.Manager{Resources: resources, DataDir: dir}
	reopened.loadEngineVersion()
	if err = reopened.settings.Validate(); err != nil {
		t.Fatal("interrupted activation prevented fallback startup", err)
	}
}

func TestLoadEngineVersionRetiresStaleInstalledEngineOlderThanBundled(t *testing.T) {
	origBundled := catalog.Bundled
	defer func() {
		catalog.Bundled = origBundled
		catalog.SetCurrent(origBundled)
	}()
	bundledTime := time.Date(2027, 1, 2, 4, 0, 0, 0, time.UTC)
	catalog.Bundled = catalog.Catalog{
		Revision: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		BuiltAt:  bundledTime,
		Plugins:  []catalog.Plugin{{ID: "quarkres"}, {ID: "susu"}},
	}

	dir := t.TempDir()
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	oldFactory := newEngineUpdater
	defer func() { newEngineUpdater = oldFactory }()
	newEngineUpdater = func(d string, s model.Settings) *engineupdate.Updater {
		u := engineupdate.New(d, s)
		u.Key = pub
		return u
	}

	installFixture := func(rev string, builtAt time.Time, plugins []catalog.Plugin) string {
		t.Helper()
		bin := []byte("fake-engine-" + rev)
		binHash := sha256.Sum256(bin)
		idBytes := sha256.Sum256([]byte("archive-" + rev))
		id := hex.EncodeToString(idBytes[:])
		u := newEngineUpdater(dir, model.Defaults())
		rel := engineupdate.Release{
			Protocol: engineupdate.Protocol,
			Revision: rev,
			BuiltAt:  builtAt,
			Catalog:  catalog.Catalog{Revision: rev, BuiltAt: builtAt, Plugins: plugins},
			Assets: map[string]engineupdate.Asset{
				u.Target: {
					URL:          u.Base + "pansou.tar.gz",
					Size:         1024,
					SHA256:       id,
					BinarySHA256: hex.EncodeToString(binHash[:]),
				},
			},
		}
		signed, err := engineupdate.Sign(rel, key)
		if err != nil {
			t.Fatal(err)
		}
		instDir := filepath.Join(u.Dir, id)
		if err = os.MkdirAll(instDir, 0700); err != nil {
			t.Fatal(err)
		}
		binName := "pansou"
		if runtime.GOOS == "windows" {
			binName += ".exe"
		}
		if err = os.WriteFile(filepath.Join(instDir, binName), bin, 0700); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(instDir, "release.json"), signed, 0600); err != nil {
			t.Fatal(err)
		}
		installed, err := u.Read(id)
		if err != nil {
			t.Fatal(err)
		}
		if err = u.Activate(installed); err != nil {
			t.Fatal(err)
		}
		return id
	}

	// 1. Stale active engine older than catalog.Bundled must be retired automatically.
	installFixture(
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		bundledTime.Add(-48*time.Hour),
		[]catalog.Plugin{{ID: "legacy_a"}, {ID: "legacy_b"}, {ID: "quarkres"}},
	)
	a := newApp()
	a.settings.Plugins = []string{"legacy_a", "legacy_b", "quarkres"}
	a.engine = &engine.Manager{DataDir: dir}
	a.loadEngineVersion()
	if a.engineInstalled != nil || catalog.Current().Revision != catalog.Bundled.Revision {
		t.Fatalf("stale engine was not retired: installed=%v current=%s", a.engineInstalled, catalog.Current().Revision)
	}
	if active, err := newEngineUpdater(dir, model.Defaults()).Active(); err != nil || active != nil {
		t.Fatalf("stale active pointer still exists: %v %v", active, err)
	}
	if err := a.settings.Validate(); err != nil {
		t.Fatalf("settings not reconciled to bundled catalog: %v", err)
	}
	if len(a.settings.Plugins) != 2 {
		t.Fatalf("expected all bundled plugins enabled after retiring stale all-enabled engine, got %v", a.settings.Plugins)
	}

	// 2. Newer active engine strictly after catalog.Bundled must stay active.
	newerRev := "cccccccccccccccccccccccccccccccccccccccc"
	installFixture(
		newerRev,
		bundledTime.Add(2*time.Hour),
		[]catalog.Plugin{{ID: "quarkres"}, {ID: "susu"}, {ID: "brand_new"}},
	)
	a2 := newApp()
	a2.engine = &engine.Manager{DataDir: dir}
	a2.loadEngineVersion()
	if a2.engineInstalled == nil || catalog.Current().Revision != newerRev {
		t.Fatalf("newer engine was not kept active: installed=%v current=%s", a2.engineInstalled, catalog.Current().Revision)
	}
}
