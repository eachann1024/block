package app

import (
	"path/filepath"

	"block/internal/files"
	"block/internal/icons"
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
	p := s.videoPlayer
	s.videoCtrl.EndPlayerBoost(p)
	s.videoCtrl.SavedPosition = p.Position()
	p.Pause()
	p.Close()
	s.videoPlayer = nil
	s.videoCtrl.ResetTransient()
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
		w, h := previewStageSize(c, stage)
		blockui.RenderVideoPlayer(c, player, &s.videoCtrl, blockui.VideoPlayerOptions{
			ID:              "tab-video",
			Label:           filepath.Base(s.Path),
			StageWidth:      w,
			StageHeight:     h,
			InLightbox:      true,
			FollowTheme:     true,
			CaptureKeys:     true,
			FillMode:        s.videoFill,
			HandleKeyboard:  true,
			AllowVolumeKeys: true,
			OnToggleFill: func() {
				s.videoFill = !s.videoFill
			},
		})
	})
}
