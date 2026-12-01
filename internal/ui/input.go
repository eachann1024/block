package ui

import (
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

// TextInputOptions configures Block's styled single-line text input.
type TextInputOptions struct {
	ID          string
	Placeholder string
	Label       string
	Password    bool
	Disabled    bool
	AutoFocus   bool
	Height      float32
}

// TextAreaOptions configures Block's styled multi-line text area.
type TextAreaOptions struct {
	ID          string
	Placeholder string
	Label       string
	Disabled    bool
	AutoFocus   bool
	Height      float32
}

// TextInput renders a single-line form field: HeightCompact (28), RadiusSM,
// 1px BtnBorder, Space8 horizontal padding, FontBody text, Placeholder tint,
// and an accent border + translucent outer halo whenever focused (keyboard or pointer).
func TextInput(c *ui.Context, value *string, opts TextInputOptions) ui.Element {
	if opts.ID != "" {
		c.Key(opts.ID)
	}
	in := ui.TextInputBase(c, value)
	StyleTextInput(in, opts.Height)
	if opts.Placeholder != "" {
		in.Placeholder(opts.Placeholder)
	}
	if opts.Label != "" {
		in.Label(opts.Label)
	}
	if opts.Password {
		in.Password()
	}
	if opts.Disabled {
		in.Disabled(true).DimDisabled(false).Opacity(theme.DisabledOpacity)
	}
	if opts.AutoFocus {
		in.AutoFocus()
	}
	if opts.ID != "" {
		Probe(in, opts.ID)
	}
	return in
}

// StyleTextInput applies the standard single-line input frame and focus halo to
// a TextInputBase/TextInput element. Pass height <= 0 for theme.InputHeight.
func StyleTextInput(in ui.Element, height float32) ui.Element {
	pal := theme.Ocean()
	h := height
	if h <= 0 {
		h = theme.InputHeight
	}
	focused := in.Focused()
	hovered := in.Hovered()
	bg, bd := pal.InputSurfaceColors(focused, hovered)
	in.Height(h).Padding(0, theme.InputPadX).Radius(theme.RadiusSM).
		FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
		TextColor(pal.Text).CaretColor(pal.Accent).PlaceholderColor(pal.Placeholder).
		FocusRing(false)
	AnimateSurfaceColors(in, bg, bd, true)
	if focused {
		ApplyInputFocusHalo(in)
	}
	return in
}

// TextArea renders a multi-line form field sharing TextInput's RadiusSM corners,
// 1px BtnBorder, FontBody typography, and focused accent border + outer halo.
func TextArea(c *ui.Context, value *string, opts TextAreaOptions) ui.Element {
	if opts.ID != "" {
		c.Key(opts.ID)
	}
	in := ui.TextAreaBase(c, value)
	StyleTextArea(in, opts.Height)
	if opts.Placeholder != "" {
		in.Placeholder(opts.Placeholder)
	}
	if opts.Label != "" {
		in.Label(opts.Label)
	}
	if opts.Disabled {
		in.Disabled(true).DimDisabled(false).Opacity(theme.DisabledOpacity)
	}
	if opts.AutoFocus {
		in.AutoFocus()
	}
	AutoHideScrollbars(c, in)
	if opts.ID != "" {
		Probe(in, opts.ID)
	}
	return in
}

// StyleTextArea applies the standard multi-line input frame and focus halo to
// a TextAreaBase/TextArea element. Pass height > 0 to fix the box height.
func StyleTextArea(in ui.Element, height float32) ui.Element {
	pal := theme.Ocean()
	focused := in.Focused()
	hovered := in.Hovered()
	bg, bd := pal.InputSurfaceColors(focused, hovered)
	in.Padding(theme.InputMultiLinePadY, theme.InputPadX).Radius(theme.RadiusSM).
		FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
		TextColor(pal.Text).CaretColor(pal.Accent).PlaceholderColor(pal.Placeholder).
		FocusRing(false)
	if height > 0 {
		in.Height(height)
	}
	AnimateSurfaceColors(in, bg, bd, true)
	if focused {
		ApplyInputFocusHalo(in)
	}
	return in
}
