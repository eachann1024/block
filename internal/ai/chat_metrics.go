package ai

import "block/internal/theme"

// chatMetrics is the one source of the chat stream's type size and spacing, so
// layout, virtualization and height estimates never drift apart.
type chatMetrics struct {
	font, line              float32
	padX, padTop, padBottom float32
	turnGap, innerGap       float32
}

func chatMetricsFor(fullscreen bool) chatMetrics {
	m := chatMetrics{
		font: theme.AIChatFont, line: theme.AIChatLine,
		padX: theme.AIChatPadX, padTop: theme.AIChatPadTop, padBottom: theme.AIChatPadBottom,
		turnGap: theme.AIChatTurnGap, innerGap: theme.AIChatInnerGap,
	}
	if fullscreen {
		m.font, m.line = theme.AIChatFontFull, theme.AIChatLineFull
		m.padX = theme.AIChatPadXFull
		m.turnGap, m.innerGap = theme.AIChatTurnGapFull, theme.AIChatInnerGapFull
	}
	return m
}

// lineHeight is the unitless multiplier markdown themes and text elements take.
func (m chatMetrics) lineHeight() float32 { return m.line / m.font }
