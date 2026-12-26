package nativeui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (c *Controller) actionButton(label string, click func()) {
	c.pillButton(func() string { return c.t(label) }, click)
}
func (c *Controller) formField(label string, value *ui.Signal[string]) {
	ui.Row().Style(s.Width(s.Fill), s.Height(U36), s.Align(s.Center), s.Gap(U8)).Children(func() {
		ui.Text(func() string { return c.t(label) }).Style(s.Width(116), s.FontSize(FsUI), s.TextColor(ColTextSecondary))
		ui.TextInput(value).Style(s.Grow(1), s.Height(U32), s.Padding(0, U10), s.Background(ColInputBg), s.Radius(U10), s.FontSize(FsUI))
	})
}
