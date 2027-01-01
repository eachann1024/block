package pluginui

import (
	"fmt"
	"time"

	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

type simulationDialog struct {
	open    bool
	id      string
	pending <-chan plugins.SimulationResult
	result  plugins.SimulationResult
}

func (d *simulationDialog) start(s *plugins.Supervisor, id string) {
	ch := make(chan plugins.SimulationResult, 1)
	*d = simulationDialog{open: true, id: id, pending: ch}
	go func() {
		result, err := s.SimulateNoteSaved(id)
		if err != nil {
			result.Status = "unavailable"
		}
		ch <- result
	}()
}

func (d *simulationDialog) render(c *ui.Context) {
	if !d.open {
		return
	}
	if d.pending != nil {
		select {
		case d.result = <-d.pending:
			d.pending = nil
		default:
			c.After(100 * time.Millisecond)
		}
	}
	title := theme.Tr("模拟保存", "Simulate save")
	bui.Dialog(c, "app-store-simulation", title, &d.open, bui.ModalLayout{Width: theme.ModalDefaultWidth, Centered: true}, func() {
		bui.ModalBody(c, func() {
			bui.ModalTitle(c, title)
			line := func(text string) {
				ui.Text(c, text).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).TextColor(theme.Ocean().Text).MinWidth(0)
			}
			line(d.id)
			line(theme.Tr("仅使用虚拟笔记 Sample.md。已阻止真实写入、联网和发送。", "Only the virtual Sample.md is available. Writes, network access and sending are blocked."))
			switch d.result.Status {
			case "":
				line(theme.Tr("正在模拟…", "Running…"))
			case "completed":
				line(theme.Tr("保存事件已返回", "Save event returned"))
			case "skipped":
				line(theme.Tr("插件跳过了保存事件", "Plugin skipped the save event"))
			case "unavailable":
				line(theme.Tr("请等其他模拟结束，并检查开发插件是否启用。", "Wait for other simulations and check that the development plugin is enabled."))
			default:
				line(theme.Tr("模拟失败", "Simulation failed") + " (" + d.result.Status + ")")
			}
			if d.pending == nil && d.result.Status != "unavailable" {
				line(fmt.Sprintf(theme.Tr("读取样例 %d 次，拦截调用 %d 次", "Sample reads %d, blocked calls %d"), d.result.Reads, d.result.Blocked))
			}
			bui.ModalFooter(c, func() {
				if bui.ActionButtonWithOptions(c, bui.ActionButtonOptions{ID: "app-store-simulation-close", Label: theme.Tr("关闭", "Close"), Style: bui.ButtonModalCancel}).Clicked() {
					d.open = false
				}
			})
		})
	})
}
