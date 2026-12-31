package theme

import (
	"sync/atomic"

	"block/internal/model"
	"github.com/egoist/mygo/ui"
)

// Keep stock palettes immutable. Theme plugins can use the same accent on a different paper.
type appearancePair struct {
	accent      model.AccentColor
	light, dark Palette
}

var builtInAppearance atomic.Pointer[appearancePair]

func SetAppearance(accent model.AccentColor) {
	if accent == model.AccentBlue {
		builtInAppearance.Store(nil)
		return
	}
	pair := &appearancePair{accent: accent, light: OceanLight, dark: OceanDark}
	pair.light.applyAccent(accent)
	pair.dark.applyAccent(accent)
	builtInAppearance.Store(pair)
}

func AccentSwatch(accent model.AccentColor, dark bool) ui.Color {
	c, _, _ := accentColors(accent, dark)
	return c
}

func accentColors(accent model.AccentColor, dark bool) (ink, link, selection ui.Color) {
	switch accent {
	case model.AccentGreen:
		if dark {
			return ui.Hex("#8ccbb0"), ui.Hex("#9ad6bd"), ui.Hex("#2d5a4a")
		}
		return ui.Hex("#2c7a5e"), ui.Hex("#226b51"), ui.Hex("#bfe4d3")
	case model.AccentClay:
		if dark {
			return ui.Hex("#f1a17d"), ui.Hex("#ffc2a4"), ui.Hex("#733f2c")
		}
		return ui.Hex("#ad5530"), ui.Hex("#8f4021"), ui.Hex("#ffd3be")
	default:
		p := OceanLight
		if dark {
			p = OceanDark
		}
		return p.Accent, p.Link, p.textSelection
	}
}

func (p *Palette) applyAccent(accent model.AccentColor) {
	p.Accent, p.Link, p.textSelection = accentColors(accent, p.Dark)
	swatch := p.Accent
	if p.Dark {
		p.AccentHover = swatch.Mix(p.Text, 0.18)
		p.AccentPressed = swatch.Mix(p.Paper, 0.15)
		p.SelectionBG = p.Paper.Mix(swatch, 0.29)
		p.SelectionFG = swatch.Mix(p.Text, 0.40)
		p.IconLitFill = p.Sidebar.Mix(swatch, 0.28)
		p.IconLitShade = p.Sidebar.Mix(swatch, 0.48)
	} else {
		p.AccentHover = p.Accent.Mix(p.Text, 0.12)
		p.AccentPressed = p.Accent.Mix(p.Text, 0.25)
		p.SelectionBG = p.Paper.Mix(swatch, 0.26)
		p.SelectionFG = p.Link.Mix(p.Text, 0.25)
		p.IconLitFill = p.Paper.Mix(swatch, 0.34)
		p.IconLitShade = p.Paper.Mix(swatch, 0.55)
	}
	p.IconLitDetail = p.Link
	p.ListBullet = p.Accent
	p.TodoRingHover = p.Accent
	p.TooltipAccent = p.Link
	p.AnnotationDone = p.SelectionBG
	p.AnnotSendFG = p.SelectionFG
}
