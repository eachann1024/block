package ui

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"block/internal/icons"
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

func testInkCenterY(img *image.RGBA, x0, x1, y0, y1 int) (minY, maxY int, cy float64, ok bool) {
	b := img.Bounds()
	x0, x1 = max(x0, b.Min.X), min(x1, b.Max.X)
	y0, y1 = max(y0, b.Min.Y), min(y1, b.Max.Y)
	minY, maxY = y1, y0-1
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			off := img.PixOffset(x, y)
			r, g, bl := img.Pix[off], img.Pix[off+1], img.Pix[off+2]
			lum := 0.299*float64(r) + 0.587*float64(g) + 0.114*float64(bl)
			if 255.0-lum > 20 {
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
				ok = true
			}
		}
	}
	if !ok {
		return 0, 0, 0, false
	}
	return minY, maxY, float64(minY+maxY) / 2.0, true
}

func testHorizontalBands(img *image.RGBA) [][2]int {
	b := img.Bounds()
	var bands [][2]int
	inX, xs := false, 0
	for x := b.Min.X; x < b.Max.X; x++ {
		hit := false
		for y := b.Min.Y; y < b.Max.Y; y++ {
			off := img.PixOffset(x, y)
			if img.Pix[off] < 235 || img.Pix[off+1] < 235 || img.Pix[off+2] < 235 {
				hit = true
				break
			}
		}
		if hit && !inX {
			xs, inX = x, true
		}
		if !hit && inX {
			bands = append(bands, [2]int{xs, x - 1})
			inX = false
		}
	}
	return bands
}

// Measure the rendered ink, including the gap to the first letter of a label.
func TestShortcutGlyphSizeAndGap(t *testing.T) {
	const scale = 2
	uiTheme := theme.Ocean().ToUITheme("")
	for _, size := range []struct {
		font, line float32
	}{
		{theme.FontMeta, theme.LineMeta},
		{theme.FontSmall, theme.LineSmall},
	} {
		render := func(label string) (*image.RGBA, [][2]int) {
			ct := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(&uiTheme)
				ui.Row(c).Fill().Background(ui.RGB(255, 255, 255)).Padding(10).AlignItems(ui.Center).Children(func() {
					ShortcutLabel(c, label, ShortcutLabelStyle{
						FontSize: size.font, LineHeight: size.line,
						Color: ui.RGB(20, 20, 20), IsShortcut: true,
					})
				})
			}, 180, 44)
			ct.SetScale(scale)
			ct.Frame()
			img := ct.Image()
			return img, testHorizontalBands(img)
		}
		height := func(img *image.RGBA, band [2]int) float64 {
			y0, y1, _, ok := testInkCenterY(img, band[0], band[1]+1, img.Bounds().Min.Y, img.Bounds().Max.Y)
			if !ok {
				t.Fatal("empty glyph")
			}
			return float64(y1-y0+1) / scale
		}
		img, bands := render("K")
		if len(bands) != 1 {
			t.Fatalf("K: expected 1 band, got %d", len(bands))
		}
		capH := height(img, bands[0])
		for _, label := range []string{"⌘⌫", "⌥⌘⌫", "⌃⌥⇧⌘", "⌘⇧↵", "↑↓←→", "⌘K", "⌥+点击", "⌘ + K"} {
			img, bands := render(label)
			keys := []rune(strings.ReplaceAll(label, " ", ""))
			// The two Chinese characters may form a single ink band.
			if len(bands) != len(keys) && !(label == "⌥+点击" && len(bands) == 3) {
				t.Errorf("%gpx %s: unexpected ink bands %v", size.font, label, bands)
				continue
			}
			_, _, iconY, _ := testInkCenterY(img, bands[0][0], bands[0][1]+1, 0, img.Bounds().Max.Y)
			for i, band := range bands {
				key := keys[i]
				if key == '点' || key == '击' || key == 'K' {
					_, _, cy, _ := testInkCenterY(img, band[0], band[1]+1, 0, img.Bounds().Max.Y)
					if delta := math.Abs(cy-iconY) / scale; delta > 0.5 {
						t.Errorf("%gpx %s: %c center off by %.2fpx", size.font, label, key, delta)
					}
					continue
				}
				h := height(img, bands[i])
				// Wide keys and connectors are deliberately shorter than a capital.
				minH := capH - 1
				switch key {
				case '⌃':
					minH = capH * 0.45
				case '⌥', '⌫', '←', '→', '+':
					minH = capH * 0.7
				}
				if h < minH || h > capH+1 {
					t.Errorf("%gpx %s: %c height %.1fpx vs K %.1fpx", size.font, label, key, h, capH)
				}
				if i+1 < len(bands) {
					gap := float64(bands[i+1][0]-bands[i][1]-1) / scale
					if gap < 1.5 || gap > 4 {
						t.Errorf("%gpx %s: gap after %c is %.1fpx", size.font, label, key, gap)
					}
				}
			}
		}
	}
}

func TestOpticalIconTextAlignment(t *testing.T) {
	pal := theme.Ocean()
	ink := ui.RGB(20, 20, 20)
	const scale float32 = 2
	const maxLogicalDelta = 0.75

	cases := []struct {
		name string
		draw func(c *ui.Context)
	}{
		{"Shortcut ⌘ + 点击", func(c *ui.Context) {
			ShortcutLabel(c, "⌘ + 点击", ShortcutLabelStyle{FontSize: theme.FontSmall, LineHeight: theme.LineSmall, FontWeight: theme.WeightControl, Color: ink})
		}},
		{"Shortcut ⌘ + ⇧ + ↵", func(c *ui.Context) {
			ShortcutLabel(c, "⌘ + ⇧ + ↵", ShortcutLabelStyle{FontSize: theme.FontSmall, LineHeight: theme.LineSmall, FontWeight: theme.WeightControl, Color: ink})
		}},
		{"Shortcut ⌥ + ⌃ + ⌫", func(c *ui.Context) {
			ShortcutLabel(c, "⌥ + ⌃ + ⌫", ShortcutLabelStyle{FontSize: theme.FontSmall, LineHeight: theme.LineSmall, FontWeight: theme.WeightControl, Color: ink})
		}},
		{"Shortcut ⌘A", func(c *ui.Context) {
			ShortcutLabel(c, "⌘A", ShortcutLabelStyle{FontSize: theme.FontMeta, LineHeight: theme.LineMeta, FontWeight: theme.WeightRegular, Color: ink, IsShortcut: true})
		}},
		{"Shortcut ⌘a", func(c *ui.Context) {
			ShortcutLabel(c, "⌘a", ShortcutLabelStyle{FontSize: theme.FontMeta, LineHeight: theme.LineMeta, FontWeight: theme.WeightRegular, Color: ink, IsShortcut: true})
		}},
		{"Shortcut ↑↓←→", func(c *ui.Context) {
			ShortcutLabel(c, "↑↓←→", ShortcutLabelStyle{FontSize: theme.FontMeta, LineHeight: theme.LineMeta, FontWeight: theme.WeightRegular, Color: ink, IsShortcut: true})
		}},
		{"IconLabel 12/16 Link + 打开链接", func(c *ui.Context) {
			IconLabel(c, IconLabelOptions{Icon: icons.LinkOpen, Label: "打开链接", FontSize: theme.FontSmall, LineHeight: theme.LineSmall, Color: ink})
		}},
		{"IconLabel 12/16 Plus + 添加", func(c *ui.Context) {
			IconLabel(c, IconLabelOptions{Icon: icons.Plus, Label: "添加", FontSize: theme.FontSmall, LineHeight: theme.LineSmall, Color: ink})
		}},
		{"IconLabel 12/16 Close + 关闭", func(c *ui.Context) {
			IconLabel(c, IconLabelOptions{Icon: icons.Close, Label: "关闭", FontSize: theme.FontSmall, LineHeight: theme.LineSmall, Color: ink})
		}},
		{"IconLabel 12/16 Check + 完成", func(c *ui.Context) {
			IconLabel(c, IconLabelOptions{Icon: icons.Check, Label: "完成", FontSize: theme.FontSmall, LineHeight: theme.LineSmall, Color: ink})
		}},
		{"IconLabel 13/18 Plus + 打开链接", func(c *ui.Context) {
			IconLabel(c, IconLabelOptions{Icon: icons.Plus, Label: "打开链接", FontSize: theme.FontBody, LineHeight: theme.LineBody, Color: ink})
		}},
	}

	for _, tc := range cases {
		ct := ui.NewTester(func(c *ui.Context) {
			ui.Row(c).Fill().Background(ui.RGB(255, 255, 255)).Padding(10).AlignItems(ui.Center).Children(func() {
				tc.draw(c)
			})
		}, 180, 44)
		ct.SetScale(scale)
		ct.Frame()
		rgba := ct.Image()
		b := rgba.Bounds()
		bands := testHorizontalBands(rgba)
		if len(bands) < 2 {
			t.Fatalf("%s: expected >=2 visual tokens, got %d", tc.name, len(bands))
		}
		_, _, iconCY, ok := testInkCenterY(rgba, bands[0][0], bands[0][1]+1, b.Min.Y, b.Max.Y)
		if !ok {
			t.Fatalf("%s: icon band empty", tc.name)
		}
		for i, xb := range bands[1:] {
			y0, y1, cy, ok := testInkCenterY(rgba, xb[0], xb[1]+1, b.Min.Y, b.Max.Y)
			if !ok {
				continue
			}
			deltaLogical := math.Abs(cy-iconCY) / float64(scale)
			t.Logf("%s token[%d]: w=%d h=%d cy=%.1f (Δ=%.2fpx logical)", tc.name, i+1, xb[1]-xb[0]+1, y1-y0+1, cy, (cy-iconCY)/float64(scale))
			if deltaLogical > maxLogicalDelta {
				t.Errorf("%s token[%d] vertical center drifted by %.2fpx logical (limit %.2fpx)", tc.name, i+1, deltaLogical, maxLogicalDelta)
			}
		}
	}

	if outDir := os.Getenv("ICON_ALIGN_OUT"); outDir != "" {
		icPlus := icons.Plus
		icLink := icons.LinkOpen
		icTrash := icons.Trash
		icSearch := icons.FindSearch
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Fill().Background(ui.RGB(255, 255, 255)).Padding(16).Gap(10).Children(func() {
				ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
					for _, s := range []string{"⌘ + 点击", "⌥ + 点击", "⇧ + ↵", "⌃ + ⌫", "↑↓←→", "⌘A", "⌘⇧K"} {
						ShortcutLabel(c, s, ShortcutLabelStyle{
							FontSize: theme.FontSmall, LineHeight: theme.LineSmall,
							FontWeight: theme.WeightControl, Color: pal.TooltipAccent,
						})
					}
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					for _, s := range []string{"⌘K", "⇧↩", "⌥↑↓", "Ctrl+K", "⌘ + 点击"} {
						Keycap(c, s)
					}
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ActionButton(c, "a1", "新建笔记", &icPlus, ButtonSecondary, false)
					ActionButton(c, "a2", "New note", &icPlus, ButtonSecondary, false)
					ActionButton(c, "a3", "打开链接", &icLink, ButtonSecondary, false)
					ActionButton(c, "a4", "删除", &icTrash, ButtonSecondary, false)
				})
				ui.Column(c).Width(260).Border(1, ui.RGB(228, 232, 238)).Radius(8).Padding(4).Children(func() {
					MenuRow(c, MenuItemSpec{ID: "m1", Label: "查找文件", Icon: &icSearch, Shortcut: "⌘K"}, false)
					MenuRow(c, MenuItemSpec{ID: "m2", Label: "删除链接", Icon: &icTrash, Shortcut: "⌫", Danger: true}, false)
					MenuRow(c, MenuItemSpec{ID: "m3", Label: "Open link", Icon: &icLink, Shortcut: "⌘⇧O", Checked: true}, false)
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					Chip(c, ChipOptions{Label: "筛选", Hint: "⌘F"})
					MetaBadge(c, "PDF")
					MetaBadge(c, "Low")
					MetaBadge(c, "已连接")
				})
				for _, spec := range []IconLabelOptions{
					{Icon: icons.LinkOpen, Label: "打开链接"},
					{Icon: icons.LinkOpen, Label: "Open link"},
					{Icon: icons.Plus, Label: "添加分支"},
					{Icon: icons.Close, Label: "关闭"},
					{Icon: icons.Check, Label: "完成"},
				} {
					IconLabel(c, spec)
				}
			})
		}, 440, 360)
		tt.SetScale(scale)
		tt.Frame()
		p := filepath.Join(outDir, "align_after_2x.png")
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}
