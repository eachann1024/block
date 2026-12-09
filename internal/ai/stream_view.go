package ai

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	mdparser "github.com/egoist/mygo/ui/markdown/parser"
)

type mdPaletteKey struct {
	paper, text, textSecondary, accent, codeBlockBG, inlineCodeBG, hairline ui.Color
}

type cachedMsgEntry struct {
	role       string
	content    string
	toolCallID string
	procLen    int
	srcLen     int
	attLen     int
	planStatus string
	qSubmitted bool
	appDec     model.ApprovalDecision
	appFailed  bool
	appErr     string
	msg        model.ChatMessage
}

type cachedTurnCard struct {
	msgIdx   int
	plan     *model.BatchPlan
	question *model.QuestionCard
	approval *model.ApprovalCard
}

type cachedReply struct {
	replyIdx int
	content  string
}

type cachedTurn struct {
	key                     string
	startIdx                int
	endIdx                  int
	hasUser                 bool
	userText                string
	userAttachments         []model.Attachment
	userAttachmentsSeparate bool
	steps                   []model.ProcessStep
	notes                   []string
	sources                 []model.SourceNote
	hasPendingPlan          bool
	hasInteractive          bool
	outcome                 string
	cards                   []cachedTurnCard
	replies                 []cachedReply
	nextReplyIdx            int
	estLines                int
	estBlocks               int
	estEms                  float32
	estHasProc              bool
	estCardCount            int
	estAttH                 float32
}

// turnCopyRowHeight is the height of the reply copy action row (22px row + 4px gap).
const turnCopyRowHeight float32 = 26

func (t *cachedTurn) estimateHeight(m chatMetrics, contentW float32) float32 {
	estH := float32(0)
	parts := 0
	if t.hasUser {
		estH += 44 + t.estAttH
		parts++
	}
	if t.estHasProc {
		estH += 28
		parts++
	}
	if t.estCardCount > 0 {
		estH += float32(t.estCardCount) * 96
		parts += t.estCardCount
	}
	if len(t.replies) > 0 {
		// The copy row is carved out of turnGap, so it adds no height of its own.
		lines := float32(t.estLines)
		if contentW > 0 {
			// Long paragraphs wrap; each block also leaves about half a line unfilled.
			lines = max(lines, t.estEms*m.font/contentW+float32(t.estBlocks)*0.5)
		}
		estH += lines*m.line + float32(t.estBlocks)*m.innerGap
		parts += len(t.replies)
	}
	if len(t.sources) > 0 {
		estH += 40
		parts++
	}
	if parts > 1 {
		estH += float32(parts-1) * m.innerGap
	}
	return max(estH, 40) + m.turnGap
}

type cachedParsedMarkdown struct {
	blockCount int
	lineCount  int
	ems        float32
}

type scrollBottomSignature struct {
	convID          uint64
	turnCount       int
	partialLen      int
	partialThinkLen int
	partialStepsLen int
	lastReplyCount  int
	lastReplyBytes  int
}

type chatStreamCache struct {
	convID             uint64
	lastWidth          float32
	lastFullscreen     bool
	msgs               []cachedMsgEntry
	turns              []cachedTurn
	turnHeights        map[string]float32
	mdMeta             map[string]cachedParsedMarkdown
	lastScrollSig      scrollBottomSignature
	lastScrollSigValid bool
	lastScrollContentH float32
}

func newChatStreamCache() *chatStreamCache {
	return &chatStreamCache{
		turnHeights: make(map[string]float32),
		mdMeta:      make(map[string]cachedParsedMarkdown),
	}
}

func cloneSingleMessage(m model.ChatMessage) model.ChatMessage {
	cp := m
	if m.Process != nil {
		cp.Process = append([]model.ProcessStep(nil), m.Process...)
	}
	if m.Sources != nil {
		cp.Sources = append([]model.SourceNote(nil), m.Sources...)
	}
	if m.Refs != nil {
		cp.Refs = append([]string(nil), m.Refs...)
	}
	if m.Skills != nil {
		cp.Skills = append([]string(nil), m.Skills...)
	}
	if m.Attachments != nil {
		cp.Attachments = slices.Clone(m.Attachments)
	}
	if m.Plan != nil {
		p := *m.Plan
		p.Ops = append([]model.PlanOp(nil), m.Plan.Ops...)
		if m.Plan.Expected != nil {
			p.Expected = make(map[string]string, len(m.Plan.Expected))
			for k, v := range m.Plan.Expected {
				p.Expected[k] = v
			}
		}
		cp.Plan = &p
	}
	if m.Question != nil {
		q := *m.Question
		q.Questions = append([]model.QuestionItem(nil), m.Question.Questions...)
		cp.Question = &q
	}
	if m.Approval != nil {
		a := *m.Approval
		cp.Approval = &a
	}
	return cp
}

func msgFingerprintMatches(cached cachedMsgEntry, m model.ChatMessage) bool {
	if cached.role != m.Role || cached.content != m.Content || cached.toolCallID != m.ToolCallID ||
		cached.procLen != len(m.Process) || cached.srcLen != len(m.Sources) || cached.attLen != len(m.Attachments) {
		return false
	}
	planSt := ""
	if m.Plan != nil {
		planSt = m.Plan.Status
	}
	if cached.planStatus != planSt {
		return false
	}
	qSub := m.Question != nil && m.Question.Submitted
	if cached.qSubmitted != qSub {
		return false
	}
	var appDec model.ApprovalDecision
	var appFailed bool
	var appErr string
	if m.Approval != nil {
		appDec = m.Approval.Decision
		appFailed = m.Approval.Failed
		appErr = m.Approval.ErrorText
	}
	return cached.appDec == appDec && cached.appFailed == appFailed && cached.appErr == appErr
}

func makeCachedMsgEntry(m model.ChatMessage) cachedMsgEntry {
	planSt := ""
	if m.Plan != nil {
		planSt = m.Plan.Status
	}
	qSub := m.Question != nil && m.Question.Submitted
	var appDec model.ApprovalDecision
	var appFailed bool
	var appErr string
	if m.Approval != nil {
		appDec = m.Approval.Decision
		appFailed = m.Approval.Failed
		appErr = m.Approval.ErrorText
	}
	return cachedMsgEntry{
		role:       m.Role,
		content:    m.Content,
		toolCallID: m.ToolCallID,
		procLen:    len(m.Process),
		srcLen:     len(m.Sources),
		attLen:     len(m.Attachments),
		planStatus: planSt,
		qSubmitted: qSub,
		appDec:     appDec,
		appFailed:  appFailed,
		appErr:     appErr,
		msg:        cloneSingleMessage(m),
	}
}

// textEms approximates the width of src on one line, in ems: wide scripts take
// a full em per rune, the rest about half.
func textEms(src string) float32 {
	var ems float32
	for _, r := range src {
		switch {
		case r == '\n':
		case r >= 0x2E80:
			ems++
		default:
			ems += 0.5
		}
	}
	return ems
}

func (sc *chatStreamCache) parseMarkdownMeta(src string) cachedParsedMarkdown {
	if meta, ok := sc.mdMeta[src]; ok {
		return meta
	}
	if len(sc.mdMeta) >= 256 {
		clear(sc.mdMeta)
	}
	doc := mdparser.Parse(src)
	blocks := 0
	lines := 0
	for range doc.Children(0) {
		blocks++
	}
	n := doc.Len()
	for i := 1; i < n; i++ {
		lines += max(doc.LineCount(i), 1)
	}
	meta := cachedParsedMarkdown{blockCount: blocks, lineCount: max(lines, 1), ems: textEms(src)}
	sc.mdMeta[src] = meta
	return meta
}

func (sc *chatStreamCache) syncLocked(found *model.Conversation) {
	if found == nil {
		sc.convID = 0
		sc.msgs = sc.msgs[:0]
		sc.turns = sc.turns[:0]
		clear(sc.turnHeights)
		return
	}
	if sc.convID != found.ID {
		sc.convID = found.ID
		sc.msgs = sc.msgs[:0]
		sc.turns = sc.turns[:0]
		clear(sc.turnHeights)
	}
	messages := found.Messages
	sharedLen := min(len(sc.msgs), len(messages))
	dirtyFrom := 0
	for dirtyFrom < sharedLen && msgFingerprintMatches(sc.msgs[dirtyFrom], messages[dirtyFrom]) {
		dirtyFrom++
	}
	if dirtyFrom == len(sc.msgs) && dirtyFrom == len(messages) {
		return
	}
	if len(messages) < len(sc.msgs) {
		clear(sc.msgs[len(messages):])
		sc.msgs = sc.msgs[:len(messages)]
	}
	for i := dirtyFrom; i < len(messages); i++ {
		m := messages[i]
		if i < len(sc.msgs) && msgFingerprintMatches(sc.msgs[i], m) {
			continue
		}
		entry := makeCachedMsgEntry(m)
		if i < len(sc.msgs) {
			sc.msgs[i] = entry
		} else {
			sc.msgs = append(sc.msgs, entry)
		}
	}
	// Include the preceding turn at a boundary: a changed or new message
	// may now belong to that turn instead of starting a new one.
	rebuildFrom := sort.Search(len(sc.turns), func(i int) bool {
		return sc.turns[i].endIdx >= dirtyFrom
	})
	start := 0
	replyIdx := 0
	if rebuildFrom > 0 {
		prev := &sc.turns[rebuildFrom-1]
		start = prev.endIdx
		replyIdx = prev.nextReplyIdx
	}
	clear(sc.turns[rebuildFrom:])
	sc.turns = sc.turns[:rebuildFrom]
	for start < len(sc.msgs) {
		end := start + 1
		for end < len(sc.msgs) && sc.msgs[end].msg.Role != "user" {
			end++
		}
		turnKey := fmt.Sprintf("%d-%d", found.ID, start)
		ct := cachedTurn{
			key:      turnKey,
			startIdx: start,
			endIdx:   end,
		}
		if sc.msgs[start].msg.Role == "user" {
			ct.hasUser = true
			ct.userText = sc.msgs[start].msg.Content
			ct.userAttachments = sc.msgs[start].msg.Attachments
			ct.userAttachmentsSeparate = sc.msgs[start].msg.AttachmentsSeparate
		}

		var turnSlice []model.ChatMessage
		for idx := start; idx < end; idx++ {
			m := sc.msgs[idx].msg
			turnSlice = append(turnSlice, m)
			if m.Role == "turn_outcome" {
				ct.outcome = m.Content
			}
			if m.Plan != nil || m.Question != nil || m.Approval != nil {
				ct.cards = append(ct.cards, cachedTurnCard{
					msgIdx:   idx,
					plan:     m.Plan,
					question: m.Question,
					approval: m.Approval,
				})
				if m.Plan != nil && m.Plan.Status == "pending" {
					ct.hasPendingPlan = true
					ct.hasInteractive = true
				}
				if m.Question != nil && !m.Question.Submitted {
					ct.hasInteractive = true
				}
				if m.Approval != nil && (m.Approval.Decision == model.ApprovalPending || m.Approval.Failed) {
					ct.hasInteractive = true
				}
			}
		}

		ct.steps, ct.notes = collectTurnProcess(turnSlice, false, "", nil)
		ct.sources = collectTurnSources(turnSlice)

		if ct.hasUser {
			ct.estAttH = estimateAttachmentsHeight(ct.userAttachments)
		}
		ct.estHasProc = len(ct.steps) > 0
		ct.estCardCount = len(ct.cards)
		if !ct.hasPendingPlan {
			for idx := start; idx < end; idx++ {
				m := sc.msgs[idx].msg
				if m.Role == "assistant" && strings.TrimSpace(m.Content) != "" {
					meta := sc.parseMarkdownMeta(m.Content)
					ct.replies = append(ct.replies, cachedReply{
						replyIdx: replyIdx,
						content:  m.Content,
					})
					ct.estLines += meta.lineCount
					ct.estBlocks += meta.blockCount
					ct.estEms += meta.ems
					replyIdx++
				}
			}
		}
		ct.nextReplyIdx = replyIdx
		sc.turns = append(sc.turns, ct)
		start = end
	}
}

func (c *Controller) renderMessageStream(cUI *ui.Context, pal theme.Palette, fullscreen bool, chrome *streamChromeState) {
	glassShell := theme.GlassShellEnabled()
	glassEdges := glassShell && !theme.GlassUsesOpaqueSurface(cUI.Preferences())
	c.mu.Lock()
	if c.streamCache == nil {
		c.streamCache = newChatStreamCache()
	}
	prevConvID := c.streamCache.convID
	found := c.findConvLocked(c.currentID)
	hasConv := found != nil
	c.streamCache.syncLocked(found)
	turns := c.streamCache.turns
	turnHeights := c.streamCache.turnHeights
	panelW := c.panelWidth
	if !fullscreen && c.renderWidth > 0 {
		panelW = c.renderWidth
	} else if glassShell && fullscreen {
		winW, _ := cUI.Size()
		panelW = max(winW-2*theme.GlassShellPad, 1)
	}
	if c.streamCache.lastWidth != panelW || c.streamCache.lastFullscreen != fullscreen {
		c.streamCache.lastWidth = panelW
		c.streamCache.lastFullscreen = fullscreen
		clear(turnHeights)
	}
	st := c.runStateLocked(c.currentID)
	streaming := st != nil && st.streaming
	now := cUI.Now()
	if c.indicatorWasStreaming && !streaming {
		c.indicatorGlintAt = now
	}
	c.indicatorWasStreaming = streaming
	indicatorGlintProg := float32(0)
	if !streaming && !c.indicatorGlintAt.IsZero() {
		if el := now.Sub(c.indicatorGlintAt).Seconds(); el >= 0 && el < 1.3 {
			indicatorGlintProg = float32(el / 1.3)
		}
	}
	partial := ""
	partialThink := ""
	var partialSteps []model.ProcessStep
	if st != nil {
		partial = st.partialText.String()
		if streaming {
			partialThink = st.partialThink.String()
		}
		if streaming && len(st.partialSteps) > 0 {
			partialSteps = append([]model.ProcessStep(nil), st.partialSteps...)
		}
	}
	convID := c.currentID
	if prevConvID != convID {
		c.messagesScroll = ui.ScrollState{}
		c.lastScrollY = 0
		c.lastScrollMaxY = 0
		c.scrollToBottom = convID != 0
		c.scrollToBottomForce = convID != 0
		c.streamCache.lastScrollSigValid = false
		c.streamCache.lastScrollContentH = 0
	}
	lastScrollSig := c.streamCache.lastScrollSig
	lastScrollSigValid := c.streamCache.lastScrollSigValid
	lastScrollContentH := c.streamCache.lastScrollContentH
	scrollSig := scrollBottomSignature{
		convID:          convID,
		turnCount:       len(turns),
		partialLen:      len(partial),
		partialThinkLen: len(partialThink),
		partialStepsLen: len(partialSteps),
	}
	if len(turns) > 0 {
		lastTurn := &turns[len(turns)-1]
		scrollSig.lastReplyCount = len(lastTurn.replies)
		for _, rep := range lastTurn.replies {
			scrollSig.lastReplyBytes += len(rep.content)
		}
	}
	wasRevealing := chrome != nil && chrome.lastReplyRevealing
	if chrome != nil {
		chrome.lastReplyRevealing = false
	}
	// 贴底跟随：在底部时内容增长（发消息、流式输出、步骤追加）一直跟到底部；
	// 不写 math.MaxFloat32（否则 ScrollIntoView 在 place 夹紧前会把 Y 算成 0 跳到最顶部），
	// 改用底部零高度锚点的 ScrollIntoView(ScrollEnd) 贴底。
	if convID != 0 && prevConvID == convID {
		y, maxY := c.messagesScroll.Y, c.messagesScroll.MaxY
		atBottom := y >= maxY-2
		if c.scrollToBottomForce {
			if atBottom {
				c.scrollToBottomForce = false
			}
		} else if c.scrollToBottom && !atBottom {
			followTail := streaming || wasRevealing || y > c.lastScrollY+0.5
			if !followTail || y < c.lastScrollY-2 {
				c.scrollToBottom = false
			}
		} else if !c.scrollToBottom && atBottom && (y > c.lastScrollY || (c.lastScrollMaxY > 0 && maxY <= 0)) {
			c.scrollToBottom = true
		}
		c.lastScrollY = y
		c.lastScrollMaxY = maxY
	}
	needScrollBottom := c.scrollToBottom && convID != 0
	forceScrollBottom := c.scrollToBottomForce && convID != 0
	emptyCentered := c.emptyCentered
	composerDockH := c.composerDockH
	expandedSnap := make(map[string]bool, len(turns))
	for i := range turns {
		k := turns[i].key
		if c.expandedProcess[k] {
			expandedSnap[k] = true
		}
	}
	c.mu.Unlock()

	scrollWrap := ui.Column(cUI.Key("ai-chat-scroll-wrap")).FillWidth().Grow(1).MinHeight(0)
	if !glassShell {
		drawScrollEdgeMasks(scrollWrap, &c.messagesScroll, pal)
	} else if h := scrollWrap.LayoutBounds().H; glassEdges && c.messagesScroll.Y > theme.Space2 && h > 0 {
		// Fade the text itself so it remains readable only below the floating header.
		fadeStart := min((theme.GlassTitlebarHeight-theme.Space8)/h, 1)
		fadeEnd := min((theme.GlassTitlebarHeight+theme.Space12)/h, 1)
		scrollWrap.MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.Transparent, At: 0}, {Color: ui.Transparent, At: fadeStart},
			{Color: pal.Text, At: fadeEnd}, {Color: pal.Text, At: 1},
		}})
	}
	scrollWrap.Children(func() {
		scroll := bui.Scroll(cUI.Key("ai-chat-scroll"), &c.messagesScroll).FillWidth().Grow(1).MinHeight(0)
		bui.Probe(scroll, "ai-chat-scroll")
		scroll.ObserveInput(func(ev ui.InputEvent) {
			if ev.Kind != ui.InputScroll {
				return
			}
			c.mu.Lock()
			if ev.DY < 0 {
				c.scrollToBottom = false
				c.scrollToBottomForce = false
			} else if ev.DY > 0 && c.messagesScroll.Y >= c.messagesScroll.MaxY-2 {
				c.scrollToBottom = true
			}
			c.mu.Unlock()
		})
		scrollH := scroll.Bounds().H
		if needScrollBottom && scrollH <= 0 {
			c.requestRedraw()
		}
		scrollY := min(c.messagesScroll.Y, c.messagesScroll.MaxY)
		overscan := max(scrollH*1.5, 600)
		visTop := scrollY - overscan
		visBot := scrollY + scrollH + overscan

		scroll.Children(func() {
			skipScrollBottom := false
			contentH := float32(0)
			m := chatMetricsFor(fullscreen)
			if glassEdges {
				m.padTop += theme.GlassTitlebarHeight
				if !emptyCentered {
					dockH := composerDockH
					if dockH <= 0 {
						dockH = 124
					}
					m.padBottom += dockH
				}
			}
			if glassShell {
				m.innerGap = max(m.innerGap, theme.GlassGroupGap)
			}
			outer := ui.Column(cUI).FillWidth().Padding(m.padTop, m.padX, m.padBottom, m.padX).Gap(0).Selectable()
			bui.InputEditMenu(outer)
			if fullscreen {
				outer.MaxWidth(theme.AIChatColumnMax).Margin(0, ui.Auto)
			}
			outer.Children(func() {
				if !hasConv || (len(turns) == 0 && !streaming) {
					c.renderEmptySuggestions(cUI, pal, fullscreen, max(scrollH-m.padTop-m.padBottom, 0))
					return
				}

				const virtualizeThreshold = 8
				contentW := panelW - 2*m.padX
				if fullscreen {
					winW, _ := cUI.Size()
					contentW = min(winW, theme.AIChatColumnMax) - 2*m.padX
				}
				curY := m.padTop
				for ti := range turns {
					t := &turns[ti]
					isLastTurn := ti == len(turns)-1
					turnStreaming := streaming && isLastTurn

					h := turnHeights[t.key]
					canVirtualize := len(turns) > virtualizeThreshold &&
						scrollH > 0 &&
						ti < len(turns)-2 &&
						!turnStreaming &&
						!t.hasInteractive &&
						!expandedSnap[t.key] &&
						(h > 0 || (scrollY > overscan && ti < len(turns)-4))
					if canVirtualize {
						phH := h
						if phH <= 0 {
							phH = t.estimateHeight(m, contentW)
						}
						yBottom := curY + phH
						if yBottom < visTop || curY > visBot {
							ui.Box(cUI.Key("ai-turn-ph-" + t.key)).FillWidth().Height(phH)
							curY = yBottom
							continue
						}
					}

					hasCopyRow := !turnStreaming && !t.hasPendingPlan && len(t.replies) > 0
					turnPadBottom := m.turnGap
					if hasCopyRow {
						turnPadBottom = max(m.turnGap-turnCopyRowHeight, 0)
					}
					turnWrap := ui.Column(cUI.Key("ai-turn-"+t.key)).FillWidth().Gap(m.innerGap).Padding(0, 0, turnPadBottom, 0)
					turnWrap.Children(func() {
						if t.hasUser {
							c.renderUserMessage(cUI, pal, m, convID, t.startIdx, t.userText, t.userAttachments, t.userAttachmentsSeparate)
						}

						if skin := theme.ActiveSkin(); skin != nil && skin.AIIndicator != nil && isLastTurn && (turnStreaming || indicatorGlintProg > 0) {
							renderSkinAIIndicator(cUI, pal, skin.AIIndicator, turnStreaming, indicatorGlintProg)
						}

						steps := t.steps
						notes := t.notes
						if turnStreaming {
							steps, notes = appendStreamingProcess(steps, notes, partial, partialSteps)
						}
						thinkText := ""
						if turnStreaming {
							thinkText = partialThink
						}
						if len(steps) > 0 || (turnStreaming && strings.TrimSpace(thinkText) != "") {
							if c.renderProcessCard(cUI, pal, t.key, t.outcome, steps, notes, turnStreaming, partial, thinkText, chrome) {
								skipScrollBottom = true
							}
						}

						if len(t.cards) > 0 {
							renderCards := func() {
								for _, card := range t.cards {
									if card.plan != nil {
										c.renderPlanCard(cUI, pal, m, convID, card.msgIdx, card.plan)
									}
									if card.question != nil {
										c.renderQuestionCard(cUI, pal, m, convID, card.msgIdx, card.question)
									}
									if card.approval != nil {
										c.renderApprovalCard(cUI, pal, m, convID, card.msgIdx, card.approval)
									}
								}
							}
							if glassShell && len(t.cards) > 1 {
								ui.Column(cUI).FillWidth().Gap(theme.GlassGroupGap).Children(renderCards)
							} else {
								renderCards()
							}
						}

						if !t.hasPendingPlan {
							var turnCopyText string
							if hasCopyRow {
								if len(t.replies) == 1 {
									turnCopyText = t.replies[0].content
								} else {
									parts := make([]string, len(t.replies))
									for i, rep := range t.replies {
										parts[i] = rep.content
									}
									turnCopyText = strings.Join(parts, "\n\n")
								}
							}
							nextReplyIdx := t.nextReplyIdx
							for ri, rep := range t.replies {
								showCopy := hasCopyRow && ri == len(t.replies)-1
								c.renderAssistantReply(cUI, pal, fullscreen, convID, rep.replyIdx, rep.content, showCopy, isLastTurn, turnCopyText, false, chrome)
								nextReplyIdx = rep.replyIdx + 1
							}
							if turnStreaming && strings.TrimSpace(partial) != "" {
								c.renderAssistantReply(cUI, pal, fullscreen, convID, nextReplyIdx, partial, false, isLastTurn, "", true, chrome)
							}
						}

					})
					if b := turnWrap.Bounds(); b.H > 0 {
						turnHeights[t.key] = b.H
						curY += b.H
					} else if h > 0 {
						curY += h
					} else {
						curY += t.estimateHeight(m, contentW)
					}
				}
				contentH = curY
			})
			anchor := ui.Box(cUI.Key("ai-chat-bottom")).Height(0)
			if needScrollBottom && !skipScrollBottom {
				revealing := chrome != nil && chrome.lastReplyRevealing
				sigChanged := !lastScrollSigValid || lastScrollSig != scrollSig
				revealHeightChanged := revealing && (contentH > lastScrollContentH+0.5 || contentH < lastScrollContentH-0.5)
				if forceScrollBottom || sigChanged || revealHeightChanged {
					var scrollAnim *ui.Animation
					if (streaming || revealing) && !forceScrollBottom {
						scrollAnim = streamingScrollAnimation()
					}
					anchor.ScrollIntoView(ui.ScrollIntoViewOptions{
						Block:     ui.ScrollEnd,
						Animation: scrollAnim,
					})
					c.mu.Lock()
					if c.streamCache != nil && c.streamCache.convID == convID {
						c.streamCache.lastScrollSig = scrollSig
						c.streamCache.lastScrollSigValid = true
						c.streamCache.lastScrollContentH = contentH
					}
					c.mu.Unlock()
				}
			}
		})
	})
}

func appendStreamingProcess(baseSteps []model.ProcessStep, baseNotes []string, partial string, partialSteps []model.ProcessStep) ([]model.ProcessStep, []string) {
	steps := make([]model.ProcessStep, len(baseSteps), len(baseSteps)+len(partialSteps)+1)
	copy(steps, baseSteps)
	notes := make([]string, len(baseNotes), len(baseNotes)+len(partialSteps))
	copy(notes, baseNotes)
	seen := make(map[string]bool, len(notes))
	for _, n := range notes {
		seen[n] = true
	}
	for _, st := range partialSteps {
		steps = append(steps, st)
		if ref := strings.TrimSpace(st.FileRef); ref != "" && !seen[ref] {
			seen[ref] = true
			notes = append(notes, ref)
		}
	}
	if live, ok := streamingLiveStep(partial, len(steps) > 0); ok {
		steps = append(steps, live)
	}
	return steps, notes
}

// streamingLiveStep is the trailing step of a running turn: a waiting placeholder
// only before any step exists; once text arrives or real steps exist, nothing
// extra is appended so the answer itself leads without redundant rows.
func streamingLiveStep(partial string, haveSteps bool) (model.ProcessStep, bool) {
	st := model.ProcessStep{ID: "streaming", Kind: model.ToolKindThink}
	if strings.TrimSpace(partial) != "" || haveSteps {
		return st, false
	}
	st.Title = theme.Tr("等待模型响应", "Waiting for model response")
	return st, true
}

func (c *Controller) renderUserMessage(cUI *ui.Context, pal theme.Palette, m chatMetrics, convID uint64, idx int, text string, atts []model.Attachment, separate bool) {
	ais := pal.AISurface()
	cleanText := displayUserMessageText(text, atts, separate)
	hasText := strings.TrimSpace(cleanText) != ""
	ui.Row(cUI.Key(fmt.Sprintf("user-row-%d-%d", convID, idx))).FillWidth().Justify(ui.End).
		Transition(probeSafeTransition(bui.CascadeItemTransition(idx, true))).Children(func() {
		ui.Column(cUI).FillWidth().AlignItems(ui.End).Gap(theme.Space6).Children(func() {
			if len(atts) > 0 {
				c.renderUserMessageAttachments(cUI, pal, convID, idx, atts, !hasText)
			}
			if hasText || len(atts) == 0 {
				bubble := ui.Box(cUI).MaxWidthPercent(theme.AIChatBubbleMaxPct).Padding(theme.Space8, theme.Space12)
				if theme.GlassShellEnabled() {
					bui.GlassUserBubbleSurface(bubble)
					if theme.GlassUsesOpaqueSurface(cUI.Preferences()) {
						bubble.Background(pal.Glass(false).AIUserBubbleBG.Over(pal.Sidebar))
					}
				} else {
					bubble.Radius(theme.RadiusXL).Background(ais.UserBubbleBG)
				}
				bui.Probe(bubble, "ai-user-message")
				bubble.Children(func() {
					lineHeight := float32(20.0 / 14.0)
					if theme.GlassShellEnabled() {
						lineHeight = m.lineHeight()
					}
					ui.Text(cUI, cleanText).FontSize(m.font).LineHeight(lineHeight).TextColor(pal.Text)
				})
			}
		})
	})
}

func (c *Controller) renderAssistantReply(cUI *ui.Context, pal theme.Palette, fullscreen bool, convID uint64, replyIdx int, text string, copyable bool, alwaysShowCopy bool, copyText string, isStreaming bool, chrome *streamChromeState) {
	boxKey := fmt.Sprintf("reply-%d-%d", convID, replyIdx)
	wrap := ui.Column(cUI.Key(boxKey)).FillWidth().Gap(4)
	if !isStreaming {
		wrap.Transition(probeSafeTransition(bui.CascadeItemTransition(replyIdx, false)))
	}
	hoveredWrap := wrap.Hovered()
	focusedWrap := wrap.FocusWithin()
	mdOpts := c.markdownOptions(pal, fullscreen, chrome)

	wrap.Children(func() {
		msgBox := ui.Box(cUI.Key(boxKey + "-md")).FillWidth()
		bui.Probe(msgBox, "ai-assistant-message")
		var mdEl ui.Element
		msgBox.Children(func() {
			if isStreaming {
				mdEl = markdown.Stream(cUI, text, mdOpts)
			} else {
				mdEl = markdown.View(cUI, text, mdOpts)
			}
		})
		if chrome != nil && !streamInstantSettle() && !markdown.Revealed(mdEl) {
			chrome.lastReplyRevealing = true
		}
		if copyable {
			revealed := streamInstantSettle() || markdown.Revealed(mdEl)
			revealTarget := float32(0)
			if revealed {
				revealTarget = 1
			}
			revealAlpha := bui.RevealTo(wrap, "ai-msg-copy-reveal", revealTarget)
			copyID := fmt.Sprintf("ai-msg-copy-%d", replyIdx)
			ui.Row(cUI).FillWidth().Height(22).Justify(ui.Start).AlignItems(ui.Center).Children(func() {
				copyBtn := bui.IconButton(cUI, icons.Copy, bui.IconButtonOptions{
					ID:       copyID,
					Label:    theme.Tr("复制回复", "Copy reply"),
					Tooltip:  theme.Tr("复制", "Copy"),
					Size:     22,
					IconSize: 14,
					Disabled: !revealed,
				})
				op := float32(0)
				if revealed {
					if alwaysShowCopy || hoveredWrap || focusedWrap || copyBtn.Hovered() {
						op = 1
					}
					op *= revealAlpha
				}
				copyBtn.Opacity(op)
				if revealed && copyBtn.Clicked() {
					c.mu.Lock()
					c.cancelPendingClipboardLocked()
					c.mu.Unlock()
					cUI.WriteClipboard(copyText)
				}
			})
		}
	})
}

func (c *Controller) markdownOptions(pal theme.Palette, fullscreen bool, chrome *streamChromeState) *markdown.Options {
	key := mdPaletteKey{
		paper:         pal.Paper,
		text:          pal.Text,
		textSecondary: pal.TextSecondary,
		accent:        pal.Accent,
		codeBlockBG:   pal.CodeBlockBG,
		inlineCodeBG:  pal.InlineCodeBG,
		hairline:      pal.Hairline,
	}
	m := chatMetricsFor(fullscreen)
	codeFont := aiResolvedCodeFont()
	if c.mdOpts.Theme == nil || c.mdThemeKey != key || c.mdOpts.Theme.CodeFont != codeFont ||
		c.mdOpts.Theme.FontSize != m.font || c.mdOpts.Theme.LineHeight != m.lineHeight() {
		c.mdThemeKey = key
		c.mdOpts.ShareSelection = true
		c.mdOpts.Reveal = aiMarkdownReveal()
		c.mdOpts.Theme = aiMarkdownTheme(pal, m, chrome)
	}
	c.mdOpts.CodeBlock = func(cUI *ui.Context, b *markdown.CodeBlockView) {
		c.renderAICodeBlock(cUI, b, chrome)
	}
	if c.mdOpts.OnLink == nil {
		c.mdOpts.OnLink = func(url string) {
			if ui.SafeToOpen(url) {
				cUI := c.services
				cUI.OpenURL(url)
				return
			}
			if c.host != nil && url != "" && !strings.HasPrefix(url, "#") {
				_ = c.host.OpenNote(url, 0)
			}
		}
	}
	return &c.mdOpts
}

func collectTurnProcess(turn []model.ChatMessage, streaming bool, partial string, partialSteps []model.ProcessStep) ([]model.ProcessStep, []string) {
	var steps []model.ProcessStep
	var notes []string
	seenNotes := make(map[string]bool)
	addNote := func(n string) {
		n = strings.TrimSpace(n)
		if n != "" && !seenNotes[n] {
			seenNotes[n] = true
			notes = append(notes, n)
		}
	}

	for _, m := range turn {
		for _, st := range m.Process {
			steps = append(steps, st)
			if st.FileRef != "" {
				addNote(st.FileRef)
			}
		}
		for _, s := range m.Sources {
			addNote(s.Title)
		}
	}
	if streaming {
		for _, st := range partialSteps {
			steps = append(steps, st)
			if st.FileRef != "" {
				addNote(st.FileRef)
			}
		}
		if live, ok := streamingLiveStep(partial, len(steps) > 0); ok {
			steps = append(steps, live)
		}
	}
	return steps, notes
}

// latestStreamLine is the newest non-empty line of a reply being written, as plain text.
func latestStreamLine(s string) string {
	lines := strings.Split(s, "\n")
	// Code is shown as written: print("**hi**") keeps its stars.
	same := make([]int, len(lines))
	code := bui.DiffFenceMask(lines, same)
	// Only a table's own separator is skipped; a later "| --- |" is a data row.
	_, seps := bui.DiffTableRoles(lines, same)
	// Show reference text and skip definitions consumed by the note parser.
	refs, defs := bui.DiffReferences(lines, same)
	// Only a table row's edge bars are its own: "| 是 Shell 的管道符" keeps its "|".
	cols := bui.DiffTableCols(lines, same)
	// Preserve ordered markers that the note reads as literal text.
	nums := bui.DiffListNumbers(lines, same)
	// A setext underline ("===") only makes the line above a heading.
	setext := bui.DiffSetextLevels(lines, same)
	fences, quotes := bui.DiffFenceLines(lines, same)
	// Only a quote's first "[!NOTE]" marks an alert, which shows no text of its own.
	alerts := bui.DiffAlertTitles(lines, same)
	// A formula shows its source without the "$$" lines around it.
	math := bui.DiffMathMask(lines, same)
	// "安装完成\" over more text breaks the line there; at a paragraph's end the "\" is text.
	breaks := bui.DiffHardBreaks(lines, same)
	for i := len(lines) - 1; i >= 0; i-- {
		raw := strings.TrimSpace(lines[i])
		// A fence line is no text of its own: after "```" closes, the code shows.
		if raw == "" || seps[i] || fences[i] || setext[i] < 0 || defs[i] && !code[i] {
			continue
		}
		if math[i] && !code[i] {
			if f := plainMathText(raw); f != "" {
				return plainClip(f)
			}
			continue
		}
		// A quote line with nothing behind its ">" only separates paragraphs.
		if !code[i] && strings.Trim(raw, "> \t") == "" {
			continue
		}
		// A rule ("---") or an alert marker ("> [!NOTE]") is no text.
		if !code[i] && (plainRuleRE.MatchString(raw) || alerts[i] != "") {
			continue
		}
		// "$$x^2$$" alone on its line is a formula too.
		if !code[i] && plainMathLineRE.MatchString(raw) {
			if f := plainMathText(raw); f != "" {
				return plainClip(f)
			}
			continue
		}
		t := raw
		// Code in a quoted fence shows without the quote's markers.
		for q := quotes[i]; q > 0 && strings.HasPrefix(t, ">"); q-- {
			t = strings.TrimPrefix(strings.TrimPrefix(t, ">"), " ")
		}
		if !code[i] {
			if breaks[i] {
				raw = raw[:len(raw)-1]
			}
			if nums[i] == -1 {
				if m := plainParaMarkerRE.FindStringSubmatchIndex(raw); m != nil {
					raw = raw[:m[3]] + `\` + raw[m[3]:]
				}
			}
			// An indented line under paragraph text is text: "    1. 启动服务" keeps "1.".
			if setext[i] == bui.DiffParaText {
				raw = bui.InlineStart(raw)
			}
			t = plainInline(raw, refs[i], cols[i] > 0)
		}
		if t == "" {
			// 只有 ** 等半截标记时保留原文，避免实时行退回“正在生成回答”。
			t = raw
		}
		return plainClip(t)
	}
	return ""
}

// plainURLUnescaper drops the escapes PlainLinks puts on a link's text:
// "<https://x/?q=go&lang=zh>" keeps its "&".
var plainURLUnescaper = strings.NewReplacer(`\\`, `\`, "\\`", "`", `\*`, "*", `\_`, "_", `\~`, "~",
	`\[`, "[", `\]`, "]", `\$`, "$", `\&`, "&", "&#91;", "[", "&#93;", "]")

// plainClip keeps the last 80 characters of a live line.
func plainClip(t string) string {
	if r := []rune(t); len(r) > 80 {
		return "…" + string(r[len(r)-80:])
	}
	return t
}

// plainMathText is a display math line without its "$$" or "\[" "\]" delimiters.
func plainMathText(t string) string {
	for _, d := range [2][2]string{{"$$", "$$"}, {`\[`, `\]`}} {
		t = strings.TrimSuffix(strings.TrimPrefix(t, d[0]), d[1])
	}
	return strings.TrimSpace(t)
}

// plainRuleRE matches a thematic break ("---", "* * *"), behind quote markers too.
var plainRuleRE = regexp.MustCompile(`^(?:>\s*)*(?:(?:-\s*){3,}|(?:\*\s*){3,}|(?:_\s*){3,})$`)

// plainMathLineRE matches a one-line display formula ("$$x^2$$", `\[x^2\]`); with
// a closer inside ("$$a$$ + $$b$$") the line holds inline formulas instead.
var plainMathLineRE = regexp.MustCompile(`^(?:\$\$(?:[^$]|\$[^$])+\$\$|\\\[(?:[^\\]|\\[^\]])+\\\])$`)

// plainBreakRE matches a line break tag ("<br>", "<BR/>").
var plainBreakRE = regexp.MustCompile(`(?i)^<br\b`)

// plainTagRE matches an inline HTML tag the note styles ("<kbd>", "</kbd>", "<br/>");
// any other ("<TOKEN>", "<div>") shows as written, as in the note.
var plainTagRE = regexp.MustCompile(`(?i)</?(?:br|b|strong|i|em|u|ins|s|del|strike|code|kbd|samp|mark|sub|sup|small)(?:\s[^<>]*)?/?>`)

// plainBlockPrefixRE matches leading quote and list markers (not "-5") and a heading
// marker after them; what follows a heading is its text: "## 1. 安装" keeps "1.".
// A task item's box goes too: "- [x] 备份完成" reads 备份完成.
var plainBlockPrefixRE = regexp.MustCompile(`^(?:>\s*|(?:[-*+]|\d{1,9}[.)])\s+(?:\[[ xX]\]\s+)?)*(?:#{1,6}\s+)?`)

// plainInlineMathRE matches an inline formula: "\(…\)", "\[…\]" or "$$…$$".
var plainInlineMathRE = regexp.MustCompile(`\\\(.+?\\\)|\\\[.+?\\\]|\$\$.+?\$\$`)

// plainEntityRE matches an HTML entity reference, which ends with ";".
var plainEntityRE = regexp.MustCompile(`&(?:#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6}|[A-Za-z][A-Za-z0-9]{1,31});`)

// plainClosingHashRE matches an ATX heading's optional closing "#"s ("## 安装 ##").
var plainClosingHashRE = regexp.MustCompile(`(?:^|\s+)#+\s*$`)

// plainParaMarkerRE finds an ordered marker ("2." behind any ">") read as paragraph text.
var plainParaMarkerRE = regexp.MustCompile(`^(?:>\s*)*\d{1,9}()[.)]`)

// plainEmphasisREs match **bold**, __bold__, *italic*, _italic_ and ~~struck~~ text.
// Stars may sit inside a word ("设置API**密钥**后"); underscores may not, so
// snake_case stays, and Python's 2**3 or a lone "**" has no closer and stays too.
// Doubled markers go first, so "**x**" is never read as "*" around "*x*", and bold
// may hold italic ("**再看 *配置***").
var plainEmphasisREs = []*regexp.Regexp{
	regexp.MustCompile(`(^|[^*\\])\*\*(\S(?:.*?\S)??)\*\*($|[^*])`),
	regexp.MustCompile(`(^|[^\p{L}\p{N}_\\])__(\S(?:.*?\S)??)__($|[^\p{L}\p{N}_])`),
	// A single "~" may sit inside: "~~20~25 元~~" and "~~1~2~~" are struck through.
	regexp.MustCompile(`(^|[^~\\])~~([^\s~](?:(?:[^~]|~[^~])*?(?:[^\s~]|~[^\s~]))?)~~($|[^~])`),
	// A single "~" between letters or digits is a range ("20~25"), not strikethrough.
	regexp.MustCompile(`(^|[^~\\\p{L}\p{N}])~(\S(?:[^~]*\S)?)~($|[^~\p{L}\p{N}])`),
	// An escaped marker ("*匹配 \* 号*") is text inside, never the closer.
	regexp.MustCompile(`(^|[^*\\])\*((?:\\.|[^\s*\\])(?:(?:\\.|[^*\\])*(?:\\.|[^\s*\\]))?)\*($|[^*])`),
	regexp.MustCompile(`(^|[^\p{L}\p{N}_\\])_((?:\\.|[^\s_\\])(?:(?:\\.|[^_\\])*(?:\\.|[^\s_\\]))?)_($|[^\p{L}\p{N}_])`),
}

// plainEmphasis drops the markers of re's matches in t; a "*" run that can't open
// or close there stays, as in the note: "file*.csv 和 data*.json" keeps both.
func plainEmphasis(re *regexp.Regexp, t string) string {
	// A code or link placeholder stands for text in backticks.
	near := func(r rune) rune {
		if r == '\uE000' || r == '\uE001' {
			return '`'
		}
		return r
	}
	var b strings.Builder
	last := 0
	for _, m := range re.FindAllStringSubmatchIndex(t, -1) {
		o, c, n := m[3], m[5], m[4]-m[3]
		if t[o] == '*' {
			before, after := '\n', '\n'
			if o > 0 {
				before, _ = utf8.DecodeLastRuneInString(t[:o])
			}
			if c+n < len(t) {
				after, _ = utf8.DecodeRuneInString(t[c+n:])
			}
			first, _ := utf8.DecodeRuneInString(t[o+n:])
			end, _ := utf8.DecodeLastRuneInString(t[:c])
			open, _ := bui.StarFlanks(near(before), near(first))
			_, closes := bui.StarFlanks(near(end), near(after))
			if !open || !closes {
				continue
			}
		}
		b.WriteString(t[last:m[0]])
		b.WriteString(t[m[2]:m[3]])
		b.WriteString(t[m[4]:m[5]])
		b.WriteString(t[m[6]:m[7]])
		last = m[1]
	}
	b.WriteString(t[last:])
	return b.String()
}

// plainEscapeRE matches a backslash escape of ASCII punctuation ("\*" shows "*").
var plainEscapeRE = regexp.MustCompile("\\\\([!-/:-@\\[-`{-~])")

// plainInline strips the Markdown markers that read as noise in a one-line label.
// refs are the reference labels defined around s (nil: none); a table row loses
// its edge bars.
func plainInline(s string, refs map[string]bool, table bool) string {
	s = strings.TrimSpace(s)
	// Each cell reads on its own, as in the note: "| */src | dist/* |" keeps both
	// stars. A cell's leading "-" or "1." is text, not a list marker.
	if table {
		if cells := bui.ParseDiffTableCells(s); cells != nil {
			for k, c := range cells {
				cells[k] = plainInline(bui.InlineStart(c), refs, false)
			}
			return strings.Join(cells, " | ")
		}
	}
	if strings.Contains(s, "#") {
		if h := plainBlockPrefixRE.FindString(s); strings.Contains(h, "#") {
			s = h + plainClosingHashRE.ReplaceAllString(s[len(h):], "")
		}
	}
	// Links show their text: "[文档](/guide)" reads 文档.
	t := bui.PlainLinks(refs, plainBlockPrefixRE.ReplaceAllString(s, ""))
	// Code spans stand in as placeholders while emphasis markers are stripped, so
	// `**/node_modules/**` keeps its stars and **run `x`** still loses its own.
	var codes []string
	var b strings.Builder
	last := 0
	for _, sp := range bui.CodeSpans(t) {
		b.WriteString(t[last:sp[0]])
		b.WriteString("\uE000" + strconv.Itoa(len(codes)) + "\uE001")
		codes = append(codes, strings.Trim(t[sp[0]:sp[1]], "`"))
		last = sp[1]
	}
	b.WriteString(t[last:])
	t = b.String()
	// A bare link keeps its "_" and "*": "https://example.com/_draft_/index" stays.
	if spans := bui.BareURLs(t); len(spans) > 0 {
		var u strings.Builder
		last := 0
		for _, sp := range spans {
			u.WriteString(t[last:sp[0]])
			u.WriteString("\uE000" + strconv.Itoa(len(codes)) + "\uE001")
			// A "<https://…>" link made text has its markers escaped already.
			codes = append(codes, plainURLUnescaper.Replace(t[sp[0]:sp[1]]))
			last = sp[1]
		}
		u.WriteString(t[last:])
		t = u.String()
	}
	// A formula ("\(a*b*c\)") shows its source, stars and all, like code.
	t = plainInlineMathRE.ReplaceAllStringFunc(t, func(m string) string {
		k := "\uE000" + strconv.Itoa(len(codes)) + "\uE001"
		codes = append(codes, strings.TrimSpace(m[2:len(m)-2]))
		return k
	})
	// Adjacent matches share the space between them, so repeat until settled.
	for prev := ""; prev != t; {
		prev = t
		for _, re := range plainEmphasisREs {
			t = plainEmphasis(re, t)
		}
	}
	// Inline HTML shows its text ("请按 <kbd>Ctrl</kbd>" reads 请按 Ctrl); it goes
	// before entities decode, so "&lt;b&gt;" stays as text.
	t = plainTagRE.ReplaceAllStringFunc(t, func(m string) string {
		// "安装完成<br>验证服务" keeps a break between its parts.
		if plainBreakRE.MatchString(m) {
			return " "
		}
		return ""
	})
	// Stray backticks go; an escaped one ("\`") is a literal backtick.
	t = strings.NewReplacer("\\`", "`", "`", "").Replace(t)
	// Escaped markers ("\**提示**") were never bold; they show without the backslash.
	// An escaped bar ("\| grep error") is text, so it waits out the trim below.
	t = plainEscapeRE.ReplaceAllStringFunc(t, func(m string) string {
		switch m {
		case `\|`:
			return ""
		case `\&`:
			return ""
		}
		return m[1:]
	})
	// Table bars are trimmed before entities and code return, so `| grep error` and
	// "&#124; grep error" keep their pipe.
	if table {
		t = strings.Trim(t, "| ")
	}
	t = strings.ReplaceAll(t, "", "|")
	// Entities show their character ("A &amp; B" reads A & B); "\&amp;" was text.
	// Only a ";"-ended one counts: "?lang=zh&currency=CNY" keeps its "&currency".
	t = plainEntityRE.ReplaceAllStringFunc(t, html.UnescapeString)
	t = strings.ReplaceAll(t, "", "&")
	// Last first: a link's text may hold an earlier placeholder ("<https://x>(`/api`)").
	for k := len(codes) - 1; k >= 0; k-- {
		code := codes[k]
		// In a table row "\|" is a bar even in code: `foo\|bar` reads foo|bar.
		if table {
			code = strings.ReplaceAll(code, `\|`, "|")
		}
		t = strings.Replace(t, "\uE000"+strconv.Itoa(k)+"\uE001", code, 1)
	}
	return strings.TrimSpace(t)
}

func collectTurnSources(turn []model.ChatMessage) []model.SourceNote {
	var out []model.SourceNote
	seen := make(map[string]bool)
	for _, m := range turn {
		for _, s := range m.Sources {
			key := s.Path + "|" + s.Title
			if !seen[key] {
				seen[key] = true
				out = append(out, s)
			}
		}
	}
	return out
}

func (c *Controller) renderProcessCard(cUI *ui.Context, pal theme.Palette, turnKey string, outcome string, steps []model.ProcessStep, notes []string, streaming bool, partial string, partialThink string, chrome *streamChromeState) bool {
	c.mu.RLock()
	// 执行中只显示最新一步和已完成步骤的图标轨迹，完整列表按用户点开状态展示。
	expanded := c.expandedProcess[turnKey]
	c.mu.RUnlock()
	localScroll := false

	processLive := streaming && strings.TrimSpace(partial) == ""
	activelyThinking := processLive && (strings.TrimSpace(partialThink) != "" ||
		(len(steps) > 0 && steps[len(steps)-1].Kind == model.ToolKindThink && steps[len(steps)-1].ID != "streaming" && !steps[len(steps)-1].Done))
	thinkSecs := updateThinkTiming(chrome, turnKey, cUI.Now(), activelyThinking)
	headline, toolBadge, toolTags := formatProcessHeadline(steps, outcome, thinkSecs)

	ais := pal.AISurface()
	glassShell := theme.GlassShellEnabled()
	card := ui.Column(cUI.Key("ai-process-card-" + turnKey)).FillWidth().Gap(theme.Space6).
		Transition(probeSafeTransition(bui.CascadeItemTransition(0, false)))
	if glassShell {
		bui.GroupCardSurface(card).Padding(theme.Space4)
	}
	bui.Probe(card, "ai-process-card")
	bui.RevealOnExpand(card, expanded)

	card.Children(func() {
		if processLive {
			if activelyThinking {
				renderThinkingLive(cUI, pal, turnKey, partialThink)
			} else if c.renderProcessLive(cUI, pal, turnKey, steps, expanded) {
				localScroll = true
			}
		} else {
			toggleBtn := ui.ButtonBase(cUI.Key("ai-process-toggle-" + turnKey)).FillWidth().MinHeight(28).
				PaddingX(0).Gap(theme.Space6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(headline)
			if glassShell {
				toggleBtn.PaddingX(theme.Space8).Radius(theme.RadiusListG)
				tipRows := []bui.TooltipRow{
					{
						Trigger:   headline,
						Badge:     toolBadge,
						BadgeMono: true,
					},
				}
				if len(toolTags) > 0 {
					chips := make([]string, 0, len(toolTags))
					for _, tg := range toolTags {
						lbl := tg.Title
						if lbl == "" {
							lbl = tg.Detail
						}
						if lbl != "" {
							chips = append(chips, lbl)
						}
					}
					if len(chips) > 0 {
						tipRows = append(tipRows, bui.TooltipRow{Chips: chips})
					}
				}
				bui.RichTooltip(cUI, toggleBtn, bui.TooltipSpec{
					Placement: bui.TooltipAbove,
					Rows:      tipRows,
				})
				if toggleBtn.Hovered() || toggleBtn.Pressed() {
					toggleBtn.Background(pal.Hover)
				}
			}
			bui.Probe(toggleBtn, "ai-process-toggle")
			toggleBtn.Children(func() {
				chev := icons.ChevronRight
				if expanded {
					chev = icons.ChevronDown
				}
				chevActive := toggleBtn.Hovered() || toggleBtn.Pressed()
				label := ui.Text(cUI.Key("ai-process-headline-"+turnKey), headline).
					FontSize(theme.FontBody).TextColor(pal.TextSecondary).
					Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
				if glassShell {
					label.FixedLineHeight(theme.LineBody)
				}
				if toolBadge != "" {
					bui.CountTag(cUI, toolBadge, false)
				}
				if glassShell {
					ui.Box(cUI).Grow(1)
				}
				icons.DrawAnimated(cUI, chev, theme.IconMicro, pal.HoverIconColors(chevActive), chevActive).Shrink(0)
			})
			if toggleBtn.Clicked() {
				c.mu.Lock()
				next := !c.expandedProcess[turnKey]
				c.expandedProcess[turnKey] = next
				if next {
					c.scrollToBottom = false
					c.scrollToBottomForce = false
				}
				c.mu.Unlock()
				if next {
					localScroll = true
				}
			}
			if !expanded && len(toolTags) > 0 {
				tagsRow := ui.Row(cUI.Key("ai-process-tool-tags-" + turnKey)).FillWidth().MinWidth(0).Wrap().Gap(theme.Space6)
				if glassShell {
					tagsRow.PaddingX(theme.Space8)
				}
				tagsRow.Children(func() {
					for _, tg := range toolTags {
						tag := tg
						opts := bui.TagOptions{
							Tone:     bui.TagOutline,
							Compact:  true,
							Truncate: true,
						}
						if tag.Title != "" && tag.Detail != "" {
							opts.Label = tag.Detail
							opts.Leading = func(_ ui.Color) {
								ui.Text(cUI, tag.Title).
									FontSize(theme.FontMeta).
									FixedLineHeight(theme.LineMeta).
									FontWeight(theme.WeightControl).
									TextColor(pal.Text).
									SingleLine().
									Shrink(0)
							}
						} else if tag.Title != "" {
							opts.Label = tag.Title
						} else {
							opts.Label = tag.Detail
						}
						bui.SemanticTag(cUI, opts).MaxWidthPercent(100)
					}
				})
			}
		}

		if expanded {
			// 不再内嵌滚动：步骤随内容自然撑开，由外层聊天区滚动。
			stepsWrap := ui.Column(cUI.Key("ai-process-steps-" + turnKey)).FillWidth()
			bui.Probe(stepsWrap, "ai-process-steps")
			stepsWrap.Children(func() {
				ui.Column(cUI).FillWidth().Gap(4).Children(func() {
					listLen := len(steps)
					if processLive {
						// 实时步骤已在顶部单独显示，列表只放已完成的步骤。
						listLen--
					}
					toolIdx := 0
					for i := 0; i < listLen; i++ {
						st := steps[i]
						if st.Kind == model.ToolKindThink {
							thinkBox := ui.Column(cUI.Key(fmt.Sprintf("ai-process-think-%s-%d", turnKey, i))).FillWidth().
								Padding(theme.Space2, theme.Space8, theme.Space2, theme.Space12).Gap(theme.Space2).
								BorderWidth(0, 0, 0, 2).BorderColor(pal.Hairline)
							thinkBox.Children(func() {
								if strings.TrimSpace(st.Title) != "" {
									ui.Text(cUI, st.Title).FontSize(theme.FontMeta).FontWeight(theme.WeightControl).TextColor(pal.TextSecondary)
								}
								detail := strings.TrimSpace(st.Detail)
								if p := plainInline(st.Detail, nil, false); p != "" {
									detail = p
								}
								if detail != "" {
									ui.Text(cUI, detail).FontSize(theme.FontMeta).LineHeight(1.45).TextColor(pal.TextSecondary.Alpha(0.8))
								}
							})
							continue
						}

						curToolIdx := toolIdx
						toolIdx++
						// 按步骤 ID 记展开状态：流式中新步骤插在实时行之前，按下标会串位。
						stepKey := fmt.Sprintf("%s#%d", turnKey, i)
						if st.ID != "" {
							stepKey = turnKey + "#id:" + st.ID
						}
						c.mu.RLock()
						detailOpen := c.expandedStepDetails[stepKey]
						c.mu.RUnlock()

						chipID := fmt.Sprintf("ai-process-tool-chip-%d", curToolIdx)
						row := ui.ButtonBase(cUI.Key(chipID + "-" + turnKey)).FillWidth().MinHeight(28).PaddingX(6).Gap(8).
							AlignItems(ui.Center).Radius(theme.RadiusSM).Cursor(ui.CursorPointer).Label(st.Title).
							Transition(probeSafeTransition(bui.CascadeItemTransition(i, false)))
						hovered := row.Hovered()
						pressed := row.Pressed()
						bg := ui.Transparent
						if pressed {
							bg = pal.Selected
						} else if hovered {
							bg = pal.Hover
						}
						if glassShell && detailOpen {
							bui.GlassListSelectedSurface(row)
						} else {
							bui.AnimateSurfaceColors(row, bg, ui.Transparent, true)
							if glassShell {
								row.Radius(theme.RadiusListG)
							}
						}
						bui.TactileCard(row, hovered, pressed, detailOpen, false)
						bui.Probe(row, chipID)

						row.Children(func() {
							iconGlyph := processStepIcon(st.Kind)
							if st.ID == "streaming" && !st.Done {
								bui.SparkleLoader(cUI, 14, pal.TextSecondary, pal.Accent)
							} else {
								icons.DrawAnimated(cUI, iconGlyph, 14, pal.DuoIconColors(pal.TextSecondary), hovered || pressed || detailOpen)
							}
							// The streaming row's detail is already plain (latestStreamLine);
							// stripping it again would eat stars that sat in code.
							detail := strings.TrimSpace(st.Detail)
							if p := plainInline(st.Detail, nil, false); st.ID != "streaming" && p != "" {
								detail = p
							}
							if live := st.ID == "streaming" && !st.Done; live && detail != "" {
								// 实时行空间有限：只显示正在生成的内容，不再重复“正在生成回答”。
								ui.Text(cUI, detail).FontSize(theme.FontBody).TextColor(pal.Text).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
							} else {
								stepTitle := ui.Text(cUI, st.Title).FontSize(theme.FontBody).FontWeight(theme.WeightControl).TextColor(pal.Text).SingleLine().Shrink(0)
								if glassShell {
									stepTitle.Shrink(1).MinWidth(0).Ellipsis("…")
								}
								if detail == "" {
									// 无详情时由标题占满剩余宽度，避免整行被居中。
									stepTitle.Grow(1).MinWidth(0)
								} else {
									ui.Text(cUI, detail).FontSize(theme.FontBody).TextColor(pal.TextSecondary).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
								}
							}
						})
						if row.Clicked() {
							c.mu.Lock()
							next := !c.expandedStepDetails[stepKey]
							c.expandedStepDetails[stepKey] = next
							if next {
								c.scrollToBottom = false
								c.scrollToBottomForce = false
							}
							c.mu.Unlock()
							if next {
								localScroll = true
							}
						}

						type stepDetailRevealKey struct{}
						type stepDetailRevealState struct {
							initialized bool
							open        bool
						}
						detRev := ui.Local(row, stepDetailRevealKey{}, func() stepDetailRevealState {
							return stepDetailRevealState{}
						})
						justOpenedDetail := false
						if !detRev.initialized {
							detRev.initialized = true
							detRev.open = detailOpen
						} else if detailOpen != detRev.open {
							detRev.open = detailOpen
							justOpenedDetail = detailOpen
						}

						if detailOpen {
							detID := fmt.Sprintf("ai-process-tool-detail-%d", curToolIdx)
							detBox := ui.Column(cUI.Key(detID+"-"+turnKey)).FillWidth().Padding(4, 12).
								BorderWidth(0, 0, 0, 2).BorderColor(pal.Hairline)
							bui.Probe(detBox, detID)
							if justOpenedDetail {
								localScroll = true
								detBox.ScrollIntoView(ui.ScrollIntoViewOptions{
									Block:     ui.ScrollNearest,
									Animation: bui.JumpScrollAnimation(true),
								})
							}
							detBox.Children(func() {
								txt := st.Detail
								if txt == "" {
									txt = st.Title
								}
								if st.Done {
									txt = "✓ " + txt
								}
								ui.Text(cUI, txt).FontSize(theme.FontBody).TextColor(pal.TextSecondary)
							})
						}
					}
				})
			})
		}

		if len(notes) > 0 && (expanded || processLive) {
			ui.Row(cUI).FillWidth().Padding(2, 4, 0, 4).Gap(6).Wrap().Children(func() {
				for i, n := range notes {
					if i >= 6 {
						break
					}
					chip := ui.Box(cUI.Key("ai-process-note-"+turnKey+"-"+n)).Padding(3, theme.Space8).Transition(probeSafeTransition(bui.LiveTrailItemTransition()))
					if glassShell {
						bui.GlassControlSurface(chip, false, false, false).MaxWidthPercent(100).MinWidth(0)
					} else {
						chip.Radius(theme.RadiusSM).Background(ais.CapsuleBG).Border(1, ais.CapsuleBorder)
					}
					chip.Children(func() {
						label := ui.Text(cUI, n+".md").FontSize(theme.FontBody).TextColor(pal.Text).SingleLine()
						if glassShell {
							label.Shrink(1).MinWidth(0).Ellipsis("…").TruncateMiddle()
						}
					})
				}
			})
		}
	})
	return localScroll
}

// renderProcessLive draws a running turn as scheme D: the newest step on one line,
// its title swept by a shimmer and swapped with a short slide as steps arrive,
// over a trail of icons for the steps already finished.
func (c *Controller) renderProcessLive(cUI *ui.Context, pal theme.Palette, turnKey string, steps []model.ProcessStep, expanded bool) bool {
	glassShell := theme.GlassShellEnabled()
	if len(steps) == 0 {
		return false
	}
	liveIdx := len(steps) - 1
	live := steps[liveIdx]
	liveID := live.ID
	if liveID == "" {
		liveID = fmt.Sprintf("#%d", liveIdx)
	}

	slot := ui.Box(cUI.Key("ai-process-live-" + turnKey)).FillWidth().Height(28).ClipY()
	bui.Probe(slot, "ai-process-live")
	slot.Children(func() {
		// 按步骤身份换 key：新步骤进来时旧行上滑淡出、新行自下滑入；同一步内容增长不重播动画。
		row := ui.Row(cUI.Key(fmt.Sprintf("ai-process-live-row-%s-%d-%s", turnKey, liveIdx, liveID))).FillWidth().Height(28).
			PaddingX(0).Gap(theme.Space8).AlignItems(ui.Center).
			Transition(probeSafeTransition(bui.LiveStepSwapTransition()))
		if glassShell {
			row.PaddingX(theme.Space8)
		}
		row.Children(func() {
			if live.ID == "streaming" {
				bui.SparkleLoader(cUI, 14, pal.TextSecondary, pal.Accent)
			} else {
				icons.DrawAnimated(cUI, processStepIcon(live.Kind), 14, pal.DuoIconColors(pal.TextSecondary), true)
			}
			title := bui.ShimmerText(cUI, live.Title, theme.FontBody, theme.WeightControl, pal.Text, pal.TextSecondary.Mix(pal.Paper, 0.55))
			if glassShell {
				title.Shrink(1).MinWidth(0).Clip()
			}
			detail := strings.TrimSpace(live.Detail)
			if p := plainInline(live.Detail, nil, false); live.ID != "streaming" && p != "" {
				detail = p
			}
			if detail != "" {
				ui.Text(cUI, detail).FontSize(theme.FontBody).TextColor(pal.TextSecondary).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
			}
		})
	})

	if liveIdx == 0 {
		return false
	}
	// 轨迹左侧与实时行标题对齐（行内边距 + 图标 + 间距，减去自身内边距）。
	trail := ui.ButtonBase(cUI.Key("ai-process-trail-"+turnKey)).AlignSelf(ui.Start).Margin(0, 0, 0, 22).
		PaddingX(6).MinHeight(22).Gap(6).AlignItems(ui.Center).
		Wrap().Radius(theme.RadiusSM).Cursor(ui.CursorPointer).
		Label(fmt.Sprintf(theme.Tr("%d 个已完成步骤", "%d finished steps"), liveIdx))
	if glassShell {
		bui.GlassControlSurface(trail, trail.Hovered(), trail.Pressed(), expanded).
			MaxWidthPercent(100).Margin(0, theme.Space8, 0, theme.Space24+theme.Space6)
	}
	bui.Probe(trail, "ai-process-trail")
	hovered := trail.Hovered() || trail.Pressed() || expanded
	trail.Children(func() {
		for i := 0; i < liveIdx; i++ {
			st := steps[i]
			key := st.ID
			if key == "" {
				key = fmt.Sprintf("#%d", i)
			}
			ic := ui.Box(cUI.Key("ai-process-trail-"+turnKey+"-"+key)).Size(14, 14).Shrink(0).
				Transition(probeSafeTransition(bui.LiveTrailItemTransition()))
			if !hovered {
				ic.Opacity(0.6)
			}
			ic.Children(func() {
				icons.Draw(cUI, processStepIcon(st.Kind), 14, pal.DuoIconColors(pal.TextSecondary))
			})
			bui.Tooltip(cUI, ic, st.Title)
		}
	})
	if trail.Clicked() {
		c.mu.Lock()
		next := !c.expandedProcess[turnKey]
		c.expandedProcess[turnKey] = next
		if next {
			c.scrollToBottom = false
			c.scrollToBottomForce = false
		}
		c.mu.Unlock()
		return next
	}
	return false
}

func processStepIcon(kind model.ToolKind) icons.Icon {
	switch kind {
	case model.ToolKindThink:
		return icons.ToolThink
	case model.ToolKindWrite:
		return icons.ToolWrite
	case model.ToolKindRun:
		return icons.ToolRun
	}
	return icons.ToolRead
}
