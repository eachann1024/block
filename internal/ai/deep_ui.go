package ai

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"block/internal/icons"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// showDeepAISetting keeps the "深层次 AI" switch hidden until it is ready to
// ship; the feature itself stays on by default.
const showDeepAISetting = false

const deepAIConfigFile = "ai-deep.json"

// deepUIFenceLangs are the code fence languages rendered as native components.
var deepUIFenceLangs = map[string]bool{"ui": true, "blockui": true, "genui": true}

// deepUIPromptHint is the always-on routing prompt; the full component catalog
// stays in the deepUI skill and is loaded on demand.
const deepUIPromptHint = "# 回复形式（默认文字）\n\n默认用 Markdown 文字回答：先给结论，再按需用短段落、列表、小标题或简单表格；建议、步骤、方案、利弊都写文字。\n只有两种情况输出 ```ui 组件：①内容核心是一组可比较的真实数值（指标、排行、占比、进度、趋势），用图表更易懂；②用户明确要图表、看板或卡片。数值须有依据，不为出图编造。要用组件时先调 `loadSkill(\"deepUI\")` 取组件目录和 JSON 格式。历史回复里的组件不作为本轮格式依据。"

type deepAIConfig struct {
	Enabled bool `json:"enabled"`
}

type deepFoldKey struct{}
type deepTabsKey struct{}

func (c *Controller) loadDeepAIConfigLocked() {
	cfg := deepAIConfig{Enabled: true}
	_ = c.readJSONFile(deepAIConfigFile, &cfg)
	c.deepAI = cfg.Enabled
}

// SetDeepAI toggles native component replies and their prompt hint.
func (c *Controller) SetDeepAI(on bool) {
	c.mu.Lock()
	c.deepAI = on
	_ = c.writeJSONFile(deepAIConfigFile, deepAIConfig{Enabled: on})
	c.mu.Unlock()
	c.requestRedraw()
}

func (c *Controller) deepAIEnabled() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.deepAI
}

func (c *Controller) renderDeepAISettingRow() {
	if !showDeepAISetting {
		return
	}
	on := c.deepAIEnabled()
	bui.SettingsRow(theme.Tr("深层次 AI", "Deep AI"), func() {
		bui.SwitchWithOptions(bui.SwitchOptions{
			ID:       "ai-deep-ui-switch",
			Label:    theme.Tr("深层次 AI", "Deep AI"),
			Value:    &on,
			OnChange: func(v bool) { c.SetDeepAI(v) },
		})
	})
}

// ---- spec parsing ----

type deepNode = map[string]any

func parseDeepUISpec(code string) (title, foot string, blocks []deepNode, ok bool) {
	code = strings.TrimSpace(code)
	if code == "" {
		return "", "", nil, false
	}
	var raw any
	if err := json.Unmarshal([]byte(code), &raw); err != nil {
		return "", "", nil, false
	}
	switch v := raw.(type) {
	case []any:
		blocks = deepNodes(v)
	case map[string]any:
		if _, has := v["blocks"]; has {
			title = deepStr(v, "title")
			foot = deepStr(v, "foot", "note")
			blocks = deepNodes(deepArr(v, "blocks"))
		} else if deepType(v) != "" {
			blocks = []deepNode{v}
		}
	}
	return title, foot, blocks, len(blocks) > 0
}

func deepNodes(xs []any) []deepNode {
	out := make([]deepNode, 0, len(xs))
	for _, x := range xs {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func deepType(m deepNode) string {
	return strings.ToLower(deepStr(m, "t", "type", "kind"))
}

func deepStr(m deepNode, keys ...string) string {
	for _, k := range keys {
		switch v := m[k].(type) {
		case string:
			if s := strings.TrimSpace(v); s != "" {
				return s
			}
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		case bool:
			return strconv.FormatBool(v)
		}
	}
	return ""
}

func deepNum(m deepNode, keys ...string) (float64, bool) {
	for _, k := range keys {
		switch v := m[k].(type) {
		case float64:
			return v, true
		case string:
			if f, ok := leadingNumber(v); ok {
				return f, true
			}
		}
	}
	return 0, false
}

func leadingNumber(s string) (float64, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	end := 0
	for end < len(s) {
		ch := s[end]
		if (ch >= '0' && ch <= '9') || ch == '.' || (end == 0 && (ch == '-' || ch == '+')) {
			end++
			continue
		}
		break
	}
	f, err := strconv.ParseFloat(s[:end], 64)
	return f, err == nil
}

func deepArr(m deepNode, keys ...string) []any {
	for _, k := range keys {
		if v, ok := m[k].([]any); ok {
			return v
		}
	}
	return nil
}

func deepStrs(m deepNode, keys ...string) []string {
	var out []string
	for _, x := range deepArr(m, keys...) {
		switch v := x.(type) {
		case string:
			if s := strings.TrimSpace(v); s != "" {
				out = append(out, s)
			}
		case float64:
			out = append(out, strconv.FormatFloat(v, 'f', -1, 64))
		case map[string]any:
			if s := deepStr(v, "l", "label", "name", "text"); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

func deepBool(m deepNode, keys ...string) bool {
	for _, k := range keys {
		switch v := m[k].(type) {
		case bool:
			return v
		case string:
			s := strings.ToLower(strings.TrimSpace(v))
			return s == "true" || s == "done" || s == "ok" || s == "yes" || s == "1"
		case float64:
			return v != 0
		}
	}
	return false
}

func formatDeepNum(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// ---- tones ----

func deepTone(pal theme.Palette, tone string) (fg, surface style.Color) {
	switch strings.ToLower(tone) {
	case "ok", "good", "success", "pass", "up":
		return pal.Success, pal.SuccessSurface
	case "warn", "warning", "risk":
		return pal.Warning, pal.WarningSurface
	case "bad", "danger", "error", "fail", "down":
		return pal.Danger, pal.DangerSurface
	case "info", "accent", "primary":
		return pal.Accent, pal.Accent.Alpha(0.1)
	}
	return pal.TextSecondary, pal.CodeBlockBG
}

func deepSeries(pal theme.Palette, i int) style.Color {
	cs := []style.Color{pal.Accent, pal.SyntaxType, pal.SyntaxString, pal.Warning, pal.SyntaxKeyword, pal.SyntaxNumber}
	return cs[((i%len(cs))+len(cs))%len(cs)]
}

// ---- rendering ----

// renderDeepUICodeBlock renders a ```ui fence as native components. It returns
// false when the block should fall back to an ordinary code card.
func (c *Controller) renderDeepUICodeBlock(b *markdown.CodeBlockView) bool {
	if !deepUIFenceLangs[strings.ToLower(strings.TrimSpace(b.Language))] || !c.deepAIEnabled() {
		return false
	}
	pal := theme.Ocean()
	key := fmt.Sprintf("ai-deep-%d", b.SourceLine())
	if b.Open() {
		ui.Row().Key(key+"-pending").Style(style.Width(style.Fill), style.Height(theme.HeightCompact), style.Padding(0, 0, 0, 0), style.Gap(theme.Space8), style.Align(style.Center)).Children(func() {
			bui.SparkleLoader(theme.IconInline, pal.TextSecondary, pal.Accent)
			bui.ShimmerText(theme.Tr("正在生成界面…", "Building view…"), theme.FontMeta, theme.WeightControl, pal.TextSecondary, pal.Text)
		})
		return true
	}
	title, foot, blocks, ok := parseDeepUISpec(b.Code())
	if !ok {
		return false
	}
	card := ui.Column().Key(key).Style(style.Width(style.Fill), style.Gap(theme.Space12))
	card.Role(ui.RoleGroup)
	card.Children(func() {
		if title != "" {
			ui.Text(title).Style(style.FontSize(theme.FontBody), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.Text), style.Width(style.Fill))
		}
		for i, blk := range blocks {
			wrap := ui.Column().Key(fmt.Sprintf("%s-b%d", key, i)).Style(style.Width(style.Fill), bui.CascadeItemTransition(i, false))
			wrap.Children(func() {
				c.renderDeepBlock(pal, fmt.Sprintf("%s-b%d", key, i), blk, 0)
			})
		}
		if foot != "" {
			ui.Text(foot).Style(style.FontSize(theme.FontMicro), style.LineHeight(1.45), style.TextColor(pal.TextSecondary), style.Width(style.Fill))
		}
	})
	return true
}

func (c *Controller) renderDeepBlock(pal theme.Palette, key string, m deepNode, depth int) {
	if depth > 3 {
		return
	}
	t := deepType(m)
	title := deepStr(m, "title")
	sub := deepStr(m, "sub", "subtitle")
	ui.Column().Key(key+"-sec").Style(style.Width(style.Fill), style.Gap(theme.Space8)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if t != "fold" && t != "callout" && (title != "" || sub != "") {
			ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space2)).Children(func() {
				if title != "" {
					// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(title).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.Text), style.Width(style.Fill))
				}
				if sub != "" {
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(sub).Style(style.FontSize(theme.FontMicro), style.TextColor(pal.TextSecondary), style.Width(style.Fill))
				}
			})
		}
		switch t {
		case "kpi", "metric", "metrics", "stats":
			renderDeepKPI(pal, key, m)
		case "bars", "bar":
			renderDeepBars(pal, key, m, false)
		case "progress":
			renderDeepBars(pal, key, m, true)
		case "line", "trend":
			renderDeepLine(pal, key, m)
		case "share", "pie", "donut":
			renderDeepShare(pal, key, m)
		case "table":
			renderDeepTable(pal, key, m)
		case "cards", "options":
			renderDeepCards(pal, key, m)
		case "steps", "timeline", "flow":
			renderDeepSteps(pal, key, m)
		case "checklist", "todo", "checks":
			renderDeepChecklist(pal, key, m)
		case "tags", "chips":
			renderDeepTags(pal, key, m)
		case "callout", "note", "alert":
			renderDeepCallout(pal, key, m)
		case "proscons", "compare":
			renderDeepProsCons(pal, key, m)
		case "group", "row", "grid":
			c.renderDeepGroup(pal, key, m, depth)
		case "fold", "details":
			c.renderDeepFold(pal, key, m, depth)
		case "tabs":
			c.renderDeepTabs(pal, key, m, depth)
		default:
			renderDeepText(pal, key, m)
		}
	})
}

func renderDeepText(pal theme.Palette, key string, m deepNode) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s := deepStr(m, "text", "md", "body", "content"); s != "" {
		// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(s).Key(key+"-txt").Style(style.FontSize(theme.FontSmall), style.LineHeight(1.55), style.TextColor(pal.Text), style.Width(style.Fill))
	}
	if pts := deepStrs(m, "items", "pts", "points"); len(pts) > 0 {
		renderDeepBullets(pal, key, pts, pal.TextSecondary)
	}
}

func renderDeepBullets(pal theme.Palette, key string, pts []string, dot style.Color) {
	ui.Column().Key(key+"-pts").Style(style.Width(style.Fill), style.Gap(theme.Space4)).Children(func() {
		for i, p := range pts {
			ui.Row().Key(fmt.Sprintf("%s-pt%d", key, i)).Style(style.Width(style.Fill), style.Gap(theme.Space8), style.Align(style.Start)).Children(func() {
				ui.Box().Style(style.Width(5), style.Height(5), style.Margin(7, 0, 0, 0), style.Radius(theme.RadiusPill), style.Background(dot), style.NoShrink(true))
				// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(p).Style(style.FontSize(theme.FontSmall), style.LineHeight(1.5), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0))
			})
		}
	})
}

func renderDeepKPI(pal theme.Palette, key string, m deepNode) {
	items := deepNodes(deepArr(m, "items"))
	ui.Row().Key(key+"-kpi").Style(style.Width(style.Fill), style.Wrap(true), style.Gap(theme.Space8)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, it := range items {
			fg, _ := deepTone(pal, deepStr(it, "tone"))
			// TODO(mygo 1.0): .Background(pal.CodeBlockBG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			tile := ui.Column().Key(fmt.Sprintf("%s-k%d", key, i)).Style(style.Basis(116), style.Grow(1), style.MinWidth(0), style.Gap(theme.Space2), style.Padding(theme.Space8, theme.Space10), style.Background(pal.CodeBlockBG), style.Radius(theme.RadiusMD))
			tile.Children(func() {
				// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(deepStr(it, "l", "label", "name", "title")).Style(style.FontSize(theme.FontMicro), style.TextColor(pal.TextSecondary), style.Width(style.Fill), style.SingleLine(true), style.Ellipsis("…"))
				ui.Row().Style(style.Width(style.Fill), style.Gap(theme.Space6), style.Align(style.Baseline)).Children(func() {
					// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(deepStr(it, "v", "value")).Style(style.FontSize(theme.FontTitle), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.Text), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					if tag := deepStr(it, "tag", "delta"); tag != "" {
						// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(tag).Style(style.FontSize(theme.FontMicro), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(fg), style.SingleLine(true), style.NoShrink(true))
					}
				})
				if s := deepStr(it, "s", "sub", "note"); s != "" {
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(s).Style(style.FontSize(theme.FontMicro), style.TextColor(pal.TextSecondary), style.Width(style.Fill))
				}
			})
		}
	})
}

func renderDeepBars(pal theme.Palette, key string, m deepNode, percent bool) {
	items := deepNodes(deepArr(m, "items"))
	unit := deepStr(m, "unit")
	maxV := 0.0
	if percent {
		maxV = 100
	}
	for _, it := range items {
		v, _ := deepNum(it, "v", "value")
		maxV = math.Max(maxV, math.Abs(v))
	}
	if maxV <= 0 {
		maxV = 1
	}
	ui.Column().Key(key+"-bars").Style(style.Width(style.Fill), style.Gap(theme.Space8)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, it := range items {
			v, _ := deepNum(it, "v", "value")
			label := deepStr(it, "l", "label", "name")
			valText := deepStr(it, "tag")
			if valText == "" {
				valText = formatDeepNum(v) + unit
				if percent && unit == "" {
					valText = formatDeepNum(v) + "%"
				}
			}
			col := deepSeries(pal, 0)
			if tone := deepStr(it, "tone"); tone != "" {
				col, _ = deepTone(pal, tone)
			} else if !percent && deepBool(m, "multi", "colorful") {
				col = deepSeries(pal, i)
			}
			frac := float32(math.Min(math.Abs(v)/maxV, 1))
			row := ui.Column().Key(fmt.Sprintf("%s-bar%d", key, i)).Style(style.Width(style.Fill), style.Gap(theme.Space4))
			row.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Gap(theme.Space8), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(label).Style(style.FontSize(theme.FontMeta), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(valText).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.NoShrink(true))
				})
				// TODO(mygo 1.0): .Background(pal.Hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				track := ui.Box().Style(style.Width(style.Fill), style.Height(6), style.Radius(theme.RadiusPill), style.Background(pal.Hover))
				track.Draw(func(p *ui.Painter, r ui.Rect) {
					if frac <= 0 {
						return
					}
					w := max(r.W*frac, r.H)
					p.Fill(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, col, r.H/2)
				})
			})
			if s := deepStr(it, "s", "note"); s != "" {
				bui.Tooltip(row, s)
			}
		}
	})
}

func renderDeepLine(pal theme.Palette, key string, m deepNode) {
	xs := deepStrs(m, "x", "labels")
	type series struct {
		name string
		vals []float64
		col  style.Color
	}
	var ss []series
	for i, sv := range deepNodes(deepArr(m, "series")) {
		var vals []float64
		for _, x := range deepArr(sv, "vals", "values", "data") {
			switch n := x.(type) {
			case float64:
				vals = append(vals, n)
			case string:
				if f, ok := leadingNumber(n); ok {
					vals = append(vals, f)
				}
			}
		}
		if len(vals) > 0 {
			ss = append(ss, series{name: deepStr(sv, "name", "l", "label"), vals: vals, col: deepSeries(pal, i)})
		}
	}
	if len(ss) == 0 {
		return
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	n := 0
	for _, s := range ss {
		n = max(n, len(s.vals))
		for _, v := range s.vals {
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
	}
	if hi-lo < 1e-9 {
		lo, hi = lo-1, hi+1
	}
	pad := (hi - lo) * 0.08
	lo, hi = lo-pad, hi+pad
	unit := deepStr(m, "yUnit", "unit")
	ui.Column().Key(key+"-line").Style(style.Width(style.Fill), style.Gap(theme.Space6)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Gap(theme.Space6)).Children(func() {
			// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(formatDeepNum(math.Round((hi-pad)*100)/100)+unit).Style(style.FontSize(theme.FontMicro), style.TextColor(pal.TextSecondary), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(formatDeepNum(math.Round((lo+pad)*100)/100)+unit).Style(style.FontSize(theme.FontMicro), style.TextColor(pal.TextSecondary), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
		})
		chart := ui.Box().Key(key+"-chart").Style(style.Width(style.Fill), style.Height(132))
		chart.Draw(func(p *ui.Painter, r ui.Rect) {
			if r.W <= 0 || r.H <= 0 {
				return
			}
			top, bot := r.Y+6, r.Y+r.H-6
			for g := 0; g < 4; g++ {
				y := top + (bot-top)*float32(g)/3
				p.Line(r.X, y, r.X+r.W, y, 1, pal.Hairline)
			}
			xAt := func(i int) float32 {
				if n <= 1 {
					return r.X + r.W/2
				}
				return r.X + 4 + (r.W-8)*float32(i)/float32(n-1)
			}
			yAt := func(v float64) float32 {
				return bot - (bot-top)*float32((v-lo)/(hi-lo))
			}
			for _, s := range ss {
				pts := make([][2]float32, 0, len(s.vals))
				for i, v := range s.vals {
					pts = append(pts, [2]float32{xAt(i), yAt(v)})
				}
				if len(pts) > 1 {
					p.StrokePolyline(pts, 2, s.col)
				}
				for _, pt := range pts {
					p.Fill(ui.Rect{X: pt[0] - 3, Y: pt[1] - 3, W: 6, H: 6}, pal.Paper, 3)
					p.Fill(ui.Rect{X: pt[0] - 2, Y: pt[1] - 2, W: 4, H: 4}, s.col, 2)
				}
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(xs) > 0 {
			shown := xs
			if len(xs) > 5 {
				shown = []string{xs[0], xs[len(xs)/2], xs[len(xs)-1]}
			}
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Gap(theme.Space6)).Children(func() {
				for _, x := range shown {
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(x).Style(style.FontSize(theme.FontMicro), style.TextColor(pal.TextSecondary), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				}
			})
		}
		if len(ss) > 1 || ss[0].name != "" {
			renderDeepLegend(pal, key, func(yield func(string, style.Color)) {
				for _, s := range ss {
					yield(s.name, s.col)
				}
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if note := deepStr(m, "note"); note != "" {
			// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(note).Style(style.FontSize(theme.FontMicro), style.TextColor(pal.TextSecondary), style.Width(style.Fill))
		}
	})
}

func renderDeepLegend(pal theme.Palette, key string, each func(yield func(string, style.Color))) {
	ui.Row().Key(key+"-legend").Style(style.Width(style.Fill), style.Wrap(true), style.Gap(theme.Space12)).Children(func() {
		each(func(name string, col style.Color) {
			ui.Row().Style(style.Gap(theme.Space4), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(8), style.Height(8), style.Radius(theme.RadiusPill), style.Background(col), style.NoShrink(true))
				// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(name).Style(style.FontSize(theme.FontMicro), style.TextColor(pal.TextSecondary), style.SingleLine(true))
			})
		})
	})
}

func renderDeepShare(pal theme.Palette, key string, m deepNode) {
	items := deepNodes(deepArr(m, "items"))
	total := 0.0
	vals := make([]float64, len(items))
	for i, it := range items {
		v, _ := deepNum(it, "v", "value")
		vals[i] = math.Max(v, 0)
		total += vals[i]
	}
	if total <= 0 {
		return
	}
	ui.Row().Key(key+"-share").Style(style.Width(style.Fill), style.Wrap(true), style.Gap(theme.Space16), style.Align(style.Center)).Children(func() {
		ring := ui.Box().Key(key+"-ring").Style(style.Width(104), style.Height(104), style.NoShrink(true))
		ring.Draw(func(p *ui.Painter, r ui.Rect) {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			const thick float32 = 14
			rad := min(r.W, r.H)/2 - thick/2
			start := -math.Pi / 2
			gap := 0.0
			if len(vals) > 1 {
				gap = 0.04
			}
			for i, v := range vals {
				sweep := v / total * 2 * math.Pi
				a0, a1 := start+gap/2, start+sweep-gap/2
				start += sweep
				if a1 <= a0 {
					continue
				}
				steps := max(int((a1-a0)/0.05), 2)
				pts := make([][2]float32, 0, steps+1)
				for s := 0; s <= steps; s++ {
					a := a0 + (a1-a0)*float64(s)/float64(steps)
					pts = append(pts, [2]float32{cx + rad*float32(math.Cos(a)), cy + rad*float32(math.Sin(a))})
				}
				col := deepSeries(pal, i)
				if tone := deepStr(items[i], "tone"); tone != "" {
					col, _ = deepTone(pal, tone)
				}
				p.StrokePolyline(pts, thick, col)
			}
		})
		ui.Column().Style(style.Basis(140), style.Grow(1), style.MinWidth(0), style.Gap(theme.Space6)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, it := range items {
				col := deepSeries(pal, i)
				if tone := deepStr(it, "tone"); tone != "" {
					col, _ = deepTone(pal, tone)
				}
				pct := vals[i] / total * 100
				ui.Row().Key(fmt.Sprintf("%s-sl%d", key, i)).Style(style.Width(style.Fill), style.Gap(theme.Space6), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(8), style.Height(8), style.Radius(theme.RadiusPill), style.Background(col), style.NoShrink(true))
					// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(deepStr(it, "l", "label", "name")).Style(style.FontSize(theme.FontMeta), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%.0f%%", pct).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.NoShrink(true))
				})
			}
		})
	})
}

func renderDeepTable(pal theme.Palette, key string, m deepNode) {
	cols := deepStrs(m, "cols", "columns", "head")
	var rows [][]string
	for _, r := range deepArr(m, "rows") {
		switch rv := r.(type) {
		case []any:
			var cells []string
			for _, cell := range rv {
				switch cv := cell.(type) {
				case string:
					cells = append(cells, cv)
				case float64:
					cells = append(cells, formatDeepNum(cv))
				case bool:
					if cv {
						cells = append(cells, "✓")
					} else {
						cells = append(cells, "—")
					}
				default:
					cells = append(cells, "")
				}
			}
			rows = append(rows, cells)
		case map[string]any:
			var cells []string
			for _, c := range cols {
				cells = append(cells, deepStr(rv, c))
			}
			rows = append(rows, cells)
		}
	}
	n := len(cols)
	for _, r := range rows {
		n = max(n, len(r))
	}
	if n == 0 {
		return
	}
	const minColW float32 = 84
	minTableW := float32(n)*minColW + float32(max(n-1, 0))*theme.Space8 + 2*theme.Space10
	cellRow := func(rk string, cells []string, head bool, last bool) {
		rowAttrs := []style.Attr{style.Width(style.Fill), style.MinWidth(minTableW), style.Gap(theme.Space8), style.Padding(theme.Space6, theme.Space10), style.Align(style.Start)}
		if head {
			rowAttrs = append(rowAttrs, style.Background(pal.CodeBlockBG))
		} else {
			rowAttrs = append(rowAttrs, style.Hover(style.Background(pal.Hover)))
		}
		if !last {
			rowAttrs = append(rowAttrs, style.BorderWidth(0, 0, 1, 0), style.BorderColor(pal.Hairline))
		}
		row := ui.Row().Key(rk).Style(rowAttrs...)
		row.Children(func() {
			for i := 0; i < n; i++ {
				s := ""
				if i < len(cells) {
					s = cells[i]
				}
				fg, weight := pal.Text, theme.WeightRegular
				if head {
					fg, weight = pal.TextSecondary, theme.WeightControl
				} else if i == 0 {
					weight = theme.WeightControl
				}
				ui.Text(s).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(weight)), style.LineHeight(1.45), style.TextColor(fg), style.Basis(minColW), style.Grow(1), style.MinWidth(minColW))
			}
		})
	}
	ui.Box().Key(key+"-table").Style(style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(pal.Hairline), style.Radius(theme.RadiusMD), style.Overflow(style.ScrollX)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(minTableW)).Children(func() {
			if len(cols) > 0 {
				cellRow(key+"-th", cols, true, len(rows) == 0)
			}
			for i, r := range rows {
				cellRow(fmt.Sprintf("%s-tr%d", key, i), r, false, i == len(rows)-1)
			}
		})
	})
}

func renderDeepCards(pal theme.Palette, key string, m deepNode) {
	items := deepNodes(deepArr(m, "items", "cards"))
	glassShell := theme.GlassShellEnabled()
	gap := theme.Space8
	if glassShell {
		gap = theme.GlassGroupGap
	}
	row := ui.Row().Key(key+"-cards").Style(style.Width(style.Fill), style.Wrap(true), style.Gap(gap))
	row.Children(func() {
		for i, it := range items {
			fg, surface := deepTone(pal, deepStr(it, "tone"))
			pick := deepBool(it, "pick", "best", "recommended")
			bd := pal.Hairline
			if pick {
				bd = pal.Accent
			}
			cardAttrs := []style.Attr{style.Basis(200), style.Grow(1), style.MinWidth(0), style.Gap(theme.Space6), style.Padding(theme.Space10, theme.Space12)}
			if !glassShell {
				cardAttrs = append(cardAttrs, style.BorderWidth(1), style.BorderColor(bd), style.Radius(theme.RadiusMD), style.Hover(style.Background(pal.Hover)))
			}
			card := ui.Column().Key(fmt.Sprintf("%s-c%d", key, i)).Style(cardAttrs...)
			if glassShell {
				bui.GroupCardSurface(card)
				if pick {
					card.Style(style.BorderWidth(1), style.BorderColor(bd))
				}
			}
			card.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Gap(theme.Space6), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(deepStr(it, "name", "l", "label", "title")).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0))
					badge := deepStr(it, "badge", "tag")
					if badge == "" && pick {
						badge = theme.Tr("推荐", "Pick")
						fg, surface = pal.Accent, pal.Accent.Alpha(0.1)
					}
					if badge != "" {
						// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(badge).Style(style.FontSize(theme.FontMicro), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(fg), style.Background(surface), style.Radius(theme.RadiusPill), style.Padding(theme.Space2, theme.Space6), style.SingleLine(true), style.NoShrink(true))
					}
				})
				if d := deepStr(it, "desc", "s", "text"); d != "" {
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(d).Style(style.FontSize(theme.FontSmall), style.LineHeight(1.45), style.TextColor(pal.TextSecondary), style.Width(style.Fill))
				}
				if pts := deepStrs(it, "pts", "points", "items"); len(pts) > 0 {
					renderDeepBullets(pal, fmt.Sprintf("%s-c%d", key, i), pts, fg)
				}
			})
		}
	})
}

func renderDeepSteps(pal theme.Palette, key string, m deepNode) {
	items := deepArr(m, "items", "steps")
	ui.Column().Key(key + "-steps").Style(style.Width(style.Fill)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, raw := range items {
			var label, sub, state string
			switch v := raw.(type) {
			case string:
				label = v
			case map[string]any:
				label = deepStr(v, "l", "label", "name", "title")
				sub = deepStr(v, "s", "sub", "desc", "note")
				state = strings.ToLower(deepStr(v, "state", "status"))
				if state == "" && deepBool(v, "done", "ok") {
					state = "done"
				}
			}
			last := i == len(items)-1
			const dot float32 = 16
			rowAttrs := []style.Attr{style.Width(style.Fill), style.Gap(theme.Space10), style.Align(style.Start)}
			if !last {
				rowAttrs = append(rowAttrs, style.Padding(0, 0, theme.Space10, 0))
			}
			row := ui.Row().Key(fmt.Sprintf("%s-s%d", key, i)).Style(rowAttrs...)
			if !last {
				row.DrawOver(func(p *ui.Painter, r ui.Rect) {
					x := r.X + dot/2
					p.Line(x, r.Y+dot+3, x, r.Y+r.H-1, 1, pal.Hairline)
				})
			}
			row.Children(func() {
				indAttrs := []style.Attr{style.Width(dot), style.Height(dot), style.Radius(theme.RadiusPill), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)}
				switch state {
				case "done", "ok", "complete", "completed":
					ui.Box().Style(append(indAttrs, style.Background(pal.Accent))...).Children(func() {
						icons.Draw(icons.Check, theme.IconMicro, pal.DuoIconColors(pal.AccentText))
					})
				case "doing", "active", "current", "now", "running":
					ui.Box().Style(append(indAttrs, style.BorderWidth(2), style.BorderColor(pal.Accent))...).Children(func() {
						ui.Box().Style(style.Width(6), style.Height(6), style.Radius(theme.RadiusPill), style.Background(pal.Accent))
					})
				case "fail", "bad", "blocked", "error":
					ui.Box().Style(append(indAttrs, style.Background(pal.DangerSurface), style.BorderWidth(1), style.BorderColor(pal.Danger))...)
				default:
					ui.Box().Style(append(indAttrs, style.BorderWidth(1), style.BorderColor(pal.BtnBorder))...)
				}
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(theme.Space2)).Children(func() {
					fg := pal.Text
					if state == "" || state == "todo" || state == "pending" {
						fg = pal.TextSecondary
					}
					ui.Text(label).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.LineHeight(1.4), style.TextColor(fg), style.Width(style.Fill))
					if sub != "" {
						ui.Text(sub).Style(style.FontSize(theme.FontMeta), style.LineHeight(1.45), style.TextColor(pal.TextSecondary), style.Width(style.Fill))
					}
				})
			})
		}
	})
}

func renderDeepChecklist(pal theme.Palette, key string, m deepNode) {
	items := deepArr(m, "items", "checks", "checklist")
	ui.Column().Key(key+"-checks").Style(style.Width(style.Fill), style.Gap(theme.Space6)).Children(func() {
		for i, raw := range items {
			label, ok := "", false
			switch v := raw.(type) {
			case string:
				label = v
			case map[string]any:
				label = deepStr(v, "l", "label", "name", "text", "title")
				ok = deepBool(v, "ok", "done", "checked", "state")
			}
			ui.Row().Key(fmt.Sprintf("%s-ck%d", key, i)).Style(style.Width(style.Fill), style.Gap(theme.Space8), style.Align(style.Start)).Children(func() {
				boxAttrs := []style.Attr{style.Width(16), style.Height(16), style.Margin(1, 0, 0, 0), style.Radius(theme.RadiusXS), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)}
				if ok {
					ui.Box().Style(append(boxAttrs, style.Background(pal.Success))...).Children(func() {
						icons.Draw(icons.Check, theme.IconMicro, pal.DuoIconColors(pal.AccentText))
					})
				} else {
					ui.Box().Style(append(boxAttrs, style.BorderWidth(1), style.BorderColor(pal.BtnBorder))...)
				}
				fg := pal.Text
				if ok {
					fg = pal.TextSecondary
				}
				// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(style.FontSize(theme.FontSmall), style.LineHeight(1.45), style.TextColor(fg), style.Grow(1), style.MinWidth(0))
			})
		}
	})
}

func renderDeepTags(pal theme.Palette, key string, m deepNode) {
	items := deepArr(m, "items", "tags")
	ui.Row().Key(key+"-tags").Style(style.Width(style.Fill), style.Wrap(true), style.Gap(theme.Space6)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, raw := range items {
			label, tone := "", ""
			switch v := raw.(type) {
			case string:
				label = v
			case map[string]any:
				label = deepStr(v, "l", "label", "name", "text", "title")
				tone = deepStr(v, "tone")
			}
			fg, surface := deepTone(pal, tone)
			if tone == "" {
				fg = pal.Text
			}
			// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(theme.FontMeta), style.TextColor(fg), style.Background(surface), style.Radius(theme.RadiusPill), style.Padding(theme.Space2, theme.Space8), style.SingleLine(true))
		}
	})
}

func renderDeepCallout(pal theme.Palette, key string, m deepNode) {
	tone := deepStr(m, "tone")
	if tone == "" {
		tone = "info"
	}
	fg, surface := deepTone(pal, tone)
	// TODO(mygo 1.0): .Background(surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space2), style.Padding(theme.Space8, theme.Space12, theme.Space8, theme.Space16), style.Background(surface), style.Radius(theme.RadiusMD), style.Overflow(style.Clip))
	box.DrawOver(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: 3, H: r.H}, fg, 0)
	})
	box.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if t := deepStr(m, "title"); t != "" {
			// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(t).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(fg), style.Width(style.Fill))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s := deepStr(m, "text", "body", "md", "sub"); s != "" {
			// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(s).Style(style.FontSize(theme.FontSmall), style.LineHeight(1.5), style.TextColor(pal.Text), style.Width(style.Fill))
		}
		if pts := deepStrs(m, "items", "pts", "points"); len(pts) > 0 {
			renderDeepBullets(pal, key+"-callout", pts, fg)
		}
	})
}

func renderDeepProsCons(pal theme.Palette, key string, m deepNode) {
	type side struct {
		name string
		pts  []string
		fg   style.Color
		mark string
	}
	sides := []side{
		{deepStr(m, "prosTitle", "aName"), deepStrs(m, "pros", "a", "good"), pal.Success, "+"},
		{deepStr(m, "consTitle", "bName"), deepStrs(m, "cons", "b", "bad"), pal.Danger, "−"},
	}
	if len(sides[0].pts) == 0 && len(sides[1].pts) == 0 {
		nodes := deepNodes(deepArr(m, "items"))
		if len(nodes) == 1 {
			sides[0].pts = deepStrs(nodes[0], "pros", "a", "good")
			sides[1].pts = deepStrs(nodes[0], "cons", "b", "bad")
		} else if len(nodes) >= 2 {
			if nm := deepStr(nodes[0], "name", "l", "label", "title"); nm != "" {
				sides[0].name = nm
			}
			sides[0].pts = deepStrs(nodes[0], "pts", "points", "items", "pros", "a", "good")
			if nm := deepStr(nodes[1], "name", "l", "label", "title"); nm != "" {
				sides[1].name = nm
			}
			sides[1].pts = deepStrs(nodes[1], "pts", "points", "items", "cons", "b", "bad")
		}
		if len(sides[0].pts) == 0 && len(sides[1].pts) == 0 {
			if pts := deepStrs(m, "items", "pts", "points"); len(pts) > 0 {
				renderDeepBullets(pal, key, pts, pal.TextSecondary)
				return
			}
		}
	}
	if sides[0].name == "" {
		sides[0].name = theme.Tr("优势", "Pros")
	}
	if sides[1].name == "" {
		sides[1].name = theme.Tr("顾虑", "Cons")
	}
	ui.Row().Key(key+"-pc").Style(style.Width(style.Fill), style.Wrap(true), style.Gap(theme.Space8)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for si, s := range sides {
			if len(s.pts) == 0 {
				continue
			}
			// TODO(mygo 1.0): .Background(pal.CodeBlockBG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key(fmt.Sprintf("%s-pc%d", key, si)).Style(style.Basis(200), style.Grow(1), style.MinWidth(0), style.Gap(theme.Space6), style.Padding(theme.Space10, theme.Space12), style.Background(pal.CodeBlockBG), style.Radius(theme.RadiusMD)).Children(func() {
				// TODO(mygo 1.0): .TextColor(s.fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(s.name).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(s.fg), style.Width(style.Fill))
				for pi, pt := range s.pts {
					ui.Row().Key(fmt.Sprintf("%s-pc%d-%d", key, si, pi)).Style(style.Width(style.Fill), style.Gap(theme.Space6), style.Align(style.Start)).Children(func() {
						// TODO(mygo 1.0): .TextColor(s.fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(s.mark).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(s.fg), style.NoShrink(true))
						// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(pt).Style(style.FontSize(theme.FontSmall), style.LineHeight(1.45), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0))
					})
				}
			})
		}
	})
}

func (c *Controller) renderDeepGroup(pal theme.Palette, key string, m deepNode, depth int) {
	kids := deepNodes(deepArr(m, "blocks", "items"))
	basis := float32(220)
	if cols, ok := deepNum(m, "cols"); ok && cols >= 3 {
		basis = 150
	}
	ui.Row().Key(key+"-grp").Style(style.Width(style.Fill), style.Wrap(true), style.Gap(theme.Space12), style.Align(style.Start)).Children(func() {
		for i, k := range kids {
			ui.Column().Key(fmt.Sprintf("%s-g%d", key, i)).Style(style.Basis(basis), style.Grow(1), style.MinWidth(0)).Children(func() {
				c.renderDeepBlock(pal, fmt.Sprintf("%s-g%d", key, i), k, depth+1)
			})
		}
	})
}

func (c *Controller) renderDeepFold(pal theme.Palette, key string, m deepNode, depth int) {
	kids := deepNodes(deepArr(m, "blocks", "items"))
	title := deepStr(m, "title", "l", "label")
	if title == "" {
		title = theme.Tr("展开详情", "Details")
	}
	wrap := ui.Column().Key(key+"-fold").Style(style.Width(style.Fill), style.Gap(theme.Space8))
	foldKey := key + "-fold"
	c.mu.Lock()
	if c.deepFolds == nil {
		c.deepFolds = make(map[string]bool)
	}
	open, exists := c.deepFolds[foldKey]
	if !exists {
		open = deepBool(m, "open")
		c.deepFolds[foldKey] = open
	}
	c.mu.Unlock()
	wrap.Children(func() {
		head := ui.ButtonBase().Key(key+"-fold-head").Style(
			style.Width(style.Fill), style.Height(theme.HeightCompact), style.Padding(0, theme.Space6, 0, theme.Space6),
			style.Gap(theme.Space6), style.Align(style.Center), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer),
			style.Hover(style.Background(pal.Hover)),
		).Label(title)
		head.Expanded(open)
		bui.AnimateSurfaceColors(head, style.Transparent, style.Transparent, true)
		head.Children(func() {
			chev := icons.ChevronRight
			if open {
				chev = icons.ChevronDown
			}
			icons.DrawAnimated(chev, theme.IconInline, pal.DuoIconColors(pal.TextSecondary), false)
			ui.Text(title).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			if s := deepStr(m, "sub"); s != "" {
				ui.Text(s).Style(style.FontSize(theme.FontMicro), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.NoShrink(true))
			}
		})
		head.OnClick(func() {
			c.mu.Lock()
			c.deepFolds[foldKey] = !open
			c.mu.Unlock()
			c.requestRedraw()
		})
		if open {
			ui.Column().Key(key+"-fold-body").Style(style.Width(style.Fill), style.Gap(theme.Space12), style.Padding(0, 0, 0, theme.Space20)).Children(func() {
				for i, k := range kids {
					c.renderDeepBlock(pal, fmt.Sprintf("%s-f%d", key, i), k, depth+1)
				}
			})
		}
	})
}

func (c *Controller) renderDeepTabs(pal theme.Palette, key string, m deepNode, depth int) {
	tabs := deepNodes(deepArr(m, "items", "tabs"))
	if len(tabs) == 0 {
		return
	}
	wrap := ui.Column().Key(key+"-tabs").Style(style.Width(style.Fill), style.Gap(theme.Space10))
	tabKey := key + "-tabs"
	c.mu.Lock()
	if c.deepTabs == nil {
		c.deepTabs = make(map[string]int)
	}
	sel := c.deepTabs[tabKey]
	if sel < 0 || sel >= len(tabs) {
		sel = 0
		c.deepTabs[tabKey] = 0
	}
	c.mu.Unlock()
	wrap.Children(func() {
		ui.Row().Key(key+"-tabbar").Style(style.Width(style.Fill), style.Wrap(true), style.Gap(theme.Space4), style.Padding(theme.Space2), style.Background(pal.CodeBlockBG), style.Radius(theme.RadiusMD)).Children(func() {
			for i, tb := range tabs {
				label := deepStr(tb, "label", "l", "name", "title")
				if label == "" {
					label = strconv.Itoa(i + 1)
				}
				active := i == sel
				btnAttrs := []style.Attr{
					style.Height(theme.HeightMicro), style.Padding(0, theme.Space10, 0, theme.Space10),
					style.Align(style.Center), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer),
					style.MaxWidth(style.Fill), style.MinWidth(0),
				}
				bg := style.Transparent
				if active {
					bg = pal.Paper
				} else {
					btnAttrs = append(btnAttrs, style.Hover(style.Background(pal.Hover)))
				}
				btn := ui.ButtonBase().Key(fmt.Sprintf("%s-tab%d", key, i)).Style(btnAttrs...).Label(label)
				btn.AccessSelected(active)
				bui.AnimateSurfaceColors(btn, bg, style.Transparent, true)
				fg := pal.TextSecondary
				if active {
					fg = pal.Text
				}
				btn.Children(func() {
					ui.Text(label).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(fg), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				})
				idx := i
				btn.OnClick(func() {
					c.mu.Lock()
					c.deepTabs[tabKey] = idx
					c.mu.Unlock()
					c.requestRedraw()
				})
			}
		})
		cur := tabs[sel]
		kids := deepNodes(deepArr(cur, "blocks"))
		ui.Column().Key(fmt.Sprintf("%s-tabbody%d", key, sel)).Style(style.Width(style.Fill), style.Gap(theme.Space12)).Children(func() {
			if len(kids) == 0 {
				renderDeepText(pal, fmt.Sprintf("%s-tt%d", key, sel), cur)
			}
			for i, k := range kids {
				c.renderDeepBlock(pal, fmt.Sprintf("%s-t%d-%d", key, sel, i), k, depth+1)
			}
		})
	})
}
