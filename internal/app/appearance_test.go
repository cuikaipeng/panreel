package app

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/cuikaipeng/panreel/internal/model"
	"github.com/egoist/mygo/ui"
)

func TestModernControlsContrastAndReactiveHygiene(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		for _, lang := range []string{"zh-Hans", "en"} {
			t.Run(theme+"/"+lang, func(t *testing.T) {
				a := newApp()
				a.prefs.Theme, a.prefs.Language = theme, lang
				a.syncPrefsSignals()
				a.online.Set(true)
				a.settings.Channels = []string{"example_channel"}
				a.restoreDraft()
				tt := ui.NewTesterWith(a.view, 1080, 700, ui.TesterOptions{Dark: theme == "dark"})
				t.Cleanup(tt.Close)

				spec := accentSpecs[model.DefaultAccent]
				ink := spec.lightOn
				if theme == "dark" {
					ink = spec.darkOn
				}

				btn, ok := tt.AccessByRole(ui.RoleButton, a.tr("搜索"))
				if !ok || btn.Offscreen {
					t.Fatalf("search button missing: %+v", btn)
				}
				center := ui.Point{X: btn.Bounds.X + btn.Bounds.W/2, Y: btn.Bounds.Y + btn.Bounds.H/2}
				for _, state := range []string{"normal", "hover", "pressed"} {
					switch state {
					case "hover":
						tt.MoveTo(center)
						tt.Advance(200 * time.Millisecond)
					case "pressed":
						tt.Press(center, 0)
						tt.Advance(200 * time.Millisecond)
					}
					cur, ok := tt.AccessByRole(ui.RoleButton, a.tr("搜索"))
					if !ok || cur.Bounds != btn.Bounds || cur.Offscreen {
						t.Fatalf("search button %s changed bounds or disappeared", state)
					}
					img, r := tt.Image(), cur.Bounds
					bg := img.RGBAAt(int(r.X+4), int(r.Y+r.H/2))
					fg := color.RGBA{R: ink.R, G: ink.G, B: ink.B, A: 255}
					if ratio := renderedContrast(fg, bg); ratio < 4.5 {
						t.Fatalf("%s primary button contrast %.2f:1 (bg=%v fg=%v)", state, ratio, bg, fg)
					}
				}
				tt.CancelPress()
				assertCleanReactive(t, tt)
			})
		}
	}
}

func renderedContrast(a, b color.RGBA) float64 {
	luminance := func(c color.RGBA) float64 {
		linear := func(v uint8) float64 {
			s := float64(v) / 255
			if s <= .04045 {
				return s / 12.92
			}
			return math.Pow((s+.055)/1.055, 2.4)
		}
		return .2126*linear(c.R) + .7152*linear(c.G) + .0722*linear(c.B)
	}
	x, y := luminance(a), luminance(b)
	return (math.Max(x, y) + .05) / (math.Min(x, y) + .05)
}
