package ui

import (
	"block/internal/theme"
	s "github.com/egoist/mygo/style"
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
	OnChange    func(string)
	OnSubmit    func(string)
}

// TextAreaOptions configures Block's styled multi-line text area.
type TextAreaOptions struct {
	ID          string
	Placeholder string
	Label       string
	Disabled    bool
	AutoFocus   bool
	Height      float32
	OnChange    func(string)
}

// TextInput renders a single-line form field.
func TextInput(value *string, opts TextInputOptions) (frame ui.Element, in *ui.TextInputElement) {
	pal := theme.Ocean()
	wellKey := ""
	if opts.ID != "" {
		wellKey = opts.ID + "-well"
	}
	valSig := ui.NewSignal(*value)
	var inEl *ui.TextInputElement
	frame, _ = InputWell(wellKey, theme.InputPadX, theme.InputPadX, func() ui.Element {
		el := ui.TextInputBase(valSig).OnTextKey(TakeHostChord)
		if opts.Placeholder != "" {
			el.Placeholder(opts.Placeholder)
		}
		if opts.Password {
			el.Password(true)
		}
		if opts.OnSubmit != nil {
			el.OnSubmit(func() { opts.OnSubmit(valSig.Peek()) })
		}
		if opts.ID != "" {
			el.Key(opts.ID)
		}
		el.Style(
			s.FontSize(theme.FontBody),
			s.FixedLineHeight(theme.LineBody),
			s.TextColor(pal.Text),
			s.CaretColor(pal.Accent),
			s.PlaceholderColor(pal.Placeholder),
		)
		if opts.Disabled {
			el.Disabled(true).DimDisabled(false)
		}
		if opts.Label != "" {
			el.Label(opts.Label)
		}
		if opts.AutoFocus {
			el.AutoFocus()
		}
		inEl = el
		return el.Element
	})
	inEl.OnChange(func() {
		v := valSig.Peek()
		if v == *value {
			return
		}
		*value = v
		if opts.OnChange != nil {
			opts.OnChange(v)
		}
	})
	h := opts.Height
	if h <= 0 {
		h = theme.InputHeight
	}
	frame.Style(s.Height(h), s.Radius(theme.RadiusSM))
	styleInputWell(frame, inEl.Element, pal, theme.RadiusPill, opts.Disabled)
	if opts.Disabled {
		frame.Style(ui.LiveOpacity(theme.DisabledOpacity))
	}
	InputEditMenu(inEl.Element)
	if opts.ID != "" {
		Probe(frame, opts.ID)
	}
	return frame, inEl
}

// InputWell hosts a single-line input inside a row that owns the frame and horizontal inset.
func InputWell(key string, padLeft, padRight float32, build func() ui.Element) (well, in ui.Element) {
	well = ui.Row().Style(s.Padding(0, padRight, 0, padLeft), s.Align(s.Center), s.Cursor(s.CursorText))
	if key != "" {
		well.Key(key)
	}
	well.Children(func() {
		in = build().Style(
			s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0), s.Radius(0),
			s.Grow(1), s.MinWidth(0), s.Height(s.Fill),
		).FocusRing(false)
	})
	well.OnClick(func() {
		in.Focus()
	})
	return well, in
}

func styleInputWell(well, in ui.Element, pal theme.Palette, glassRadius float32, disabled bool) {
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		bg := glassControlBackground(g, false, false, false)
		hoverBG := glassControlBackground(g, !disabled, false, false)
		hoverBD := g.ControlBorder
		if !disabled {
			hoverBD = g.ControlBorder.Mix(pal.Text, 0.10)
		}
		focusBD := pal.GlassTextColor(pal.Accent, bg)
		glassSurfaceFill(well, nil, bg, bg.Over(pal.Card)).Style(
			s.Radius(glassRadius),
			s.BorderWidth(theme.GlassBorderWidth),
			s.BorderColor(g.ControlBorder),
			s.Hover(s.Background(hoverBG), s.BorderColor(hoverBD)),
			s.Dynamic(func() s.Attr {
				if !disabled && in.Focused() {
					return s.Of(s.BorderColor(focusBD), ThemeBoxShadows(pal.InputFocusHalo()))
				}
				return s.Attr{}
			}),
		)
		in.Style(s.PlaceholderColor(pal.GlassTextColor(pal.TextSecondary, bg)))
	} else {
		restBG, restBD := pal.InputSurfaceColors(false, false)
		hoverBG, hoverBD := pal.InputSurfaceColors(false, true)
		focusBG, focusBD := pal.InputSurfaceColors(true, false)
		well.Style(
			s.Background(restBG),
			s.Hover(s.Background(hoverBG)),
			s.Dynamic(func() s.Attr {
				if !disabled && in.Focused() {
					return s.Of(s.Background(focusBG), s.BorderColor(focusBD), ThemeBoxShadows(pal.InputFocusHalo()))
				}
				_ = restBD
				_ = hoverBD
				return s.Attr{}
			}),
		)
	}
}

// TextArea renders a multi-line form field.
func TextArea(value *string, opts TextAreaOptions) *ui.TextAreaElement {
	valSig := ui.NewSignal(*value)
	in := ui.TextAreaBase(valSig).OnTextKey(TakeHostChord)
	if opts.Placeholder != "" {
		in.Placeholder(opts.Placeholder)
	}
	if opts.ID != "" {
		in.Key(opts.ID)
	}
	if opts.Label != "" {
		in.Label(opts.Label)
	}
	if opts.Disabled {
		in.Disabled(true).DimDisabled(false).Style(ui.LiveOpacity(theme.DisabledOpacity))
	}
	StyleTextArea(in.Element, opts.Height)
	in.OnChange(func() {
		v := valSig.Peek()
		if v == *value {
			return
		}
		*value = v
		if opts.OnChange != nil {
			opts.OnChange(v)
		}
	})
	InputEditMenu(in.Element)
	if opts.AutoFocus {
		in.AutoFocus()
	}
	AutoHideScrollbars(in.Element)
	if opts.ID != "" {
		Probe(in.Element, opts.ID)
	}
	return in
}

// StyleTextArea applies the standard multi-line input frame and focus halo.
func StyleTextArea(in ui.Element, height float32) ui.Element {
	pal := theme.Ocean()
	attrs := []s.Attr{
		s.Padding(theme.InputMultiLinePadY, theme.InputPadX),
		s.Radius(theme.RadiusSM),
		s.FontSize(theme.FontBody),
		s.FixedLineHeight(theme.LineBody),
		s.TextColor(pal.Text),
		s.CaretColor(pal.Accent),
		s.PlaceholderColor(pal.Placeholder),
	}
	if height > 0 {
		attrs = append(attrs, s.Height(height))
	}
	in.Style(attrs...).FocusRing(false)
	return styleInputSurface(in, pal, theme.RadiusListG)
}

func styleInputSurface(in ui.Element, pal theme.Palette, glassRadius float32) ui.Element {
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		bg := glassControlBackground(g, false, false, false)
		hoverBG := glassControlBackground(g, true, false, false)
		focusBD := pal.GlassTextColor(pal.Accent, bg)
		glassSurfaceFill(in, nil, bg, bg.Over(pal.Card)).Style(
			s.Radius(glassRadius),
			s.BorderWidth(theme.GlassBorderWidth),
			s.BorderColor(g.ControlBorder),
			s.PlaceholderColor(pal.GlassTextColor(pal.TextSecondary, bg)),
			s.Hover(s.Background(hoverBG), s.BorderColor(g.ControlBorder.Mix(pal.Text, 0.10))),
			s.Focused(s.BorderColor(focusBD), ThemeBoxShadows(pal.InputFocusHalo())),
		)
	} else {
		restBG, _ := pal.InputSurfaceColors(false, false)
		hoverBG, _ := pal.InputSurfaceColors(false, true)
		focusBG, _ := pal.InputSurfaceColors(true, false)
		in.Style(
			s.Background(restBG),
			s.Hover(s.Background(hoverBG)),
			s.Focused(s.Background(focusBG), ThemeBoxShadows(pal.InputFocusHalo())),
		)
	}
	return in
}
