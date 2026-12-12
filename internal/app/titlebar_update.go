package app

import (
	"fmt"

	"block/internal/icons"
	"block/internal/modals"
	"block/internal/theme"
	blockui "block/internal/ui"
	"block/internal/updater"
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

func renderTitlebarUpdate(c *ui.Context, p TitlebarProps) {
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
		opts.InCapsule = true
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
			blockui.UpdateProgressRing(c, size, snap.Percent)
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
	btn := blockui.ActionButtonWithOptions(c, opts).Shrink(0)
	if len(tooltipRows) > 0 {
		blockui.RichTooltip(c, btn, blockui.TooltipSpec{
			Placement: blockui.TooltipBelow,
			Rows:      tooltipRows,
		})
	}
	if btn.Clicked() && action != nil {
		action()
	}
}
