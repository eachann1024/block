package app

import (
	"fmt"
	"math"

	"block/internal/icons"
	"block/internal/modals"
	"block/internal/theme"
	blockui "block/internal/ui"
	"block/internal/updater"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func showTitlebarUpdate(status updater.Status) bool {
	switch status {
	case updater.StatusDownloading, updater.StatusReady, updater.StatusInstalling:
		return true
	default:
		return false
	}
}

func renderTitlebarUpdate(p TitlebarProps) {
	snap := p.Update
	if !showTitlebarUpdate(snap.Status) {
		return
	}

	opts := blockui.ActionButtonOptions{
		ID:       "titlebar-update-action",
		Style:    blockui.ButtonGhost,
		Height:   theme.HeightChrome,
		PaddingX: theme.Space8,
		Radius:   theme.RadiusSM,
	}
	if theme.GlassShellEnabled() {
		opts.Radius = theme.RadiusPill
	}
	var action func()
	var tooltipRows []blockui.TooltipRow
	switch snap.Status {
	case updater.StatusDownloading:
		opts.Label = fmt.Sprintf("%d%%", snap.Percent)
		row1 := blockui.TooltipRow{
			Trigger: theme.Tr("正在下载更新", "Downloading update"),
		}
		if snap.LatestVersion != "" {
			row1.Trigger = theme.Tr("正在下载", "Downloading")
			row1.Badge = "v" + snap.LatestVersion
			row1.BadgeTone = blockui.TooltipToneAccent
			row1.BadgeMono = true
		}
		tooltipRows = append(tooltipRows, row1)
		speed, remaining := modals.UpdaterDownloadRate(snap, theme.IsEn())
		if speed != "" || remaining != "" {
			tooltipRows = append(tooltipRows, blockui.TooltipRow{
				Badge:     speed,
				BadgeMono: true,
				Detail:    remaining,
			})
		}
		opts.AccessibilityLabel = theme.Tr("查看更新下载进度", "View update download progress") + " " + opts.Label
		opts.LeadingCustom = func(size float32, _ theme.IconColors, _ bool) {
			renderTitlebarUpdateRing(size, snap.Percent)
		}
		action = p.OnOpenUpdater
	case updater.StatusReady:
		refresh := icons.Refresh
		opts.Label = theme.Tr("重启更新", "Restart to Update")
		opts.Leading = &refresh
		opts.Style = blockui.ButtonPrimary
		opts.Radius = theme.RadiusPill
		action = p.OnInstallUpdate
	case updater.StatusInstalling:
		opts.Label = theme.Tr("正在重启…", "Restarting…")
		opts.Loading = true
	}
	btn := blockui.ActionButtonWithOptions(opts).Style(s.NoShrink(true))
	if len(tooltipRows) > 0 {
		blockui.RichTooltip(btn, blockui.TooltipSpec{
			Placement: blockui.TooltipBelow,
			Rows:      tooltipRows,
		})
	}
	if action != nil {
		btn.OnClick(action)
	}
}

func renderTitlebarUpdateRing(size float32, percent int) {
	colors := theme.Ocean().UpdaterColors()
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		const stroke = 1.5
		x, y := r.X+r.W/2, r.Y+r.H/2
		radius := (min(r.W, r.H) - stroke) / 2
		var circle ui.Path
		circle.Circle(x, y, radius)
		p.StrokePath(&circle, stroke, colors.ProgressTrack)
		if percent >= 100 {
			p.StrokePath(&circle, stroke, colors.ProgressFill)
		} else if percent > 0 {
			const circleSegments = 32
			sweep := float64(percent) * 2 * math.Pi / 100
			segments := (percent*circleSegments + 99) / 100
			var arc ui.Path
			arc.MoveTo(x, y-radius).Cap(ui.RoundCap)
			for i := 1; i <= segments; i++ {
				angle := sweep*float64(i)/float64(segments) - math.Pi/2
				arc.LineTo(x+radius*float32(math.Cos(angle)), y+radius*float32(math.Sin(angle)))
			}
			p.StrokePath(&arc, stroke, colors.ProgressFill)
		}
	})
}
