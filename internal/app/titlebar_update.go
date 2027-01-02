package app

import (
	"fmt"
	"strings"

	"block/internal/icons"
	"block/internal/theme"
	bui "block/internal/ui"
	"block/internal/updater"
	"github.com/egoist/mygo/ui"
)

func titlebarUpdateText(s updater.Indicator) (string, string) {
	if s.Status == updater.StatusChecking {
		return theme.Tr("检查更新中…", "Checking for updates…"), ""
	}
	if s.HasActionableUpdate() {
		version := "v" + s.LatestVersion
		switch s.Status {
		case updater.StatusDownloading:
			return theme.Tr("正在下载更新", "Downloading update"), fmt.Sprintf("%d%%", s.Percent)
		case updater.StatusInstalling:
			return theme.Tr("正在安装更新", "Installing update"), version
		case updater.StatusReady:
			return theme.Tr("新版本已就绪", "Update ready"), version
		default:
			return theme.Tr("发现新版本", "Update available"), version
		}
	}
	return theme.Tr("检查更新…", "Check for updates…"), ""
}

func renderTitlebarUpdate(c *ui.Context, p TitlebarProps, leadingGap float32) {
	label, hint := titlebarUpdateText(p.Update)
	status := strings.TrimSpace(label + " " + hint)
	pal := theme.Ocean()
	size, _ := titlebarButtonMetrics()
	opts := bui.IconButtonOptions{
		ID: "titlebar-update", Size: size, IconSize: theme.IconChrome,
		Label: status, Tooltip: status, ChromeHover: true, RestColor: pal.Accent,
	}
	rim := titlebarBadgeRim(c, pal)
	if theme.GlassShellEnabled() {
		opts.Radius = theme.RadiusPill
		if glassHeaderHasUpdate(c, p) {
			rim = pal.Sidebar
		}
	}
	btn := bui.IconButton(c, icons.Download, opts).Margin(0, 0, 0, leadingGap)
	btn.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		bui.RecordBounds("titlebar-update", r)
		paintTitlebarBadgeDot(pt, r, theme.UpdaterBadgeDotSize, theme.Space2, pal.Accent, rim)
	})
	if btn.Clicked() && p.OnOpenUpdater != nil {
		p.OnOpenUpdater()
	}
}
