// licenses collects notices for the exact Go modules and Rust crates used in both shipped apps.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const rustToolchain = "1.100.0"

var errNoLicense = errors.New("no license found")

type module struct {
	Path, Version, Dir string
	Main               bool
}
type pkg struct{ Module *module }

type cargoMetadata struct {
	WorkspaceMembers []string       `json:"workspace_members"`
	Packages         []cargoPackage `json:"packages"`
	Resolve          cargoResolve   `json:"resolve"`
}
type cargoPackage struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	Source       *string  `json:"source"`
	ManifestPath string   `json:"manifest_path"`
	License      string   `json:"license"`
	LicenseFile  string   `json:"license_file"`
	Authors      []string `json:"authors"`
	Repository   string   `json:"repository"`
}
type cargoResolve struct {
	Nodes []cargoNode `json:"nodes"`
}
type cargoNode struct {
	ID   string     `json:"id"`
	Deps []cargoDep `json:"deps"`
}
type cargoDep struct {
	Pkg      string         `json:"pkg"`
	DepKinds []cargoDepKind `json:"dep_kinds"`
}
type cargoDepKind struct {
	Kind *string `json:"kind"`
}

func main() {
	check := flag.Bool("check", false, "verify committed notices without changing them; fail on license or dependency drift")
	flag.Parse()
	if err := collect(*check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func collect(check bool) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	engineDir := filepath.Join(root, ".cache", "pansou", "source")
	files := map[string][]byte{}
	for source, name := range map[string]string{
		filepath.Join(root, "LICENSE"):                "PanReel-LICENSE.txt",
		filepath.Join(root, "THIRD_PARTY_NOTICES.md"): "NOTICE.txt",
		filepath.Join(engineDir, "LICENSE"):           "PanSou-LICENSE.txt",
	} {
		data, err := os.ReadFile(source)
		if err != nil {
			return fmt.Errorf("read license source (run cmd/prepare first): %w", err)
		}
		files[name] = data
	}
	engineNotices, err := moduleNotices(engineDir)
	if err != nil {
		return fmt.Errorf("PanSou: %w", err)
	}
	for name, data := range engineNotices {
		if name != "LICENSE" {
			files[filepath.Join("dependencies", "pansou", name)] = data
		}
	}

	// 1. Collect Go module dependencies for PanReel across all three desktop targets.
	modules := map[string]module{}
	for _, target := range []struct{ os, arch string }{{"darwin", "arm64"}, {"darwin", "amd64"}, {"windows", "amd64"}} {
		cmd := exec.Command("go", "list", "-deps", "-json", "./cmd/panreel")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+target.os, "GOARCH="+target.arch)
		data, err := cmd.Output()
		if err != nil {
			return fmt.Errorf("Go dependency inventory (%s/%s): %w", target.os, target.arch, err)
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		for {
			var p pkg
			if err = dec.Decode(&p); err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			if p.Module != nil && !p.Module.Main {
				modules[p.Module.Path+"@"+p.Module.Version] = *p.Module
			}
		}
	}
	goRoot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return err
	}
	rootPath := strings.TrimSpace(string(goRoot))
	goLicense, err := os.ReadFile(filepath.Join(rootPath, "LICENSE"))
	if os.IsNotExist(err) {
		goLicense, err = os.ReadFile(filepath.Join(filepath.Dir(rootPath), "LICENSE"))
	}
	if err != nil {
		return err
	}
	files["Go-LICENSE.txt"] = goLicense

	// 2. Collect Rust crate dependencies for bundled PanSou across all three desktop targets.
	rustEnv := append(os.Environ(),
		"RUSTUP_TOOLCHAIN="+rustToolchain,
		"CARGO_HOME="+filepath.Join(root, ".cache", "pansou", "cargo"),
	)
	crates := map[string]cargoPackage{}
	for _, triple := range []string{"aarch64-apple-darwin", "x86_64-apple-darwin", "x86_64-pc-windows-msvc"} {
		cmd := exec.Command("cargo", "metadata", "--manifest-path", filepath.Join(engineDir, "Cargo.toml"), "--format-version", "1", "--locked", "--filter-platform", triple)
		cmd.Dir = engineDir
		cmd.Env = rustEnv
		data, err := cmd.Output()
		if err != nil {
			return fmt.Errorf("Cargo dependency inventory (%s): %w", triple, err)
		}
		found, err := runtimeCrates(data, "pansou-server")
		if err != nil {
			return fmt.Errorf("Cargo dependency graph (%s): %w", triple, err)
		}
		for key, cp := range found {
			crates[key] = cp
		}
	}
	sysrootCmd := exec.Command("rustc", "--print", "sysroot")
	sysrootCmd.Env = rustEnv
	sysrootOut, err := sysrootCmd.Output()
	if err != nil {
		return fmt.Errorf("rustc sysroot: %w", err)
	}
	sysroot := strings.TrimSpace(string(sysrootOut))
	for src, dst := range map[string]string{
		filepath.Join(sysroot, "share", "doc", "rust", "licenses", "MIT.txt"):        "Rust-LICENSE-MIT.txt",
		filepath.Join(sysroot, "share", "doc", "rust", "licenses", "Apache-2.0.txt"): "Rust-LICENSE-APACHE.txt",
	} {
		data, err := os.ReadFile(src)
		if err != nil {
			return fmt.Errorf("read Rust stdlib license %s: %w", src, err)
		}
		files[dst] = data
	}

	// 3. Assemble dependency notices and index.
	goKeys := make([]string, 0, len(modules))
	for key := range modules {
		goKeys = append(goKeys, key)
	}
	sort.Strings(goKeys)
	crateKeys := make([]string, 0, len(crates))
	for key := range crates {
		crateKeys = append(crateKeys, key)
	}
	sort.Strings(crateKeys)

	var index strings.Builder
	index.WriteString("PanReel (Go) and bundled PanSou (Rust) — dependency notices\n\n")
	for _, key := range goKeys {
		m := modules[key]
		notices, err := moduleNotices(m.Dir)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		name := sanitizeDepDir(key)
		for rel, data := range notices {
			files[filepath.Join("dependencies", name, rel)] = data
		}
		fmt.Fprintf(&index, "%s (%d notice files)\n", key, len(notices))
	}
	for _, key := range crateKeys {
		cp := crates[key]
		notices, err := crateNotices(filepath.Dir(cp.ManifestPath), cp)
		if err != nil {
			return fmt.Errorf("cargo/%s: %w", key, err)
		}
		name := sanitizeDepDir("cargo/" + key)
		for rel, data := range notices {
			files[filepath.Join("dependencies", name, rel)] = data
		}
		fmt.Fprintf(&index, "cargo/%s (%d notice files)\n", key, len(notices))
	}
	files["DEPENDENCIES.txt"] = []byte(index.String())
	for name, data := range files {
		files[name] = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	}
	if err = syncNotices(filepath.Join(root, "resources", "licenses"), files, check); err != nil {
		return err
	}
	verb := "Collected"
	if check {
		verb = "Verified"
	}
	fmt.Printf("%s licenses for %d Go modules and %d Rust crates across all three desktop targets.\n", verb, len(goKeys), len(crateKeys))
	return nil
}

func sanitizeDepDir(key string) string {
	return strings.NewReplacer("/", "_", "\\", "_", ":", "_").Replace(key)
}

func runtimeCrates(metadataJSON []byte, rootPackageName string) (map[string]cargoPackage, error) {
	var meta cargoMetadata
	if err := json.Unmarshal(metadataJSON, &meta); err != nil {
		return nil, err
	}
	workspace := map[string]bool{}
	for _, id := range meta.WorkspaceMembers {
		workspace[id] = true
	}
	byID := map[string]cargoPackage{}
	rootID := ""
	for _, p := range meta.Packages {
		byID[p.ID] = p
		if p.Name == rootPackageName && workspace[p.ID] {
			rootID = p.ID
		}
	}
	if rootID == "" {
		return nil, fmt.Errorf("workspace package %q not found", rootPackageName)
	}
	nodes := map[string]cargoNode{}
	for _, n := range meta.Resolve.Nodes {
		nodes[n.ID] = n
	}
	seen := map[string]bool{rootID: true}
	queue := []string{rootID}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, dep := range nodes[cur].Deps {
			normal := len(dep.DepKinds) == 0
			for _, kind := range dep.DepKinds {
				if kind.Kind == nil {
					normal = true
					break
				}
			}
			if !normal || seen[dep.Pkg] {
				continue
			}
			seen[dep.Pkg] = true
			queue = append(queue, dep.Pkg)
		}
	}
	out := map[string]cargoPackage{}
	for id := range seen {
		p := byID[id]
		if workspace[id] || p.Source == nil || *p.Source == "" {
			continue
		}
		out[p.Name+"@"+p.Version] = p
	}
	return out, nil
}

func crateNotices(dir string, cp cargoPackage) (map[string][]byte, error) {
	notices, err := collectNotices(dir)
	if err == nil {
		return notices, nil
	}
	if !errors.Is(err, errNoLicense) {
		return nil, err
	}
	spdx := strings.TrimSpace(cp.License)
	if spdx == "" {
		return nil, errNoLicense
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Crate: %s %s\n", cp.Name, cp.Version)
	fmt.Fprintf(&b, "SPDX-License-Identifier: %s\n", spdx)
	if repo := strings.TrimSpace(cp.Repository); repo != "" {
		fmt.Fprintf(&b, "Repository: %s\n", repo)
	}
	if len(cp.Authors) > 0 {
		fmt.Fprintf(&b, "Authors: %s\n", strings.Join(cp.Authors, ", "))
	}
	b.WriteString("\nThis crate does not ship a standalone license text file in its published\ncrates.io archive; license terms are declared in its Cargo.toml manifest.\n")
	if notices == nil {
		notices = map[string][]byte{}
	}
	notices["LICENSE-METADATA.txt"] = []byte(b.String())
	return notices, nil
}

func isNotice(name string) bool {
	name = strings.ToLower(name)
	for _, prefix := range []string{"license", "licence", "notice", "copying", "copyright", "authors", "ofl"} {
		if name == prefix || strings.HasPrefix(name, prefix+".") || strings.HasPrefix(name, prefix+"-") {
			return true
		}
	}
	return false
}

func moduleNotices(dir string) (map[string][]byte, error) {
	return collectNotices(dir)
}

func collectNotices(dir string) (map[string][]byte, error) {
	files := map[string][]byte{}
	licenseFound := false
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "testdata" || d.Name() == "node_modules" || d.Name() == "target" {
				return filepath.SkipDir
			}
			return nil
		}
		if !isNotice(d.Name()) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > 1024*1024 {
			return fmt.Errorf("license is not a regular file of at most 1 MiB: %s", path)
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[rel] = data
		name := strings.ToLower(d.Name())
		if strings.HasPrefix(name, "license") || strings.HasPrefix(name, "licence") || strings.HasPrefix(name, "copying") || strings.HasPrefix(name, "ofl") {
			licenseFound = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !licenseFound {
		return files, errNoLicense
	}
	return files, nil
}

// Only generated dependency files are removed. Manually maintained attribution
// files (Kivrix, kero, icons) remain untouched. Check mode never writes anything.
func syncNotices(dest string, files map[string][]byte, check bool) error {
	var changed, stale []string
	for name, expected := range files {
		actual, err := os.ReadFile(filepath.Join(dest, name))
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err != nil || !bytes.Equal(actual, expected) {
			changed = append(changed, name)
		}
	}
	depDir := filepath.Join(dest, "dependencies")
	err := filepath.WalkDir(depDir, func(path string, d fs.DirEntry, err error) error {
		if os.IsNotExist(err) && path == depDir {
			return nil
		}
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dest, path)
		if err != nil {
			return err
		}
		if _, ok := files[rel]; !ok {
			stale = append(stale, rel)
		}
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(changed)
	sort.Strings(stale)
	if check && (len(changed) != 0 || len(stale) != 0) {
		return fmt.Errorf("license review required: %d missing/changed and %d obsolete notices; review upstream terms, run go run ./cmd/licenses, and commit the reviewed notices\nchanged: %s\nobsolete: %s", len(changed), len(stale), strings.Join(changed, ", "), strings.Join(stale, ", "))
	}
	for _, name := range changed {
		path := filepath.Join(dest, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(path, files[name], 0644); err != nil {
			return err
		}
	}
	for _, name := range stale {
		path := filepath.Join(dest, name)
		if err := os.Remove(path); err != nil {
			return err
		}
		for dir := filepath.Dir(path); dir != depDir; dir = filepath.Dir(dir) {
			if err := os.Remove(dir); err != nil {
				break
			}
		}
	}
	return nil
}
