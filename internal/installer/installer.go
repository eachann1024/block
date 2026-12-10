// Package installer draws Block's own setup window. The NSIS setup executable
// starts it (block.exe --installer-ui) in place of its wizard pages; the window
// then runs that same setup executable silently to lay down files and registry
// keys, so every install rule stays in scripts/release/block.nsi.
package installer

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"block/assets"
	"block/internal/icons"
	"block/internal/theme"
	bui "block/internal/ui"
	"block/internal/updater"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Environment handed over by the NSIS stub (see .onInit in block.nsi).
const (
	EnvSetupExe         = "BLOCK_SETUP_EXE"          // setup executable to run silently
	EnvDir              = "BLOCK_SETUP_DIR"          // initial install directory
	EnvUpdate           = "BLOCK_SETUP_UPDATE"       // "1": started by the in-app updater
	EnvAllUsers         = "BLOCK_SETUP_ALLUSERS"     // "1": machine-wide install requested
	EnvVerifyMachineDir = "BLOCK_VERIFY_MACHINE_DIR" // non-empty: headless ACL/reparse check for NSIS
	// EnvPreview shows the window without installing anything, for design
	// review on any platform: a comma list of a stage (ready, progress, done,
	// error) and the modifiers hidden and dark.
	EnvPreview = "BLOCK_SETUP_PREVIEW"
)

const (
	windowWidth  = 520
	windowHeight = 340
	titlebarH    = 36
	footerH      = 44
	iconSize     = 72
	actionAreaH  = 76
	progressW    = 220
	progressH    = 3
	badgeSize    = 22
	appExeName   = "block.exe"
	// lockWait is how long an install waits for a running Block to exit.
	lockWait = 20 * time.Second
)

type stage int

const (
	stageReady stage = iota
	stageInstalling
	stageDone
	stageError
)

var errAppRunning = errors.New("block is running")

type setup struct {
	mu       sync.Mutex
	win      *mygo.Window
	stage    stage
	dir      string
	setupExe string
	update   bool
	allUsers bool
	preview  bool
	previews map[string]bool
	errText  string
	started  time.Time
	picking  bool
	icon     ui.ImageSource
	tr       stringsTable
}

// Run shows the setup window and blocks until it closes. It returns the process
// exit code: 0 once the window took over the install, non-zero when it could
// not start, which makes the NSIS stub fall back to its classic pages.
func Run() int {
	if verifyDir := strings.TrimSpace(os.Getenv(EnvVerifyMachineDir)); verifyDir != "" {
		if err := validateMachineInstallDir(cleanInstallDir(verifyDir)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	s := &setup{
		dir:      strings.TrimSpace(os.Getenv(EnvDir)),
		setupExe: strings.TrimSpace(os.Getenv(EnvSetupExe)),
		update:   os.Getenv(EnvUpdate) == "1",
		allUsers: os.Getenv(EnvAllUsers) == "1",
		previews: map[string]bool{},
	}
	var previewLang string
	for _, part := range strings.Split(os.Getenv(EnvPreview), ",") {
		if part = strings.TrimSpace(part); part != "" {
			s.preview = true
			if after, ok := strings.CutPrefix(part, "lang="); ok {
				previewLang = strings.TrimSpace(after)
				continue
			}
			s.previews[part] = true
		}
	}
	if s.setupExe == "" && !s.preview {
		return 2
	}
	if s.dir == "" {
		s.dir = defaultInstallDir()
	}
	if data, err := assets.Read("app-icon/apple-touch-icon.png"); err == nil {
		if img, decErr := ui.DecodeImage(data); decErr == nil {
			s.icon = img
		}
	}
	s.tr = resolveStrings(previewLang)
	theme.SetLanguage(s.tr.appLang)

	mygo.App.SetLanguages("en", "zh-Hans", "zh-Hant", "ja")
	mygo.App.SetName(s.tr.title)
	if s.previews["dark"] {
		mygo.Theme.SetSource(mygo.ThemeDark)
	}
	mygo.App.WhenReady(func() {
		theme.SetDark(mygo.Theme.IsDark())
		mygo.Theme.OnUpdated(func() {
			theme.SetDark(mygo.Theme.IsDark())
			s.invalidate()
		})
		s.open()
	})
	if err := mygo.App.Run(); err != nil {
		return 1
	}
	return 0
}

func (s *setup) open() {
	opts := mygo.WindowOptions{
		Title:             s.tr.title,
		Width:             windowWidth,
		Height:            windowHeight,
		Hidden:            s.previews["hidden"],
		TitleBarStyle:     mygo.TitleBarHidden,
		HideWindowButtons: true,
		DisableResize:     true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		BackgroundColor:   "light-dark(#ffffff, #181818)",
		Content:           ui.View(s.render),
		Page:              mygo.PageOptions{DevTools: mygo.DevToolsDisabled},
	}
	if theme.GlassShellEnabled() && theme.WindowGlassSupported() {
		opts.Vibrancy = mygo.VibrancyGlass
	}
	win := mygo.NewWindow(opts)
	s.mu.Lock()
	s.win = win
	s.mu.Unlock()
	win.OnClose(func(e *mygo.CloseEvent) {
		// Closing mid-install would leave a half-written installation behind.
		if s.snapshot().stage == stageInstalling {
			e.PreventDefault()
		}
	})
	win.OnClosed(func() { mygo.App.Quit() })

	switch {
	case s.previews["progress"]:
		s.mu.Lock()
		s.stage, s.started = stageInstalling, time.Now()
		s.mu.Unlock()
	case s.previews["done"]:
		s.setStage(stageDone, "")
	case s.previews["error"]:
		s.setStage(stageError, s.tr.errAppRunning)
	default:
		if s.update {
			s.startInstall()
		}
	}
}

type snapshot struct {
	stage   stage
	dir     string
	errText string
	started time.Time
	update  bool
}

func (s *setup) snapshot() snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return snapshot{stage: s.stage, dir: s.dir, errText: s.errText, started: s.started, update: s.update}
}

func (s *setup) invalidate() {
	s.mu.Lock()
	win := s.win
	s.mu.Unlock()
	if win != nil {
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		win.Invalidate()
	}
}

func (s *setup) setStage(st stage, errText string) {
	s.mu.Lock()
	s.stage, s.errText = st, errText
	s.mu.Unlock()
	s.invalidate()
}

func (s *setup) closeWindow() {
	s.mu.Lock()
	win := s.win
	s.mu.Unlock()
	if win != nil {
		win.Close()
	}
}

func (s *setup) minimizeWindow() {
	s.mu.Lock()
	win := s.win
	s.mu.Unlock()
	if win != nil {
		win.Minimize()
	}
}

// startInstall runs the silent setup off the UI thread and moves to the done or
// error stage when it returns.
func (s *setup) startInstall() {
	s.mu.Lock()
	if s.stage == stageInstalling {
		s.mu.Unlock()
		return
	}
	s.stage, s.errText, s.started = stageInstalling, "", time.Now()
	dir, setupExe, update, allUsers, preview := s.dir, s.setupExe, s.update, s.allUsers, s.preview
	s.mu.Unlock()
	s.invalidate()

	go func() {
		err := install(setupExe, dir, allUsers, preview)
		if err != nil {
			s.setStage(stageError, s.installErrorText(err))
			return
		}
		// Let the bar visibly finish before the stage switches.
		time.Sleep(350 * time.Millisecond)
		s.setStage(stageDone, "")
		if update && !preview {
			// An update returns the user straight to the app they came from.
			time.Sleep(600 * time.Millisecond)
			_ = launchInstalledApp(filepath.Join(dir, appExeName))
			s.closeWindow()
		}
	}()
}

func install(setupExe, dir string, allUsers, preview bool) error {
	if preview {
		time.Sleep(2500 * time.Millisecond)
		return nil
	}
	dir = cleanInstallDir(dir)
	if !validInstallDir(dir) {
		return errInvalidDir
	}
	if shouldInstallMachineScope(dir, allUsers) {
		if err := validateMachineInstallDir(dir); err != nil {
			if !setupNeedsElevation(dir, allUsers) || !errors.Is(err, errACLReadDenied) {
				return errUnsafeMachineDir
			}
		}
	}
	target := filepath.Join(dir, appExeName)
	if !setupNeedsElevation(dir, allUsers) && !waitWritable(target, lockWait) {
		return errAppRunning
	}
	if err := runSilentSetup(setupExe, dir, allUsers); err != nil {
		return err
	}
	// A silent NSIS run can exit cleanly without having used /D=, so confirm
	// the executable really landed where the user asked.
	if _, err := os.Stat(target); err != nil {
		return errNotInstalled
	}
	return nil
}

var (
	errInvalidDir        = errors.New("invalid install directory")
	errUnsafeMachineDir  = errors.New("machine-wide install directory is not administrator-protected")
	errACLReadDenied     = errors.New("access denied reading directory ACL")
	errNotInstalled      = errors.New("setup finished without installing")
	errElevationCanceled = errors.New("administrator elevation was canceled")
)

func (s *setup) installErrorText(err error) string {
	switch {
	case errors.Is(err, errAppRunning):
		return s.tr.errAppRunning
	case errors.Is(err, errInvalidDir):
		return s.tr.errInvalidDir
	case errors.Is(err, errUnsafeMachineDir):
		return s.tr.errUnsafeMachineDir
	case errors.Is(err, errElevationCanceled):
		return s.tr.errElevationCanceled
	default:
		return s.tr.errGeneric
	}
}

// waitWritable waits until target is absent or can be opened for writing, i.e.
// no running Block still holds its executable.
func waitWritable(target string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if _, err := os.Stat(target); os.IsNotExist(err) {
			return true
		}
		f, err := os.OpenFile(target, os.O_WRONLY, 0)
		if err == nil {
			_ = f.Close()
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// cleanInstallDir trims the path the way NSIS reads /D=: no quotes and no
// trailing separator (a drive root keeps its own).
func cleanInstallDir(dir string) string {
	dir = strings.TrimSpace(strings.Trim(strings.TrimSpace(dir), `"`))
	for len(dir) > 3 && (strings.HasSuffix(dir, `\`) || strings.HasSuffix(dir, "/")) {
		dir = dir[:len(dir)-1]
	}
	return dir
}

// pickedInstallDir turns a folder chosen in the picker into the install
// directory: Block gets its own "Block" folder unless the user picked one.
func pickedInstallDir(picked string) string {
	picked = cleanInstallDir(picked)
	if picked == "" {
		return ""
	}
	base := picked
	if i := strings.LastIndexAny(picked, `\/`); i >= 0 {
		base = picked[i+1:]
	}
	if strings.EqualFold(base, "Block") {
		return picked
	}
	sep := `\`
	if !strings.Contains(picked, `\`) && strings.Contains(picked, "/") {
		sep = "/"
	}
	if strings.HasSuffix(picked, `\`) || strings.HasSuffix(picked, "/") {
		return picked + "Block"
	}
	return picked + sep + "Block"
}

func (s *setup) chooseDir() {
	s.mu.Lock()
	if s.picking || s.stage == stageInstalling {
		s.mu.Unlock()
		return
	}
	s.picking = true
	win, current := s.win, s.dir
	s.mu.Unlock()

	go func() {
		defer func() {
			s.mu.Lock()
			s.picking = false
			s.mu.Unlock()
		}()
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            win,
			Title:             s.tr.chooseDirTitle,
			DefaultPath:       existingAncestor(current),
			ButtonLabel:       s.tr.selectBtn,
			Directory:         true,
			CreateDirectories: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		if dir := pickedInstallDir(paths[0]); dir != "" {
			s.mu.Lock()
			s.dir = dir
			if s.stage == stageError {
				s.stage, s.errText = stageReady, ""
			}
			s.mu.Unlock()
			s.invalidate()
		}
	}()
}

// existingAncestor returns the nearest directory on the way up from dir that
// exists, so the picker opens somewhere real before the first install.
func existingAncestor(dir string) string {
	for dir != "" {
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func (s *setup) render() {
	bui.RenderRoot(ui.Current(), func(*ui.Context) {
		s.renderFrame()
	})
}

func (s *setup) renderFrame() {
	c := ui.Current()
	pal := theme.Ocean()
	snap := s.snapshot()
	busy := snap.stage == stageInstalling
	glassShell := theme.GlassShellEnabled()
	cardBG := pal.Paper

	root := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill))
	if glassShell {
		if theme.WindowGlassActive(true) {
			c.Root().Style(style.Background(style.Transparent))
		}
		bui.FloatingSurface(root, bui.FloatingModal).Style(style.Padding(theme.GlassShellPad), style.Gap(theme.GlassShellPad), style.Overflow(style.Clip))
		cardBG = pal.Glass(false).SettingsCardBG
	} else {
		root.Style(style.Background(pal.Paper))
	}
	root.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(titlebarH), style.NoShrink(true), style.Align(style.Center), style.Padding(0, theme.Space6, 0, theme.Space6), style.Gap(theme.Space2)).Children(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).DragWindow()
			minBtn := bui.IconButton(icons.Minus, bui.IconButtonOptions{
				ID: "setup-minimize", Label: s.tr.minimize, Variant: bui.IconPlain,
			})
			if glassShell {
				bui.GlassControlSurface(minBtn, false, false, false)
			}
			minBtn.OnClick(func() {
				s.minimizeWindow()
			})
			closeBtn := bui.IconButton(icons.Close, bui.IconButtonOptions{
				ID: "setup-close", Label: s.tr.close, Variant: bui.IconPlain, Disabled: busy,
			})
			if glassShell {
				bui.GlassControlSurface(closeBtn, false, false, false)
			}
			closeBtn.OnClick(func() {
				if !busy {
					s.closeWindow()
				}
			})
		})

		main := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).DragWindow()
		if glassShell {
			bui.GroupCardSurface(main).Style(style.MinHeight(0))
		}
		main.Children(func() {
			s.renderIcon(snap.stage == stageDone, cardBG)
			ui.Box().Style(style.Width(1), style.Height(theme.Space12), style.NoShrink(true))
			ui.Text("Block").Style(style.FontSize(theme.FontHeading), style.FixedLineHeight(theme.LineHeading), style.FontWeight(style.Weight(
				theme.WeightTitle)), style.TextColor(pal.Text), style.SingleLine(true))
			ui.Box().Style(style.Width(1), style.Height(theme.Space2), style.NoShrink(true))
			ui.Text(updater.CurrentVersion()).Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(pal.TextSecondary), style.SingleLine(true))

			ui.Column().Style(style.Width(style.Fill), style.Height(actionAreaH), style.NoShrink(true), style.Align(style.Center), style.Justify(style.End), style.Padding(0, theme.Space24, 0, theme.Space24)).Children(func() {
				s.renderAction(snap)
			})
		})

		showLocation := !snap.update && (snap.stage == stageReady || snap.stage == stageError)
		footer := ui.Row().Style(style.Width(style.Fill), style.Height(footerH), style.NoShrink(true), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(theme.Space12), style.Padding(0, theme.Space16, 0, theme.Space16))
		if glassShell && showLocation {
			bui.GroupCardSurface(footer)
		}
		footer.Children(func() {
			if !showLocation {
				return
			}
			ui.Text(snap.dir).Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.Shrink(1), style.MinWidth(0)).TruncateMiddle()
			change := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
				ID:          "setup-change-dir",
				Label:       s.tr.changeLocation,
				Style:       bui.ButtonGhost,
				Height:      theme.HeightChrome,
				PaddingX:    theme.Space8,
				CompactText: true,
			})
			if glassShell {
				bui.GlassControlSurface(change, false, false, false)
			}
			change.OnClick(func() {
				s.chooseDir()
			})
		})
	})
}

func (s *setup) renderIcon(done bool, ringBG style.Color) {
	pal := theme.Ocean()
	box := ui.Box().Key("setup-icon").Style(style.Width(iconSize), style.Height(iconSize), style.NoShrink(true))
	box.Children(func() {
		if s.icon != nil {
			ic := s.icon
			ui.Image(func() ui.ImageSource { return ic }).Style(style.Width(iconSize), style.Height(iconSize))
		}
	})
	if !done {
		return
	}
	box.DrawOver(func(p *ui.Painter, r ui.Rect) {
		const ring = 2
		outer := ui.Rect{X: r.X + r.W - badgeSize + 6, Y: r.Y + r.H - badgeSize + 6, W: badgeSize, H: badgeSize}
		p.Fill(outer, ringBG, badgeSize/2)
		inner := ui.Rect{X: outer.X + ring, Y: outer.Y + ring, W: outer.W - 2*ring, H: outer.H - 2*ring}
		p.Fill(inner, pal.Accent, inner.W/2)
		cx, cy := inner.X+inner.W/2, inner.Y+inner.H/2
		p.StrokePolyline([][2]float32{{cx - 4, cy + 0.5}, {cx - 1.2, cy + 3.2}, {cx + 4.2, cy - 3}}, 1.8, pal.AccentText)
	})
}

func (s *setup) renderAction(snap snapshot) {
	pal := theme.Ocean()
	switch snap.stage {
	case stageReady:
		btn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
			ID: "setup-install", Label: s.tr.install, Style: bui.ButtonPrimary,
			MinWidth: 120, Height: theme.HeightControl,
		})
		btn.OnClick(func() {
			s.startInstall()
		})
	case stageInstalling:
		started := snap.started
		ui.Box().Key("setup-progress").Style(style.Width(progressW), style.Height(progressH), style.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
			// The silent setup reports no progress, so ease toward 92% and let
			// completion close the gap.
			elapsed := p.Now().Sub(started).Seconds()
			pct := float32(0.92 * (1 - math.Exp(-elapsed/1.1)))
			p.Fill(r, pal.Selected, r.H/2)
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * pct, H: r.H}, pal.Accent, r.H/2)
			p.AnimationFrameRate(60)
		})
		label := s.tr.installing
		if snap.update {
			label = s.tr.updating
		}
		ui.Box().Style(style.Width(1), style.Height(theme.Space10), style.NoShrink(true))
		ui.Text(label).Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(pal.TextSecondary), style.SingleLine(true))
		ui.Box().Style(style.Width(1), style.Height(theme.Space4), style.NoShrink(true))
	case stageDone:
		btn := bui.ActionButtonWithOptions(bui.ActionButtonOptions{
			ID: "setup-open", Label: s.tr.openBlock, Style: bui.ButtonPrimary,
			MinWidth: 120, Height: theme.HeightControl,
		})
		btn.OnClick(func() {
			if !s.preview {
				_ = launchInstalledApp(filepath.Join(cleanInstallDir(snap.dir), appExeName))
			}
			s.closeWindow()
		})
	case stageError:
		textAttrs := []style.Attr{style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.TextColor(pal.Danger), style.Ellipsis("…")}
		if theme.GlassShellEnabled() {
			textAttrs = append(textAttrs, style.Width(style.Fill), style.MinWidth(0), style.MaxLines(2), style.TextAlign(style.Center))
		} else {
			textAttrs = append(textAttrs, style.SingleLine(true))
		}
		ui.Text(snap.errText).Style(textAttrs...)
		ui.Box().Style(style.Width(1), style.Height(theme.Space8), style.NoShrink(true))
		btn := bui.BtnRetry("setup-retry", bui.PresetOptions{Label: s.tr.retry, MinWidth: 120, Height: theme.HeightControl})
		btn.OnClick(func() {
			s.startInstall()
		})
	}
}
