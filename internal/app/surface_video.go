package app

import (
	"context"
	"path/filepath"
	"testing"

	"block/internal/files"
	"block/internal/icons"
	"block/internal/media"
	"block/internal/theme"
	blockui "block/internal/ui"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

// ensureVideoPlayer lazily opens the tab's own video player (streamed from disk).
func (s *TabSurface) ensureVideoPlayer() *ui.VideoPlayer {
	if s == nil || !s.IsVideo || s.videoFailed || s.Path == "" {
		return nil
	}
	if p := s.videoPlayer; p != nil {
		if p.Err() == nil {
			return p
		}
		p.Close()
		s.videoPlayer = nil
		s.videoFailed = true
		return nil
	}
	p, err := video.Open(s.Path)
	if err != nil {
		files.LogWarnf("open video tab failed: path=%s err=%v", s.Path, err)
		s.videoFailed = true
		return nil
	}
	p.Pause()
	if pos := s.videoCtrl.SavedPosition; pos > 0 {
		p.Seek(pos)
	}
	s.videoPlayer = p
	return p
}

// releaseVideo stops and frees the tab's player, keeping the position so it resumes there.
func (s *TabSurface) releaseVideo() {
	if s == nil || s.videoPlayer == nil {
		return
	}
	s.videoTheater.Exit()
	p := s.videoPlayer
	s.videoCtrl.EndPlayerBoost(p)
	s.videoCtrl.SavedPosition = p.Position()
	p.Pause()
	p.Close()
	s.videoPlayer = nil
	s.videoCtrl.ResetTransient()
}

// videoCoverImage returns the video's cover, extracting it off the UI thread on first use
// (embedded artwork, else a representative frame); nil until it is ready or when there is none.
func (s *TabSurface) videoCoverImage() ui.ImageSource {
	s.imgMu.Lock()
	defer s.imgMu.Unlock()
	if s.videoCoverAsked {
		return s.videoCover
	}
	s.videoCoverAsked = true
	path, onRedraw := s.Path, s.OnRedraw
	if path == "" || onRedraw == nil || testing.Testing() || blockui.IsProbeEnabled() {
		return nil
	}
	go func() {
		res, err := media.ExtractVideoPoster(context.Background(), path)
		if err != nil || len(res.JPEG) == 0 {
			return
		}
		img, err := ui.DecodeImage(res.JPEG)
		if err != nil || img == nil {
			return
		}
		s.imgMu.Lock()
		s.videoCover = img
		s.imgMu.Unlock()
		onRedraw()
	}()
	return nil
}

// renderVideoPreview draws a video file tab with Block's own player, the same one the expanded viewer uses.
func (s *TabSurface) renderVideoPreview(c *ui.Context, onOpenExternal func(path string)) {
	pal := theme.Ocean()
	player := s.ensureVideoPlayer()
	if player == nil {
		c.Key("video-preview-failed")
		blockui.EmptyStage(c, pal.Paper, theme.EmptyStateWidth, func() {
			icons.Mascot(c, icons.MascotReadError, theme.EmptyMascotSize)
			blockui.EmptyHeading(c, filepath.Base(s.Path))
			blockui.EmptyLead(c, theme.Tr("当前视频格式不支持预览", "This video format can't be previewed")).
				MaxWidth(theme.EmptyActionWidth)
			ui.Row(c).Margin(theme.Space20, 0, 0, 0).Children(func() {
				ic := icons.LinkOpen
				btn := blockui.ActionButton(c, "video-open-external", theme.Tr("用默认应用打开", "Open in Default App"), &ic, blockui.ButtonSecondary, false)
				if btn.Clicked() && onOpenExternal != nil {
					onOpenExternal(s.Path)
				}
			})
		})
		return
	}
	c.Key("video-preview-stage")
	stage := ui.Box(c).Fill().Background(pal.Paper)
	blockui.Probe(stage, "video-preview-stage")
	stage.Children(func() {
		opts := blockui.VideoPlayerOptions{
			ID:                "tab-video",
			Label:             filepath.Base(s.Path),
			FillMode:          s.videoFill,
			Poster:            s.videoCoverImage(),
			PosterUntilPlayed: true,
			OnToggleFill: func() {
				s.videoFill = !s.videoFill
			},
		}
		if s.videoTheater.Active {
			// Fullscreen: the player moves to a window-covering layer; the tab underneath stays blank.
			blockui.RenderVideoTheater(c, player, &s.videoCtrl, &s.videoTheater, opts)
			return
		}
		opts.StageWidth, opts.StageHeight = previewStageSize(c, stage)
		opts.InLightbox = true
		opts.FollowTheme = true
		opts.CaptureKeys = true
		opts.HandleKeyboard = true
		opts.AllowVolumeKeys = true
		opts.OnToggleFullscreen = func() {
			s.videoTheater.Enter()
			c.Invalidate()
		}
		blockui.RenderVideoPlayer(c, player, &s.videoCtrl, opts)
	})
}
