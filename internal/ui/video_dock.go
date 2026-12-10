package ui

import (
	"fmt"
	"math"
	"time"

	"block/internal/icons"
	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// renderVideoCapsuleDock draws the floating player controls as one glass capsule in the titlebar's
// design language: play · seek · time · scrubber · duration · volume · speed · fullscreen.
func renderVideoCapsuleDock(player *ui.VideoPlayer, st *VideoControlState, opts VideoPlayerOptions, now time.Time, theater bool) {
	pal := theme.Ocean()
	target := uiVideoTarget{p: player}
	interact := func() {
		if opts.OnInteract != nil {
			opts.OnInteract()
		}
	}
	muted := func() s.Color {
		if theater {
			return pal.LightboxChromeMutedFG()
		}
		return pal.TextSecondary
	}()

	wrap := ui.Column().Key(opts.ID+"-dock").Style(s.Position(s.Absolute), s.Left(theme.Space12), s.Right(theme.Space12), s.Bottom(max(opts.BottomInset, theme.Space12)), s.Align(s.Center), s.Gap(theme.Space6), videoChromeTransition())
	wrap.OnHover(func(in bool) {
		st.DockHovered = in
		Invalidate()
	})
	wrap.Children(func() {
		if st.SpeedMenuOpen {
			renderVideoSpeedCapsule(opts.ID+"-speed-tray", st, target, now, theater)
		}

		padLeft := theme.Space4
		if opts.OnPrev != nil {
			padLeft = theme.Space8
		}
		capsule := ui.Row().Key(opts.ID+"-capsule").Style(s.Width(s.Fill), s.MaxWidth(theme.VideoDockMaxWidth), s.Padding(0, theme.Space8, 0, padLeft), s.Gap(theme.Space4), s.Align(s.Center))
		videoCapsuleSurface(capsule, theater)
		capsule.Children(func() {
			dur := player.Duration()
			pos := player.Position()
			if player.Ended() && dur > 0 {
				pos = dur
			}
			if st.Scrubbing {
				pos = st.ScrubTarget
			}

			playIcon, playTip := svgVidPlay, theme.Tr("播放", "Play")
			if player.Playing() {
				playIcon, playTip = svgVidPause, theme.Tr("暂停", "Pause")
			} else if player.Ended() {
				playIcon, playTip = svgVidReplay, theme.Tr("重新播放", "Replay")
			}
			renderVideoSiblingButton(opts, theater, false)
			playBtn := renderVideoPlayButton(opts.ID+"-play", playIcon, playTip, theater)
			if opts.PlayProbeID != "" {
				Probe(playBtn, opts.PlayProbeID)
			}
			playBtn.OnClick(func() {
				interact()
				st.TogglePlayPause(target, now)
			})
			renderVideoSiblingButton(opts, theater, true)
			if opts.OnPrev != nil || opts.OnNext != nil {
				ui.Box().Style(s.Width(theme.Space4))
			}
			renderVideoGlyphButton(opts.ID+"-rew", svgVidRewind, theme.Tr("后退 5 秒", "Rewind 5s"), "←", false, theater).OnClick(func() {
				interact()
				st.SeekBy(target, -videoSeekStep, now)
			})
			renderVideoGlyphButton(opts.ID+"-fwd", svgVidForward, theme.Tr("快进 5 秒（按住 → 3 倍速）", "Forward 5s (Hold → for 3x)"), "→", false, theater).OnClick(func() {
				interact()
				st.SeekBy(target, videoSeekStep, now)
			})

			timeText := func(d time.Duration) {
				// TODO(mygo 1.0): .TextColor(muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ApplyUIFontFeatures(ui.Text(FormatMediaDuration(d)).
					Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.TextColor(muted), s.SingleLine(true), s.NoShrink(true)), "tnum")
			}
			ui.Box().Style(s.Width(theme.Space4))
			timeText(pos)
			ui.Box().Style(s.Grow(1), s.MinWidth(theme.VideoVolumeSliderW)).Children(func() {
				renderVideoScrubber(opts.ID+"-scrubber", pal, theater, target, st, pos, dur, opts.OnInteract)
			})
			if dur > 0 {
				timeText(dur)
			}
			ui.Box().Style(s.Width(theme.Space4))

			vol := player.Volume()
			isMuted := player.Muted() || vol <= 0.001
			volIcon, volTip := svgVidVolHigh, theme.Tr("静音", "Mute")
			if isMuted {
				volIcon, volTip = svgVidVolMute, theme.Tr("取消静音", "Unmute")
			} else if vol < 0.5 {
				volIcon = svgVidVolLow
			}
			renderVideoGlyphButton(opts.ID+"-mute", volIcon, volTip, "M", false, theater).OnClick(func() {
				interact()
				st.ToggleMute(target, now)
			})
			renderVideoVolumeSlider(opts.ID+"-vol", pal, theater, target, st, vol, isMuted, opts.OnInteract)

			shownRate := st.effectiveBaseRate(target)
			if st.BoostActive {
				shownRate = videoBoostRate
			}
			speedActive := st.BoostActive || st.SpeedMenuOpen || math.Abs(shownRate-1.0) > 0.01
			speedBtn := renderVideoTextPill(opts.ID+"-speed", formatPlaybackRate(shownRate), theme.Tr("倍速", "Speed"), speedActive, theater)
			RichTooltip(speedBtn, TooltipSpec{
				Placement: TooltipAbove,
				Rows: []TooltipRow{
					{Trigger: theme.Tr("切换播放倍速", "Playback speed"), Shortcut: "< / >"},
					{Trigger: theme.Tr("按住右键 / → 3x 倍速", "Hold Right / → for 3x")},
				},
			})
			// TODO(mygo 1.0): this handler changes st.SpeedMenuOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			speedBtn.OnClick(func() {
				interact()
				st.SpeedMenuOpen = !st.SpeedMenuOpen
			})

			if opts.OnToggleFullscreen != nil {
				fsIcon, fsTip := svgVidExpand, theme.Tr("全屏", "Fullscreen")
				if opts.IsFullscreen {
					fsIcon, fsTip = svgVidExitExpand, theme.Tr("退出全屏", "Exit Fullscreen")
				}
				renderVideoGlyphButton(opts.ID+"-fullscreen", fsIcon, fsTip, "F", opts.IsFullscreen, theater).OnClick(func() {
					interact()
					opts.OnToggleFullscreen()
				})
			}
			if opts.OnOpenExternal != nil {
				openBtn := IconButton(icons.LinkOpen, IconButtonOptions{
					ID:       opts.ID + "-open-ext",
					Label:    theme.Tr("用默认播放器打开", "Open in default player"),
					Tooltip:  theme.Tr("用默认播放器打开", "Open in default player"),
					Size:     theme.IconButtonBox,
					IconSize: theme.IconInline,
				})
				openBtn.OnClick(func() {
					player.Pause()
					opts.OnOpenExternal()
				})
			}
		})
	})
}

// renderVideoTextPill is a ghost pill button holding short text, as the speed control.
func renderVideoTextPill(id, text, label string, active, theater bool) ui.Element {
	pal := theme.Ocean()
	hoveredSig := ui.NewSignal(false)
	pressedSig := ui.NewSignal(false)
	btn := ui.ButtonBase().Key(id).Style(
		s.Height(theme.IconButtonBox), s.Padding(0, theme.Space8, 0, theme.Space8),
		s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.RadiusPill), s.Cursor(s.CursorPointer),
		s.Background(func() s.Color {
			hov, prs := hoveredSig.Get(), pressedSig.Get()
			if theater {
				switch {
				case active || prs:
					return pal.LightboxChromeActive()
				case hov:
					return pal.LightboxChromeHover()
				}
				return s.Transparent
			}
			switch {
			case active || prs:
				return pal.Selected
			case hov:
				return pal.Hover
			}
			return s.Transparent
		}),
		ui.Animate(&ui.Transition{Animation: FadeColor}),
	).Label(label).FocusRing(false)
	btn.OnHover(func(in bool) { hoveredSig.Set(in) })
	btn.OnPress(func(down bool) { pressedSig.Set(down) })
	fgFn := func() s.Color {
		hov, prs := hoveredSig.Get(), pressedSig.Get()
		if theater {
			if active || prs || hov {
				return pal.LightboxChromeFG()
			}
			return pal.LightboxChromeMutedFG()
		}
		if active || prs || hov {
			return pal.Text
		}
		return pal.TextSecondary
	}
	btn.Children(func() {
		ApplyUIFontFeatures(ui.Text(text).
			Style(s.FontSize(theme.FontMeta), s.FixedLineHeight(theme.LineMeta), s.FontWeight(s.Weight(
				theme.WeightControl)), s.TextColor(fgFn), s.SingleLine(true)), "tnum")
	})
	return btn
}

// renderVideoSpeedCapsule is the small capsule of playback rates floating above the dock.
func renderVideoSpeedCapsule(id string, st *VideoControlState, target videoControlTarget, now time.Time, theater bool) {
	cur := st.effectiveBaseRate(target)
	tray := ui.Row().Key(id).Style(s.Padding(0, theme.Space6, 0, theme.Space6), s.Gap(theme.Space2), s.Align(s.Center), videoBadgeTransition())
	videoCapsuleSurface(tray, theater)
	tray.Children(func() {
		for _, rate := range videoPlaybackRates {
			r := rate
			lbl := formatPlaybackRate(r)
			btn := renderVideoTextPill(fmt.Sprintf("%s-%s", id, lbl), lbl, lbl, math.Abs(cur-r) < 0.01, theater)
			btn.OnClick(func() {
				st.SetBaseRate(target, r, now)
				st.SpeedMenuOpen = false
				Invalidate()
			})
		}
	})
}
