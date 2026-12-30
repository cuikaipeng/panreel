package app

import (
	"time"

	"github.com/cuikaipeng/panreel/internal/model"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	topBarH          = 46
	sidebarW         = 204
	windowBackground = "light-dark(#f3f5f9, #0e121a)"
)

// Adaptive surface tokens that follow light/dark automatically without bindings.
var (
	sidebarBg     = s.LightDark(s.Hex("#f3f5f9"), s.Hex("#0e121a"))
	workspaceBg   = s.LightDark(s.Hex("#ffffff"), s.Hex("#141923"))
	elevatedBg    = s.LightDark(s.Hex("#f8fafc"), s.Hex("#1b2230"))
	elevatedHover = s.LightDark(s.Hex("#f1f5f9"), s.Hex("#232c3d"))
	subtleBorder  = s.LightDark(s.Hex("#e5eaf2"), s.Hex("#242e40"))
	strongBorder  = s.LightDark(s.Hex("#cbd5e1"), s.Hex("#36445d"))
	mutedInk      = s.LightDark(s.Hex("#64748b"), s.Hex("#94a3b8"))
	faintInk      = s.LightDark(s.Hex("#94a3b8"), s.Hex("#64748b"))
	codeBg        = s.LightDark(s.Hex("#eef4ff"), s.Hex("#1a2740"))
	successBg     = s.LightDark(s.Hex("#ecfdf3"), s.Hex("#0f2b1d"))
	warningBg     = s.LightDark(s.Hex("#fffbeb"), s.Hex("#2e220b"))
	dangerBg      = s.LightDark(s.Hex("#fef2f2"), s.Hex("#2f1517"))
	cardShadow    = s.LightDark(s.RGBA(15, 23, 42, 0.055), s.RGBA(0, 0, 0, 0.28))
	heroShadow    = s.LightDark(s.RGBA(15, 23, 42, 0.08), s.RGBA(0, 0, 0, 0.36))
)

// Accent presets with balanced light/dark contrast.
type accentSpec struct {
	light, dark     s.Color
	lightOn, darkOn s.Color
}

var accentSpecs = map[string]accentSpec{
	model.DefaultAccent: {s.Hex("#3b6ee8"), s.Hex("#6ea1ff"), s.Hex("#ffffff"), s.Hex("#0b162c")},
	"Teal":              {s.Hex("#0d9488"), s.Hex("#2dd4bf"), s.Hex("#ffffff"), s.Hex("#062321")},
	"Blue":              {s.Hex("#2563eb"), s.Hex("#60a5fa"), s.Hex("#ffffff"), s.Hex("#0b1936")},
	"Violet":            {s.Hex("#7c3aed"), s.Hex("#a78bfa"), s.Hex("#ffffff"), s.Hex("#1b1038")},
	"Green":             {s.Hex("#059669"), s.Hex("#34d399"), s.Hex("#ffffff"), s.Hex("#06261a")},
	"Orange":            {s.Hex("#d97706"), s.Hex("#fbbf24"), s.Hex("#ffffff"), s.Hex("#2a1704")},
	"Red":               {s.Hex("#dc2626"), s.Hex("#f87171"), s.Hex("#ffffff"), s.Hex("#2e0c0c")},
	"Pink":              {s.Hex("#db2777"), s.Hex("#f472b6"), s.Hex("#ffffff"), s.Hex("#2e0b1d")},
}

func accentSwatchColor(name string, dark bool) s.Color {
	spec, ok := accentSpecs[name]
	if !ok {
		spec = accentSpecs[model.DefaultAccent]
	}
	if dark {
		return spec.dark
	}
	return spec.light
}

func buildThemes(accentName string) (light, dark *ui.Theme) {
	spec, ok := accentSpecs[accentName]
	if !ok {
		spec = accentSpecs[model.DefaultAccent]
	}

	l := *ui.LightTheme()
	l.Dark = false
	l.Background = s.Hex("#ffffff")
	l.Surface = s.Hex("#f8fafc")
	l.SurfaceHover = s.Hex("#f1f5f9")
	l.SurfacePressed = s.Hex("#e2e8f0")
	l.Border = s.Hex("#e5eaf2")
	l.BorderStrong = s.Hex("#cbd5e1")
	l.Text = s.Hex("#0f172a")
	l.TextMuted = s.Hex("#526075")
	l.Accent = spec.light
	l.AccentHover = spec.light.Mix(s.Hex("#000000"), 0.08)
	l.AccentPressed = spec.light.Mix(s.Hex("#000000"), 0.16)
	l.AccentText = spec.lightOn
	l.Selection = spec.light.Alpha(0.13)
	l.Focus = spec.light.Alpha(0.55)
	l.Danger = s.Hex("#dc2626")
	l.Warning = s.Hex("#d97706")
	l.Success = s.Hex("#16a34a")
	l.Inverse = s.Hex("#0f172a")
	l.InverseText = s.Hex("#f8fafc")
	l.Scrollbar = s.Hex("#94a3b8").Alpha(0.45)
	l.Radius = 8
	l.FontSize = 13
	l.Spacing = 4

	d := *ui.DarkTheme()
	d.Dark = true
	d.Background = s.Hex("#141923")
	d.Surface = s.Hex("#1b2230")
	d.SurfaceHover = s.Hex("#232c3d")
	d.SurfacePressed = s.Hex("#2c374d")
	d.Border = s.Hex("#242e40")
	d.BorderStrong = s.Hex("#384660")
	d.Text = s.Hex("#f1f5f9")
	d.TextMuted = s.Hex("#94a3b8")
	d.Accent = spec.dark
	d.AccentHover = spec.dark.Mix(s.Hex("#ffffff"), 0.08)
	d.AccentPressed = spec.dark.Mix(s.Hex("#ffffff"), 0.16)
	d.AccentText = spec.darkOn
	d.Selection = spec.dark.Alpha(0.18)
	d.Focus = spec.dark.Alpha(0.55)
	d.Danger = s.Hex("#f87171")
	d.Warning = s.Hex("#fbbf24")
	d.Success = s.Hex("#4ade80")
	d.Inverse = s.Hex("#f1f5f9")
	d.InverseText = s.Hex("#0f172a")
	d.Scrollbar = s.Hex("#64748b").Alpha(0.48)
	d.Radius = 8
	d.FontSize = 13
	d.Spacing = 4

	return &l, &d
}

// Per-drive badge colors for instant visual scanning across 14 drive types.
type driveTone struct {
	bg, fg, dot s.Color
}

var driveTones = map[string]driveTone{
	"baidu":   {s.LightDark(s.Hex("#e8f2ff"), s.Hex("#17263f")), s.LightDark(s.Hex("#1d5bd6"), s.Hex("#7cb2ff")), s.Hex("#2b72ff")},
	"aliyun":  {s.LightDark(s.Hex("#f1ecff"), s.Hex("#241b3d")), s.LightDark(s.Hex("#6d38e8"), s.Hex("#b794ff")), s.Hex("#7c4dff")},
	"quark":   {s.LightDark(s.Hex("#e6f6ff"), s.Hex("#132a3c")), s.LightDark(s.Hex("#0b76c2"), s.Hex("#63c5ff")), s.Hex("#0ea5e9")},
	"guangya": {s.LightDark(s.Hex("#eef2ff"), s.Hex("#1b2140")), s.LightDark(s.Hex("#4338ca"), s.Hex("#93a5ff")), s.Hex("#6366f1")},
	"tianyi":  {s.LightDark(s.Hex("#e7f7f5"), s.Hex("#122c2a")), s.LightDark(s.Hex("#0f766e"), s.Hex("#5eead4")), s.Hex("#14b8a6")},
	"uc":      {s.LightDark(s.Hex("#fff3e6"), s.Hex("#362210")), s.LightDark(s.Hex("#c2590a"), s.Hex("#ffb067")), s.Hex("#f97316")},
	"mobile":  {s.LightDark(s.Hex("#e6f8f0"), s.Hex("#112d21")), s.LightDark(s.Hex("#0e7d51"), s.Hex("#6ee7b7")), s.Hex("#10b981")},
	"115":     {s.LightDark(s.Hex("#fef3e2"), s.Hex("#33230f")), s.LightDark(s.Hex("#b45309"), s.Hex("#fcd34d")), s.Hex("#f59e0b")},
	"pikpak":  {s.LightDark(s.Hex("#ede9fe"), s.Hex("#231c3d")), s.LightDark(s.Hex("#5b21b6"), s.Hex("#c4b5fd")), s.Hex("#8b5cf6")},
	"xunlei":  {s.LightDark(s.Hex("#e6f0ff"), s.Hex("#15243d")), s.LightDark(s.Hex("#1d4ed8"), s.Hex("#7da8ff")), s.Hex("#3b82f6")},
	"123":     {s.LightDark(s.Hex("#eafbf1"), s.Hex("#122c1d")), s.LightDark(s.Hex("#15803d"), s.Hex("#6ee79c")), s.Hex("#22c55e")},
	"magnet":  {s.LightDark(s.Hex("#ffeef2"), s.Hex("#36151f")), s.LightDark(s.Hex("#be123c"), s.Hex("#fda4af")), s.Hex("#f43f5e")},
	"ed2k":    {s.LightDark(s.Hex("#f1f5f9"), s.Hex("#1f2735")), s.LightDark(s.Hex("#475569"), s.Hex("#cbd5e1")), s.Hex("#64748b")},
	"others":  {s.LightDark(s.Hex("#f3f4f6"), s.Hex("#202632")), s.LightDark(s.Hex("#4b5563"), s.Hex("#cbd5e1")), s.Hex("#94a3b8")},
}

func toneForDrive(drive string) driveTone {
	if t, ok := driveTones[drive]; ok {
		return t
	}
	return driveTones["others"]
}

// Reusable animations and style bundles (decoded once at startup).
var (
	quickColorTr = &ui.Transition{
		Animation: ui.Animation{Duration: 130 * time.Millisecond, Ease: ui.EaseOut},
		Colors:    true,
		Opacity:   true,
	}
	hoverCardTr = &ui.Transition{
		Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut},
		Colors:    true,
		Shadow:    true,
	}

	surfaceCardStyle = s.Of(
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(subtleBorder),
		s.Radius(12),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: cardShadow}),
	)

	softCardStyle = s.Of(
		s.Background(elevatedBg),
		s.BorderWidth(1),
		s.BorderColor(subtleBorder),
		s.Radius(12),
	)

	ghostBtnStyle = s.Of(
		s.Height(32),
		s.Padding(0, 12),
		s.Radius(8),
		s.Background(s.Transparent),
		s.BorderWidth(1),
		s.BorderColor(s.Transparent),
		s.TextColor(s.Palette.TextMuted),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(elevatedHover), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text)),
		s.Disabled(s.Opacity(0.45)),
		ui.Animate(quickColorTr),
	)

	secondaryBtnStyle = s.Of(
		s.Height(34),
		s.Padding(0, 14),
		s.Radius(8),
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(subtleBorder),
		s.TextColor(s.Palette.Text),
		s.FontWeight(s.Medium),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(elevatedHover), s.BorderColor(strongBorder)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
		s.Disabled(s.Opacity(0.45)),
		ui.Animate(quickColorTr),
	)

	primaryBtnStyle = s.Of(
		s.Height(34),
		s.Padding(0, 16),
		s.Radius(8),
		s.Background(s.Palette.Accent),
		s.BorderWidth(1),
		s.BorderColor(s.Transparent),
		s.TextColor(s.Palette.AccentText),
		s.FontWeight(s.Semibold),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.AccentHover)),
		s.Pressed(s.Background(s.Palette.AccentPressed)),
		s.Disabled(s.Opacity(0.45)),
		ui.Animate(quickColorTr),
	)

	chipBtnStyle = s.Of(
		s.Height(28),
		s.Padding(0, 11),
		s.Radius(999),
		s.Background(elevatedBg),
		s.BorderWidth(1),
		s.BorderColor(subtleBorder),
		s.TextColor(s.Palette.TextMuted),
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(elevatedHover), s.BorderColor(strongBorder), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
		ui.Animate(quickColorTr),
	)

	iconBtnStyle = s.Of(
		s.Width(30),
		s.Height(30),
		s.Radius(8),
		s.Background(s.Transparent),
		s.BorderWidth(1),
		s.BorderColor(s.Transparent),
		s.TextColor(s.Palette.TextMuted),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(elevatedHover), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text)),
		s.Disabled(s.Opacity(0.4)),
		ui.Animate(quickColorTr),
	)

	rowActionBtnStyle = s.Of(
		s.Width(28),
		s.Height(28),
		s.Radius(7),
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(subtleBorder),
		s.TextColor(s.Palette.TextMuted),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(elevatedHover), s.BorderColor(strongBorder), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
		ui.Animate(quickColorTr),
	)

	inputFieldStyle = s.Of(
		s.Height(36),
		s.Radius(9),
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(subtleBorder),
		s.FocusWithin(s.BorderColor(s.Palette.Accent)),
		s.Invalid(s.BorderColor(s.Palette.Danger)),
		ui.Animate(quickColorTr),
	)

	selectControlStyle = s.Of(
		s.Height(32),
		s.Radius(8),
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(subtleBorder),
		s.Hover(s.Background(elevatedHover), s.BorderColor(strongBorder)),
		ui.Animate(quickColorTr),
	)

	mutedTextStyle = s.Of(s.FontSize(12.5), s.TextColor(mutedInk))
	labelTextStyle = s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(mutedInk))
)

// Lucide-style crisp vector icons (MIT/ISC; see resources/licenses/lucide.txt).
func iconSVG(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

var (
	searchIcon   = iconSVG(`<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>`)
	bookmarkIcon = iconSVG(`<path d="m19 21-7-4-7 4V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2z"/>`)
	historyIcon  = iconSVG(`<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l3 2"/>`)
	sourcesIcon  = iconSVG(`<ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v6c0 1.66 3.58 3 8 3s8-1.34 8-3V5"/><path d="M4 11v6c0 1.66 3.58 3 8 3s8-1.34 8-3v-6"/>`)
	settingsIcon = iconSVG(`<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>`)
	checkIcon    = iconSVG(`<path d="m5 12 4.5 4.5L19 7"/>`)
	alertIcon    = iconSVG(`<circle cx="12" cy="12" r="9"/><path d="M12 8v4m0 4h.01"/>`)
	updateIcon   = iconSVG(`<path d="M12 3v12m-4-4 4 4 4-4"/><path d="M5 17v2a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-2"/>`)
	engineIcon   = iconSVG(`<rect x="6" y="6" width="12" height="12" rx="2"/><path d="M9 2v4m6-4v4M9 18v4m6-4v4M2 9h4m-4 6h4m12-6h4m-4 6h4"/><rect x="10" y="10" width="4" height="4" rx="0.5"/>`)
	copyIcon     = iconSVG(`<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`)
	externalIcon = iconSVG(`<path d="M15 3h6v6"/><path d="M10 14 21 3"/><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>`)
	refreshIcon  = iconSVG(`<path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v6h-6"/>`)
	stopIcon     = iconSVG(`<rect x="6" y="6" width="12" height="12" rx="2"/>`)
	trashIcon    = iconSVG(`<path d="M3 6h18"/><path d="M8 6V4a1 1 0 0 1 1-1h6a1 1 0 0 1 1 1v2"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/>`)
	keyIcon      = iconSVG(`<circle cx="8" cy="15" r="4"/><path d="m10.85 12.15 8.15-8.15"/><path d="m15 7 3 3"/><path d="m18 4 2 2"/>`)
	bellIcon     = iconSVG(`<path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/>`)
	folderIcon   = iconSVG(`<path d="M4 20h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.93a2 2 0 0 1-1.66-.9l-.82-1.2A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13c0 1.1.9 2 2 2Z"/>`)
	sparklesIcon = iconSVG(`<path d="m12 3-1.9 5.8a2 2 0 0 1-1.3 1.3L3 12l5.8 1.9a2 2 0 0 1 1.3 1.3L12 21l1.9-5.8a2 2 0 0 1 1.3-1.3L21 12l-5.8-1.9a2 2 0 0 1-1.3-1.3Z"/>`)
	sunIcon      = iconSVG(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M4.93 4.93l1.41 1.41m11.32 11.32 1.41 1.41M2 12h2m16 0h2M4.93 19.07l1.41-1.41m11.32-11.32 1.41-1.41"/>`)
	moonIcon     = iconSVG(`<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>`)
	monitorIcon  = iconSVG(`<rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8m-4-4v4"/>`)
	minimizeIcon = iconSVG(`<path d="M5 12h14"/>`)
	maximizeIcon = iconSVG(`<rect x="5" y="5" width="14" height="14" rx="1.5"/>`)
	restoreIcon  = iconSVG(`<path d="M9 5h10v10M5 9h10v10H5z"/>`)
	closeIcon    = iconSVG(`<path d="m6 6 12 12M6 18 18 6"/>`)
	filterIcon   = iconSVG(`<path d="M3 6h18M7 12h10M10 18h4"/>`)
	lockIcon     = iconSVG(`<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>`)
)

func actionBtn(label any, primary bool) ui.Element {
	st := secondaryBtnStyle
	if primary {
		st = primaryBtnStyle
	}
	b := ui.ButtonBase().Style(st)
	switch v := label.(type) {
	case string:
		b.Label(v).Children(func() { ui.Text(v).Style(s.FontSize(13), s.SingleLine(true)) })
	case func() string:
		b.Label(v).Children(func() { ui.Text(v).Style(s.FontSize(13), s.SingleLine(true)) })
	}
	return b
}

func drivePill(drive string, label any) ui.Element {
	tone := toneForDrive(drive)
	return ui.Row().Style(
		s.Padding(3, 8),
		s.Radius(6),
		s.Background(tone.bg),
		s.Gap(5),
		s.Align(s.Center),
		s.NoShrink(true),
	).Children(func() {
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(tone.dot), s.NoShrink(true))
		switch v := label.(type) {
		case string:
			ui.Text(v).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(tone.fg), s.SingleLine(true))
		case func() string:
			ui.Text(v).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(tone.fg), s.SingleLine(true))
		}
	})
}

func statusPill(text any, fg, bg s.Color) ui.Element {
	el := ui.Row().Style(
		s.Padding(3, 8),
		s.Radius(6),
		s.Background(bg),
		s.Align(s.Center),
		s.NoShrink(true),
	)
	switch v := text.(type) {
	case string:
		el.Children(func() {
			ui.Text(v).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(fg), s.SingleLine(true))
		})
	case func() string:
		el.Children(func() {
			ui.Text(v).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(fg), s.SingleLine(true))
		})
	}
	return el
}

func metaTag(text any) ui.Element {
	return ui.Box().Style(
		s.Padding(2, 7),
		s.Radius(5),
		s.Background(elevatedBg),
		s.BorderWidth(1),
		s.BorderColor(subtleBorder),
		s.NoShrink(true),
	).Children(func() {
		switch v := text.(type) {
		case string:
			ui.Text(v).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(mutedInk), s.SingleLine(true))
		case func() string:
			ui.Text(v).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(mutedInk), s.SingleLine(true))
		}
	})
}
