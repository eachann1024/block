package ui

import (
	"fmt"
	"math"
	"sync"
	"time"

	"block/internal/icons"
	"block/internal/theme"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	videoSeekStep          = 5 * time.Second
	videoSeekLargeStep     = 10 * time.Second
	videoFrameStep         = 33 * time.Millisecond
	videoVolumeStep        = 0.10
	videoBoostRate         = 3.0
	videoRightHoldDelay    = 220 * time.Millisecond
	videoOSDDuration       = 1100 * time.Millisecond
	videoResumeOSDExtra    = 1400 * time.Millisecond
	videoScrubSeekInterval = 90 * time.Millisecond
	videoBoostSourceNone   = 0
	videoBoostSourceKey    = 1
	videoBoostSourceMouse  = 2
)

var videoPlaybackRates = []float64{0.5, 0.75, 1.0, 1.25, 1.5, 2.0, 3.0}

// videoControlTarget abstracts *ui.VideoPlayer so playback logic and the hold-right
// 3x boost state machine can be exercised deterministically in unit tests.
type videoControlTarget interface {
	Play()
	Pause()
	Playing() bool
	Ended() bool
	Duration() time.Duration
	Position() time.Duration
	Seek(d time.Duration)
	Rate() float64
	SetRate(r float64)
	Volume() float64
	SetVolume(v float64)
	Muted() bool
	SetMuted(m bool)
	Loop() bool
	SetLoop(loop bool)
}

type uiVideoTarget struct {
	p *ui.VideoPlayer
}

func (t uiVideoTarget) Play()                   { t.p.Play() }
func (t uiVideoTarget) Pause()                  { t.p.Pause() }
func (t uiVideoTarget) Playing() bool           { return t.p.Playing() }
func (t uiVideoTarget) Ended() bool             { return t.p.Ended() }
func (t uiVideoTarget) Duration() time.Duration { return t.p.Duration() }
func (t uiVideoTarget) Position() time.Duration { return t.p.Position() }
func (t uiVideoTarget) Seek(d time.Duration)    { t.p.Seek(d) }
func (t uiVideoTarget) Rate() float64           { return t.p.Rate() }
func (t uiVideoTarget) SetRate(r float64)       { t.p.SetRate(r) }
func (t uiVideoTarget) Volume() float64         { return t.p.Volume() }
func (t uiVideoTarget) SetVolume(v float64)     { t.p.SetVolume(v) }
func (t uiVideoTarget) Muted() bool             { return t.p.Muted() }
func (t uiVideoTarget) SetMuted(m bool)         { t.p.SetMuted(m) }
func (t uiVideoTarget) Loop() bool              { return t.p.Loop() }
func (t uiVideoTarget) SetLoop(loop bool)       { t.p.SetLoop(loop) }

// VideoControlState stores per-player UI and playback control state shared
// between inline video players and the full-window media lightbox.
type VideoControlState struct {
	BaseRate        float64
	BoostActive     bool
	BoostSource     uint8
	BoostSavedRate  float64
	BoostWasPaused  bool
	RightKeyPending bool
	RightKeyDownAt  time.Time
	SavedVolume     float64
	SavedPosition   time.Duration

	Scrubbing      bool
	ScrubTarget    time.Duration
	lastScrubSeek  time.Time
	lastSeekTarget time.Duration
	VolScrubbing   bool
	SpeedMenuOpen  bool
	DockHovered    bool
	posSig         *ui.Signal[time.Duration]

	OSDText      string
	OSDBadge     string
	OSDUntil     time.Time
	OSDVolume    float64
	OSDHasVolume bool

	pulseAt       time.Time
	pulsePlaying  bool
	toggleBurstAt time.Time
	toggleBurst   int
	confettiAt    time.Time
	wasEnded      bool

	// played turns true once playback has started or the playhead has moved; the cover hides from then on.
	played bool
	// clickWasPlaying is the play state before the last stage click, restored when it turns out to be a double click.
	clickWasPlaying bool

	rightMouseDownAt  time.Time
	rightMouseBoosted bool
	menuOpen          bool
	menuX, menuY      float32
	menuCursor        int

	PendingPlay bool
}

func (s *VideoControlState) posSignal(pos time.Duration) *ui.Signal[time.Duration] {
	if s.posSig == nil {
		s.posSig = ui.NewSignal(pos)
	} else if !s.Scrubbing && s.posSig.Peek() != pos {
		s.posSig.Set(pos)
	}
	return s.posSig
}

// ResetTransient clears transient gesture/OSD state while preserving BaseRate and SavedVolume.
func (s *VideoControlState) ResetTransient() {
	if s == nil {
		return
	}
	s.Scrubbing = false
	s.lastScrubSeek = time.Time{}
	s.VolScrubbing = false
	s.SpeedMenuOpen = false
	s.RightKeyPending = false
	s.RightKeyDownAt = time.Time{}
	s.OSDText = ""
	s.OSDBadge = ""
	s.OSDUntil = time.Time{}
	s.OSDHasVolume = false
	s.PendingPlay = false
	s.pulseAt = time.Time{}
	s.confettiAt = time.Time{}
}

// NoteResumed marks the player as picked up at pos from an earlier session: the cover stays away
// and a short notice says where playback continues.
func (s *VideoControlState) NoteResumed(pos time.Duration) {
	if s == nil || pos <= 0 {
		return
	}
	s.played = true
	s.showOSD(theme.Tr("上次看到 ", "Resuming at ")+FormatMediaDuration(pos), time.Now().Add(videoResumeOSDExtra))
}

// CarryFrom takes over the listening preferences of the player this one replaces.
func (s *VideoControlState) CarryFrom(src *VideoControlState) {
	if s == nil || src == nil {
		return
	}
	s.BaseRate = src.BaseRate
	s.SavedVolume = src.SavedVolume
}

// renderVideoSiblingButton draws the previous or next video button that flanks a dock's play button.
func renderVideoSiblingButton(opts VideoPlayerOptions, dark, next bool) {
	id, glyph, tip, key, fn := "-prev", svgVidPrev, theme.Tr("上一个视频", "Previous Video"), "⇧P", opts.OnPrev
	if next {
		id, glyph, tip, key, fn = "-next", svgVidNext, theme.Tr("下一个视频", "Next Video"), "⇧N", opts.OnNext
	}
	if fn != nil {
		btn := renderVideoGlyphButton(opts.ID+id, glyph, tip, key, false, dark)
		btn.OnClick(func() {
			if opts.OnInteract != nil {
				opts.OnInteract()
			}
			fn()
		})
	}
}

func (s *VideoControlState) effectiveBaseRate(target videoControlTarget) float64 {
	if s != nil && s.BaseRate > 0 {
		return s.BaseRate
	}
	if target != nil {
		if r := target.Rate(); r > 0 {
			return r
		}
	}
	return 1.0
}

func (s *VideoControlState) showOSD(text string, now time.Time) {
	s.showOSDWithBadge(text, "", now)
}

func (s *VideoControlState) showOSDWithBadge(text, badge string, now time.Time) {
	if s == nil {
		return
	}
	s.OSDText = text
	s.OSDBadge = badge
	s.OSDUntil = now.Add(videoOSDDuration)
	s.OSDHasVolume = false
}

func (s *VideoControlState) showVolumeOSD(vol float64, muted bool, now time.Time) {
	if s == nil {
		return
	}
	s.OSDBadge = ""
	if muted || vol <= 0.001 {
		s.OSDText = theme.Tr("静音", "Muted")
		s.OSDVolume = 0
	} else {
		pct := int(math.Round(clampFloat64(vol, 0, 1) * 100))
		s.OSDText = fmt.Sprintf("%s %d%%", theme.Tr("音量", "Volume"), pct)
		s.OSDVolume = clampFloat64(vol, 0, 1)
	}
	s.OSDUntil = now.Add(videoOSDDuration)
	s.OSDHasVolume = true
}

// TogglePlayPause toggles playback, restarting from the beginning if the video ended.
func (s *VideoControlState) TogglePlayPause(target videoControlTarget, now time.Time) {
	if target == nil {
		return
	}
	if target.Ended() {
		target.Seek(0)
		target.Play()
		s.notePlayToggle(true, now)
		return
	}
	if target.Playing() {
		target.Pause()
		s.notePlayToggle(false, now)
	} else {
		target.Play()
		s.notePlayToggle(true, now)
	}
}

// SeekBy moves the playhead by delta seconds, clamped to [0, duration].
func (s *VideoControlState) SeekBy(target videoControlTarget, delta time.Duration, now time.Time) {
	if target == nil {
		return
	}
	pos := target.Position()
	dur := target.Duration()
	if target.Ended() && dur > 0 {
		pos = dur
	}
	next := pos + delta
	if next < 0 {
		next = 0
	}
	if dur > 0 && next > dur {
		next = dur
	}
	target.Seek(next)
	secs := int(math.Round(delta.Seconds()))
	if secs >= 0 {
		s.showOSD(fmt.Sprintf("+%ds", secs), now)
	} else {
		s.showOSD(fmt.Sprintf("%ds", secs), now)
	}
}

// SeekToRatio jumps to ratio in [0, 1] of the video's duration.
func (s *VideoControlState) SeekToRatio(target videoControlTarget, ratio float64, now time.Time, showOSD bool) {
	if target == nil {
		return
	}
	dur := target.Duration()
	if dur <= 0 {
		return
	}
	r := clampFloat64(ratio, 0, 1)
	dest := time.Duration(float64(dur) * r)
	target.Seek(dest)
	if showOSD {
		s.showOSD(FormatMediaDuration(dest), now)
	}
}

// FrameStep steps one video frame (~33ms) forward or backward when paused.
func (s *VideoControlState) FrameStep(target videoControlTarget, forward bool, now time.Time) {
	if target == nil {
		return
	}
	if target.Playing() {
		target.Pause()
	}
	delta := videoFrameStep
	label := theme.Tr("下一帧", "Next frame")
	if !forward {
		delta = -videoFrameStep
		label = theme.Tr("上一帧", "Prev frame")
	}
	pos := target.Position() + delta
	if pos < 0 {
		pos = 0
	}
	if dur := target.Duration(); dur > 0 && pos > dur {
		pos = dur
	}
	target.Seek(pos)
	s.showOSD(label, now)
}

// AdjustVolume changes volume by delta in [-1, 1], automatically unmuting when increasing.
func (s *VideoControlState) AdjustVolume(target videoControlTarget, delta float64, now time.Time) {
	if target == nil {
		return
	}
	cur := target.Volume()
	if target.Muted() {
		if delta > 0 {
			cur = 0
			target.SetMuted(false)
		} else {
			s.showVolumeOSD(0, true, now)
			return
		}
	}
	next := clampFloat64(math.Round((cur+delta)*100)/100, 0, 1)
	target.SetVolume(next)
	if next > 0.001 {
		target.SetMuted(false)
		s.SavedVolume = next
	} else {
		target.SetMuted(true)
	}
	s.showVolumeOSD(next, next <= 0.001, now)
}

// SetVolumeDirect sets volume from a slider interaction in [0, 1].
func (s *VideoControlState) SetVolumeDirect(target videoControlTarget, vol float64, now time.Time) {
	if target == nil {
		return
	}
	next := clampFloat64(vol, 0, 1)
	target.SetVolume(next)
	if next <= 0.001 {
		target.SetMuted(true)
	} else {
		target.SetMuted(false)
		s.SavedVolume = next
	}
	s.showVolumeOSD(next, next <= 0.001, now)
}

// ToggleMute toggles mute while remembering the previous non-zero volume.
func (s *VideoControlState) ToggleMute(target videoControlTarget, now time.Time) {
	if target == nil {
		return
	}
	if target.Muted() || target.Volume() <= 0.001 {
		restore := s.SavedVolume
		if restore <= 0.05 {
			restore = 1.0
		}
		target.SetVolume(restore)
		target.SetMuted(false)
		s.showVolumeOSD(restore, false, now)
	} else {
		s.SavedVolume = target.Volume()
		target.SetMuted(true)
		s.showVolumeOSD(0, true, now)
	}
}

// ToggleLoop toggles continuous looping for the player.
func (s *VideoControlState) ToggleLoop(target videoControlTarget, now time.Time) {
	if target == nil {
		return
	}
	next := !target.Loop()
	target.SetLoop(next)
	if next {
		s.showOSD(theme.Tr("循环播放：开", "Loop: On"), now)
	} else {
		s.showOSD(theme.Tr("循环播放：关", "Loop: Off"), now)
	}
}

// SetBaseRate updates the user's preferred playback speed and applies it immediately
// unless a temporary 3x boost is currently held.
func (s *VideoControlState) SetBaseRate(target videoControlTarget, rate float64, now time.Time) {
	if rate <= 0 {
		rate = 1.0
	}
	s.BaseRate = rate
	if target != nil {
		if s.BoostActive {
			s.BoostSavedRate = rate
		} else {
			target.SetRate(rate)
		}
	}
	label := formatPlaybackRate(rate)
	badge := ""
	switch {
	case rate <= 0.5:
		badge = theme.Tr("慢慢看", "Slow and steady")
	case rate >= videoBoostRate:
		badge = theme.Tr("起飞", "Liftoff")
	}
	s.showOSDWithBadge(label, badge, now)
}

// StepRate moves to the next slower (dir < 0) or faster (dir > 0) preset playback speed.
func (s *VideoControlState) StepRate(target videoControlTarget, dir int, now time.Time) {
	cur := s.effectiveBaseRate(target)
	bestIdx := 2 // 1.0x
	bestDiff := math.MaxFloat64
	for i, r := range videoPlaybackRates {
		if d := math.Abs(r - cur); d < bestDiff {
			bestDiff = d
			bestIdx = i
		}
	}
	nextIdx := bestIdx + dir
	if nextIdx < 0 {
		nextIdx = 0
	} else if nextIdx >= len(videoPlaybackRates) {
		nextIdx = len(videoPlaybackRates) - 1
	}
	s.SetBaseRate(target, videoPlaybackRates[nextIdx], now)
}

// StartBoost activates temporary 3x playback speed, remembering base rate and pause state.
func (s *VideoControlState) StartBoost(target videoControlTarget, source uint8) {
	if s == nil || target == nil {
		return
	}
	if s.BoostActive {
		return
	}
	base := s.effectiveBaseRate(target)
	s.BaseRate = base
	s.BoostSavedRate = base
	s.BoostWasPaused = !target.Playing()
	s.BoostActive = true
	s.BoostSource = source
	target.SetRate(videoBoostRate)
	if !target.Playing() {
		if target.Ended() {
			target.Seek(0)
		}
		target.Play()
	}
}

// EndBoost restores the original playback speed (and paused state if it was paused before boost).
func (s *VideoControlState) EndBoost(target videoControlTarget) {
	if s == nil {
		return
	}
	wasBoosted := s.BoostActive
	savedRate := s.BoostSavedRate
	wasPaused := s.BoostWasPaused
	s.BoostActive = false
	s.BoostSource = videoBoostSourceNone
	s.BoostSavedRate = 0
	s.BoostWasPaused = false
	s.RightKeyPending = false
	s.RightKeyDownAt = time.Time{}

	if !wasBoosted || target == nil {
		return
	}
	if savedRate <= 0 {
		savedRate = s.effectiveBaseRate(target)
	}
	target.SetRate(savedRate)
	if wasPaused {
		target.Pause()
	}
}

// EndPlayerBoost is a convenience wrapper for *ui.VideoPlayer callers.
func (s *VideoControlState) EndPlayerBoost(player *ui.VideoPlayer) {
	if s == nil {
		return
	}
	if player == nil {
		s.EndBoost(nil)
		return
	}
	s.EndBoost(uiVideoTarget{p: player})
}

// BeginRightKey records a fresh right-arrow press. If stillDown is already false
// (single-frame tap), it immediately seeks forward +5s; otherwise it waits up to
// videoRightHoldDelay to distinguish a tap (+5s) from a hold (3x speed).
func (s *VideoControlState) BeginRightKey(target videoControlTarget, stillDown bool, now time.Time) (bool, time.Duration) {
	if s == nil || target == nil {
		return false, 0
	}
	if !stillDown {
		s.SeekBy(target, videoSeekStep, now)
		return false, 0
	}
	s.RightKeyPending = true
	s.RightKeyDownAt = now
	return true, videoRightHoldDelay
}

// UpdateRightKey advances the right-arrow tap-vs-hold state machine on every frame.
func (s *VideoControlState) UpdateRightKey(target videoControlTarget, stillDown bool, now time.Time) (bool, time.Duration) {
	if s == nil {
		return false, 0
	}
	if !s.RightKeyPending {
		if s.BoostActive && s.BoostSource == videoBoostSourceKey && !stillDown {
			s.EndBoost(target)
		}
		return false, 0
	}
	if !stillDown {
		if s.BoostActive && s.BoostSource == videoBoostSourceKey {
			s.EndBoost(target)
		} else {
			s.RightKeyPending = false
			s.RightKeyDownAt = time.Time{}
			s.SeekBy(target, videoSeekStep, now)
		}
		return false, 0
	}
	if s.BoostActive {
		return false, 0
	}
	elapsed := now.Sub(s.RightKeyDownAt)
	if elapsed >= videoRightHoldDelay {
		s.StartBoost(target, videoBoostSourceKey)
		return false, 0
	}
	return true, videoRightHoldDelay - elapsed
}

// UpdateMouseBoost activates 3x speed while the secondary (right) mouse button is held
// over the video canvas and restores the original speed as soon as it is released.
func (s *VideoControlState) UpdateMouseBoost(target videoControlTarget, rightHeld bool, now time.Time) {
	if s == nil || target == nil {
		return
	}
	// A short right click opens the menu; only a held button boosts.
	if rightHeld {
		if s.rightMouseDownAt.IsZero() {
			s.rightMouseDownAt = now
			s.rightMouseBoosted = false
		}
		if !s.BoostActive && now.Sub(s.rightMouseDownAt) >= videoRightHoldDelay {
			s.StartBoost(target, videoBoostSourceMouse)
			s.rightMouseBoosted = true
		}
		return
	}
	s.rightMouseDownAt = time.Time{}
	if s.BoostActive && s.BoostSource == videoBoostSourceMouse {
		s.EndBoost(target)
	}
}

// FormatMediaDuration formats a media timestamp as MM:SS or H:MM:SS.
func FormatMediaDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d / time.Second)
	h := total / 3600
	m := (total % 3600) / 60
	sec := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%02d:%02d", m, sec)
}

func formatPlaybackRate(r float64) string {
	if math.Abs(r-math.Round(r)) < 0.01 {
		return fmt.Sprintf("%.0fx", math.Round(r))
	}
	if math.Abs(r*10-math.Round(r*10)) < 0.01 {
		return fmt.Sprintf("%.1fx", r)
	}
	return fmt.Sprintf("%.2fx", r)
}

func clampFloat64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// VideoPlayerOptions configures RenderVideoPlayer for inline or lightbox usage.
type VideoPlayerOptions struct {
	ID                 string
	Label              string
	PlayProbeID        string
	MaxHeight          float32
	PlaceholderHeight  float32
	StageWidth         float32
	StageHeight        float32
	InLightbox         bool
	FillMode           bool
	HideVideo          bool
	IsFullscreen       bool
	ChromeHidden       bool
	TopInset           float32
	BottomInset        float32
	HandleKeyboard     bool
	AllowVolumeKeys    bool
	KeyboardOverlay    *ui.Element
	OnExpand           func()
	OnToggleFullscreen func()
	OnToggleFill       func()
	OnOpenExternal     func()
	OnInteract         func()
	// OnPrev and OnNext switch to the neighbouring video; nil hides the control.
	OnPrev        func()
	OnNext        func()
	Poster        ui.ImageSource
	PosterLoading bool
	OnRequestPlay func()
	// PosterUntilPlayed keeps Poster over a loaded player as its cover until playback first starts.
	PosterUntilPlayed bool
	// FollowTheme paints a lightbox-style stage with the app's light or dark theme instead of the theater dark.
	FollowTheme bool
	// CaptureKeys makes the player hold the keyboard focus: a click anywhere in it, buttons included,
	// returns focus to the player so Space and friends always drive playback, never the last button pressed.
	CaptureKeys bool
}

// HandleVideoShortcuts processes video keyboard controls (Space/K, Left/Right, Hold-Right 3x,
// Up/Down volume, M mute, R loop, F expand, J/L ±10s, Home/End, 0-9 jump, ,/. frame step, </> speed).
func HandleVideoShortcuts(overlay *ui.Element, player *ui.VideoPlayer, st *VideoControlState, allowVolume bool, onExpand func()) {
	handleVideoShortcuts(nil, overlay, player, st, allowVolume, onExpand, nil, nil)
}

// handleVideoShortcuts is HandleVideoShortcuts with an optional focus scope: keys registered on it
// beat a focused button inside the player, so Space never presses that button instead of playing.
func handleVideoShortcuts(scope, overlay *ui.Element, player *ui.VideoPlayer, st *VideoControlState, allowVolume bool, onExpand, onPrev, onNext func()) {
	c := ui.Current()
	if player == nil || st == nil {
		return
	}
	target := uiVideoTarget{p: player}
	now := c.Now()

	bind := func(mods ui.Modifiers, key ui.Key, fn func()) {
		fired := func() {
			fn()
			InvalidateContext(c)
		}
		if scope != nil && scope.Valid() {
			scope.OnShortcut(mods, key, fired)
		}
		if overlay != nil && overlay.Valid() {
			overlay.OverlayShortcut(mods, key, fired)
		} else {
			ui.Shortcut(mods, key, fired)
		}
	}

	// Keep hold-right 3x boost responsive across frames.
	if wake, wait := st.UpdateRightKey(target, c.KeyDown(ui.KeyRight), now); wake {
		ScheduleInvalidate(wait + 10*time.Millisecond)
	}

	togglePlay := func() {
		st.TogglePlayPause(target, time.Now())
	}
	bind(0, ui.KeySpace, togglePlay)
	bind(0, ui.KeyK, togglePlay)
	bind(0, ui.KeyRight, func() {
		if wake, wait := st.BeginRightKey(target, c.KeyDown(ui.KeyRight), time.Now()); wake {
			ScheduleInvalidate(wait + 10*time.Millisecond)
		}
	})
	bind(0, ui.KeyLeft, func() { st.SeekBy(target, -videoSeekStep, time.Now()) })
	bind(ui.Shift, ui.KeyRight, func() { st.SeekBy(target, videoSeekLargeStep, time.Now()) })
	bind(0, ui.KeyL, func() { st.SeekBy(target, videoSeekLargeStep, time.Now()) })
	bind(ui.Shift, ui.KeyLeft, func() { st.SeekBy(target, -videoSeekLargeStep, time.Now()) })
	bind(0, ui.KeyJ, func() { st.SeekBy(target, -videoSeekLargeStep, time.Now()) })
	if allowVolume {
		bind(0, ui.KeyUp, func() { st.AdjustVolume(target, videoVolumeStep, time.Now()) })
		bind(0, ui.KeyDown, func() { st.AdjustVolume(target, -videoVolumeStep, time.Now()) })
	}
	bind(0, ui.KeyM, func() { st.ToggleMute(target, time.Now()) })
	bind(0, ui.KeyR, func() { st.ToggleLoop(target, time.Now()) })
	if onExpand != nil {
		bind(0, ui.KeyF, onExpand)
	}
	if onNext != nil {
		bind(ui.Shift, ui.KeyN, onNext)
		bind(0, ui.KeyPageDown, onNext)
	}
	if onPrev != nil {
		bind(ui.Shift, ui.KeyP, onPrev)
		bind(0, ui.KeyPageUp, onPrev)
	}
	bind(0, ui.KeyHome, func() { st.SeekToRatio(target, 0, time.Now(), true) })
	bind(0, ui.KeyEnd, func() { st.SeekToRatio(target, 0.99, time.Now(), true) })
	bind(0, ui.KeyComma, func() { st.FrameStep(target, false, time.Now()) })
	bind(0, ui.KeyPeriod, func() { st.FrameStep(target, true, time.Now()) })
	bind(ui.Shift, ui.KeyComma, func() { st.StepRate(target, -1, time.Now()) })
	bind(ui.Shift, ui.KeyPeriod, func() { st.StepRate(target, 1, time.Now()) })
	digitKeys := [10]ui.Key{
		ui.Key0, ui.Key1, ui.Key2, ui.Key3, ui.Key4,
		ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9,
	}
	for i, dk := range digitKeys {
		idx := i
		bind(0, dk, func() { st.SeekToRatio(target, float64(idx)/10.0, time.Now(), true) })
	}
}

// Inline media SVGs parsed once so video controls stay razor sharp across DPI scales
// without adding extra icon asset files.
var (
	videoIconsOnce   sync.Once
	svgVidPlay       *ui.SVG
	svgVidPause      *ui.SVG
	svgVidReplay     *ui.SVG
	svgVidRewind     *ui.SVG
	svgVidForward    *ui.SVG
	svgVidVolHigh    *ui.SVG
	svgVidVolLow     *ui.SVG
	svgVidVolMute    *ui.SVG
	svgVidLoop       *ui.SVG
	svgVidExpand     *ui.SVG
	svgVidExitExpand *ui.SVG
	svgVidFastSpeed  *ui.SVG
	svgVidPrev       *ui.SVG
	svgVidNext       *ui.SVG
)

func loadVideoIcons() {
	videoIconsOnce.Do(func() {
		parse := func(src string) *ui.SVG {
			s, _ := ui.ParseSVG([]byte(src))
			return s
		}
		svgVidPlay = parse(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor"><path d="M4.5 2.9a.75.75 0 0 1 1.13-.65l8.1 4.85a.75.75 0 0 1 0 1.29l-8.1 4.85a.75.75 0 0 1-1.13-.65V2.9z"/></svg>`)
		svgVidPause = parse(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor"><rect x="3.5" y="2.75" width="3.2" height="10.5" rx="1"/><rect x="9.3" y="2.75" width="3.2" height="10.5" rx="1"/></svg>`)
		svgVidReplay = parse(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M3.2 7.5A4.8 4.8 0 1 1 4.6 11"/><path d="M3.2 4.2v3.3h3.3"/></svg>`)
		svgVidRewind = parse(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor"><path d="M7.8 4.1a.65.65 0 0 0-1-.54L2.3 7.1a.65.65 0 0 0 0 1.02l4.5 3.54a.65.65 0 0 0 1-.54V4.1z"/><path d="M13.8 4.1a.65.65 0 0 0-1-.54L8.3 7.1a.65.65 0 0 0 0 1.02l4.5 3.54a.65.65 0 0 0 1-.54V4.1z"/></svg>`)
		svgVidForward = parse(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor"><path d="M2.2 4.1a.65.65 0 0 1 1-.54l4.5 3.54a.65.65 0 0 1 0 1.02l-4.5 3.54a.65.65 0 0 1-1-.54V4.1z"/><path d="M8.2 4.1a.65.65 0 0 1 1-.54l4.5 3.54a.65.65 0 0 1 0 1.02l-4.5 3.54a.65.65 0 0 1-1-.54V4.1z"/></svg>`)
		svgVidVolHigh = parse(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2.2 6.2h2.6l3.4-2.8v9.2L4.8 9.8H2.2z" fill="currentColor" stroke="none"/><path d="M10.8 5.5a3.5 3.5 0 0 1 0 5"/><path d="M12.8 3.6a6 6 0 0 1 0 8.8"/></svg>`)
		svgVidVolLow = parse(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2.2 6.2h2.6l3.4-2.8v9.2L4.8 9.8H2.2z" fill="currentColor" stroke="none"/><path d="M10.8 5.6a3.4 3.4 0 0 1 0 4.8"/></svg>`)
		svgVidVolMute = parse(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2.2 6.2h2.6l3.4-2.8v9.2L4.8 9.8H2.2z" fill="currentColor" stroke="none"/><path d="M10.5 6l3.5 4M14 6l-3.5 4"/></svg>`)
		svgVidLoop = parse(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M11.5 2.5L13.8 4.8 11.5 7.1"/><path d="M2.5 7.8V6.3a1.5 1.5 0 0 1 1.5-1.5h9.5"/><path d="M4.5 13.5L2.2 11.2 4.5 8.9"/><path d="M13.5 8.2v1.5a1.5 1.5 0 0 1-1.5 1.5H2.5"/></svg>`)
		svgVidExpand = parse(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M10 2.5h3.5V6"/><path d="M6 13.5H2.5V10"/><path d="M13.5 2.5L9.3 6.7"/><path d="M2.5 13.5l4.2-4.2"/></svg>`)
		svgVidExitExpand = parse(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M13.5 6H10V2.5"/><path d="M2.5 10H6v3.5"/><path d="M10 6l3.5-3.5"/><path d="M6 10l-3.5 3.5"/></svg>`)
		svgVidPrev = parse(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor"><rect x="2.8" y="3" width="1.8" height="10" rx=".9"/><path d="M13 3.6a.7.7 0 0 0-1.1-.57l-6.2 4.4a.7.7 0 0 0 0 1.14l6.2 4.4a.7.7 0 0 0 1.1-.57V3.6z"/></svg>`)
		svgVidNext = parse(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor"><path d="M3 3.6a.7.7 0 0 1 1.1-.57l6.2 4.4a.7.7 0 0 1 0 1.14l-6.2 4.4A.7.7 0 0 1 3 12.4V3.6z"/><rect x="11.4" y="3" width="1.8" height="10" rx=".9"/></svg>`)
		svgVidFastSpeed = parse(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor"><path d="M1.8 4.2a.6.6 0 0 1 .93-.5l4.2 3.3a.6.6 0 0 1 0 .96l-4.2 3.3a.6.6 0 0 1-.93-.5V4.2z"/><path d="M6.8 4.2a.6.6 0 0 1 .93-.5l4.2 3.3a.6.6 0 0 1 0 .96l-4.2 3.3a.6.6 0 0 1-.93-.5V4.2z"/><path d="M11.8 4.2a.6.6 0 0 1 .93-.5l2.1 1.7a.6.6 0 0 1 0 .96l-2.1 1.7a.6.6 0 0 1-.93-.5V4.2z"/></svg>`)
	})
}

// DrawMediaExpandBadge renders a subtle translucent top-right zoom/expand badge over
// an image or video when hovered. Returns the badge element (caller attaches OnClick if desired).
func DrawMediaExpandBadge(id string, tooltip string, visible bool, onClick ...func()) ui.Element {
	if !visible {
		return ui.Element{}
	}
	loadVideoIcons()
	pal := theme.Ocean()
	btn := ui.ButtonBase().Key(id).
		Style(
			style.Position(style.Absolute), style.Top(theme.Space8), style.Right(theme.Space8),
			style.Width(theme.HeightCompact), style.Height(theme.HeightCompact),
			style.Align(style.Center), style.Justify(style.Center),
			style.Radius(theme.RadiusMD), style.Cursor(style.CursorPointer),
		).
		Label(tooltip)
	if theme.GlassShellEnabled() {
		FloatingSurface(btn, FloatingMediaTooltip).Style(
			style.Radius(theme.RadiusListG),
			style.Hover(style.BorderColor(pal.LightboxChromeFG().Alpha(0.35))),
			style.Pressed(style.BorderColor(pal.LightboxChromeFG().Alpha(0.65))),
		)
		applyMediaControlColors(btn, pal, style.Transparent, style.Transparent, true)
	} else {
		btn.Style(
			style.Background(pal.ImageOverlayBadgeBG()),
			style.Hover(style.Background(pal.ImageOverlayBadgeHoverBG())),
			style.Pressed(style.Background(pal.ImageOverlayBadgeHoverBG())),
		)
		Elevate(btn, theme.ElevationRaised)
	}
	if tooltip != "" {
		Tooltip(btn, tooltip)
	}
	if len(onClick) > 0 && onClick[0] != nil {
		fn := onClick[0]
		btn.OnClick(fn)
	}
	btn.Children(func() {
		if svgVidExpand != nil {
			ui.Icon(svgVidExpand).Style(style.Width(theme.IconInline), style.Height(theme.IconInline), style.TextColor(pal.ImageOverlayBadgeFG()))
		}
	})
	return btn
}

// RenderVideoPlayer draws a complete Ocean Paper video player with interactive progress
// scrubber, seek ±5s, hold-right 3x speed boost (both keyboard → and right mouse button),
// volume/mute slider, playback speed selector, loop toggle, OSD feedback, and expand action.
func RenderVideoPlayer(player *ui.VideoPlayer, st *VideoControlState, opts VideoPlayerOptions) ui.Element {
	c := ui.Current()
	loadVideoIcons()
	pal := theme.Ocean()
	if opts.ID == "" {
		opts.ID = "video-player"
	}
	if st == nil {
		st = &VideoControlState{}
	}
	if st.BaseRate <= 0 {
		if player != nil && player.Rate() > 0 {
			st.BaseRate = player.Rate()
		} else {
			st.BaseRate = 1.0
		}
	}
	if st.SavedVolume <= 0 {
		if player != nil && player.Volume() > 0 {
			st.SavedVolume = player.Volume()
		} else {
			st.SavedVolume = 1.0
		}
	}

	now := c.Now()
	target := uiVideoTarget{p: player}

	// Auto-start playback once a deferred decoder finishes warming up after click-to-play.
	if player != nil && player.Ready() && st.PendingPlay {
		st.PendingPlay = false
		player.Play()
	}

	// Keep the UI ticking smoothly while playing or while an OSD pill is visible.
	if player != nil && player.Playing() && !st.Scrubbing && !st.VolScrubbing {
		ScheduleInvalidate(100 * time.Millisecond)
	}
	osdActive := !st.OSDUntil.IsZero() && now.Before(st.OSDUntil)
	if osdActive {
		if rem := st.OSDUntil.Sub(now); rem > 0 {
			ScheduleInvalidate(rem + 10*time.Millisecond)
		}
	}

	if player != nil && (player.Playing() || player.Position() > 0 || st.Scrubbing || st.PendingPlay) {
		st.played = true
	}
	showCover := opts.PosterUntilPlayed && opts.Poster != nil && player != nil && !st.played && !opts.HideVideo
	// chromeGone: the controls are hidden for undisturbed viewing, and the pointer hides with them.
	chromeGone := opts.InLightbox && opts.ChromeHidden && player != nil && player.Playing() &&
		!st.Scrubbing && !st.VolScrubbing && !st.SpeedMenuOpen && !st.menuOpen

	floatingDock := opts.InLightbox
	darkDock := opts.InLightbox && !opts.FollowTheme
	glassMode := theme.GlassShellEnabled()
	stageBG := pal.LightboxStageBG()
	if opts.FollowTheme {
		stageBG = pal.Paper
	}

	var root ui.Element
	if opts.InLightbox {
		root = ui.Box().Key(opts.ID).
			Style(style.Width(max(opts.StageWidth, 240)), style.Height(max(opts.StageHeight, 180)), style.Background(stageBG), style.Overflow(style.Clip))
	} else {
		root = ui.Column().Key(opts.ID).Style(style.Width(style.Fill), style.MinWidth(0), style.Background(pal.CodeBlockBG))
	}
	rootHoveredSig := ui.NewSignal(false)
	root.OnHover(func(in bool) { rootHoveredSig.Set(in) })

	var keyScope *ui.Element
	if opts.CaptureKeys && player != nil && !opts.HideVideo {
		root.TabStop(false).FocusRing(false)
		if opts.HandleKeyboard {
			root.AutoFocus()
		}
		root.OnPressInside(func() {
			root.Focus(ui.FocusOptions{PreventScroll: true})
		})
		keyScope = &root
	}

	if opts.HandleKeyboard && player != nil && !opts.HideVideo && !st.menuOpen {
		allowVol := opts.AllowVolumeKeys || opts.InLightbox
		onF := opts.OnExpand
		if opts.InLightbox && opts.OnToggleFullscreen != nil {
			onF = opts.OnToggleFullscreen
		}
		handleVideoShortcuts(keyScope, opts.KeyboardOverlay, player, st, allowVol, onF, opts.OnPrev, opts.OnNext)
	}

	// Easter egg: a burst of sparks when the video plays through to its natural end.
	if player != nil && player.Ready() {
		ended := player.Ended()
		if ended && !st.wasEnded && !player.Loop() && player.Duration() > 0 {
			st.confettiAt = now
		}
		st.wasEnded = ended
	}
	root.Children(func() {
		// 1. Video visual stage.
		stageAttrs := []style.Attr{style.Align(style.Center), style.Justify(style.Center), style.Overflow(style.Clip)}
		if opts.InLightbox {
			stageAttrs = append(stageAttrs, style.Width(style.Fill), style.Height(style.Fill), style.Background(stageBG))
		} else {
			stageAttrs = append(stageAttrs, style.Width(style.Fill), style.Background(pal.AISurface().MediaFrameBG))
			if opts.MaxHeight > 0 {
				stageAttrs = append(stageAttrs, style.MaxHeight(opts.MaxHeight))
			}
		}
		if chromeGone {
			stageAttrs = append(stageAttrs, style.Cursor(style.CursorNone))
		} else if !opts.HideVideo {
			stageAttrs = append(stageAttrs, style.Cursor(style.CursorPointer))
		}
		stage := ui.Box().Key(opts.ID + "-stage").Style(stageAttrs...)
		stageHoveredSig := ui.NewSignal(false)
		stage.OnHover(func(in bool) { stageHoveredSig.Set(in) })

		vw, vh := 0, 0
		if player != nil {
			vw, vh = player.Size()
		}

		// Pointer interactions on the stage: primary click / double-click, right-click menu & hold-right 3x boost.
		rightHeldSig := ui.NewSignal(false)
		if !opts.HideVideo && player != nil {
			stage.OnPointer(func(ev ui.PointerEvent) {
				if ev.Button == 1 {
					switch ev.Kind {
					case ui.PointerPress:
						rightHeldSig.Set(true)
						st.UpdateMouseBoost(target, true, time.Now())
						ScheduleInvalidate(videoRightHoldDelay + 10*time.Millisecond)
					case ui.PointerRelease, ui.PointerCancel:
						wasBoosted := st.rightMouseBoosted
						rightHeldSig.Set(false)
						st.UpdateMouseBoost(target, false, time.Now())
						if ev.Kind == ui.PointerRelease && !wasBoosted {
							b := stage.Bounds()
							st.menuOpen, st.menuX, st.menuY, st.menuCursor = true, b.X+ev.X, b.Y+ev.Y, -1
							st.SpeedMenuOpen = false
						}
						st.rightMouseBoosted = false
						Invalidate()
					}
					return
				}
				if ev.Button == 0 && ev.Kind == ui.PointerPress {
					if opts.OnInteract != nil {
						opts.OnInteract()
					}
					if ev.Clicks >= 2 {
						if opts.InLightbox && opts.OnToggleFullscreen != nil {
							if st.clickWasPlaying && !player.Playing() {
								player.Play()
							} else if !st.clickWasPlaying && player.Playing() {
								player.Pause()
							}
							st.pulseAt = time.Time{}
							opts.OnToggleFullscreen()
						} else if opts.InLightbox && opts.OnToggleFill != nil {
							opts.OnToggleFill()
						} else if !opts.InLightbox && opts.OnExpand != nil {
							st.EndBoost(target)
							opts.OnExpand()
						}
						Invalidate()
						return
					}
					st.SpeedMenuOpen = false
					st.clickWasPlaying = player.Playing() || showCover
					st.TogglePlayPause(target, time.Now())
					Invalidate()
				}
			})
			if !st.rightMouseDownAt.IsZero() && rightHeldSig.Peek() {
				st.UpdateMouseBoost(target, true, now)
				if !st.BoostActive {
					ScheduleInvalidate(videoRightHoldDelay + 10*time.Millisecond)
				}
			}
		}

		placeholderH := opts.PlaceholderHeight
		if placeholderH <= 0 {
			placeholderH = theme.VideoPlaceholderHeight
		}
		if opts.MaxHeight > 0 && placeholderH > opts.MaxHeight {
			placeholderH = opts.MaxHeight
		}

		loadingIndicator := func(key string) {
			ui.Box().Key(key).Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0), style.Align(style.Center), style.Justify(style.Center), videoBadgeTransition()).IgnoreInput(true).
				Children(func() {
					if glassMode {
						badge := ui.Box().Style(style.Width(theme.VideoPlayBadgeSize), style.Height(theme.VideoPlayBadgeSize), style.Align(style.Center), style.Justify(style.Center))
						FloatingSurface(badge, FloatingMediaTooltip).Style(style.Radius(theme.RadiusPill))
						badge.Children(func() {
							SparkleLoader(theme.IconChrome, pal.LightboxChromeFG(), pal.LightboxChromeMutedFG())
						})
					} else {
						SparkleLoader(theme.IconChrome, pal.Accent, pal.AccentHover)
					}
				})
		}
		posterFit := ui.Contain
		if opts.FillMode {
			posterFit = ui.Cover
		}
		facadeMode := !opts.HideVideo && player == nil && opts.Poster != nil
		posterSrc := opts.Poster
		posterFn := func() ui.ImageSource { return posterSrc }
		if facadeMode {
			stage.OnPointer(func(ev ui.PointerEvent) {
				if ev.Button != 0 || ev.Kind != ui.PointerPress {
					return
				}
				if opts.OnInteract != nil {
					opts.OnInteract()
				}
				if ev.Clicks >= 2 {
					if opts.InLightbox && opts.OnToggleFullscreen != nil {
						opts.OnToggleFullscreen()
					} else if opts.InLightbox && opts.OnToggleFill != nil {
						opts.OnToggleFill()
					} else if !opts.InLightbox && opts.OnExpand != nil {
						opts.OnExpand()
					}
					return
				}
				if !opts.PosterLoading && opts.OnRequestPlay != nil {
					opts.OnRequestPlay()
				}
			})
		}
		stage.Children(func() {
			switch {
			case opts.HideVideo:
				ui.Column().Style(style.Width(style.Fill), style.Height(placeholderH), style.Align(style.Center), style.Justify(style.Center), style.Gap(theme.Space8)).Children(func() {
					icons.Duo(icons.Video, theme.IconChrome, true)
					ui.Text(theme.Tr("正在放大视图中播放", "Playing in expanded viewer")).
						Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.TextSecondary), style.SingleLine(true))
				})

			case player != nil && player.Ready() && vw > 0 && vh > 0:
				vidEl := ui.Video(player)
				if opts.InLightbox {
					fit := ui.Contain
					if opts.FillMode {
						fit = ui.Cover
					}
					vidEl.Fit(fit).Style(style.Width(style.Fill), style.Height(style.Fill)).Label(opts.Label)
				} else {
					attrs := []style.Attr{style.Width(style.Fill), style.Height(style.Auto), style.AspectRatio(float32(vw) / float32(vh))}
					if opts.MaxHeight > 0 {
						attrs = append(attrs, style.MaxHeight(opts.MaxHeight))
					}
					vidEl.Fit(ui.Contain).Style(attrs...).Label(opts.Label)
				}
				if showCover {
					ui.Image(posterFn).
						Fit(posterFit).Key(opts.ID+"-cover").Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0), style.Width(style.Fill), style.Height(style.Fill)).
						IgnoreInput(true).Label(opts.Label)
				}

			case player != nil:
				if opts.InLightbox {
					ui.Video(player).Fit(posterFit).Style(style.Width(style.Fill), style.Height(style.Fill)).Label(opts.Label)
				} else {
					ui.Video(player).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(placeholderH)).Label(opts.Label)
				}
				if opts.Poster != nil {
					ui.Image(posterFn).
						Fit(posterFit).Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0), style.Width(style.Fill), style.Height(style.Fill)).
						IgnoreInput(true).Label(opts.Label)
				}
				loadingIndicator(opts.ID + "-loading-badge")

			case facadeMode:
				if opts.InLightbox {
					ui.Image(posterFn).Fit(posterFit).Style(style.Width(style.Fill), style.Height(style.Fill)).Label(opts.Label)
				} else {
					attrs := []style.Attr{style.Width(style.Fill), style.Height(placeholderH)}
					if opts.MaxHeight > 0 {
						attrs = append(attrs, style.MaxHeight(opts.MaxHeight))
					}
					ui.Image(posterFn).Fit(posterFit).Style(attrs...).Label(opts.Label)
				}
				if opts.PosterLoading {
					loadingIndicator(opts.ID + "-poster-loading-badge")
				} else {
					renderVideoCenterBadge(opts.ID+"-poster-play-badge", svgVidPlay, darkDock)
				}
			}

			// Center badge: buffering takes priority over paused so two glass badges never overlap.
			if !opts.HideVideo && player != nil && player.Ready() {
				if player.Buffering() {
					loadingIndicator(opts.ID + "-buffering-badge")
				} else if !player.Playing() && !st.BoostActive {
					ui.Show(func() bool { return rootHoveredSig.Get() || showCover }, func() {
						glyph := svgVidPlay
						if player.Ended() {
							glyph = svgVidReplay
						}
						renderVideoCenterBadge(opts.ID+"-pause-badge", glyph, darkDock)
					})
				}
			}
			if !opts.HideVideo && player != nil {
				renderVideoPulse(opts.ID+"-pulse", st, now, darkDock)
				renderVideoConfetti(opts.ID+"-confetti", st, now)
			}

			// 3x hold boost: a floating dock already lights its speed pill, so the picture stays clear;
			// with no dock in sight a faint corner chip says it instead.
			if !opts.HideVideo && st.BoostActive && (chromeGone || !opts.InLightbox) {
				chipFG := pal.LightboxChromeFG().Alpha(0.9)
				ui.Row().Key(opts.ID+"-boost-chip").Style(style.Position(style.Absolute), style.Top(max(opts.TopInset, theme.Space12)), style.Right(theme.Space12), style.Padding(theme.Space2, theme.Space8), style.Gap(theme.Space4), style.Align(style.Center), style.Radius(theme.RadiusPill), style.Background(pal.LightboxStageBG().Alpha(0.4)), videoBadgeTransition()).
					IgnoreInput(true).Children(func() {
					if svgVidFastSpeed != nil {
						ui.Icon(svgVidFastSpeed).Style(style.Width(theme.IconMicro), style.Height(theme.IconMicro), style.TextColor(chipFG))
					}
					ApplyUIFontFeatures(ui.Text("3x").
						Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
							theme.WeightControl)), style.TextColor(chipFG), style.SingleLine(true)), "tnum")
				})
			}

			// Floating top-center OSD pill, transient for seek/volume/speed/loop.
			if !opts.HideVideo && !st.BoostActive && osdActive {
				osdTop := max(opts.TopInset, theme.Space12)
				ui.Row().Style(style.Position(style.Absolute), style.Top(osdTop), style.Left(0), style.Right(0), style.Justify(style.Center)).IgnoreInput(true).Children(func() {
					pill := ui.Row().Key(opts.ID+"-osd").
						Style(style.Padding(theme.Space6, theme.Space12), style.Gap(theme.Space6), style.Align(style.Center))
					if glassMode {
						FloatingSurface(pill, FloatingMediaTooltip).Style(style.Radius(theme.RadiusPill))
					} else {
						pill.Style(style.Radius(theme.RadiusPill), style.Background(pal.ImageOverlayBadgeBG()))
						Elevate(pill, theme.ElevationPopover)
					}
					pill.Children(func() {
						ApplyUIFontFeatures(ui.Text(st.OSDText).
							Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
								theme.WeightControl)), style.TextColor(pal.ImageOverlayBadgeFG()), style.SingleLine(true)), "tnum")
						if st.OSDBadge != "" {
							ui.Row().Style(style.Height(theme.KeycapHeight), style.Padding(0, theme.Space6, 0, theme.Space6), style.Radius(theme.RadiusPill), style.Background(pal.ImageOverlayBadgeFG().Alpha(0.16)), style.NoShrink(true), style.Align(style.Center)).Children(func() {
								ui.Text(st.OSDBadge).
									Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
										theme.WeightControl)), style.TextColor(pal.ImageOverlayBadgeFG()), style.SingleLine(true))
							})
						}
						if st.OSDHasVolume {
							volFrac := float32(clampFloat64(st.OSDVolume, 0, 1))
							bar := ui.Box().Style(style.Width(theme.VideoOSDVolumeBarW), style.Height(theme.VideoOSDVolumeBarH), style.Radius(theme.RadiusPill), style.Background(pal.ImageOverlayBadgeFG().Alpha(0.28)), style.Overflow(style.Clip))
							bar.Children(func() {
								ui.Box().Style(style.Width(theme.VideoOSDVolumeBarW*volFrac), style.Height(theme.VideoOSDVolumeBarH), style.Radius(theme.RadiusPill), style.Background(pal.ImageOverlayBadgeFG()))
							})
						}
					})
				})
			}

			// Top-right expand badge on hover for inline videos; hide while 3x boost chip owns the corner.
			if !opts.HideVideo && !opts.InLightbox && opts.OnExpand != nil && !st.BoostActive {
				onExp := opts.OnExpand
				ui.Show(stageHoveredSig.Get, func() {
					DrawMediaExpandBadge(opts.ID+"-expand-badge", theme.Tr("放大观看", "Expand"), true, func() {
						st.EndBoost(target)
						onExp()
					})
				})
			}
		})

		if !opts.HideVideo && player != nil {
			renderVideoContextMenu(opts.ID+"-menu", player, st, opts, now)
		}

		// 2. Control dock (scrubber + controls row).
		if opts.HideVideo || player == nil {
			if !opts.InLightbox && (opts.HideVideo || facadeMode) {
				ui.Box().Key(opts.ID+"-dock-ph").Style(style.Width(style.Fill), style.Height(InlineVideoDockHeight()))
			}
			return
		}
		if chromeGone {
			return
		}
		if floatingDock {
			renderVideoCapsuleDock(player, st, opts, now, darkDock)
			return
		}
		dock := ui.Column().Key(opts.ID + "-dock").Style(style.Width(style.Fill), style.MinWidth(0))
		if glassMode {
			g := pal.Glass(false)
			applyGlassControlColors(dock, pal, c.Preferences(), g.SegmentTrackBG, style.Transparent)
		} else {
			dock.Style(style.Background(pal.Paper), style.BorderWidth(1, 0, 0, 0), style.BorderColor(pal.Hairline))
		}
		dock.OnHover(func(in bool) {
			st.DockHovered = in
			if !st.Scrubbing && !st.VolScrubbing {
				Invalidate()
			}
		})
		dock.Children(func() {
			dur := player.Duration()
			pos := player.Position()
			if player.Ended() && dur > 0 {
				pos = dur
			}
			if st.Scrubbing {
				pos = st.ScrubTarget
			}
			renderVideoScrubber(opts.ID+"-scrubber", pal, darkDock, target, st, pos, dur, opts.OnInteract)

			// Controls row.
			bar := ui.Row().Key(opts.ID+"-controls").Style(style.Width(style.Fill), style.MinWidth(0), style.Height(theme.VideoControlBarHeight), style.Padding(0, theme.Space10, 0, theme.Space10), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(theme.Space8))
			bar.Children(func() {
				// Left cluster: Play/Pause, -5s, +5s, Time.
				ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space4), style.Shrink(1), style.MinWidth(0)).Children(func() {
					playIcon := svgVidPlay
					playTip := theme.Tr("播放", "Play")
					if player.Playing() {
						playIcon = svgVidPause
						playTip = theme.Tr("暂停", "Pause")
					} else if player.Ended() {
						playIcon = svgVidReplay
						playTip = theme.Tr("重新播放", "Replay")
					}
					renderVideoSiblingButton(opts, darkDock, false)
					playBtn := renderVideoPlayButton(opts.ID+"-play", playIcon, playTip, darkDock)
					if opts.PlayProbeID != "" {
					}
					playBtn.OnClick(func() {
						if opts.OnInteract != nil {
							opts.OnInteract()
						}
						st.TogglePlayPause(target, now)
					})
					renderVideoSiblingButton(opts, darkDock, true)
					if opts.OnPrev != nil || opts.OnNext != nil {
						ui.Box().Style(style.Width(theme.Space4))
					}

					rewBtn := renderVideoGlyphButton(opts.ID+"-rew", svgVidRewind, theme.Tr("后退 5 秒", "Rewind 5s"), "←", false, darkDock)
					rewBtn.OnClick(func() {
						if opts.OnInteract != nil {
							opts.OnInteract()
						}
						st.SeekBy(target, -videoSeekStep, now)
					})

					fwdBtn := renderVideoGlyphButton(opts.ID+"-fwd", svgVidForward, theme.Tr("快进 5 秒（按住 → 3 倍速）", "Forward 5s (Hold → for 3x)"), "→", false, darkDock)
					fwdBtn.OnClick(func() {
						if opts.OnInteract != nil {
							opts.OnInteract()
						}
						st.SeekBy(target, videoSeekStep, now)
					})

					posSig := st.posSignal(pos)
					timeColor := pal.TextSecondary
					if darkDock {
						timeColor = pal.LightboxChromeMutedFG()
					}
					ApplyUIFontFeatures(ui.Text(func() string {
						s := FormatMediaDuration(posSig.Get())
						if dur > 0 {
							s += " / " + FormatMediaDuration(dur)
						}
						return s
					}).
						Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(timeColor), style.SingleLine(true), style.NoShrink(true), style.Margin(0, 0, 0, theme.Space4)), "tnum")
				})

				// Right cluster: Mute + Volume slider, Speed selector, Loop, Expand/Fullscreen, Open External.
				ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space4), style.NoShrink(true)).Children(func() {
					vol := player.Volume()
					muted := player.Muted() || vol <= 0.001
					volIcon := svgVidVolHigh
					volTip := theme.Tr("静音", "Mute")
					if muted {
						volIcon = svgVidVolMute
						volTip = theme.Tr("取消静音", "Unmute")
					} else if vol < 0.5 {
						volIcon = svgVidVolLow
					}
					muteBtn := renderVideoGlyphButton(opts.ID+"-mute", volIcon, volTip, "M", false, darkDock)
					muteBtn.OnClick(func() {
						if opts.OnInteract != nil {
							opts.OnInteract()
						}
						st.ToggleMute(target, now)
					})

					renderVideoVolumeSlider(opts.ID+"-vol", pal, darkDock, target, st, vol, muted, opts.OnInteract)

					// Playback speed pill (click to open compact speed picker or cycle).
					shownRate := st.effectiveBaseRate(target)
					if st.BoostActive {
						shownRate = videoBoostRate
					}
					rateText := formatPlaybackRate(shownRate)
					speedActive := st.BoostActive || st.SpeedMenuOpen || math.Abs(shownRate-1.0) > 0.01
					speedHovSig := ui.NewSignal(false)
					speedPrsSig := ui.NewSignal(false)
					speedRad := theme.RadiusSM
					if glassMode {
						speedRad = theme.RadiusPill
					}
					speedBtn := ui.ButtonBase().Key(opts.ID+"-speed").
						Style(style.Height(theme.HeightMicro), style.Padding(0, theme.Space6, 0, theme.Space6), style.Align(style.Center), style.Justify(style.Center), style.Radius(speedRad), style.Cursor(style.CursorPointer)).
						Label(theme.Tr("倍速", "Speed"))
					speedBtn.OnHover(func(in bool) { speedHovSig.Set(in) })
					speedBtn.OnPress(func(down bool) { speedPrsSig.Set(down) })
					resolveSpeedColors := func(hov, prs bool) (bg, fg style.Color) {
						bg, fg = style.Transparent, pal.TextSecondary
						if darkDock {
							fg = pal.LightboxChromeMutedFG()
							if speedActive {
								bg, fg = pal.LightboxChromeActive(), pal.LightboxChromeFG()
							} else if hov {
								bg, fg = pal.LightboxChromeHover(), pal.LightboxChromeFG()
							}
						} else if speedActive {
							bg, fg = pal.Selected, pal.Accent
						} else if hov {
							bg, fg = pal.Hover, pal.Text
						}
						if glassMode {
							if prs {
								bg = pal.LightboxChromeActive()
								if !darkDock {
									bg = pal.Glass(false).CapsuleActiveBG
								}
							}
							if !darkDock {
								fg = pal.GlassTextColor(fg, bg)
							}
						}
						return bg, fg
					}
					speedBtn.Style(style.Dynamic(func() style.Attr {
						bg, _ := resolveSpeedColors(speedHovSig.Get(), speedPrsSig.Get())
						return style.Background(bg)
					}), ui.Animate(&ui.Transition{Animation: FadeColor}))
					if glassMode {
						bg0, _ := resolveSpeedColors(false, false)
						applyMediaControlColors(speedBtn, pal, bg0, style.Transparent, darkDock)
					}
					RichTooltip(speedBtn, TooltipSpec{
						Placement: TooltipAbove,
						Rows: []TooltipRow{
							{Trigger: theme.Tr("切换播放倍速", "Playback speed"), Shortcut: "< / >"},
							{Trigger: theme.Tr("按住右键 / → 3x 倍速", "Hold Right / → for 3x")},
						},
					})
					speedBtn.Children(func() {
						ApplyUIFontFeatures(ui.Text(rateText).
							Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
								theme.WeightControl)), style.TextColor(func() style.Color {
								_, fg := resolveSpeedColors(speedHovSig.Get(), speedPrsSig.Get())
								return fg
							}), style.SingleLine(true)), "tnum")
					})
					speedBtn.OnClick(func() {
						if opts.OnInteract != nil {
							opts.OnInteract()
						}
						st.SpeedMenuOpen = !st.SpeedMenuOpen
						Invalidate()
					})

					if opts.InLightbox && opts.OnToggleFullscreen != nil {
						fsIcon := svgVidExpand
						fsTip := theme.Tr("全屏", "Fullscreen")
						if opts.IsFullscreen {
							fsIcon = svgVidExitExpand
							fsTip = theme.Tr("退出全屏", "Exit Fullscreen")
						}
						fsBtn := renderVideoGlyphButton(opts.ID+"-fullscreen", fsIcon, fsTip, "F", opts.IsFullscreen, darkDock)
						fsBtn.OnClick(func() {
							if opts.OnInteract != nil {
								opts.OnInteract()
							}
							opts.OnToggleFullscreen()
						})
					} else if !opts.InLightbox && opts.OnExpand != nil {
						expBtn := renderVideoGlyphButton(opts.ID+"-expand", svgVidExpand, theme.Tr("放大观看", "Expand"), "F", false, darkDock)
						expBtn.OnClick(func() {
							st.EndBoost(target)
							opts.OnExpand()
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

			// Inline compact speed picker tray when opened.
			if st.SpeedMenuOpen {
				curBase := st.effectiveBaseRate(target)
				trayBG := pal.Shell
				trayBorder := pal.Hairline
				trayMuted := pal.TextSecondary
				if darkDock {
					trayBG = pal.LightboxChromeBG()
					trayBorder = pal.LightboxChromeBorder()
					trayMuted = pal.LightboxChromeMutedFG()
				}
				tray := ui.Row().Key(opts.ID+"-speed-tray").Style(style.Width(style.Fill), style.Padding(theme.Space6, theme.Space10, theme.Space8, theme.Space10), style.Gap(theme.Space4), style.Align(style.Center), style.Justify(style.End), videoSpeedTrayTransition())
				if glassMode {
					trayBG = pal.Glass(false).SegmentTrackBG
					if darkDock {
						trayBG = pal.LightboxKeycapBG()
					}
					tray.Style(style.Radius(theme.RadiusListG))
					applyMediaControlColors(tray, pal, trayBG, style.Transparent, darkDock)
				} else {
					tray.Style(style.Background(trayBG), style.BorderWidth(1, 0, 0, 0), style.BorderColor(trayBorder))
				}
				tray.Children(func() {
					ui.Text(theme.Tr("倍速", "Speed")).
						Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(trayMuted), style.Margin(0, theme.Space6, 0, 0), style.SingleLine(true))
					for _, rate := range videoPlaybackRates {
						r := rate
						active := math.Abs(curBase-r) < 0.01
						lbl := formatPlaybackRate(r)
						hovSig := ui.NewSignal(false)
						optRad := theme.RadiusSM
						if glassMode {
							optRad = theme.RadiusPill
						}
						optBtn := ui.ButtonBase().Key(fmt.Sprintf("%s-rate-%s", opts.ID, lbl)).
							Style(style.Height(theme.HeightMicro), style.Padding(0, theme.Space8, 0, theme.Space8), style.Align(style.Center), style.Justify(style.Center), style.Radius(optRad), style.Cursor(style.CursorPointer)).Label(lbl)
						optBtn.OnHover(func(in bool) { hovSig.Set(in) })
						optColors := func(hov bool) (bg, fg style.Color) {
							bg, fg = style.Transparent, pal.TextSecondary
							if darkDock {
								fg = pal.LightboxChromeMutedFG()
								if active {
									bg, fg = pal.LightboxChromeActive(), pal.LightboxChromeFG()
								} else if hov {
									bg, fg = pal.LightboxChromeHover(), pal.LightboxChromeFG()
								}
							} else if active {
								bg, fg = pal.Selected, pal.Accent
							} else if hov {
								bg, fg = pal.Hover, pal.Text
							}
							if glassMode && !darkDock {
								fg = pal.GlassTextColor(fg, bg)
							}
							return bg, fg
						}
						optBtn.Style(style.Background(func() style.Color {
							bg, _ := optColors(hovSig.Get())
							return bg
						}), ui.Animate(&ui.Transition{Animation: FadeColor}))
						if glassMode {
							bg0, _ := optColors(false)
							applyMediaControlColors(optBtn, pal, bg0, style.Transparent, darkDock)
						}
						optBtn.Children(func() {
							ApplyUIFontFeatures(ui.Text(lbl).
								Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
									theme.WeightControl)), style.TextColor(func() style.Color {
									_, fg := optColors(hovSig.Get())
									return fg
								}), style.SingleLine(true)), "tnum")
						})
						optBtn.OnClick(func() {
							st.SetBaseRate(target, r, time.Now())
							st.SpeedMenuOpen = false
							Invalidate()
						})
					}
				})
			}
		})
	})

	return root
}

func renderVideoGlyphButton(id string, glyph *ui.SVG, tip, shortcut string, active, dark bool) ui.Element {
	pal := theme.Ocean()
	glassMode := theme.GlassShellEnabled()
	rad := theme.RadiusSM
	if glassMode {
		rad = theme.RadiusPill
	}
	hovSig := ui.NewSignal(false)
	prsSig := ui.NewSignal(false)
	btn := ui.ButtonBase().Key(id).
		Style(style.Width(theme.IconButtonBox), style.Height(theme.IconButtonBox), style.Align(style.Center), style.Justify(style.Center), style.Radius(rad), style.Cursor(style.CursorPointer)).Label(tip)
	btn.OnHover(func(in bool) { hovSig.Set(in) })
	btn.OnPress(func(down bool) { prsSig.Set(down) })
	resolveColors := func(hov, prs bool) (bg, fg style.Color) {
		bg, fg = style.Transparent, pal.TextSecondary
		if dark {
			fg = pal.LightboxChromeMutedFG()
			if active || prs {
				bg, fg = pal.LightboxChromeActive(), pal.LightboxChromeFG()
			} else if hov {
				bg, fg = pal.LightboxChromeHover(), pal.LightboxChromeFG()
			}
		} else {
			if active {
				bg, fg = pal.Selected, pal.Accent
			} else if prs {
				bg, fg = pal.Selected, pal.Text
			} else if hov {
				bg, fg = pal.Hover, pal.Text
			}
		}
		if glassMode && !dark {
			fg = pal.GlassTextColor(fg, bg)
		}
		return bg, fg
	}
	btn.Style(style.Background(func() style.Color {
		bg, _ := resolveColors(hovSig.Get(), prsSig.Get())
		return bg
	}), ui.Animate(&ui.Transition{Animation: FadeColor}))
	if glassMode {
		bg0, _ := resolveColors(false, false)
		applyMediaControlColors(btn, pal, bg0, style.Transparent, dark)
	}
	if tip != "" {
		if shortcut != "" {
			RichTooltip(btn, TooltipSpec{
				Placement: TooltipAbove,
				Rows:      []TooltipRow{{Trigger: tip, Shortcut: shortcut}},
			})
		} else {
			Tooltip(btn, tip)
		}
	}
	btn.Children(func() {
		if glyph != nil {
			ui.Icon(glyph).Style(style.Width(theme.IconInline), style.Height(theme.IconInline), style.TextColor(func() style.Color {
				_, fg := resolveColors(hovSig.Get(), prsSig.Get())
				return fg
			}))
		}
	})
	return btn
}

// InlineVideoDockHeight returns the exact height of the inline video control dock
// (scrubber + controls row + top hairline border when GlassShell is disabled).
func InlineVideoDockHeight() float32 {
	h := theme.VideoScrubberHeight + theme.VideoControlBarHeight
	if !theme.GlassShellEnabled() {
		h += 1
	}
	return h
}

func renderVideoScrubber(

	id string,
	pal theme.Palette,
	dark bool,
	target videoControlTarget,
	st *VideoControlState,
	pos time.Duration,
	dur time.Duration,
	onInteract func(),
) {
	scrubber := ui.Box().Key(id).Style(style.Width(style.Fill), style.Height(theme.VideoScrubberHeight), style.Padding(0, theme.Space10, 0, theme.Space10), style.Cursor(style.CursorPointer))
	hoveredSig := ui.NewSignal(false)
	ptrXSig := ui.NewSignal(float32(0))
	hasPtrSig := ui.NewSignal(false)

	padX := theme.Space10
	ratioFor := func(px float32) float64 {
		b := scrubber.Bounds()
		tw := max(b.W-2*padX, 1)
		if b.W <= 0 {
			return 0
		}
		return clampFloat64(float64(px-padX)/float64(tw), 0, 1)
	}
	scrubber.OnHover(func(in bool) {
		hoveredSig.Set(in)
		if !in && !st.Scrubbing {
			hasPtrSig.Set(false)
		}
		scrubber.Repaint()
	})
	scrubber.OnPointerMove(func(px, _ float32) {
		ptrXSig.Set(px)
		hasPtrSig.Set(true)
		scrubber.Repaint()
	})
	scrubber.OnPointer(HoldPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 || dur <= 0 {
			return
		}
		ptrXSig.Set(ev.X)
		hasPtrSig.Set(true)
		switch ev.Kind {
		case ui.PointerPress, ui.PointerMove:
			wasScrubbing := st.Scrubbing
			st.Scrubbing = true
			if !wasScrubbing && onInteract != nil {
				onInteract()
			}
			r := ratioFor(ev.X)
			st.ScrubTarget = time.Duration(float64(dur) * r)
			if st.posSig != nil {
				st.posSig.Set(st.ScrubTarget)
			}
			now := time.Now()
			if !wasScrubbing || st.lastScrubSeek.IsZero() || now.Sub(st.lastScrubSeek) >= videoScrubSeekInterval {
				target.Seek(st.ScrubTarget)
				st.lastScrubSeek = now
				st.lastSeekTarget = st.ScrubTarget
			}
			scrubber.Repaint()
		case ui.PointerRelease, ui.PointerCancel:
			if st.Scrubbing {
				st.Scrubbing = false
				st.lastScrubSeek = time.Time{}
				if st.ScrubTarget != st.lastSeekTarget {
					target.Seek(st.ScrubTarget)
					st.lastSeekTarget = st.ScrubTarget
				}
				scrubber.Repaint()
				Invalidate()
			}
		}
	}))

	trackCol := pal.Hairline
	hoverCol := pal.TextSecondary.Alpha(0.18)
	thumbRing := pal.Paper
	if dark {
		trackCol = pal.LightboxChromeTrack()
		hoverCol = pal.LightboxChromeFG().Alpha(0.32)
		thumbRing = pal.LightboxChromeFG()
	}
	fillCol, ringWidth := pal.Accent, float32(1.5)
	if theme.GlassShellEnabled() {
		trackCol, fillCol, thumbRing, ringWidth = videoGlassSliderColors(pal, dark)
	}
	scrubber.Draw(func(p *ui.Painter, r ui.Rect) {
		hovered := hoveredSig.Peek()
		hasPos := hasPtrSig.Peek()
		px := ptrXSig.Peek()
		curPos := pos
		if st.Scrubbing {
			curPos = st.ScrubTarget
		}
		progress := float32(0)
		if dur > 0 {
			progress = float32(clampFloat64(float64(curPos)/float64(dur), 0, 1))
		}
		hoverT := float32(0)
		if hovered || st.Scrubbing {
			hoverT = 1
		}
		tw := max(r.W-2*padX, 1)
		tx := r.X + padX
		th := theme.VideoScrubberTrackH + (theme.VideoScrubberTrackHoverH-theme.VideoScrubberTrackH)*hoverT
		ty := r.Y + (r.H-th)*0.5
		p.Fill(ui.Rect{X: tx, Y: ty, W: tw, H: th}, trackCol, th*0.5)
		if hovered && hasPos && dur > 0 {
			hw := tw * float32(clampFloat64(float64(px-padX)/float64(tw), 0, 1))
			p.Fill(ui.Rect{X: tx, Y: ty, W: hw, H: th}, hoverCol, th*0.5)
		}
		fw := tw * progress
		if fw > 0 {
			p.Fill(ui.Rect{X: tx, Y: ty, W: fw, H: th}, fillCol, th*0.5)
		}
		if hoverT > 0.01 || dur > 0 {
			baseThumb := theme.VideoScrubberTrackHoverH + theme.Space2
			thumbSize := baseThumb + (theme.VideoScrubberThumbSize-baseThumb)*hoverT
			cx := tx + fw
			thumbR := ui.Rect{
				X: cx - thumbSize*0.5,
				Y: r.Y + (r.H-thumbSize)*0.5,
				W: thumbSize,
				H: thumbSize,
			}
			p.Fill(thumbR, fillCol, thumbSize*0.5)
			if hoverT > 0.01 {
				ringCol := thumbRing.Alpha(float32(thumbRing.A) / 255.0 * hoverT)
				p.Border(thumbR, ringCol, ringWidth, thumbSize*0.5)
			}
		}
	})

	// Floating timestamp preview while hovering or scrubbing the timeline.
	if dur > 0 {
		scrubber.Children(func() {
			ui.Show(func() bool { return hasPtrSig.Get() && (hoveredSig.Get() || st.Scrubbing) }, func() {
				tipW := float32(46)
				tip := ui.Row().Key(id+"-tip").
					Style(
						style.Position(style.Absolute),
						style.Left(func() float32 {
							px := ptrXSig.Get()
							b := scrubber.Bounds()
							return min(max(px-tipW*0.5, padX), max(b.W-padX-tipW, padX))
						}),
						style.Top(-theme.HeightMicro-theme.Space2),
						style.Width(tipW), style.Height(theme.HeightMicro),
						style.Align(style.Center), style.Justify(style.Center),
						videoTipTransition(),
					).IgnoreInput(true)
				if theme.GlassShellEnabled() {
					FloatingSurface(tip, FloatingMediaTooltip).Style(style.Radius(theme.RadiusPill))
				} else {
					tip.Style(style.Radius(theme.RadiusXS), style.Background(pal.ImageOverlayBadgeBG()))
				}
				tip.Children(func() {
					ApplyUIFontFeatures(ui.Text(func() string {
						r := ratioFor(ptrXSig.Get())
						return FormatMediaDuration(time.Duration(float64(dur) * r))
					}).Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(pal.ImageOverlayBadgeFG()), style.SingleLine(true)), "tnum")
				})
			})
		})
	}
}

func videoBadgeTransition() style.Attr {
	return style.Of(
		style.Enter(style.Opacity(0), style.Scale(0.94)),
		style.Exit(style.Opacity(0), style.Scale(0.94)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 140 * time.Millisecond, Ease: motionEase},
			ExitDuration: 110 * time.Millisecond,
		}),
	)
}

func videoChromeTransition() style.Attr {
	return style.Of(
		style.Enter(style.Opacity(0)),
		style.Exit(style.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 160 * time.Millisecond, Ease: motionEase},
			ExitDuration: 140 * time.Millisecond,
		}),
	)
}

func videoSpeedTrayTransition() style.Attr {
	return style.Of(
		style.Enter(style.Opacity(0)),
		style.Exit(style.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 150 * time.Millisecond, Ease: motionEase},
			ExitDuration: 110 * time.Millisecond,
		}),
	)
}

func videoTipTransition() style.Attr {
	return style.Of(
		style.Enter(style.Opacity(0)),
		style.Exit(style.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 120 * time.Millisecond, Ease: motionEase},
			ExitDuration: 90 * time.Millisecond,
		}),
	)
}

func renderVideoVolumeSlider(

	id string,
	pal theme.Palette,
	dark bool,
	target videoControlTarget,
	st *VideoControlState,
	vol float64,
	muted bool,
	onInteract func(),
) {
	slider := ui.Box().Key(id).Style(style.Width(theme.VideoVolumeSliderW), style.Height(theme.IconButtonBox), style.Cursor(style.CursorPointer))
	hoveredSig := ui.NewSignal(false)
	volSig := ui.NewSignal(vol)
	mutedSig := ui.NewSignal(muted)
	padX := theme.Space4

	slider.OnHover(func(in bool) {
		hoveredSig.Set(in)
		slider.Repaint()
	})
	slider.OnPointer(HoldPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress, ui.PointerMove:
			wasVolScrubbing := st.VolScrubbing
			st.VolScrubbing = true
			if !wasVolScrubbing && onInteract != nil {
				onInteract()
			}
			b := slider.Bounds()
			if b.W > 0 {
				tw := max(b.W-2*padX, 1)
				ratio := clampFloat64(float64(ev.X-padX)/float64(tw), 0, 1)
				st.SetVolumeDirect(target, ratio, time.Now())
				volSig.Set(ratio)
				mutedSig.Set(ratio <= 0.001)
			}
			slider.Repaint()
		case ui.PointerRelease, ui.PointerCancel:
			st.VolScrubbing = false
			slider.Repaint()
			Invalidate()
		}
	}))

	trackCol := pal.Hairline
	thumbRing := pal.Paper
	if dark {
		trackCol = pal.LightboxChromeTrack()
		thumbRing = pal.LightboxChromeFG()
	}
	fillCol, ringWidth := pal.Accent, float32(1)
	if theme.GlassShellEnabled() {
		trackCol, fillCol, thumbRing, ringWidth = videoGlassSliderColors(pal, dark)
	}
	slider.Draw(func(p *ui.Painter, r ui.Rect) {
		shownVol := float32(clampFloat64(volSig.Peek(), 0, 1))
		if mutedSig.Peek() {
			shownVol = 0
		}
		expanded := hoveredSig.Peek() || st.VolScrubbing
		tw := max(r.W-2*padX, 1)
		tx := r.X + padX
		th := theme.VideoScrubberTrackH
		ty := r.Y + (r.H-th)*0.5
		p.Fill(ui.Rect{X: tx, Y: ty, W: tw, H: th}, trackCol, th*0.5)
		fw := tw * shownVol
		if fw > 0 {
			p.Fill(ui.Rect{X: tx, Y: ty, W: fw, H: th}, fillCol, th*0.5)
		}
		thumbSize := theme.Space8
		if expanded {
			thumbSize = theme.Space10
		}
		cx := tx + fw
		thumbR := ui.Rect{
			X: cx - thumbSize*0.5,
			Y: r.Y + (r.H-thumbSize)*0.5,
			W: thumbSize,
			H: thumbSize,
		}
		p.Fill(thumbR, fillCol, thumbSize*0.5)
		if expanded {
			p.Border(thumbR, thumbRing, ringWidth, thumbSize*0.5)
		}
	})
}

func videoGlassSliderColors(pal theme.Palette, dark bool) (track, fill, ring style.Color, ringWidth float32) {
	c := ui.Current()
	base, track := pal.Card, pal.BtnBorder
	if dark {
		base, track = pal.LightboxPopoverBG(), pal.LightboxChromeTrack()
	}
	base.A = 255
	fill = pal.GlassTextColor(pal.Accent, base)
	ring, ringWidth = base, theme.GlassBadgeRingWidth
	if theme.GlassUsesOpaqueSurface(c.Preferences()) {
		track = track.Over(base)
		ringWidth = theme.GlassAccessibleBorderWidth
	}
	return track, fill, ring, ringWidth
}
