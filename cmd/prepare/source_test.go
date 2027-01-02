package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckoutRevisionInitializesEmptyCacheAndReplacesPatchedRevision(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git is required to prepare PanSou")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	files := []string{
		"crates/pansou-core/src/config.rs",
		"crates/pansou-service/src/lib.rs",
		"crates/pansou-server/src/main.rs",
	}
	write := func(dir, content string) {
		t.Helper()
		for _, name := range files {
			path := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	origin, cache := t.TempDir(), t.TempDir()
	git(origin, "init")
	commit := func(content string) string {
		write(origin, content)
		git(origin, "add", ".")
		git(origin, "-c", "user.name=PanReel tests", "-c", "user.email=tests@example.invalid", "-c", "commit.gpgSign=false", "commit", "-m", content)
		return git(origin, "rev-parse", "HEAD")
	}
	first := commit("first revision\n")
	git(cache, "init")
	git(cache, "remote", "add", "origin", origin)
	if err := checkoutRevision(cache, first); err != nil {
		t.Fatalf("fresh cache failed: %v", err)
	}
	if got := git(cache, "rev-parse", "HEAD"); got != first {
		t.Fatalf("fresh cache HEAD = %s, want %s", got, first)
	}
	write(cache, "generated desktop patch\n")
	untracked := filepath.Join(cache, "crates", "pansou-server", "src", "panreel_desktop.rs")
	if err := os.WriteFile(untracked, []byte("// generated\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := checkoutRevision(cache, first); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(cache, files[0])); err != nil || string(data) != "generated desktop patch\n" {
		t.Fatal("same revision unexpectedly changed cached files", err)
	}
	second := commit("second revision\n")
	if err := checkoutRevision(cache, second); err != nil {
		t.Fatalf("updating patched cache failed: %v", err)
	}
	for _, name := range files {
		if data, err := os.ReadFile(filepath.Join(cache, name)); err != nil || string(data) != "second revision\n" {
			t.Fatalf("%s did not update to the second revision: %v", name, err)
		}
	}
	if _, err := os.Stat(untracked); !os.IsNotExist(err) {
		t.Fatalf("untracked generated patch survived revision switch")
	}
}

func TestExtractPlugins(t *testing.T) {
	sample := "p01,p02,p03,p04,p05,p06,p07,p08,p09,p10,p11,p12,p13,p14,p15,p16,p17,p18,p19,p20,p01"
	t.Run("config constant", func(t *testing.T) {
		got, err := extractPlugins(`pub const DEFAULT_PLUGINS: &str = "`+sample+`";`, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 20 || got[0].ID != "p01" || got[19].ID != "p20" {
			t.Fatalf("unexpected plugins: %+v", got)
		}
	})
	t.Run("dockerfile standalone ENV", func(t *testing.T) {
		dockerfile := "FROM debian:bookworm-slim\nENV ENABLED_PLUGINS=" + sample + "\nENV CACHE_PATH=/app/cache\n"
		got, err := extractPlugins("// no DEFAULT_PLUGINS constant", dockerfile)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 20 || got[0].ID != "p01" || got[19].ID != "p20" {
			t.Fatalf("unexpected plugins: %+v", got)
		}
	})
	t.Run("dockerfile multiline ENV", func(t *testing.T) {
		dockerfile := "ENV CACHE_PATH=/app/cache \\\n    ENABLED_PLUGINS=" + sample + " \\\n    PORT=8888\n"
		got, err := extractPlugins("", dockerfile)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 20 || got[0].ID != "p01" || got[19].ID != "p20" {
			t.Fatalf("unexpected plugins: %+v", got)
		}
	})
	t.Run("missing everywhere", func(t *testing.T) {
		if _, err := extractPlugins("", "FROM scratch\n"); err == nil {
			t.Fatal("expected error when no default plugin list is present")
		}
	})
}
