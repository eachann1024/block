package ai

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"block/assets"
	"block/internal/model"
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

// Keep the native editor in display coordinates. Saved drafts, history and
// model requests always use full attachment tokens, including the extension.
type imageLabels map[string]string

// Block Inline contains just the two strokes and dot of assets/icons/image.
// A fallback glyph follows the native text layout through wrapping and IME.
const imageGlyph = "\U000f0312"
const imagePrefix = imageGlyph + "\u00a0"

var inlineImageFont = sync.OnceValue(func() bool {
	data, err := assets.ReadFont("fonts/BlockInline.ttf")
	return err == nil && ui.RegisterFont(data, "Block Inline") == nil
})

func compactImageName(name string) string {
	// Bound the label even for wide CJK filenames in a narrow sidebar.
	n := 0
	for _, r := range name {
		n++
		if r > 127 {
			n++
		}
	}
	if n <= 26 {
		return name
	}
	runes := []rune(name)
	head, tail := 13, 10
	if len(runes) < n {
		head, tail = 6, 6
	}
	return string(runes[:head]) + "…" + string(runes[len(runes)-tail:])
}

func (c *Controller) imageLabelsLocked() imageLabels {
	for _, a := range c.draftAttachments {
		if !a.IsImage() || !inlineImageFont() {
			continue
		}
		tok := attachmentInlineToken(a)
		if c.imageLabels[tok] != "" {
			continue
		}
		if c.imageLabels == nil {
			c.imageLabels = make(imageLabels)
		}
		name := compactImageName(sanitizeAttachmentInlineLabel(a.Name, true))
		// A word joiner terminates a label so a.png cannot match a.png.png.
		label := imagePrefix + name + "\u2060"
		for n := 2; ; n++ {
			used := false
			for _, existing := range c.imageLabels {
				if existing == label {
					used = true
					break
				}
			}
			if !used {
				break
			}
			label = fmt.Sprintf("%s%d %s\u2060", imagePrefix, n, name)
		}
		c.imageLabels[tok] = label
	}
	return c.imageLabels
}

func (l imageLabels) display(s string) string {
	for tok, label := range l {
		s = strings.ReplaceAll(s, tok, label)
	}
	return s
}

func (l imageLabels) source(s string) string {
	for tok, label := range l {
		s = strings.ReplaceAll(s, label, tok)
	}
	return s
}

func (l imageLabels) token(a model.Attachment) string {
	tok := attachmentInlineToken(a)
	if label := l[tok]; label != "" {
		return label
	}
	return tok
}

func (l imageLabels) sourceOffset(text string, pos int) int {
	if len(l) == 0 {
		return pos
	}
	return utf8.RuneCountInString(l.source(text[:runeOffsetToByteOffset(text, pos)]))
}

// Snap the native selection to image boundaries. Leave IME composition and
// ordinary text entirely in the native control.
func (c *Controller) styleComposerAttachments(input ui.Element, text string, atts []model.Attachment, labels imageLabels, pal theme.Palette, composing bool) {
	spans := attachmentRanges(text, atts, labels)
	if len(spans) == 0 {
		return
	}
	ranges := make([]ui.TextRange, 0, len(spans))
	a, b := input.TextAnchorCaret()
	anchor, caret := a, b
	clicked := input.Clicked()
	dragging := input.Pressed() && !clicked
	adjusting := !composing && !dragging
	preview := -1
	for _, sp := range spans {
		color := pal.Accent
		if sp.att.IsImage() {
			color = pal.Text
			lo, hi := sp.runeStart, sp.runeEnd
			if adjusting && a == b && b > lo && b < hi {
				if clicked {
					preview = slices.Index(atts, sp.att)
				}
				caret = hi
				if b == hi-1 || (b > lo+1 && b-lo < hi-b) {
					caret = lo
				}
				anchor = caret
			} else if adjusting && a != b {
				if a > lo && a < hi {
					anchor = lo
					if a > b {
						anchor = hi
					}
				}
				if b > lo && b < hi {
					caret = hi
					if b < a {
						caret = lo
					}
				}
			}
		}
		ranges = append(ranges, ui.TextRange{Start: sp.runeStart, End: sp.runeEnd, Color: color, Weight: theme.WeightControl})
	}
	input.TextRanges(ranges...)
	if anchor != a || caret != b {
		input.SetTextSelection(anchor, caret)
	}
	if preview >= 0 {
		c.openDraftLightbox(preview)
	}
}

// A native ReplaceText records a single undo step, including the separator.
// TextKey runs between builds, so apply the operation to the next live element.
type imageEdit struct {
	text       string
	start, end int
}

func (edit *imageEdit) deleteKey(k ui.TextKey, text string, caret int, atts []model.Attachment, labels imageLabels) bool {
	if k.Mods != 0 || (k.Key != ui.KeyBackspace && k.Key != ui.KeyDelete) || len(labels) == 0 {
		return false
	}
	for _, sp := range attachmentRanges(text, atts, labels) {
		if !sp.att.IsImage() {
			continue
		}
		start, end := sp.runeStart, sp.runeEnd
		space := sp.byteEnd < len(text) && text[sp.byteEnd] == ' '
		backspace := k.Key == ui.KeyBackspace && (caret == end || (space && caret == end+1))
		if backspace || (k.Key == ui.KeyDelete && caret == start) {
			if space {
				end++
			}
			*edit = imageEdit{text, start, end}
			return true
		}
	}
	return false
}
