package ui

import (
	"fmt"
	"time"

	"block/internal/icons"
	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	dotPagerTrackH   float32 = 20
	dotPagerTrackPad float32 = 5
	dotPagerSlotSize float32 = 20
	dotPagerSlotGap  float32 = 2
	dotPagerBeadSize float32 = 12
)

// DotPagerOptions configures a recessed-track tactile bead slot indicator.
type DotPagerOptions struct {
	PagerID     string
	IDPrefix    string
	Count       int
	Active      int
	Tooltip     string
	SlotTooltip func(index int) *TooltipSpec
	OnSelect    func(index int)

	// Optional morphing capsule countdown mode for auto-advancing carousels.
	CountdownMode     bool
	CountdownRunning  bool
	CountdownProgress float32 // 0..1 forward fill progress for the active capsule
	// CountdownAt, when set, gives the fill at paint time and whether it is
	// still moving, so the fill animates without rebuilding the window.
	CountdownAt func(now time.Time) (float32, bool)
	AccentColor s.Color // optional active tint; defaults to pal.Accent
}

// DotPager renders the recessed-track circular bead pager ("嵌槽圆珠")
// driven by the shared short control animation. When CountdownMode is enabled,
// the active bead morphs into a pill track that fills forward from 0 to 1.
func DotPager(opts DotPagerOptions) ui.Element {
	if opts.CountdownMode {
		return capsuleCountdownPager(opts)
	}
	pal := theme.Ocean()
	dp := pal.DotPager()

	pagerID := opts.PagerID
	if pagerID == "" {
		pagerID = opts.IDPrefix + "-pager"
	}
	pager := ui.Row().Key(pagerID).Style(s.Height(dotPagerTrackH), s.Padding(0, dotPagerTrackPad, 0, dotPagerTrackPad), s.Align(s.Center), s.Radius(theme.RadiusPill)).KeepFocus()
	AnimateSurfaceColors(pager, dp.TrackBG, dp.TrackBorder, true)
	Probe(pager, pagerID)

	pager.Children(func() {
		inner := ui.Row().Key(pagerID+"-inner").Style(s.Height(s.Fill), s.Gap(dotPagerSlotGap), s.Align(s.Center))
		inner.Children(func() {
			activeHoveredSig := ui.NewSignal(false)
			activePressedSig := ui.NewSignal(false)

			for i := 0; i < opts.Count; i++ {
				slot := i
				isActive := slot == opts.Active
				dotID := fmt.Sprintf("%s-%d", opts.IDPrefix, slot)
				hoveredSig := ui.NewSignal(false)
				pressedSig := ui.NewSignal(false)
				btn := ui.ButtonBase().Key(dotID).Style(s.Width(dotPagerSlotSize), s.Height(dotPagerSlotSize), s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.RadiusPill), s.Cursor(s.CursorPointer)).KeepFocus().
					Role(ui.RoleTab).AccessSelected(isActive).
					Label(fmt.Sprintf("Slot %d", slot+1))
				if opts.SlotTooltip != nil {
					if spec := opts.SlotTooltip(slot); spec != nil {
						RichTooltip(btn, *spec)
					}
				} else if opts.Tooltip != "" {
					Tooltip(btn, opts.Tooltip)
				}
				btn.OnHover(func(in bool) {
					hoveredSig.Set(in)
					if isActive {
						activeHoveredSig.Set(in)
					}
				})
				btn.OnPress(func(down bool) {
					pressedSig.Set(down)
					if isActive {
						activePressedSig.Set(down)
					}
				})
				if opts.OnSelect != nil {
					onSel := opts.OnSelect
					btn.OnClick(func() { onSel(slot) })
				}

				btn.Children(func() {
					ui.Box().Style(
						s.Radius(theme.RadiusPill),
						s.Dynamic(func() s.Attr {
							hovered, pressed := hoveredSig.Get(), pressedSig.Get()
							pipSize := float32(4.5)
							pipLift := float32(0)
							pipCol := dp.Idle
							switch {
							case isActive:
								pipSize = 3.5
							case pressed:
								pipSize = 4.0
								pipLift = 0.3
								pipCol = dp.Hover
							case hovered:
								pipSize = 6.0
								pipLift = -0.6
								pipCol = dp.Hover
							}
							return s.Of(s.Width(pipSize), s.Height(pipSize), s.Background(pipCol), s.Y(pipLift))
						}),
						ui.Animate(&ui.Transition{Animation: FadeColor}),
					)
				})
				Probe(btn, dotID)
			}

			if opts.Count > 0 {
				clamped := min(max(opts.Active, 0), opts.Count-1)
				step := dotPagerSlotSize + dotPagerSlotGap
				targetX := float32(clamped) * step

				beadWrap := ui.Row().Key(pagerID+"-bead").Style(
					s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(targetX),
					s.Width(dotPagerSlotSize), s.Align(s.Center), s.Justify(s.Center),
					ui.Animate(&ui.Transition{Animation: FadeColor}),
				).PassThrough(true)

				beadWrap.Children(func() {
					bead := ui.Row().Style(
						s.Width(dotPagerBeadSize), s.Height(dotPagerBeadSize),
						s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.RadiusPill),
						s.Dynamic(func() s.Attr {
							hov, prs := activeHoveredSig.Get(), activePressedSig.Get()
							sc, dy, col := float32(1.08), float32(0.0), pal.Accent
							switch {
							case prs:
								sc, dy, col = 0.94, 0.4, pal.AccentPressed
							case hov:
								sc, dy, col = 1.14, -0.6, pal.AccentHover
							}
							return s.Of(s.Background(col), s.Y(dy), s.Scale(sc))
						}),
						ui.Animate(&ui.Transition{Animation: FadeColor}),
					)
					bead.Children(func() {
						ui.Box().Style(
							s.Radius(theme.RadiusPill), s.Background(dp.Core),
							s.Dynamic(func() s.Attr {
								hov, prs := activeHoveredSig.Get(), activePressedSig.Get()
								coreSz := float32(2.5)
								switch {
								case prs:
									coreSz = 2.0
								case hov:
									coreSz = 3.2
								}
								return s.Of(s.Width(coreSz), s.Height(coreSz))
							}),
							ui.Animate(&ui.Transition{Animation: FadeColor}),
						)
					})
				})
			}
		})
	})
	return pager
}

func capsuleCountdownPager(opts DotPagerOptions) ui.Element {
	pal := theme.Ocean()
	dp := pal.DotPager()

	accent := opts.AccentColor
	if accent.A == 0 {
		accent = pal.Accent
	}
	pagerID := opts.PagerID
	if pagerID == "" {
		pagerID = opts.IDPrefix + "-pager"
	}
	pager := ui.Row().Key(pagerID).Style(s.Height(dotPagerTrackH), s.Padding(0, dotPagerTrackPad+1, 0, dotPagerTrackPad+1), s.Align(s.Center), s.Radius(theme.RadiusPill)).KeepFocus()
	AnimateSurfaceColors(pager, dp.TrackBG, dp.TrackBorder, true)
	Probe(pager, pagerID)

	progress := min(max(opts.CountdownProgress, 0), 1)

	pager.Children(func() {
		inner := ui.Row().Key(pagerID+"-inner").Style(s.Height(s.Fill), s.Gap(theme.Space4), s.Align(s.Center))
		inner.Children(func() {
			for i := 0; i < opts.Count; i++ {
				slot := i
				isActive := slot == opts.Active
				dotID := fmt.Sprintf("%s-%d", opts.IDPrefix, slot)

				targetPillW := float32(7)
				if isActive {
					if opts.CountdownRunning {
						targetPillW = 34
					} else {
						targetPillW = 18
					}
				}
				hitW := max(targetPillW+6, 14)
				hoveredSig := ui.NewSignal(false)
				pressedSig := ui.NewSignal(false)
				btn := ui.ButtonBase().Key(dotID).Style(
					s.Width(hitW), s.Height(dotPagerSlotSize), s.Align(s.Center), s.Justify(s.Center),
					s.Radius(theme.RadiusPill), s.Cursor(s.CursorPointer),
					ui.Animate(&ui.Transition{Animation: FadeColor}),
				).KeepFocus().
					Role(ui.RoleTab).AccessSelected(isActive).
					Label(fmt.Sprintf("Slot %d", slot+1))

				if opts.SlotTooltip != nil {
					if spec := opts.SlotTooltip(slot); spec != nil {
						RichTooltip(btn, *spec)
					}
				} else if opts.Tooltip != "" {
					Tooltip(btn, opts.Tooltip)
				}
				if opts.OnSelect != nil {
					onSel := opts.OnSelect
					btn.OnClick(func() { onSel(slot) })
				}

				activeNow := isActive
				runningNow := opts.CountdownRunning
				btn.Children(func() {
					pill := ui.Box().Style(
						s.Width(targetPillW), s.Height(7), s.Radius(theme.RadiusPill), s.Overflow(s.Clip),
						s.Dynamic(func() s.Attr {
							hov, prs := hoveredSig.Get(), pressedSig.Get()
							sc := float32(1)
							if !activeNow && hov {
								sc = 1.18
							} else if prs {
								sc = 0.92
							}
							return s.Scale(sc)
						}),
						ui.Animate(&ui.Transition{Animation: FadeColor}),
					)
					btn.OnHover(func(in bool) {
						hoveredSig.Set(in)
						pill.Repaint()
					})
					btn.OnPress(func(down bool) {
						pressedSig.Set(down)
						pill.Repaint()
					})
					pill.Draw(func(p *ui.Painter, bounds ui.Rect) {
						hov, prs := hoveredSig.Peek(), pressedSig.Peek()
						trackCol := dp.Idle
						if activeNow {
							if runningNow {
								trackCol = accent.Alpha(0.22)
							} else {
								trackCol = accent
							}
						} else if hov || prs {
							trackCol = dp.Hover
						}
						p.Fill(bounds, trackCol, theme.RadiusPill)
						if activeNow && runningNow {
							prog := progress
							if opts.CountdownAt != nil {
								var moving bool
								prog, moving = opts.CountdownAt(p.Now())
								if moving {
									// A 34px fill over 5s needs no more.
									p.AnimationFrameRate(30)
								}
							}
							baseW := min(bounds.H, bounds.W)
							fillW := baseW + (bounds.W-baseW)*prog
							if fillW > 0.5 {
								p.Fill(ui.Rect{
									X: bounds.X,
									Y: bounds.Y,
									W: fillW,
									H: bounds.H,
								}, accent, theme.RadiusPill)
							}
						}
					})
				})
				Probe(btn, dotID)
			}
		})
	})
	return pager
}

// WindowDismissDot renders a quiet 12px circular dismiss dot inside a 24x24 hit target,
// colour-matched to DotPager's recessed track at rest and blooming a crisp danger "x" on hover.
func WindowDismissDot(id, label, tooltip, shortcut string) ui.Element {
	pal := theme.Ocean()
	dp := pal.DotPager()
	hoveredSig := ui.NewSignal(false)
	pressedSig := ui.NewSignal(false)
	btn := ui.ButtonBase().Style(s.Width(theme.IconButtonBox), s.Height(theme.IconButtonBox), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.RadiusPill), s.Cursor(s.CursorPointer)).Label(label)
	if id != "" {
		btn.Key(id)
	}
	btn.OnHover(func(in bool) { hoveredSig.Set(in) })
	btn.OnPress(func(down bool) { pressedSig.Set(down) })
	if tooltip != "" || shortcut != "" {
		RichTooltip(btn, TooltipSpec{
			Rows: []TooltipRow{{
				Trigger:  tooltip,
				Shortcut: shortcut,
			}},
		})
	}
	TactileButton(btn, false, false, false)

	btn.Children(func() {
		dot := ui.Row().Style(
			s.Width(theme.IconMicro), s.Height(theme.IconMicro), s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.RadiusPill), s.BorderWidth(1),
			s.Dynamic(func() s.Attr {
				if hoveredSig.Get() || pressedSig.Get() {
					return s.Of(s.Background(pal.DangerSurface), s.BorderColor(dp.CloseHoverBorder))
				}
				return s.Of(s.Background(dp.TrackBG), s.BorderColor(dp.TrackBorder))
			}),
			ui.Animate(&ui.Transition{Animation: FadeColor}),
		)
		dot.Children(func() {
			glyphWrap := ui.Row().Style(
				s.Width(8), s.Height(8), s.Align(s.Center), s.Justify(s.Center),
				s.Dynamic(func() s.Attr {
					if hoveredSig.Get() || pressedSig.Get() {
						return s.Of(s.Opacity(1), s.Scale(1))
					}
					return s.Of(s.Opacity(0), s.Scale(0.72))
				}),
				ui.Animate(&ui.Transition{Animation: FadeColor}),
			)
			glyphWrap.Children(func() {
				icons.Draw(icons.Close, 7, pal.MonoIconColors(pal.Danger))
			})
		})
	})
	if id != "" {
		Probe(btn, id)
	}
	return btn
}
