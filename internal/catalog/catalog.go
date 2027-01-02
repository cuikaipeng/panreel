package catalog

import (
	_ "embed"
	"encoding/json"
	"slices"
	"sync/atomic"
	"time"
)

//go:embed catalog.json
var raw []byte

type Plugin struct {
	ID  string   `json:"id"`
	Env []string `json:"env,omitempty"`
}
type Catalog struct {
	Revision string    `json:"revision"`
	BuiltAt  time.Time `json:"built_at,omitempty"`
	Plugins  []Plugin  `json:"plugins"`
}

var Bundled = func() Catalog {
	var c Catalog
	if err := json.Unmarshal(raw, &c); err != nil {
		panic(err)
	}
	return c
}()

var active atomic.Pointer[Catalog]

func Current() Catalog {
	if c := active.Load(); c != nil {
		return *c
	}
	return Bundled
}

// Catalogs are immutable once published, including their nested slices.
func SetCurrent(c Catalog) {
	copy := Catalog{
		Revision: c.Revision,
		BuiltAt:  c.BuiltAt,
		Plugins:  make([]Plugin, len(c.Plugins)),
	}
	for i, p := range c.Plugins {
		copy.Plugins[i] = Plugin{ID: p.ID, Env: slices.Clone(p.Env)}
	}
	active.Store(&copy)
}

func PluginIDs() []string {
	return Current().PluginIDs()
}
func (c Catalog) PluginIDs() []string {
	out := make([]string, 0, len(c.Plugins))
	for _, p := range c.Plugins {
		out = append(out, p.ID)
	}
	return out
}
func (c Catalog) AllowedEnv() map[string]bool {
	out := map[string]bool{}
	for _, p := range c.Plugins {
		for _, v := range p.Env {
			out[v] = true
		}
	}
	return out
}

type Drive struct{ ID, Name string }

var Drives = []Drive{{"baidu", "百度网盘"}, {"aliyun", "阿里云盘"}, {"quark", "夸克网盘"}, {"guangya", "光鸭云盘"}, {"tianyi", "天翼云盘"}, {"uc", "UC 网盘"}, {"mobile", "移动云盘"}, {"115", "115 网盘"}, {"pikpak", "PikPak"}, {"xunlei", "迅雷网盘"}, {"123", "123 云盘"}, {"magnet", "磁力链接"}, {"ed2k", "电驴链接"}, {"others", "其他链接"}}

func DriveIDs() []string {
	ids := make([]string, len(Drives))
	for i, d := range Drives {
		ids[i] = d.ID
	}
	return ids
}

var driveNames = func() map[string]string {
	m := make(map[string]string, len(Drives))
	for _, d := range Drives {
		m[d.ID] = d.Name
	}
	return m
}()

func HasDrive(id string) bool {
	_, ok := driveNames[id]
	return ok
}

func DriveName(id string) string {
	if name, ok := driveNames[id]; ok {
		return name
	}
	return id
}
