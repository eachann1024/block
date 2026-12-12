package theme

import (
	"sync/atomic"

	"block/internal/model"
	"github.com/egoist/mygo/ui"
)

// Keep the stock palettes immutable. Export, previews and plugin themes also
// use them directly, independent of the appearance selected for the app.
type appearancePair struct {
	light, dark Palette
}

var builtInAppearance atomic.Pointer[appearancePair]

// SetAppearance publishes both modes together so a system appearance change
// doesn't need to rebuild the palette or overwrite the user's accent choice.
func SetAppearance(style model.InterfaceTheme, accent model.AccentColor) {
	if style == model.InterfaceClassic && accent == model.AccentBlue {
		builtInAppearance.Store(nil)
		return
	}
	pair := &appearancePair{light: OceanLight, dark: OceanDark}
	for _, p := range []*Palette{&pair.light, &pair.dark} {
		if style == model.InterfaceOcean {
			p.applyOceanStyle()
		}
		p.applyAccent(accent)
	}
	builtInAppearance.Store(pair)
}

func (p *Palette) applyOceanStyle() {
	p.OceanStyle = true
	if p.Dark {
		p.Shell = ui.Hex("#2a323f")
		p.Sidebar = ui.Hex("#222832")
		p.Paper = ui.Hex("#191b20")
		p.Card = ui.Hex("#242932")
		p.Text = ui.Hex("#f4f5f7")
		p.TextSecondary = ui.Hex("#b1bac8")
		p.Placeholder = ui.Hex("#8b97aa")
		p.IconFill = ui.Hex("#424e60")
		p.IconShade = ui.Hex("#62728b")
		p.IconDetail = ui.Hex("#95a8c0")
		p.Selected = ui.Hex("#354051")
		p.CodeBG = ui.Hex("#232933")
		p.TodoRing = ui.Hex("#768399")
		p.ListGuide = ui.Hex("#424c5a")
		p.Hover = p.Text.Alpha(0.065)
	} else {
		p.Shell = ui.Hex("#dbe7f1")
		p.Sidebar = ui.Hex("#eff5fa")
		p.Paper = ui.Hex("#ffffff")
		p.Text = ui.Hex("#171b21")
		p.TextSecondary = ui.Hex("#596779")
		p.Placeholder = ui.Hex("#758399")
		p.IconFill = ui.Hex("#d6e4f0")
		p.IconShade = ui.Hex("#b5c9dc")
		p.IconDetail = ui.Hex("#7a90a7")
		p.Selected = ui.Hex("#d8e5f3")
		p.CodeBG = ui.Hex("#f3f7fb")
		p.TodoRing = ui.Hex("#a6b6c9")
		p.ListGuide = ui.Hex("#d9e3ec")
		p.Hover = ui.Hex("#365b81").Alpha(0.075)
	}
	p.SettingsBG = p.Paper
	p.Menu = p.Card
	p.MenuIcon = p.TextSecondary
	p.SelectedBorder = p.TextSecondary.Alpha(0.10)
	p.Hairline = p.TextSecondary.Alpha(0.16)
	p.SidebarBorder = p.TextSecondary.Alpha(0.12)
	p.BtnBorder = p.TextSecondary.Alpha(0.21)
	p.MenuBorder, p.MenuSeparator = p.Hairline, p.Hairline
	p.CodeBlockBG, p.CodeLine, p.HintBand, p.TodoBG = p.CodeBG, p.CodeBG, p.CodeBG, p.CodeBG
	p.QuoteBar, p.GutterText = p.ListGuide, p.Placeholder
}

// AccentSwatch is the vivid pigment shown in the picker. Text and small
// strokes use darker shades on paper and lighter shades against graphite.
func AccentSwatch(accent model.AccentColor, dark bool) ui.Color {
	switch accent {
	case model.AccentGreen:
		if dark {
			return ui.Hex("#83d987")
		}
		return ui.Hex("#62c55f")
	case model.AccentClay:
		if dark {
			return ui.Hex("#f1a17d")
		}
		return ui.Hex("#d5794f")
	default:
		if dark {
			return ui.Hex("#8ab4ff")
		}
		return OceanLight.Accent
	}
}

func (p *Palette) applyAccent(accent model.AccentColor) {
	swatch := AccentSwatch(accent, p.Dark)
	p.Accent = swatch
	if p.Dark {
		p.Link = swatch.Mix(p.Text, 0.14)
		p.AccentHover = swatch.Mix(p.Text, 0.18)
		p.AccentPressed = swatch.Mix(p.Paper, 0.15)
		p.SelectionBG = p.Paper.Mix(swatch, 0.29)
		p.SelectionFG = swatch.Mix(p.Text, 0.40)
		p.IconLitFill = p.Sidebar.Mix(swatch, 0.28)
		p.IconLitShade = p.Sidebar.Mix(swatch, 0.48)
	} else {
		switch accent {
		case model.AccentGreen:
			p.Accent, p.Link = ui.Hex("#398844"), ui.Hex("#30743a")
		case model.AccentClay:
			p.Accent, p.Link = ui.Hex("#bd633c"), ui.Hex("#a04a28")
		}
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
