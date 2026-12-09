package editor

import (
	"path/filepath"
	"strings"
	"unicode/utf8"

	"block/internal/theme"
	appUi "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

const inlineTitleDraftPrefix = ".block-draft-"

// InlineTitleCallbacks wires validation and rename/materialization for the paper-top inline title.
type InlineTitleCallbacks struct {
	// Validate 在编辑草稿变化时即时校验（不改盘）；返回 nil 表示合法
	Validate func(notePath, newTitle string) error
	// Commit 在按 Enter 或失焦时执行重命名/物化；返回 error 时保持错误提示
	Commit func(notePath, newTitle string) error
}

// inlineTitleDisplayName computes the editable title shown at the top of the editor paper.
func inlineTitleDisplayName(path string) string {
	if path == "" {
		return ""
	}
	base := filepath.Base(path)
	if strings.HasPrefix(base, inlineTitleDraftPrefix) {
		return ""
	}
	if strings.EqualFold(filepath.Ext(base), ".md") && len(base) > len(".md") {
		return base[:len(base)-len(".md")]
	}
	return base
}

func (s *Session) canShowInlineTitle() bool {
	if s == nil {
		return false
	}
	return s.inlineTitleEnabled && !s.embedded && !s.minimal && s.previewMedia == nil && s.isMarkdownNote() && s.notePath != ""
}

func (s *Session) pointInInlineTitleBand(wy float32) bool {
	return s.canShowInlineTitle() && s.inlineTitleRect.H > 0 && wy <= s.inlineTitleRect.Y+s.inlineTitleRect.H
}

// SetInlineTitleEnabled toggles rendering of the paper-top inline note title.
func (s *Session) SetInlineTitleEnabled(enabled bool) {
	if s == nil {
		return
	}
	s.inlineTitleEnabled = enabled
	if !enabled {
		s.inlineTitleDraft = inlineTitleDisplayName(s.notePath)
		s.inlineTitleErr = ""
		s.inlineTitleEditing = false
		s.inlineTitleRect = ui.Rect{}
		s.inlineTitleHeight = 0
		s.inlineTitleScrolledPast = false
		s.inlineTitleFocusPending = false
		s.inlineTitleSelectAll = false
		s.inlineTitleSkipBlurOnce = false
		s.inlineTitleComposing = false
		s.inlineTitleWasFocused = false
		s.inlineTitleFocusEntered = false
		return
	}
	if !s.inlineTitleEditing {
		s.inlineTitleDraft = inlineTitleDisplayName(s.notePath)
		s.inlineTitleErr = ""
	}
}

// SetInlineTitleCallbacks installs live validation and commit handlers for the inline note title.
func (s *Session) SetInlineTitleCallbacks(cb InlineTitleCallbacks) {
	if s == nil {
		return
	}
	s.inlineTitleCallbacks = cb
}

// FocusInlineTitle scrolls to the top of the paper and moves keyboard focus into the inline title.
func (s *Session) FocusInlineTitle(selectAll bool) {
	if s == nil || !s.canShowInlineTitle() || s.readOnly {
		return
	}
	if !s.inlineTitleEditing {
		s.inlineTitleDraft = inlineTitleDisplayName(s.notePath)
		s.inlineTitleErr = ""
	}
	s.inlineTitleFocusPending = true
	s.inlineTitleSelectAll = selectAll
	s.inlineTitleEditing = true
	s.inlineTitleSkipBlurOnce = false
	s.focusedBlock = -1
	s.focusPending = false
	s.focusPreventScroll = false
	s.multiSelFocusPending = false
	s.selSyncPending = false
	s.tableActiveBlock = 0
	s.navCarry = false
	s.closeTransientOverlays()
	s.bodyScroll.Y = 0
	if s.bodyScroll.Scrolling() {
		s.bodyScroll.ScrollTo(s.bodyScroll.X, 0, ui.Animation{})
	}
}

// CancelInlineTitleEdit reverts any uncommitted title draft, clears errors, and cancels pending title focus.
func (s *Session) CancelInlineTitleEdit() {
	if s == nil {
		return
	}
	s.inlineTitleDraft = inlineTitleDisplayName(s.notePath)
	s.inlineTitleErr = ""
	s.inlineTitleEditing = false
	s.inlineTitleFocusPending = false
	s.inlineTitleSelectAll = false
	s.inlineTitleSkipBlurOnce = false
	s.inlineTitleComposing = false
	s.inlineTitleHandle.CancelFocus()
}

// CommitInlineTitle commits the current inline title draft through InlineTitleCallbacks.Commit.
func (s *Session) CommitInlineTitle() error {
	return s.commitInlineTitleInternal()
}

// InlineTitleFocused reports whether the inline note title input currently holds keyboard focus.
func (s *Session) InlineTitleFocused(c *ui.Context) bool {
	if s == nil || c == nil {
		return false
	}
	return s.inlineTitleHandle.Focused(c)
}

// InlineTitleFocusEntered reports whether the inline note title freshly gained focus on the current frame.
func (s *Session) InlineTitleFocusEntered() bool {
	return s != nil && s.inlineTitleFocusEntered
}

// HasInlineTitleDraft reports whether the inline note title has an active uncommitted edit or error.
func (s *Session) HasInlineTitleDraft() bool {
	if s == nil || !s.canShowInlineTitle() || !s.inlineTitleEditing {
		return false
	}
	return s.inlineTitleComposing || s.inlineTitleErr != "" || s.inlineTitleDraft != inlineTitleDisplayName(s.notePath)
}

// InlineTitleScrolledPast reports whether the paper has scrolled past the top inline title.
func (s *Session) InlineTitleScrolledPast() bool {
	if s == nil {
		return false
	}
	return s.canShowInlineTitle() && s.inlineTitleScrolledPast
}

func (s *Session) commitInlineTitleInternal() error {
	if s == nil {
		return nil
	}
	current := inlineTitleDisplayName(s.notePath)
	draft := s.inlineTitleDraft
	if strings.TrimSpace(draft) == "" {
		s.inlineTitleDraft = current
		s.inlineTitleErr = ""
		s.inlineTitleEditing = false
		return nil
	}
	if draft == current {
		s.inlineTitleErr = ""
		s.inlineTitleEditing = false
		return nil
	}
	if s.inlineTitleCallbacks.Commit == nil {
		s.inlineTitleDraft = current
		s.inlineTitleErr = ""
		s.inlineTitleEditing = false
		return nil
	}
	prevPath := s.notePath
	if err := s.inlineTitleCallbacks.Commit(s.notePath, draft); err != nil {
		s.inlineTitleErr = err.Error()
		s.inlineTitleEditing = true
		return err
	}
	s.inlineTitleErr = ""
	s.inlineTitleEditing = false
	if s.notePath != prevPath {
		s.inlineTitleDraft = inlineTitleDisplayName(s.notePath)
	}
	return nil
}

func (s *Session) focusBodyStart() {
	if s == nil {
		return
	}
	if s.doc == nil || len(s.doc.Blocks) == 0 {
		s.inlineTitleHandle.CancelFocus()
		return
	}
	s.FocusBlock(0)
	s.selAnchor = Position{Block: 0, Offset: 0}
	s.selHead = Position{Block: 0, Offset: 0}
	s.focusPreventScroll = true
}

func (s *Session) updateInlineTitleScrolledPast() {
	if !s.canShowInlineTitle() {
		s.inlineTitleScrolledPast = false
		return
	}
	titleH := s.inlineTitleHeight
	if titleH <= 0 {
		titleH = s.scale(theme.LineDisplay) + theme.Space6 + s.scale(theme.Space16)
	}
	threshold := s.canvasTopPad() + titleH
	if theme.GlassShellEnabled() {
		threshold -= theme.GlassTopOverlayClear
	}
	const hysteresis float32 = 4
	next := s.inlineTitleScrolledPast
	if !next {
		if s.bodyScroll.Y >= threshold+hysteresis {
			next = true
		}
	} else {
		if s.bodyScroll.Y <= threshold-hysteresis {
			next = false
		}
	}
	if next != s.inlineTitleScrolledPast {
		s.inlineTitleScrolledPast = next
	}
}

func (s *Session) renderInlineTitle(c *ui.Context, readOnly bool) {
	if !s.canShowInlineTitle() {
		s.inlineTitleRect = ui.Rect{}
		s.inlineTitleHeight = 0
		s.inlineTitleScrolledPast = false
		s.inlineTitleComposing = false
		s.inlineTitleWasFocused = false
		s.inlineTitleFocusEntered = false
		return
	}

	s.updateInlineTitleScrolledPast()

	pal := theme.Ocean()
	wrap := ui.Column(c.Key("editor-inline-title-wrap")).
		FillWidth().
		MaxWidth(s.outerFlowWidth()).
		Padding(0, s.rightContentInset(), s.scale(theme.Space16), s.leftContentGutter())
	if wb := wrap.Bounds(); wb.H > 0 {
		s.inlineTitleRect = wb
		s.inlineTitleHeight = wb.H
	}
	wrap.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		s.inlineTitleRect = r
		s.inlineTitleHeight = r.H
	})

	wrap.Children(func() {
		in := ui.TextInputBase(c.Key("editor-inline-title"), &s.inlineTitleDraft).
			Bind(&s.inlineTitleHandle).
			FillWidth().
			Padding(0, 0, theme.Space6, 0).
			Label(theme.Tr("笔记标题", "Note title")).
			Placeholder(theme.Tr("未命名", "Untitled")).
			PlaceholderColor(pal.ListBullet).
			Font(resolvedEditorFont()).
			FontSize(s.scale(theme.FontDisplay)).
			FixedLineHeight(s.scale(theme.LineDisplay)).
			FontWeight(theme.WeightTitle).
			TextColor(pal.Text).
			CaretColor(pal.Accent).
			CaretWidth(2).
			FocusRing(false).
			ReadOnly(readOnly)
		appUi.Probe(in, "editor-inline-title")

		if !readOnly {
			in.OnTextKey(appUi.WithHostChords(func(k ui.TextKey) bool {
				if k.Mods == 0 && (k.Key == ui.KeyEnter || k.Key == ui.KeyDown) {
					s.inlineTitleDraft = k.Text()
					if err := s.commitInlineTitleInternal(); err == nil {
						if k.Text() != s.inlineTitleDraft {
							k.SetText(s.inlineTitleDraft)
						}
						s.inlineTitleSkipBlurOnce = true
						s.focusBodyStart()
					}
					return true
				}
				if k.Mods == 0 && k.Key == ui.KeyEscape {
					s.CancelInlineTitleEdit()
					k.SetText(s.inlineTitleDraft)
					s.inlineTitleSkipBlurOnce = true
					s.focusBodyStart()
					return true
				}
				return false
			}))

			if s.inlineTitleFocusPending {
				if s.inlineTitleSelectAll {
					s.inlineTitleHandle.SelectAll(c)
				} else {
					s.inlineTitleHandle.Focus(c)
					n := utf8.RuneCountInString(s.inlineTitleDraft)
					in.SetTextSelection(n, n)
				}
				s.inlineTitleFocusPending = false
				s.inlineTitleSelectAll = false
			}

			composing := in.Composing()
			s.inlineTitleComposing = composing

			if in.Changed() && !composing {
				s.inlineTitleEditing = true
				s.inlineTitleSkipBlurOnce = false
				if s.inlineTitleCallbacks.Validate != nil && strings.TrimSpace(s.inlineTitleDraft) != "" {
					if err := s.inlineTitleCallbacks.Validate(s.notePath, s.inlineTitleDraft); err != nil {
						s.inlineTitleErr = err.Error()
					} else {
						s.inlineTitleErr = ""
					}
				} else {
					s.inlineTitleErr = ""
				}
			}

			if in.Submitted() {
				if err := s.commitInlineTitleInternal(); err == nil {
					s.inlineTitleSkipBlurOnce = true
					s.focusBodyStart()
				}
				c.Invalidate()
			}

			if in.FocusLeft() {
				s.inlineTitleComposing = false
				if s.inlineTitleSkipBlurOnce {
					s.inlineTitleSkipBlurOnce = false
				} else if s.inlineTitleEditing {
					_ = s.CommitInlineTitle()
					c.Invalidate()
				}
			}
		} else {
			s.inlineTitleFocusPending = false
			s.inlineTitleSelectAll = false
			s.inlineTitleComposing = false
		}

		focused := !readOnly && in.Focused()
		s.inlineTitleFocusEntered = focused && !s.inlineTitleWasFocused
		s.inlineTitleWasFocused = focused
		if focused {
			s.frameTabChildFocused = true
		}
		hasErr := !readOnly && s.inlineTitleErr != ""
		in.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if !hasErr && !focused {
				return
			}
			lineCol := pal.Accent
			if hasErr {
				lineCol = pal.Danger
			}
			const lineH float32 = 1.5
			p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - lineH, W: r.W, H: lineH}, lineCol, 0)
		})

		if hasErr {
			ui.Row(c.Key("editor-inline-title-error")).
				FillWidth().
				Margin(theme.Space6, 0, 0, 0).
				Padding(theme.Space6, theme.Space10).
				Gap(theme.Space8).
				AlignItems(ui.Center).
				Background(pal.DangerSurface).
				Border(1, pal.Danger.Alpha(0.35)).
				Radius(theme.RadiusSM).
				Children(func() {
					ui.Text(c, s.inlineTitleErr).
						FontSize(theme.FontSmall).
						FixedLineHeight(theme.LineSmall).
						TextColor(pal.Danger).
						Grow(1).
						MinWidth(0)
					shrinkZero := float32(0)
					revertBtn := appUi.ActionButtonWithOptions(c, appUi.ActionButtonOptions{
						ID:          "editor-inline-title-revert",
						Label:       theme.Tr("恢复原名", "Revert"),
						Style:       appUi.ButtonGhost,
						Height:      theme.HeightMicro,
						PaddingX:    theme.Space8,
						Radius:      theme.RadiusXS,
						Shrink:      &shrinkZero,
						CompactText: true,
					}).KeepFocus()
					if revertBtn.Clicked() {
						s.CancelInlineTitleEdit()
						c.Invalidate()
					}
				})
		}
	})

	s.updateInlineTitleScrolledPast()
}
