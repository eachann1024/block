package theme

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"block/internal/model"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Ocean Paper layout & radius constants (matching DESIGN.md & src/theme.rs).
const (
	TitleBarHeight      float32 = 36
	FullscreenBarHeight float32 = 52
	TrafficX            float32 = 16
	TrafficY            float32 = 11
	TrafficYTall        float32 = 19
	TrafficLeadingMacOS float32 = 82
	TrafficLeadingOther float32 = 16
	SidebarDefaultWidth float32 = 240
	SidebarMinWidth     float32 = 190
	SidebarMaxWidth     float32 = 420
	AIPanelDefaultWidth float32 = 380
	AIPanelMinWidth     float32 = 320
	AIPanelMaxWidth     float32 = 720
	EditorStandardWidth float32 = 672
	EditorMaxOuterWidth float32 = 720
	EditorSelectionPadX float32 = 3
)

func IsMacOS() bool {
	return runtime.GOOS == "darwin" || runtime.GOOS == "js"
}

func TrafficLeading() float32 {
	if IsMacOS() {
		return TrafficLeadingMacOS
	}
	return TrafficLeadingOther
}

func TitleBarActionTrailing() float32 {
	if IsMacOS() {
		return TrafficX - 4
	}
	return 0
}

// Palette holds the complete Ocean Paper Light or Dark token set.
type Palette struct {
	Dark           bool
	Shell          style.Color
	Sidebar        style.Color
	SettingsBG     style.Color
	Paper          style.Color
	Card           style.Color
	Menu           style.Color
	Text           style.Color
	TextSecondary  style.Color
	Placeholder    style.Color
	Accent         style.Color
	AccentHover    style.Color
	AccentPressed  style.Color
	AccentText     style.Color
	IconFill       style.Color
	IconShade      style.Color
	IconDetail     style.Color
	IconLitFill    style.Color
	IconLitShade   style.Color
	IconLitDetail  style.Color
	Hover          style.Color
	Selected       style.Color
	SelectedBorder style.Color // neutral ring on selected rows/chips
	Hairline       style.Color
	SidebarBorder  style.Color
	BtnBorder      style.Color
	CodeBG         style.Color
	QuoteBar       style.Color
	SelectionBG    style.Color
	SelectionFG    style.Color
	Danger         style.Color
	DangerSurface  style.Color
	Warning        style.Color
	WarningSurface style.Color
	Success        style.Color
	SuccessSurface style.Color
	DiffAddBG      style.Color
	DiffAddFG      style.Color
	DiffDelBG      style.Color
	DiffDelFG      style.Color

	// Extended component tokens mirrored from thinkly-fast (theme.rs, dropdown.rs,
	// tooltip.rs, scrollbar.rs and the editor paint modules).
	MenuBorder          style.Color
	MenuIcon            style.Color
	MenuMuted           style.Color
	MenuHover           style.Color
	MenuSeparator       style.Color
	MenuDangerFG        style.Color
	MenuDangerHoverBG   style.Color
	MenuDangerHoverFG   style.Color
	SwitchTrackOff      style.Color
	SwitchTrackHover    style.Color
	SwitchTrackPressed  style.Color
	SwitchKnob          style.Color
	SwitchKnobOff       style.Color
	SwitchKnobBorder    style.Color
	SwitchKnobShadow    style.Color
	TooltipBG           style.Color
	TooltipBorder       style.Color
	TooltipDivider      style.Color
	TooltipMuted        style.Color
	TooltipAccent       style.Color
	TooltipDanger       style.Color
	TooltipDangerBorder style.Color
	TooltipPillBG       style.Color
	TooltipPillBorder   style.Color
	TooltipPillFG       style.Color
	ScrollThumb         style.Color
	ScrollThumbHover    style.Color
	Link                style.Color
	InlineCodeFG        style.Color
	InlineCodeBG        style.Color
	InlineCodeHoverBG   style.Color
	InlineCodeEditBG    style.Color
	CodeBlockBG         style.Color
	HintBand            style.Color
	ListGuide           style.Color
	ListBullet          style.Color
	TodoBG              style.Color
	TodoRing            style.Color
	TodoRingHover       style.Color
	AnnotationBG        style.Color
	AnnotationActive    style.Color
	AnnotationDone      style.Color
	AnnotSendFG         style.Color
	AnnotSendDot        style.Color
	FindMatch           style.Color
	FindActive          style.Color
	FindRing            style.Color
	SearchHighlight     style.Color
	OutlineBarLit       style.Color
	OutlineBarDim       style.Color

	// Source editor (non-Markdown files): current-line band and syntax colors.
	CodeLine       style.Color
	GutterText     style.Color
	SyntaxKeyword  style.Color
	SyntaxString   style.Color
	SyntaxComment  style.Color
	SyntaxNumber   style.Color
	SyntaxFunction style.Color
	SyntaxType     style.Color
	SyntaxKey      style.Color
	SyntaxTag      style.Color
	SyntaxLiteral  style.Color
}

var OceanLight = Palette{
	Dark:           false,
	Shell:          style.Hex("#f1f1f1"),
	Sidebar:        style.Hex("#fafafa"),
	SettingsBG:     style.Hex("#f8f8f8"),
	Paper:          style.Hex("#ffffff"),
	Card:           style.Hex("#ffffff"),
	Menu:           style.Hex("#ffffff"),
	Text:           style.Hex("#111110"),
	TextSecondary:  style.Hex("#5c5b58"),
	Placeholder:    style.Hex("#93918c"),
	Accent:         style.Hex("#547dd0"),
	AccentHover:    style.Hex("#456ec2"),
	AccentPressed:  style.Hex("#395fb0"),
	AccentText:     style.Hex("#ffffff"),
	IconFill:       style.Hex("#dcdcd9"),
	IconShade:      style.Hex("#c1c1bd"),
	IconDetail:     style.Hex("#8a909a"),
	IconLitFill:    style.Hex("#c9d8f3"),
	IconLitShade:   style.Hex("#a3bcea"),
	IconLitDetail:  style.Hex("#5372ac"),
	Hover:          style.RGBA(17, 17, 16, 0.05),
	Selected:       style.RGBA(17, 17, 16, 0.08),
	SelectedBorder: style.RGBA(0, 0, 0, 0.10),
	Hairline:       style.RGBA(17, 17, 16, 0.10),
	SidebarBorder:  style.RGBA(17, 17, 16, 0.08),
	BtnBorder:      style.RGBA(17, 17, 16, 0.15),
	CodeBG:         style.Hex("#f8f8f6"),
	QuoteBar:       style.Hex("#dbd9d4"),
	SelectionBG:    style.Hex("#cde2fb"),
	SelectionFG:    style.Hex("#184f95"),
	Danger:         style.Hex("#d64545"),
	DangerSurface:  style.Hex("#fdeeee"),
	Warning:        style.Hex("#c9822b"),
	WarningSurface: style.Hex("#fef5e7"),
	Success:        style.Hex("#1f7344"),
	SuccessSurface: style.Hex("#eaf6ef"),
	DiffAddBG:      style.Hex("#e9f7ef"),
	DiffAddFG:      style.Hex("#1e6b3f"),
	DiffDelBG:      style.Hex("#fdecea"),
	DiffDelFG:      style.Hex("#9e2a2b"),

	MenuBorder:          style.Hex("#e4e4e4"),
	MenuIcon:            style.Hex("#3d3c39"),
	MenuMuted:           style.Hex("#898781"),
	MenuHover:           style.RGBA(0x0b, 0x0b, 0x0b, 0x0d/255.0),
	MenuSeparator:       style.RGBA(0x0b, 0x0b, 0x0b, 0x1a/255.0),
	MenuDangerFG:        style.Hex("#8e2626"),
	MenuDangerHoverBG:   style.Hex("#d03b3b"),
	MenuDangerHoverFG:   style.Hex("#ffffff"),
	SwitchTrackOff:      style.Hex("#e4e4e2"),
	SwitchTrackHover:    style.Hex("#dadad7"),
	SwitchTrackPressed:  style.Hex("#cfcfcc"),
	SwitchKnob:          style.Hex("#ffffff"),
	SwitchKnobOff:       style.Hex("#8c8b87"),
	SwitchKnobBorder:    style.RGBA(0, 0, 0, 0.06),
	SwitchKnobShadow:    style.RGBA(0, 0, 0, 0.20),
	TooltipBG:           style.Hex("#ffffff"),
	TooltipBorder:       style.Hex("#dedede"),
	TooltipDivider:      style.Hex("#edf0f5"),
	TooltipMuted:        style.Hex("#586272"),
	TooltipAccent:       style.Hex("#2f57a6"),
	TooltipDanger:       style.Hex("#b82e2e"),
	TooltipDangerBorder: style.Hex("#f1c6c6"),
	TooltipPillBG:       style.Hex("#f2f4f8"),
	TooltipPillBorder:   style.Hex("#dfe4ed"),
	TooltipPillFG:       style.Hex("#3e4c63"),
	ScrollThumb:         style.RGBA(0x0b, 0x0b, 0x0b, 0.26),
	ScrollThumbHover:    style.RGBA(0x0b, 0x0b, 0x0b, 0.45),
	Link:                style.Hex("#256abf"),
	InlineCodeFG:        style.Hex("#eb5757"),
	InlineCodeBG:        style.RGBA(135, 131, 120, 0.10),
	InlineCodeHoverBG:   style.RGBA(135, 131, 120, 0.17),
	InlineCodeEditBG:    style.RGBA(135, 131, 120, 0.24),
	CodeBlockBG:         style.Hex("#f8f8f6"),
	HintBand:            style.Hex("#f8f8f6"),
	ListGuide:           style.Hex("#e6e4df"),
	ListBullet:          style.Hex("#6f6e69"),
	TodoBG:              style.Hex("#f8f8f6"),
	TodoRing:            style.Hex("#dedcd6"),
	TodoRingHover:       style.Hex("#c4c2bb"),
	AnnotationBG:        style.Hex("#fef0d1"),
	AnnotationActive:    style.Hex("#fdda8c"),
	AnnotationDone:      style.Hex("#e5edfc"),
	AnnotSendFG:         style.Hex("#184f95"),
	AnnotSendDot:        style.Hex("#f5c84c"),
	FindMatch:           style.Hex("#fbe7a6"),
	FindActive:          style.Hex("#f4c84f"),
	FindRing:            style.Hex("#c9971c"),
	SearchHighlight:     style.Hex("#fbe7a6"),
	OutlineBarLit:       style.Hex("#1f1e1d"),
	OutlineBarDim:       style.Hex("#cfd5de"),

	CodeLine:       style.Hex("#f8f8f6"),
	GutterText:     style.Hex("#93918c"),
	SyntaxKeyword:  style.Hex("#395fb0"),
	SyntaxString:   style.Hex("#1e6b3f"),
	SyntaxComment:  style.Hex("#8a8884"),
	SyntaxNumber:   style.Hex("#a5641a"),
	SyntaxFunction: style.Hex("#7a4a12"),
	SyntaxType:     style.Hex("#2b6f86"),
	SyntaxKey:      style.Hex("#395fb0"),
	SyntaxTag:      style.Hex("#9e2a2b"),
	SyntaxLiteral:  style.Hex("#8a3fb0"),
}

var OceanDark = Palette{
	Dark:           true,
	Shell:          style.Hex("#262626"),
	Sidebar:        style.Hex("#222222"),
	SettingsBG:     style.Hex("#181818"),
	Paper:          style.Hex("#181818"),
	Card:           style.Hex("#222222"),
	Menu:           style.Hex("#222222"),
	Text:           style.Hex("#ececec"),
	TextSecondary:  style.Hex("#b4b4b4"),
	Placeholder:    style.Hex("#7e7e7a"),
	Accent:         style.Hex("#779de8"),
	AccentHover:    style.Hex("#88aae9"),
	AccentPressed:  style.Hex("#638ad8"),
	AccentText:     style.Hex("#111622"),
	IconFill:       style.Hex("#474747"),
	IconShade:      style.Hex("#5e5e5e"),
	IconDetail:     style.Hex("#8a8a8a"),
	IconLitFill:    style.Hex("#31456a"),
	IconLitShade:   style.Hex("#47629c"),
	IconLitDetail:  style.Hex("#8ea6d4"),
	Hover:          style.RGBA(0xff, 0xff, 0xff, 0.06),
	Selected:       style.RGBA(0xff, 0xff, 0xff, 0.10),
	SelectedBorder: style.RGBA(0xff, 0xff, 0xff, 0.14),
	Hairline:       style.RGBA(0xff, 0xff, 0xff, 0.10),
	SidebarBorder:  style.RGBA(0xff, 0xff, 0xff, 0.08),
	BtnBorder:      style.RGBA(0xff, 0xff, 0xff, 0.16),
	CodeBG:         style.Hex("#242424"),
	QuoteBar:       style.Hex("#525252"),
	SelectionBG:    style.Hex("#2d426b"),
	SelectionFG:    style.Hex("#9dbcf5"),
	Danger:         style.Hex("#ef6b6b"),
	DangerSurface:  style.Hex("#3a2020"),
	Warning:        style.Hex("#e5a54b"),
	WarningSurface: style.Hex("#382c1a"),
	Success:        style.Hex("#4fb87d"),
	SuccessSurface: style.Hex("#1c3527"),
	DiffAddBG:      style.Hex("#1b3526"),
	DiffAddFG:      style.Hex("#7be0a6"),
	DiffDelBG:      style.Hex("#3b1f21"),
	DiffDelFG:      style.Hex("#f59393"),

	MenuBorder:          style.Hex("#404040"),
	MenuIcon:            style.Hex("#b4b4b4"),
	MenuMuted:           style.Hex("#989792"),
	MenuHover:           style.RGBA(0xff, 0xff, 0xff, 0x16/255.0),
	MenuSeparator:       style.RGBA(0xff, 0xff, 0xff, 0x1a/255.0),
	MenuDangerFG:        style.Hex("#f28b82"),
	MenuDangerHoverBG:   style.Hex("#d03b3b"),
	MenuDangerHoverFG:   style.Hex("#ffffff"),
	SwitchTrackOff:      style.Hex("#333333"),
	SwitchTrackHover:    style.Hex("#3d3d3d"),
	SwitchTrackPressed:  style.Hex("#474747"),
	SwitchKnob:          style.Hex("#f4f4f4"),
	SwitchKnobOff:       style.Hex("#8e8d88"),
	SwitchKnobBorder:    style.RGBA(0, 0, 0, 0.22),
	SwitchKnobShadow:    style.RGBA(0, 0, 0, 0.36),
	TooltipBG:           style.Hex("#292a2e"),
	TooltipBorder:       style.Hex("#44464d"),
	TooltipDivider:      style.Hex("#3a3c42"),
	TooltipMuted:        style.Hex("#b4b4b4"),
	TooltipAccent:       style.Hex("#8bb0f9"),
	TooltipDanger:       style.Hex("#ff8f8f"),
	TooltipDangerBorder: style.Hex("#5a3238"),
	TooltipPillBG:       style.Hex("#33353b"),
	TooltipPillBorder:   style.Hex("#494c55"),
	TooltipPillFG:       style.Hex("#e0e0e0"),
	ScrollThumb:         style.RGBA(0xff, 0xff, 0xff, 0.26),
	ScrollThumbHover:    style.RGBA(0xff, 0xff, 0xff, 0.45),
	Link:                style.Hex("#8bb0f9"),
	InlineCodeFG:        style.Hex("#f08a80"),
	InlineCodeBG:        style.RGBA(255, 255, 255, 0.085),
	InlineCodeHoverBG:   style.RGBA(255, 255, 255, 0.11),
	InlineCodeEditBG:    style.RGBA(255, 255, 255, 0.13),
	CodeBlockBG:         style.Hex("#242424"),
	HintBand:            style.Hex("#242424"),
	ListGuide:           style.Hex("#3c3c3c"),
	ListBullet:          style.Hex("#aeada9"),
	TodoBG:              style.Hex("#1f1f1f"),
	TodoRing:            style.Hex("#707070"),
	TodoRingHover:       style.Hex("#8c8c8c"),
	AnnotationBG:        style.Hex("#4a3c21"),
	AnnotationActive:    style.Hex("#81611e"),
	AnnotationDone:      style.Hex("#2d426b"),
	AnnotSendFG:         style.Hex("#e6eefc"),
	AnnotSendDot:        style.Hex("#f5c84c"),
	FindMatch:           style.Hex("#43371a"),
	FindActive:          style.Hex("#684c17"),
	FindRing:            style.Hex("#dfa928"),
	SearchHighlight:     style.Hex("#634b16"),
	OutlineBarLit:       style.Hex("#c6c6c6"),
	OutlineBarDim:       style.Hex("#505050"),

	CodeLine:       style.Hex("#222222"),
	GutterText:     style.Hex("#767676"),
	SyntaxKeyword:  style.Hex("#9dbcf5"),
	SyntaxString:   style.Hex("#7be0a6"),
	SyntaxComment:  style.Hex("#8a8a8a"),
	SyntaxNumber:   style.Hex("#e5a54b"),
	SyntaxFunction: style.Hex("#f0d48a"),
	SyntaxType:     style.Hex("#7fd3e6"),
	SyntaxKey:      style.Hex("#9dbcf5"),
	SyntaxTag:      style.Hex("#f59393"),
	SyntaxLiteral:  style.Hex("#d1a6f5"),
}

type IconColors struct {
	Line   style.Color
	Fill   style.Color
	Shade  style.Color
	Detail style.Color
	Accent style.Color

	// Lit enables staggered Ocean-blue color lighting in icons.DrawAnimated when active.
	Lit       bool
	LitFill   style.Color
	LitShade  style.Color
	LitDetail style.Color
	LitAccent style.Color
}

// TintedIconColors returns a harmonious single-hue 5-layer icon palette
// (e.g. Danger, Warning, Success, Callout tones) without Ocean-blue hover override.
func (p Palette) TintedIconColors(tone style.Color) IconColors {
	fillAlpha := float32(0.18)
	shadeAlpha := float32(0.32)
	if p.Dark {
		fillAlpha = 0.28
		shadeAlpha = 0.42
	}
	return IconColors{
		Line:   tone,
		Fill:   tone.Alpha(fillAlpha),
		Shade:  tone.Alpha(shadeAlpha),
		Detail: tone.Alpha(0.68),
		Accent: tone,
	}
}

// DuoIconColors returns the 5-layer neutral resting palette with Ocean-blue hover
// targets for neutral line colors, or a harmonious tinted 5-layer set when line
// is a semantic theme color (Accent, Success, Danger, Warning).
func (p Palette) DuoIconColors(line style.Color) IconColors {
	if line == p.Accent {
		return p.LitDuoIconColors(p.Accent)
	}
	if line == p.Success || line == p.Danger || line == p.Warning {
		return p.TintedIconColors(line)
	}
	return IconColors{
		Line:      line,
		Fill:      p.IconFill,
		Shade:     p.IconShade,
		Detail:    p.IconDetail,
		Accent:    line,
		Lit:       true,
		LitFill:   p.IconLitFill,
		LitShade:  p.IconLitShade,
		LitDetail: p.IconLitDetail,
		LitAccent: p.Accent,
	}
}

// LitDuoIconColors returns the Ocean-lit 5-layer icon colors for active/selected states.
func (p Palette) LitDuoIconColors(line style.Color) IconColors {
	return IconColors{
		Line:      line,
		Fill:      p.IconLitFill,
		Shade:     p.IconLitShade,
		Detail:    p.IconLitDetail,
		Accent:    p.Accent,
		Lit:       true,
		LitFill:   p.IconLitFill,
		LitShade:  p.IconLitShade,
		LitDetail: p.IconLitDetail,
		LitAccent: p.Accent,
	}
}

// HoverIconColors returns the idle or hovered/pressed 5-layer icon colors.
func (p Palette) HoverIconColors(hot bool) IconColors {
	if hot {
		return p.DuoIconColors(p.Text)
	}
	return p.DuoIconColors(p.TextSecondary)
}

func (p Palette) MonoIconColors(c style.Color) IconColors {
	return IconColors{
		Line:   c,
		Fill:   style.Transparent,
		Shade:  style.Transparent,
		Detail: c.Alpha(0.68),
		Accent: c,
	}
}

// MinimalIconColors renders only the primary stroke and accent layers in a
// single color (omitting fill, shade, and fine detail) for compact ticks,
// checkmarks, and shortcut keycap glyphs.
func (p Palette) MinimalIconColors(c style.Color) IconColors {
	return IconColors{
		Line:   c,
		Fill:   style.Transparent,
		Shade:  style.Transparent,
		Detail: style.Transparent,
		Accent: c,
	}
}

// IconTint names one of the Ocean Paper custom icon accent tints.
type IconTint string

const (
	IconTintNone   IconTint = "none"
	IconTintBlue   IconTint = "blue"
	IconTintTeal   IconTint = "teal"
	IconTintGreen  IconTint = "green"
	IconTintAmber  IconTint = "amber"
	IconTintRed    IconTint = "red"
	IconTintPurple IconTint = "purple"
)

// IconTints lists the icon picker tint swatches in display order.
var IconTints = []IconTint{
	IconTintNone,
	IconTintBlue,
	IconTintTeal,
	IconTintGreen,
	IconTintAmber,
	IconTintRed,
	IconTintPurple,
}

// NormalizeIconTint canonicalizes any tint string to a known IconTint.
func NormalizeIconTint(raw string) IconTint {
	switch IconTint(raw) {
	case IconTintBlue, IconTintTeal, IconTintGreen, IconTintAmber, IconTintRed, IconTintPurple:
		return IconTint(raw)
	default:
		return IconTintNone
	}
}

// IconTintLabel returns the localized display name for tint.
func IconTintLabel(t IconTint) string {
	switch t {
	case IconTintBlue:
		return Tr("蓝", "Blue")
	case IconTintTeal:
		return Tr("青", "Teal")
	case IconTintGreen:
		return Tr("绿", "Green")
	case IconTintAmber:
		return Tr("琥珀", "Amber")
	case IconTintRed:
		return Tr("红", "Red")
	case IconTintPurple:
		return Tr("紫", "Purple")
	default:
		return Tr("默认", "Default")
	}
}

// IconTintHue returns the semantic hue for a chromatic IconTint.
func (p Palette) IconTintHue(t IconTint) (style.Color, bool) {
	if p.Dark {
		switch t {
		case IconTintBlue:
			return style.Hex("#779de8"), true
		case IconTintTeal:
			return style.Hex("#4fb8cf"), true
		case IconTintGreen:
			return style.Hex("#5cb883"), true
		case IconTintAmber:
			return style.Hex("#dfae52"), true
		case IconTintRed:
			return style.Hex("#e8776c"), true
		case IconTintPurple:
			return style.Hex("#a987e0"), true
		}
		return style.Color{}, false
	}
	switch t {
	case IconTintBlue:
		return style.Hex("#547dd0"), true
	case IconTintTeal:
		return style.Hex("#2f9fb8"), true
	case IconTintGreen:
		return style.Hex("#3f9a62"), true
	case IconTintAmber:
		return style.Hex("#c08a2f"), true
	case IconTintRed:
		return style.Hex("#d0574b"), true
	case IconTintPurple:
		return style.Hex("#8a5fc0"), true
	}
	return style.Color{}, false
}

// IconTintSwatch returns the swatch dot color for t in the icon picker footer.
func (p Palette) IconTintSwatch(t IconTint) style.Color {
	if hue, ok := p.IconTintHue(t); ok {
		return hue
	}
	return p.MenuMuted
}

// MindMapBranchColors returns the 6 Ocean Paper mind map branch colors for Light or Dark mode.
func (p Palette) MindMapBranchColors() [6]style.Color {
	if p.Dark {
		return [6]style.Color{
			style.Hex("#779de8"),
			style.Hex("#4fb8cf"),
			style.Hex("#5cb883"),
			style.Hex("#dfae52"),
			style.Hex("#e8776c"),
			style.Hex("#a987e0"),
		}
	}
	return [6]style.Color{
		style.Hex("#547dd0"),
		style.Hex("#2f9fb8"),
		style.Hex("#3f9a62"),
		style.Hex("#c08a2f"),
		style.Hex("#d0574b"),
		style.Hex("#8a5fc0"),
	}
}

// TintedDuoIconColors returns 5-layer icon colors for a custom file icon
// with optional tint and interactive Ocean-blue hover lighting.
func (p Palette) TintedDuoIconColors(t IconTint, line style.Color, accentHover bool) IconColors {
	if hue, ok := p.IconTintHue(t); ok {
		fillAlpha := float32(0.24)
		shadeAlpha := float32(0.38)
		litFillAlpha := float32(0.34)
		litShadeAlpha := float32(0.48)
		if p.Dark {
			fillAlpha = 0.36
			shadeAlpha = 0.50
			litFillAlpha = 0.46
			litShadeAlpha = 0.60
		}
		if accentHover {
			return IconColors{
				Line:      line,
				Fill:      hue.Alpha(litFillAlpha),
				Shade:     hue.Alpha(litShadeAlpha),
				Detail:    hue.Alpha(0.88),
				Accent:    hue,
				Lit:       true,
				LitFill:   hue.Alpha(litFillAlpha),
				LitShade:  hue.Alpha(litShadeAlpha),
				LitDetail: hue.Alpha(0.88),
				LitAccent: hue,
			}
		}
		return IconColors{
			Line:      line,
			Fill:      hue.Alpha(fillAlpha),
			Shade:     hue.Alpha(shadeAlpha),
			Detail:    hue.Alpha(0.72),
			Accent:    hue,
			Lit:       true,
			LitFill:   hue.Alpha(litFillAlpha),
			LitShade:  hue.Alpha(litShadeAlpha),
			LitDetail: hue.Alpha(0.88),
			LitAccent: hue,
		}
	}
	if accentHover {
		return p.LitDuoIconColors(line)
	}
	return p.DuoIconColors(line)
}

// SidebarIconTileHover returns the subtle translucent tile highlight shown behind
// an interactive sidebar file icon on hover or while its picker is open.
func (p Palette) SidebarIconTileHover() style.Color {
	if p.Dark {
		return p.Text.Alpha(0.10)
	}
	return p.Text.Alpha(0.07)
}

// IconTileActive returns the translucent accent fill and border shown behind an
// active icon tile (for example while its icon picker is open).
func (p Palette) IconTileActive() (bg, border style.Color) {
	bg = p.Accent.Alpha(0.14)
	if p.Dark {
		bg = p.Accent.Alpha(0.24)
	}
	return bg, p.Accent.Alpha(0.45)
}

// EditorSelectionBG returns the unified soft translucent selection fill shared by
// empty-line bands and inline text selection pills (Option B).
func (p Palette) EditorSelectionBG() style.Color {
	if p.Dark {
		return p.SelectionBG.Alpha(0.65)
	}
	return p.SelectionBG.Alpha(0.55)
}

func (p Palette) ToUITheme(fontFamily string) ui.Theme {
	base := *ui.LightTheme()
	if p.Dark {
		base = *ui.DarkTheme()
	}
	base.Dark = p.Dark
	base.Background = p.Paper
	if p.Dark {
		base.Surface = p.Text.Alpha(0.065)
	} else {
		base.Surface = p.Text.Alpha(0.055)
	}
	base.SurfaceHover = p.Hover
	base.SurfacePressed = p.Selected
	base.Border = style.Transparent
	base.Text = p.Text
	base.TextMuted = p.TextSecondary
	base.Accent = p.Accent
	base.AccentHover = p.AccentHover
	base.AccentPressed = p.AccentPressed
	base.AccentText = p.AccentText
	base.InactiveAccent = p.Accent
	base.Danger = p.Danger
	base.Warning = p.Warning
	base.Success = p.Success
	base.Selection = p.EditorSelectionBG()
	base.Focus = p.Accent
	base.FocusRingWidth = 2
	base.FocusRingOffset = 1
	base.Radius = RadiusSM
	base.FontSize = FontBody
	if strings.TrimSpace(fontFamily) == "" {
		base.Font = DefaultUIFontStack()
	} else {
		base.Font = fontFamily
	}
	base.Scrollbar = p.ScrollThumb
	base.ScrollbarWidth = ScrollThumbWidth
	return base
}

// windowsCJKFonts leads with Microsoft YaHei UI: the same glyphs as Microsoft
// YaHei with tighter vertical metrics, so Chinese doesn't sink below the Latin
// baseline or loosen mixed lines.
const windowsCJKFonts = "Microsoft YaHei UI, Microsoft YaHei"

// DefaultUIFontStack is the chrome stack: sidebar, title bar, menus,
// settings, and buttons. Each platform leads with its native sans-serif and
// CJK faces; bundled JetBrains Mono sits at the tail as an open-source symbol
// patch for arrows, box-drawing, and geometric glyphs (U+2190-21FF, U+2500-25FF).
func DefaultUIFontStack() string {
	switch runtime.GOOS {
	case "darwin":
		return "system-ui, PingFang SC, Hiragino Sans GB, Microsoft YaHei, Noto Sans SC, " + DefaultCodeFontName
	case "js":
		return "system-ui, PingFang SC, Hiragino Sans GB, Microsoft YaHei, Noto Sans SC, " + DefaultCodeFontName + ", sans-serif"
	case "windows":
		return "Segoe UI, " + windowsCJKFonts + ", Noto Sans SC, " + DefaultCodeFontName + ", sans-serif"
	default:
		return "Cantarell, Ubuntu, DejaVu Sans, Noto Sans CJK SC, Noto Sans SC, " + DefaultCodeFontName + ", sans-serif"
	}
}

// DefaultEditorFontStack is the editor body stack for the default sans-serif
// mode. It uses platform system sans-serif and CJK faces, with bundled
// JetBrains Mono at the tail for box-drawing and arrow symbol coverage.
func DefaultEditorFontStack() string {
	switch runtime.GOOS {
	case "darwin":
		return "system-ui, PingFang SC, Hiragino Sans GB, Microsoft YaHei, Noto Sans SC, " + DefaultCodeFontName
	case "js":
		return "system-ui, PingFang SC, Hiragino Sans GB, Microsoft YaHei, Noto Sans SC, " + DefaultCodeFontName + ", sans-serif"
	case "windows":
		return "Segoe UI, " + windowsCJKFonts + ", Noto Sans SC, " + DefaultCodeFontName + ", sans-serif"
	default:
		return "Cantarell, Ubuntu, DejaVu Sans, Noto Sans CJK SC, Noto Sans SC, " + DefaultCodeFontName + ", sans-serif"
	}
}

// DefaultCodeFontStack is the default monospace stack, led by bundled
// JetBrains Mono (which also supplies arrow, box-drawing, and geometric symbol
// coverage before falling back to system monospace faces).
func DefaultCodeFontStack() string {
	if runtime.GOOS == "windows" {
		// Without a CJK face in the list, Chinese in code falls to whatever the
		// system locale picks (SimSun or a Japanese face on non-Chinese Windows).
		return DefaultCodeFontName + ", Cascadia Mono, Consolas, " + windowsCJKFonts + ", monospace"
	}
	return DefaultCodeFontName + ", Menlo, Monaco, Cascadia Mono, Consolas, DejaVu Sans Mono, Liberation Mono, monospace"
}

// ResolvedCodeFont resolves the configured code font into a complete fallback
// stack, always keeping bundled JetBrains Mono immediately after any custom
// primary face as a symbol patch for arrows and box-drawing glyphs.
func ResolvedCodeFont() string {
	_, cdFont, _ := Typography()
	f := strings.TrimSpace(cdFont)
	if f == "" || strings.EqualFold(f, "auto") {
		return DefaultCodeFontStack()
	}
	if !strings.Contains(f, ",") {
		if strings.EqualFold(f, DefaultCodeFontName) {
			return DefaultCodeFontStack()
		}
		return f + ", " + DefaultCodeFontStack()
	}
	parts := strings.Split(f, ",")
	out := make([]string, 0, len(parts)+2)
	hasSymbolPatch := false
	hasGenericMono := false
	for _, raw := range parts {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if strings.EqualFold(strings.Trim(p, `"'`), DefaultCodeFontName) {
			hasSymbolPatch = true
		}
		if strings.EqualFold(p, "monospace") {
			if !hasSymbolPatch {
				out = append(out, DefaultCodeFontName)
				hasSymbolPatch = true
			}
			hasGenericMono = true
		}
		out = append(out, p)
	}
	if !hasSymbolPatch {
		out = append(out, DefaultCodeFontName)
	}
	if !hasGenericMono {
		out = append(out, "monospace")
	}
	return strings.Join(out, ", ")
}

// ResolvedEditorFont resolves the configured editor body font into a complete CSS/CoreText family list.
func ResolvedEditorFont() string {
	if sf := ActiveSerifFont(); sf != "" {
		return sf
	}
	if df := ActiveDisplayFont(); df != "" {
		return df
	}
	edFont, _, _ := Typography()
	f := strings.TrimSpace(edFont)
	switch f {
	case "", "system-sans":
		return DefaultEditorFontStack()
	case "system-serif":
		return "LXGW WenKai, LXGW WenKai Screen, Kaiti SC, Songti SC, Source Han Serif SC, Noto Serif CJK SC, SimSun, " + DefaultCodeFontName + ", serif"
	default:
		return f + ", PingFang SC, Songti SC, Noto Sans SC, Microsoft YaHei, " + DefaultCodeFontName
	}
}

// ResolvedDisplayFont returns the active skin's display font stack when set,
// falling back to ResolvedEditorFont.
func ResolvedDisplayFont() string {
	if df := ActiveDisplayFont(); df != "" {
		return df
	}
	return ResolvedEditorFont()
}

// Inline highlight/text colors supported in selection palette & Markdown spans.
type NamedColor struct {
	Name string
	Zh   string
	En   string
	FG   style.Color
	BG   style.Color
}

func FormatPalette(dark bool) []NamedColor {
	if dark {
		return []NamedColor{
			{Name: "default", Zh: "默认", En: "Default", FG: OceanDark.Text, BG: style.Transparent},
			{Name: "gray", Zh: "灰", En: "Gray", FG: style.Hex("#a6a6a6"), BG: style.Hex("#2f2f2f")},
			{Name: "brown", Zh: "棕", En: "Brown", FG: style.Hex("#c99a7c"), BG: style.Hex("#3a2b22")},
			{Name: "orange", Zh: "橙", En: "Orange", FG: style.Hex("#eba059"), BG: style.Hex("#3e2b18")},
			{Name: "yellow", Zh: "黄", En: "Yellow", FG: style.Hex("#e5c454"), BG: style.Hex("#3c3417")},
			{Name: "green", Zh: "绿", En: "Green", FG: style.Hex("#6bc48d"), BG: style.Hex("#1e3628")},
			{Name: "blue", Zh: "蓝", En: "Blue", FG: style.Hex("#779de8"), BG: style.Hex("#20304d")},
			{Name: "purple", Zh: "紫", En: "Purple", FG: style.Hex("#b58ce6"), BG: style.Hex("#312344")},
			{Name: "pink", Zh: "粉", En: "Pink", FG: style.Hex("#e386b1"), BG: style.Hex("#3e2230")},
			{Name: "red", Zh: "红", En: "Red", FG: style.Hex("#ef7676"), BG: style.Hex("#402121")},
		}
	}
	return []NamedColor{
		{Name: "default", Zh: "默认", En: "Default", FG: OceanLight.Text, BG: style.Transparent},
		{Name: "gray", Zh: "灰", En: "Gray", FG: style.Hex("#6f6e69"), BG: style.Hex("#f1f0ec")},
		{Name: "brown", Zh: "棕", En: "Brown", FG: style.Hex("#8c5a3c"), BG: style.Hex("#f6ede7")},
		{Name: "orange", Zh: "橙", En: "Orange", FG: style.Hex("#c4681c"), BG: style.Hex("#fbefe3")},
		{Name: "yellow", Zh: "黄", En: "Yellow", FG: style.Hex("#9e7b12"), BG: style.Hex("#fbf5dd")},
		{Name: "green", Zh: "绿", En: "Green", FG: style.Hex("#2b7a4b"), BG: style.Hex("#e8f5ee")},
		{Name: "blue", Zh: "蓝", En: "Blue", FG: style.Hex("#3563b8"), BG: style.Hex("#e8f0fc")},
		{Name: "purple", Zh: "紫", En: "Purple", FG: style.Hex("#7145a6"), BG: style.Hex("#f1ebf9")},
		{Name: "pink", Zh: "粉", En: "Pink", FG: style.Hex("#b03b72"), BG: style.Hex("#fae9f1")},
		{Name: "red", Zh: "红", En: "Red", FG: style.Hex("#c43838"), BG: style.Hex("#fceaea")},
	}
}

func ResolveNamedFG(name string, dark bool) (style.Color, bool) {
	if name == "" || name == "default" {
		return style.Transparent, false
	}
	for _, item := range FormatPalette(dark) {
		if item.Name == name {
			return item.FG, true
		}
	}
	return style.Transparent, false
}

func ResolveNamedBG(name string, dark bool) (style.Color, bool) {
	if name == "" || name == "default" {
		return style.Transparent, false
	}
	for _, item := range FormatPalette(dark) {
		if item.Name == name {
			return item.BG, true
		}
	}
	return style.Transparent, false
}

// Global reactive runtime theme/language/folder-rule state.
var (
	langAtomic      atomic.Int32 // 0 = unset, 1 = Zh, 2 = En
	darkAtomic      atomic.Bool
	fontEpochAtomic atomic.Uint64
	modeMu          sync.RWMutex
	themeMode       = model.ThemeSystem
	editorFont      = ""
	codeFont        = "Menlo"
	lineHeight      = model.LineHeightNormal
	zoomLevel       = float32(1.0)
)

// BumpFontEpoch increments the global font-registration generation so cached layouts
// and font pickers refresh as soon as runtime CDN fonts finish registering.
func BumpFontEpoch() uint64 {
	return fontEpochAtomic.Add(1)
}

// FontEpoch returns the current runtime font-registration generation.
func FontEpoch() uint64 {
	return fontEpochAtomic.Load()
}

func Language() model.LanguageMode {
	switch langAtomic.Load() {
	case 1:
		return model.LangZh
	case 2:
		return model.LangEn
	default:
		l := SystemLanguage()
		SetLanguage(l)
		return l
	}
}

func SetLanguage(l model.LanguageMode) {
	var next int32 = 1
	if l == model.LangEn {
		next = 2
	}
	if langAtomic.Swap(next) != next {
		BumpRevision()
	}
}

func IsEn() bool {
	return Language() == model.LangEn
}

func Tr(zh, en string) string {
	if IsEn() {
		return en
	}
	return zh
}

func SetDark(dark bool) {
	if darkAtomic.Swap(dark) != dark {
		BumpRevision()
	}
}

func IsDark() bool {
	return darkAtomic.Load()
}

var (
	surfaceMu      sync.RWMutex
	surfaceOverlay string
)

// WithSurface temporarily scopes theme.Ocean() to surface ("paper" or "chrome")
// while fn executes, restoring the previous surface on return.
func WithSurface(surface string, fn func()) {
	if fn == nil {
		return
	}
	norm := normalizeSurface(surface)
	surfaceMu.Lock()
	prev := surfaceOverlay
	surfaceOverlay = norm
	surfaceMu.Unlock()
	defer func() {
		surfaceMu.Lock()
		surfaceOverlay = prev
		surfaceMu.Unlock()
	}()
	fn()
}

func Ocean() Palette {
	base := OceanLight
	if IsDark() {
		base = OceanDark
	}
	if !skinActive() {
		return base
	}
	surfaceMu.RLock()
	surface := surfaceOverlay
	surfaceMu.RUnlock()
	return applySkinPaletteNormalized(base, surface)
}

// relLuminance returns the WCAG relative luminance of c (alpha ignored).
func relLuminance(c style.Color) float64 {
	ch := func(v uint8) float64 {
		x := float64(v) / 255.0
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
}

// contrastRatio returns the WCAG contrast ratio between two opaque colors.
func contrastRatio(a, b style.Color) float64 {
	la, lb := relLuminance(a), relLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// tooltipGround is the tooltip fill composited over the shell, i.e. what is seen.
func (p Palette) tooltipGround() style.Color {
	bg := p.TooltipBG
	if bg.A < 255 {
		bg = bg.Over(p.Shell)
	}
	return bg
}

// readableOn keeps preferred when it reaches 4.5:1 over bg, else picks the
// higher-contrast of the two fallbacks.
func readableOn(bg, preferred, light, dark style.Color) style.Color {
	if contrastRatio(preferred, bg) >= 4.5 {
		return preferred
	}
	if contrastRatio(light, bg) >= contrastRatio(dark, bg) {
		return light
	}
	return dark
}

// TooltipPrimaryFG returns a readable primary text color over p.TooltipBG,
// preventing dark text on a dark-surface tooltip in mixed light/dark skins.
func (p Palette) TooltipPrimaryFG() style.Color {
	return readableOn(p.tooltipGround(), p.Text, style.Hex("#ffffff"), style.Hex("#1e1e1e"))
}

// TooltipSecondaryFG returns a readable muted text color over p.TooltipBG.
func (p Palette) TooltipSecondaryFG() style.Color {
	return readableOn(p.tooltipGround(), p.TooltipMuted, style.Hex("#c3cad6"), style.Hex("#4a5260"))
}

func SetThemeMode(m model.ThemeMode, systemDark bool) {
	modeMu.Lock()
	themeMode = m
	modeMu.Unlock()
	switch m {
	case model.ThemeDark:
		SetDark(true)
	case model.ThemeLight:
		SetDark(false)
	default:
		SetDark(systemDark)
	}
}

func CurrentThemeMode() model.ThemeMode {
	modeMu.RLock()
	defer modeMu.RUnlock()
	return themeMode
}

var (
	harmonyEnsurerMu sync.RWMutex
	harmonyEnsurer   func()

	exportEnsurerMu sync.RWMutex
	exportEnsurer   func(families []string)
)

// SetHarmonyFontEnsurer registers a callback invoked when typography or an
// active theme skin explicitly requests HarmonyOS Sans SC.
func SetHarmonyFontEnsurer(fn func()) {
	harmonyEnsurerMu.Lock()
	harmonyEnsurer = fn
	harmonyEnsurerMu.Unlock()
}

// SetExportFontEnsurer registers a callback invoked by export preview/rendering
// to ensure the requested export theme font families are cached and registered.
func SetExportFontEnsurer(fn func(families []string)) {
	exportEnsurerMu.Lock()
	exportEnsurer = fn
	exportEnsurerMu.Unlock()
}

// EnsureExportFontsForFamilies ensures any needed webfont families for export
// themes are loaded or scheduled for silent background download.
func EnsureExportFontsForFamilies(families []string) {
	if len(families) == 0 {
		return
	}
	exportEnsurerMu.RLock()
	fn := exportEnsurer
	exportEnsurerMu.RUnlock()
	if fn != nil {
		fn(families)
	}
}

func containsHarmonyFont(raw string) bool {
	lower := strings.ToLower(raw)
	return strings.Contains(lower, "harmonyos sans sc") || strings.Contains(lower, "harmonyos_sans_sc")
}

// NeedsHarmonyFont reports whether the active typography or skin explicitly
// requests HarmonyOS Sans SC.
func NeedsHarmonyFont() bool {
	modeMu.RLock()
	ed := editorFont
	cd := codeFont
	modeMu.RUnlock()
	return containsHarmonyFont(ed) || containsHarmonyFont(cd) ||
		containsHarmonyFont(ActiveSerifFont()) || containsHarmonyFont(ActiveDisplayFont())
}

func maybeEnsureHarmonyFont(fonts ...string) {
	for _, f := range fonts {
		if containsHarmonyFont(f) {
			harmonyEnsurerMu.RLock()
			fn := harmonyEnsurer
			harmonyEnsurerMu.RUnlock()
			if fn != nil {
				fn()
			}
			return
		}
	}
}

func SetTypography(edFont, cdFont string, lh model.LineHeightMode) {
	ed := strings.TrimSpace(edFont)
	cd := strings.TrimSpace(cdFont)
	modeMu.Lock()
	changed := ed != editorFont || (cd != "" && cd != codeFont) || (lh != "" && lh != lineHeight)
	editorFont = ed
	if cd != "" {
		codeFont = cd
	}
	if lh != "" {
		lineHeight = lh
	}
	modeMu.Unlock()
	maybeEnsureHarmonyFont(ed, cd)
	if changed {
		BumpRevision()
	}
}

func Typography() (edFont, cdFont string, lh model.LineHeightMode) {
	modeMu.RLock()
	defer modeMu.RUnlock()
	return editorFont, codeFont, lineHeight
}

func SetZoom(z float32) float32 {
	if z < 0.7 {
		z = 0.7
	}
	if z > 2.0 {
		z = 2.0
	}
	modeMu.Lock()
	changed := zoomLevel != z
	zoomLevel = z
	modeMu.Unlock()
	if changed {
		BumpRevision()
	}
	return z
}

func Zoom() float32 {
	modeMu.RLock()
	defer modeMu.RUnlock()
	if zoomLevel <= 0 {
		return 1.0
	}
	return zoomLevel
}

// Folder rules & search ignore helpers (matching src/theme_folders.rs).
type compiledFolderRule struct {
	rule model.FolderRule
	re   *regexp.Regexp
}

var (
	folderMu             sync.RWMutex
	compiledRules        []compiledFolderRule
	ignoredSearchFolders []string
)

func SetFolderRules(rules []model.FolderRule) {
	compiled := make([]compiledFolderRule, 0, len(rules))
	for _, r := range rules {
		var re *regexp.Regexp
		if r.Regex && strings.TrimSpace(r.Pattern) != "" {
			re, _ = regexp.Compile(strings.TrimSpace(r.Pattern))
		}
		compiled = append(compiled, compiledFolderRule{rule: r, re: re})
	}
	folderMu.Lock()
	compiledRules = compiled
	folderMu.Unlock()
}

func FolderRules() []model.FolderRule {
	folderMu.RLock()
	defer folderMu.RUnlock()
	out := make([]model.FolderRule, len(compiledRules))
	for i, c := range compiledRules {
		out[i] = c.rule
	}
	return out
}

func NormalizeFolderPattern(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && strings.HasPrefix(s, "/") && strings.HasSuffix(s, "/") {
		return s[1 : len(s)-1]
	}
	return s
}

func ValidateFolderRule(raw string, isRegex bool) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errString(Tr("规则不能为空", "Pattern cannot be empty"))
	}
	if isRegex {
		if _, err := regexp.Compile(trimmed); err != nil {
			return "", errString(Tr("正则表达式格式无效", "Invalid regular expression"))
		}
		return trimmed, nil
	}
	if trimmed == "." || trimmed == ".." || strings.ContainsAny(trimmed, `/\`) {
		return "", errString(Tr("文件夹名称不能包含路径分隔符", "Folder name cannot contain path separators"))
	}
	return trimmed, nil
}

type errString string

func (e errString) Error() string { return string(e) }

// IsFolderHidden evaluates default hidden dot-folders, assets folder, and custom FolderRules.
// Later rules override earlier rules, allowing explicit unhide (`Hidden: false`) of dot-folders.
func IsFolderHidden(folderName string, assetsFolder string, hideAssets bool, showHidden bool) bool {
	hidden := !showHidden && strings.HasPrefix(folderName, ".")
	if hideAssets && assetsFolder != "" && strings.EqualFold(folderName, assetsFolder) {
		hidden = true
	}
	folderMu.RLock()
	defer folderMu.RUnlock()
	for _, c := range compiledRules {
		pat := strings.TrimSpace(c.rule.Pattern)
		if pat == "" {
			continue
		}
		matched := false
		if c.rule.Regex {
			if c.re != nil && c.re.MatchString(folderName) {
				matched = true
			}
		} else if folderName == pat {
			matched = true
		}
		if matched {
			hidden = c.rule.Hidden
		}
	}
	return hidden
}

func SetIgnoredSearchFolders(paths []string) {
	dedup := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, p := range paths {
		clean := filepath.Clean(strings.TrimSpace(p))
		if clean == "" || clean == "." || seen[clean] {
			continue
		}
		seen[clean] = true
		dedup = append(dedup, clean)
	}
	folderMu.Lock()
	ignoredSearchFolders = dedup
	folderMu.Unlock()
}

func IgnoredSearchFolders() []string {
	folderMu.RLock()
	defer folderMu.RUnlock()
	return append([]string(nil), ignoredSearchFolders...)
}

func IsSearchFolderIgnored(absPath string) bool {
	clean := filepath.Clean(absPath)
	folderMu.RLock()
	defer folderMu.RUnlock()
	for _, ignored := range ignoredSearchFolders {
		if clean == ignored || strings.HasPrefix(clean, ignored+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func DisplayFolderPath(absPath string) string {
	home, err := os.UserHomeDir()
	if err == nil && home != "" {
		if rel, err := filepath.Rel(home, absPath); err == nil && !strings.HasPrefix(rel, "..") {
			if rel == "." {
				return "~"
			}
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return absPath
}
