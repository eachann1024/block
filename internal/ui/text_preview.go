package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// FadedTextPreview reserves a fixed number of lines and fades the last line
	// when the text lays out past it. Background should match the surface behind it.
)

func FadedTextPreview(text string, lines int, fontSize, lineHeight float32, foreground, background s.Color) {
	height := float32(lines) * lineHeight
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Height(height), s.NoShrink(true), s.Overflow(s.Clip)).Children(func() {
		if text == "" {
			return
		}
		// One extra line is enough to detect overflow at the actual laid-out width.
		ui.Text(text).Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.FontSize(fontSize), s.FixedLineHeight(lineHeight), s.TextColor(foreground), s.MaxLines(lines+1)).
			DrawOver(func(p *ui.Painter, box ui.Rect) {
				if box.H <= height {
					return
				}
				fade := ui.Rect{X: box.X, Y: box.Y + height - lineHeight, W: box.W, H: lineHeight}
				p.FillGradient(fade, ui.LinearGradient{From: background.Alpha(0), To: background, Angle: 180}, 0)
			})
	})
}
