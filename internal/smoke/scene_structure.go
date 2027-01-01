package smoke

import (
	"fmt"
	"strings"

	"block/internal/app"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

// SCENES=structure-json-expanded,structure-xml-hover bun run shot
// Each sample has a short branch beside a much longer single-line preview.
func structureSample(ext string) string {
	long := strings.Repeat("资料尚未核实，保留原始记录。", 16) + "末段"
	switch ext {
	case "json", "jsonc":
		comment := ""
		if ext == "jsonc" {
			comment = "// 按来源顺序保留\n"
		}
		return comment + fmt.Sprintf(`{
  "country": "GE",
  "observed": "2027-01-02",
  "gaps": ["Sales counts, measurement windows and platform rankings unavailable", %q],
  "products": [
    {"name": "კაბელი Type-C / 数据线", "description": %q, "price": 29.90},
    {"available": false, "stock": null, "sizes": [1, 2, 3]}
  ],
  "empty": {"list": [], "map": {}, "": ""},
  "version": 12345678901234567890
}`, long, long)
	case "json5":
		return fmt.Sprintf(`{region:'GE', gaps:['样本',%q,], products:[{id:0xff, price:+1.5,}], active:true,}`, long)
	case "jsonl", "ndjson":
		return fmt.Sprintf("{\"gaps\":[\"样本\",%q]}\n\n{\"products\":[{\"id\":12,\"price\":null}]}\n", long)
	case "yaml", "yml":
		return fmt.Sprintf(`region: GE
gaps: &notes
  - 样本
  - %s
products:
  - name: 数据线
    details: *notes
    description: |
      多行内容
      保留末段
`, long)
	case "toml":
		return fmt.Sprintf(`region = "GE"
gaps = ["样本", %q]
[[products]]
name = "数据线"
dimensions = { length = 2, unit = "m" }
[[products]]
stock = 0
`, long)
	case "xml":
		return fmt.Sprintf(`<?xml version="1.0"?>
<catalog xmlns:p="urn:products">
  <gaps lang="zh"><note>样本</note><note>%s</note></gaps>
  <!-- 重复条目 -->
  <p:item id="1"><![CDATA[数据线 & 充电器]]></p:item>
  <p:item id="2"/>
</catalog>`, long)
	}
	return ""
}

func driveStructureShot(tt *ui.Tester, surface *app.TabSurface, state string) error {
	if !targetPainted(tt, "structure-tree") {
		return fmt.Errorf("missing structure tree")
	}
	switch state {
	case "all", "collapsed":
		if err := clickTarget(tt, "structure-expand"); err != nil {
			return err
		}
		if state == "collapsed" {
			if err := clickTarget(tt, "structure-collapse"); err != nil {
				return err
			}
		}
		tt.Frame()
		tree, _ := bui.TargetBounds("structure-tree")
		for _, item := range tt.AccessAll() {
			if item.Role == ui.RoleTreeItem && item.Expandable && !item.Offscreen &&
				tree.Contains(item.Bounds.X, item.Bounds.Y) && item.Expanded != (state == "all") {
				return fmt.Errorf("unexpected expansion of %q", item.Name)
			}
		}
		return nil
	}
	r, ok := tt.Find("gaps")
	if !ok {
		// JSON Lines starts with one collapsed root per record.
		r, ok = tt.Find("#1")
	}
	if !ok {
		return fmt.Errorf("missing sample branch")
	}
	if state == "" || state == "static" {
		return nil
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.Move(x, y)
	switch state {
	case "hover":
		return nil
	case "press":
		tt.Press(x, y)
		return nil
	case "cancel":
		tt.Press(x, y)
		tt.Move(x, y+r.H*2)
		tt.Release(x, y+r.H*2)
	case "selected", "expanded", "source", "copy":
		tt.ClickAt(x, y)
		if state == "expanded" {
			tt.Key(0, ui.KeyRight)
		}
	default:
		return fmt.Errorf("unknown structure state %q", state)
	}
	tt.Frame()
	for _, item := range tt.AccessAll() {
		if item.Role != ui.RoleTreeItem || !item.Bounds.Contains(x, y) {
			continue
		}
		if item.Selected != (state != "cancel") || item.Expanded != (state == "expanded") {
			return fmt.Errorf("unexpected sample state: selected=%t expanded=%t", item.Selected, item.Expanded)
		}
		switch state {
		case "source":
			if err := clickTarget(tt, "structure-reveal"); err != nil {
				return err
			}
			if !surface.ShowsSource() {
				return fmt.Errorf("source did not open")
			}
		case "copy":
			if err := clickTarget(tt, "structure-copy"); err != nil {
				return err
			}
			if !strings.Contains(tt.Clipboard(), "末段") {
				return fmt.Errorf("copied a shortened fragment")
			}
		}
		return nil
	}
	return fmt.Errorf("sample tree item missing at click location")
}
