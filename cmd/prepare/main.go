// prepare fetches the pinned upstream Rust PanSou engine and packages a self-contained helper.
// End users never run this command or need a Rust toolchain.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

const rustToolchain = "1.100.0"

var revision = "8e0ae2d92d3055a0fe7b37c73f40153f96571cf4"

type plugin struct {
	ID  string   `json:"id"`
	Env []string `json:"env,omitempty"`
}
type catalog struct {
	Revision string    `json:"revision"`
	BuiltAt  time.Time `json:"built_at,omitempty"`
	Plugins  []plugin  `json:"plugins"`
}

func main() {
	target := flag.String("platform", runtime.GOOS+"/"+runtime.GOARCH, "comma-separated darwin/arm64,darwin/amd64,windows/amd64")
	flag.StringVar(&revision, "revision", revision, "exact upstream commit for an independent engine release")
	flag.Parse()
	if !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(revision) {
		fmt.Fprintln(os.Stderr, "revision must be a full commit SHA")
		os.Exit(1)
	}
	if err := prepare(*target); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(dir string, env []string, command string, args ...string) error {
	c := exec.Command(command, args...)
	c.Dir = dir
	c.Env = env
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	return c.Run()
}

func rustTarget(platform string) (triple, osName, archName, binaryName string, err error) {
	switch platform {
	case "darwin/arm64":
		return "aarch64-apple-darwin", "darwin", "arm64", "pansou", nil
	case "darwin/amd64":
		return "x86_64-apple-darwin", "darwin", "amd64", "pansou", nil
	case "windows/amd64":
		return "x86_64-pc-windows-msvc", "windows", "amd64", "pansou.exe", nil
	default:
		return "", "", "", "", fmt.Errorf("unsupported platform %s", platform)
	}
}

func extractPlugins(configSource, dockerfileSource string) ([]plugin, error) {
	var rawList string
	if match := regexp.MustCompile(`pub const DEFAULT_PLUGINS:\s*&str\s*=\s*"([^"]+)";`).FindStringSubmatch(configSource); len(match) == 2 {
		rawList = match[1]
	} else if match := regexp.MustCompile(`(?m)(?:^ENV\s+|^\s+)ENABLED_PLUGINS="?([a-zA-Z0-9_,-]+)"?(?:\s|\\|$)`).FindStringSubmatch(dockerfileSource); len(match) == 2 {
		rawList = match[1]
	} else {
		return nil, fmt.Errorf("upstream default plugins not found in config.rs or Dockerfile")
	}
	seen := map[string]bool{}
	var plugins []plugin
	for _, raw := range strings.Split(rawList, ",") {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		plugins = append(plugins, plugin{ID: id})
	}
	slices.SortFunc(plugins, func(a, b plugin) int { return strings.Compare(a.ID, b.ID) })
	if len(plugins) < 20 {
		return nil, fmt.Errorf("incomplete upstream catalog (%d plugins)", len(plugins))
	}
	return plugins, nil
}

func replaceOnce(content, target, replacement, label string) (string, error) {
	if count := strings.Count(content, target); count != 1 {
		return "", fmt.Errorf("upstream desktop patch does not apply (%s: matched %d times)", label, count)
	}
	return strings.Replace(content, target, replacement, 1), nil
}

func writeIfChanged(path string, data []byte, perm os.FileMode) error {
	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, data) {
		return nil
	}
	return os.WriteFile(path, data, perm)
}

func applyDesktopPatches(root, source string) error {
	// 1. Keep user-configured empty TG channels instead of falling back to upstream defaults.
	configBytes, err := exec.Command("git", "-C", source, "show", revision+":crates/pansou-core/src/config.rs").Output()
	if err != nil {
		return fmt.Errorf("read upstream config.rs: %w", err)
	}
	configPatched, err := replaceOnce(
		string(configBytes),
		"        if channels.is_empty() {\n            channels.push(\"tgsearchers7\".into());\n        }",
		"        if channels.is_empty() && env::var(\"PANREEL_MANAGED\").as_deref() != Ok(\"1\") {\n            channels.push(\"tgsearchers7\".into());\n        }",
		"empty-channel gate",
	)
	if err != nil {
		return err
	}
	if err = writeIfChanged(filepath.Join(source, "crates", "pansou-core", "src", "config.rs"), []byte(configPatched), 0644); err != nil {
		return err
	}

	// 2. Expose cache/in-flight progress snapshot API on pansou-service.
	serviceLibBytes, err := exec.Command("git", "-C", source, "show", revision+":crates/pansou-service/src/lib.rs").Output()
	if err != nil {
		return fmt.Errorf("read upstream pansou-service/src/lib.rs: %w", err)
	}
	serviceLib, err := replaceOnce(
		string(serviceLibBytes),
		"mod view;",
		"mod panreel_desktop;\nmod view;",
		"pansou-service module",
	)
	if err != nil {
		return err
	}
	if err = writeIfChanged(filepath.Join(source, "crates", "pansou-service", "src", "lib.rs"), []byte(serviceLib), 0644); err != nil {
		return err
	}
	servicePatch, err := os.ReadFile(filepath.Join(root, "buildtools", "pansou-desktop-service.rs.txt"))
	if err != nil {
		return err
	}
	if err = writeIfChanged(filepath.Join(source, "crates", "pansou-service", "src", "panreel_desktop.rs"), servicePatch, 0644); err != nil {
		return err
	}

	// 3. Add loopback bind, bearer auth, identity/snapshot routes, and parent-EOF shutdown to pansou-server.
	serverMainBytes, err := exec.Command("git", "-C", source, "show", revision+":crates/pansou-server/src/main.rs").Output()
	if err != nil {
		return fmt.Errorf("read upstream pansou-server/src/main.rs: %w", err)
	}
	serverMain := string(serverMainBytes)
	edits := []struct{ target, replacement, label string }{
		{
			target:      "mod management;",
			replacement: "mod management;\nmod panreel_desktop;",
			label:       "server module declaration",
		},
		{
			target:      "        .route(\"/api/auth/logout\", post(auth::logout))\n        .layer(Extension(auth))",
			replacement: "        .route(\"/api/auth/logout\", post(auth::logout))\n        .route(\"/api/panreel\", get(panreel_desktop::identity))\n        .route(\"/api/panreel/search/snapshot\", post(panreel_desktop::snapshot))\n        .layer(Extension(auth))",
			label:       "desktop routes",
		},
		{
			target:      "        .layer(DefaultBodyLimit::max(1 << 20))\n        .layer(middleware::from_fn(cors));",
			replacement: "        .layer(DefaultBodyLimit::max(1 << 20))\n        .layer(middleware::from_fn(cors))\n        .layer(middleware::from_fn(panreel_desktop::authorize));",
			label:       "bearer auth middleware",
		},
		{
			target:      "    let host = if local_test {\n        Ipv4Addr::LOCALHOST\n    } else {\n        Ipv4Addr::UNSPECIFIED\n    };",
			replacement: "    let host = if local_test || panreel_desktop::managed() {\n        Ipv4Addr::LOCALHOST\n    } else {\n        Ipv4Addr::UNSPECIFIED\n    };",
			label:       "loopback bind",
		},
		{
			target:      "async fn stop() {\n    #[cfg(unix)]\n    if let Ok(mut term) = tokio::signal::unix::signal(tokio::signal::unix::SignalKind::terminate())\n    {\n        tokio::select! {_=term.recv()=>(),_=tokio::signal::ctrl_c()=>()}\n        return;\n    }\n    let _ = tokio::signal::ctrl_c().await;\n}",
			replacement: "async fn stop() {\n    #[cfg(unix)]\n    if let Ok(mut term) = tokio::signal::unix::signal(tokio::signal::unix::SignalKind::terminate())\n    {\n        tokio::select! {_=term.recv()=>(),_=tokio::signal::ctrl_c()=>(),_=panreel_desktop::parent_eof()=>()}\n        return;\n    }\n    tokio::select! {_=tokio::signal::ctrl_c()=>(),_=panreel_desktop::parent_eof()=>()}\n}",
			label:       "parent stdin EOF lifetime",
		},
	}
	for _, edit := range edits {
		serverMain, err = replaceOnce(serverMain, edit.target, edit.replacement, edit.label)
		if err != nil {
			return err
		}
	}
	if err = writeIfChanged(filepath.Join(source, "crates", "pansou-server", "src", "main.rs"), []byte(serverMain), 0644); err != nil {
		return err
	}
	serverPatch, err := os.ReadFile(filepath.Join(root, "buildtools", "pansou-desktop-server.rs.txt"))
	if err != nil {
		return err
	}
	serverPatch = []byte(strings.ReplaceAll(string(serverPatch), "PANREEL_ENGINE_REVISION", revision))
	return writeIfChanged(filepath.Join(source, "crates", "pansou-server", "src", "panreel_desktop.rs"), serverPatch, 0644)
}

func copyExecutable(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0755)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err = out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

func prepare(targets string) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	cache := filepath.Join(root, ".cache", "pansou")
	source := filepath.Join(cache, "source")
	if err = os.MkdirAll(cache, 0755); err != nil {
		return err
	}
	if _, err = os.Stat(filepath.Join(source, ".git")); os.IsNotExist(err) {
		if err = run(root, nil, "git", "init", source); err != nil {
			return err
		}
		if err = run(source, nil, "git", "remote", "add", "origin", "https://github.com/fish2018/pansou.git"); err != nil {
			return err
		}
	}
	if err = checkoutRevision(source, revision); err != nil {
		return err
	}
	configBytes, err := exec.Command("git", "-C", source, "show", revision+":crates/pansou-core/src/config.rs").Output()
	if err != nil {
		return fmt.Errorf("read upstream config.rs: %w", err)
	}
	dockerfileBytes, _ := exec.Command("git", "-C", source, "show", revision+":Dockerfile").Output()
	plugins, err := extractPlugins(string(configBytes), string(dockerfileBytes))
	if err != nil {
		return err
	}
	commitTimeBytes, err := exec.Command("git", "-C", source, "show", "-s", "--format=%cI", revision).Output()
	if err != nil {
		return fmt.Errorf("read upstream commit timestamp: %w", err)
	}
	builtAt, err := time.Parse(time.RFC3339, strings.TrimSpace(string(commitTimeBytes)))
	if err != nil {
		return fmt.Errorf("parse upstream commit timestamp: %w", err)
	}
	// Channels are supplied only by the user; do not import upstream's
	// default channel list into the desktop catalog.
	c := catalog{Revision: revision, BuiltAt: builtAt.UTC(), Plugins: plugins}
	data, _ := json.MarshalIndent(c, "", "  ")
	data = append(data, '\n')
	if err = os.MkdirAll(filepath.Join(root, "internal", "catalog"), 0755); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(root, "internal", "catalog", "catalog.json"), data, 0644); err != nil {
		return err
	}
	if err = applyDesktopPatches(root, source); err != nil {
		return err
	}
	cargoHome := filepath.Join(cache, "cargo")
	targetDir := filepath.Join(cache, "target")
	for _, target := range strings.Split(targets, ",") {
		target = strings.TrimSpace(target)
		if target == "" {
			continue
		}
		triple, osName, archName, binaryName, err := rustTarget(target)
		if err != nil {
			return err
		}
		dir := filepath.Join(root, "resources", osName+"-"+archName, "bin")
		if err = os.MkdirAll(dir, 0755); err != nil {
			return err
		}
		env := append(
			os.Environ(),
			"RUSTUP_TOOLCHAIN="+rustToolchain,
			"CARGO_HOME="+cargoHome,
			"CARGO_TARGET_DIR="+targetDir,
		)
		if osName == "darwin" {
			env = append(env, "MACOSX_DEPLOYMENT_TARGET=13.0")
		}
		fmt.Printf("Building bundled PanSou (Rust) for %s (%d plugins, user-configured channels)…\n", target, len(c.Plugins))
		if err = run(source, env, "cargo", "build", "--locked", "--release", "--bin", "pansou", "--target", triple); err != nil {
			return err
		}
		built := filepath.Join(targetDir, triple, "release", binaryName)
		if err = copyExecutable(built, filepath.Join(dir, binaryName)); err != nil {
			return err
		}
	}
	return nil
}
