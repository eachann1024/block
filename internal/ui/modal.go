package ui

import (
	"block/internal/theme"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	modalDepth       int
	modalFooterDepth int
)

func inModal() bool       { return modalDepth > 0 }
func inModalFooter() bool { return modalFooterDepth > 0 }

// ModalLayout describes a dialog's preferred dimensions in logical pixels.
// By default the card is horizontally centered below the title bar with
// theme.ModalDefaultWidth (480px) when Width is omitted.
type ModalLayout struct {
	Width, MaxHeight float32
	Centered         bool
	Offset           ui.Point
	OffsetSig        *ui.Signal[ui.Point]
	NoScroll         bool
	OnClose          func()
}

func ModalCard(id, title string, open *bool, width, maxHeight float32, body func()) {
	Dialog(id, title, open, ModalLayout{Width: width, MaxHeight: maxHeight}, body)
}

func Dialog(id, title string, open *bool, layout ModalLayout, body func()) {
	c := ui.Current()
	if !*open {
		return
	}
	w, h := WindowSize(c)
	margin := theme.ModalMargin
	top := min(float32(96), max(h/4, 0))
	if layout.Centered {
		margin, top = theme.ModalMarginCentered, theme.ModalMarginCentered
	}
	prefW := layout.Width
	if prefW <= 0 {
		prefW = theme.ModalDefaultWidth
	}
	width := min(prefW, max(w-2*margin, 1))
	height := max(h-top-margin, 1)
	if layout.MaxHeight > 0 {
		height = min(height, layout.MaxHeight)
	}
	overlayID := id
	if overlayID == "" {
		overlayID = "dialog-" + title
	}
	geom := OverlayGeom{
		Width:     width,
		MaxHeight: height,
		Centered:  layout.Centered,
		PadTop:    top,
		PadRight:  margin,
		PadBottom: margin,
		PadLeft:   margin,
		Offset:    layout.Offset,
	}
	closeModal := func() {
		if *open {
			*open = false
			if layout.OnClose != nil {
				layout.OnClose()
			}
			Invalidate()
		}
	}
	PersistentOverlay(overlayID, geom, closeModal, func(slot *OverlaySlot) {
		layer := ModalLayer(id).Style(s.Dynamic(func() s.Attr {
			g := slot.Geom()
			attrs := []s.Attr{s.Padding(g.PadTop, g.PadRight, g.PadBottom, g.PadLeft)}
			if g.Centered {
				attrs = append(attrs, s.Justify(s.Center))
			}
			return s.Of(attrs...)
		}))
		layer.Children(func() {
			var card ui.Element
			if layout.NoScroll {
				card = ui.Column().Key(id).Style(s.Overflow(s.Clip))
			} else {
				card = Scroll(slot.Scroll()).Key(id).Style(s.Direction(s.Vertical))
			}
			card.Style(s.Dynamic(func() s.Attr {
				g := slot.Geom()
				off := g.Offset
				if layout.OffsetSig != nil {
					off = layout.OffsetSig.Get()
				}
				return s.Of(
					s.Width(g.Width),
					s.MaxHeight(g.MaxHeight),
					s.Left(off.X),
					s.Top(off.Y),
				)
			})).Role(ui.RoleDialog).Label(title)
			FloatingSurface(card, FloatingModal)
			slot.panel = card
			card.Children(func() {
				slot.RenderBody()
			})
			card.OnPressOutside(slot.Close)
			layer.OverlayShortcut(0, ui.KeyEscape, slot.Close)
		})
	}, func(_ *OverlaySlot) {
		modalDepth++
		defer func() { modalDepth-- }()
		if body != nil {
			body()
		}
	})
}

// ModalLayer builds the dimming scrim and focus scope as siblings inside an
// overlay.
func ModalLayer(id string) ui.Element {
	scrimMotion := ScrimFadeTransition()
	pal := theme.Ocean()
	ui.Box().Key(id+"-scrim").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), scrimMotion).
		Material(scrimMaterial{blur: glass.Blur{Radius: theme.ScrimBlurRadius}, tint: pal.ScrimBlurTint(), flat: pal.Scrim()})
	layer := ui.Column().Key(id+"-layer").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Align(s.Center), ModalSpringTransition()).Modal().TabStop(false).FocusRing(false)
	ApplyUIFontFeatures(layer)
	return layer
}

// scrimMaterial blurs the window behind a modal, the way macOS frosts what a
// sheet or Spotlight floats over. With Reduce Transparency, or over a native
// WebView whose pixels cannot be sampled, it falls back to the flat dim.
type scrimMaterial struct {
	blur glass.Blur
	tint s.Color
	flat s.Color
}

func (m scrimMaterial) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if box.W <= 0 || box.H <= 0 {
		return
	}
	if theme.GlassUsesOpaqueSurface(p.Preferences()) || overlapsWebViewHole(box) {
		p.FillRadii(box, radii, m.flat)
		return
	}
	m.blur.PaintMaterial(p, box, radii)
	p.FillRadii(box, radii, m.tint)
}

// ModalBody wraps standard modal content with Space20 padding and Space16
// inter-group spacing.
func ModalBody(children func()) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(theme.ModalPad), s.Gap(theme.ModalSectionGap)).Children(children)
}

// ModalTitle renders a system modal title (FontBody, title weight, primary text).
func ModalTitle(text string) ui.Element {
	pal := theme.Ocean()
	// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Text(text).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.FontWeight(s.Weight(
		theme.WeightTitle)), s.TextColor(pal.Text), s.MinWidth(0))
}

// ModalDescription renders secondary explanatory copy inside a modal.
func ModalDescription(text string) ui.Element {
	pal := theme.Ocean()
	// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Text(text).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.FontWeight(s.Weight(
		theme.WeightRegular)), s.TextColor(pal.TextSecondary), s.MinWidth(0))
}

// ModalField renders a labelled form field group (Space8 intra-group gap,
// FontBody/WeightControl label, optional FontSmall/TextSecondary help text).
func ModalField(label, help string, control func()) ui.Element {
	pal := theme.Ocean()
	return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.ModalGroupGap)).Children(func() {
		if label != "" {
			// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(s.FontSize(theme.FontBody), s.FixedLineHeight(theme.LineBody), s.FontWeight(s.Weight(
				theme.WeightControl)), s.TextColor(pal.Text), s.SingleLine(true))
		}
		if control != nil {
			control()
		}
		if help != "" {
			// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(help).Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.FontWeight(s.Weight(
				theme.WeightRegular)), s.TextColor(pal.TextSecondary), s.MinWidth(0))
		}
	})
}

// ModalFooter renders the right-aligned pill button bar at the bottom of a
// modal with Space24 top spacing and Space10 button gap. Buttons placed inside
// automatically use HeightCompact (28), ModalButtonPadX (14), and RadiusPill.
func ModalFooter(children func()) ui.Element {
	modalFooterDepth++
	defer func() { modalFooterDepth-- }()
	return ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Margin(theme.ModalFooterTopGap, 0, 0, 0), s.Align(s.Center), s.Justify(s.End), s.Gap(theme.ModalButtonGap)).Children(children)
}

// ConfirmDialogOptions configures a reusable system-style confirmation modal.
type ConfirmDialogOptions struct {
	ID              string
	Title           string
	Description     string
	ConfirmLabel    string
	CancelLabel     string
	Danger          bool
	ConfirmDisabled bool
	Width           float32
	OnConfirm       func()
	OnCancel        func()
}

// ConfirmDialog renders a centered confirmation modal with pill Cancel and
// Confirm/Danger buttons.
func ConfirmDialog(open *bool, opts ConfirmDialogOptions) (confirmed, cancelled bool) {
	c := ui.Current()
	if open == nil || !*open {
		return false, false
	}
	cancelLbl := opts.CancelLabel
	if cancelLbl == "" {
		cancelLbl = theme.Tr("取消", "Cancel")
	}
	confirmLbl := opts.ConfirmLabel
	if confirmLbl == "" {
		confirmLbl = theme.Tr("确定", "Confirm")
	}
	_, winH := WindowSize(c)
	reservedH := 2*theme.ModalPad + theme.ModalSectionGap + theme.ModalFooterTopGap + theme.HeightCompact
	maxContentH := float32(420)
	if winH > 0 {
		maxContentH = max(winH-2*theme.ModalMarginCentered-reservedH, 1)
	}
	Dialog(opts.ID, opts.Title, open, ModalLayout{
		Width:    opts.Width,
		Centered: true,
		NoScroll: true,
	}, func() {
		ModalBody(func() {
			Scroll().Style(s.Direction(s.Vertical), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Shrink(1), s.MaxHeight(maxContentH)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(theme.ModalGroupGap)).Children(func() {
					ModalTitle(opts.Title)
					if opts.Description != "" {
						ModalDescription(opts.Description)
					}
				})
			})
			ModalFooter(func() {
				cancelBtn := ActionButtonWithOptions(ActionButtonOptions{
					ID:    opts.ID + "-cancel",
					Label: cancelLbl,
					Style: ButtonModalCancel,
				})
				cancelBtn.OnClick(func() {
					*open = false
					if opts.OnCancel != nil {
						opts.OnCancel()
					}
					Invalidate()
				})
				confirmStyle := ButtonPrimary
				if opts.Danger {
					confirmStyle = ButtonModalDanger
				}
				confirmBtn := ActionButtonWithOptions(ActionButtonOptions{
					ID:       opts.ID + "-confirm",
					Label:    confirmLbl,
					Style:    confirmStyle,
					Disabled: opts.ConfirmDisabled,
				})
				confirmBtn.OnClick(func() {
					*open = false
					if opts.OnConfirm != nil {
						opts.OnConfirm()
					}
					Invalidate()
				})
			}).Style(s.NoShrink(true))
		})
	})
	return false, false
}
