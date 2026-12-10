package ui

import (
	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TableGridRuleWidth is the layout space reserved for one grid line.
const TableGridRuleWidth float32 = 1

// TableGrid exposes one background through the perimeter and the gaps
// between cells. Cell backgrounds should be opaque.
func TableGrid(ruleColor s.Color) ui.Element {
	return ui.Column().Style(s.Radius(theme.RadiusSM), s.Overflow(s.Clip), s.BorderWidth(TableGridRuleWidth), s.BorderColor(s.Transparent), s.Background(ruleColor), s.Gap(TableGridRuleWidth))
}

func TableGridRow() ui.Element {
	return ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Gap(TableGridRuleWidth))
}
