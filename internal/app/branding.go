package app

import (
	_ "embed"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/logo.png
var logoPNG []byte

var logoBitmap = func() *ui.Bitmap {
	img, err := ui.DecodeBitmap(logoPNG)
	if err != nil {
		panic("invalid embedded PanReel logo: " + err.Error())
	}
	return img
}()

func brandMark(size float32) ui.Element {
	return ui.Image(logoBitmap).Fit(ui.Contain).
		Label("PanReel").
		Style(s.Width(size), s.Height(size), s.NoShrink(true))
}
