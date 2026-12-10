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

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	mdparser "github.com/egoist/mygo/ui/markdown/parser"
)

type mdPaletteKey struct {
	paper, text, textSecondary, accent, codeBlockBG, inlineCodeBG, hairline style.Color
}

type replySigKey struct {
	convID   uint64
	replyIdx int
}

type replySignalEntry struct {
	textSig *ui.Signal[string]
	doneSig *ui.Signal[bool]
}

func (c *Controller) streamRevSignal() *ui.Signal[uint64] {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.streamRevSig == nil {
		c.streamRevSig = ui.NewSignal[uint64](0)
	}
	return c.streamRevSig
}

func (c *Controller) streamThinkSignal() *ui.Signal[string] {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.streamThinkSig == nil {
		c.streamThinkSig = ui.NewSignal("")
	}
	return c.streamThinkSig
}

func (c *Controller) ensureReplySignals(cUI *ui.Context, convID uint64, replyIdx int, text string, done bool) *replySignalEntry {
	key := replySigKey{convID: convID, replyIdx: replyIdx}
	c.mu.Lock()
	if c.replySignals == nil {
		c.replySignals = make(map[replySigKey]*replySignalEntry)
	}
	entry := c.replySignals[key]
	if entry == nil {
		if len(c.replySignals) >= 256 {
			for k := range c.replySignals {
				if k.convID != convID {
					if st := c.runs[k.convID]; st == nil || !st.streaming {
						delete(c.replySignals, k)
					}
				}
			}
		}
		entry = &replySignalEntry{
			textSig: ui.NewSignal(text),
			doneSig: ui.NewSignal(done),
		}
		c.replySignals[key] = entry
		c.mu.Unlock()
		return entry
	}
	c.mu.Unlock()
	if entry.textSig.Peek() != text {
		bui.PostSignalSet(cUI, entry.textSig, text)
	}
	if entry.doneSig.Peek() != done {
		bui.PostSignalSet(cUI, entry.doneSig, done)
	}
	return entry
}

type cachedMsgEntry struct {
	role          string
	content       string
	toolCallID    string
	procLen       int
	srcLen        int
	attLen        int
	planStatus    string
	qSubmitted    bool
	appDec        model.ApprovalDecision
	appFailed     bool
	appErr        string
	hasPluginCard bool
	pluginCard    model.PluginInstallCard
	msg           model.ChatMessage
}

type cachedTurnCard struct {
	msgIdx     int
	plan       *model.BatchPlan
	question   *model.QuestionCard
	approval   *model.ApprovalCard
	pluginCard *model.PluginInstallCard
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
	if m.PluginCard != nil {
		pc := *m.PluginCard
		cp.PluginCard = &pc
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
	if cached.appDec != appDec || cached.appFailed != appFailed || cached.appErr != appErr {
		return false
	}
	hasPluginCard := m.PluginCard != nil
	var pluginCard model.PluginInstallCard
	if m.PluginCard != nil {
		pluginCard = *m.PluginCard
	}
	return cached.hasPluginCard == hasPluginCard && cached.pluginCard == pluginCard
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
	hasPluginCard := m.PluginCard != nil
	var pluginCard model.PluginInstallCard
	if m.PluginCard != nil {
		pluginCard = *m.PluginCard
	}
	return cachedMsgEntry{
		role:          m.Role,
		content:       m.Content,
		toolCallID:    m.ToolCallID,
		procLen:       len(m.Process),
		srcLen:        len(m.Sources),
		attLen:        len(m.Attachments),
		planStatus:    planSt,
		qSubmitted:    qSub,
		appDec:        appDec,
		appFailed:     appFailed,
		appErr:        appErr,
		hasPluginCard: hasPluginCard,
		pluginCard:    pluginCard,
		msg:           cloneSingleMessage(m),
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
			if m.Plan != nil || m.Question != nil || m.Approval != nil || m.PluginCard != nil {
				card := cachedTurnCard{
					msgIdx:     idx,
					plan:       m.Plan,
					question:   m.Question,
					approval:   m.Approval,
					pluginCard: m.PluginCard,
				}
				replacedPlugin := false
				if m.PluginCard != nil && m.Plan == nil && m.Question == nil && m.Approval == nil {
					for ci := range ct.cards {
						if ct.cards[ci].pluginCard != nil && ct.cards[ci].pluginCard.PluginID == m.PluginCard.PluginID &&
							ct.cards[ci].plan == nil && ct.cards[ci].question == nil && ct.cards[ci].approval == nil {
							ct.cards[ci] = card
							replacedPlugin = true
							break
						}
					}
				}
				if !replacedPlugin {
					ct.cards = append(ct.cards, card)
				}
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

func (c *Controller) renderMessageStream(pal theme.Palette, fullscreen bool, chrome *streamChromeState) {
	cUI := ui.Current()
	glassShell := theme.GlassShellEnabled()
	glassEdges := glassShell && !theme.GlassUsesOpaqueSurface(cUI.Preferences())
	c.mu.Lock()
	if c.streamCache == nil {
		c.streamCache = newChatStreamCache()
	}
	prevConvID := c.streamCache.convID
	convID := c.currentID
	msgScroll := ensureScrollState(&c.messagesScroll)
	if prevConvID != convID {
		msgScroll = ui.NewScrollState()
		c.messagesScroll = msgScroll
		c.lastScrollY = 0
		c.lastScrollMaxY = 0
		c.scrollToBottom = convID != 0
		c.scrollToBottomForce = convID != 0
		c.streamCache.lastScrollSigValid = false
		c.streamCache.lastScrollContentH = 0
		c.activeStreamMounted = false
		c.activeThinkMounted = false
	}
	scrollWrapH := c.scrollWrapH
	if scrollWrapH <= 0 {
		scrollWrapH = c.panelBox.H
	}
	if scrollWrapH <= 0 {
		_, scrollWrapH = bui.WindowSize(cUI)
	}
	c.mu.Unlock()

	streamRevSig := c.streamRevSignal()
	scrollWrapHSig := c.scrollWrapHeightSignal()
	dockHSig := c.composerDockHeightSignal()
	scrollWrap := ui.Column().Key("ai-chat-scroll-wrap").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
	scrollWrap.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		if r.H > 0 {
			c.mu.Lock()
			changed := bui.FloatMoved(r.H, c.scrollWrapH, 0.5)
			c.scrollWrapH = r.H
			c.mu.Unlock()
			if changed {
				bui.PostSignalSet(cUI, scrollWrapHSig, r.H)
			}
		}
	})
	if !glassShell {
		drawScrollEdgeMasks(scrollWrap, msgScroll, pal)
	} else if glassEdges {
		type aiHeaderEdge struct {
			scrolled bool
			h        int
		}
		ui.Watch(func() aiHeaderEdge {
			h := scrollWrapH
			if b := scrollWrap.Bounds(); b.H > 0 {
				h = b.H
			}
			return aiHeaderEdge{
				scrolled: msgScroll.Y() > theme.Space2,
				h:        int(h + 0.5),
			}
		}, func(st, _ aiHeaderEdge) {
			if !scrollWrap.Valid() {
				return
			}
			if st.scrolled && st.h > 0 {
				h := float32(st.h)
				fadeStart := min((theme.GlassTitlebarHeight-theme.Space8)/h, 1)
				fadeEnd := min((theme.GlassTitlebarHeight+theme.Space12)/h, 1)
				scrollWrap.Mask(ui.Mask{Image: ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{Color: style.Transparent, At: 0}, {Color: style.Transparent, At: fadeStart},
					{Color: pal.Text, At: fadeEnd}, {Color: pal.Text, At: 1},
				}}})
			} else {
				scrollWrap.Mask()
			}
		})
	}
	scrollWrap.Children(func() {
		scroll := bui.Scroll(msgScroll).Key("ai-chat-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
		scroll.OnScroll(func(ev ui.ScrollEvent) bool {
			bui.NotifyScrollActivity()
			c.mu.Lock()
			if ev.DY < 0 {
				c.scrollToBottom = false
				c.scrollToBottomForce = false
			} else if ev.DY > 0 && msgScroll.Y() >= msgScroll.MaxY()-2 {
				c.scrollToBottom = true
			}
			c.mu.Unlock()
			return false
		})
		if convID != 0 {
			type scrollPos struct{ y, maxY float32 }
			firstWatch := true
			ui.Watch(func() scrollPos {
				return scrollPos{y: msgScroll.Y(), maxY: msgScroll.MaxY()}
			}, func(cur, _ scrollPos) {
				if firstWatch {
					firstWatch = false
					return
				}
				atBottom := cur.y >= cur.maxY-2
				c.mu.Lock()
				if c.currentID == convID {
					if c.scrollToBottomForce {
						if atBottom {
							c.scrollToBottomForce = false
						}
					} else if c.scrollToBottom && !atBottom && cur.y < c.lastScrollY-2 {
						c.scrollToBottom = false
					} else if !c.scrollToBottom && atBottom && cur.y > c.lastScrollY {
						c.scrollToBottom = true
					}
					c.lastScrollY = cur.y
					c.lastScrollMaxY = cur.maxY
				}
				c.mu.Unlock()
			})
		}

		scroll.Children(func() {
			var anchor ui.Element
			var initScrollBottom bool
			var initScrollAnim *ui.Animation
			ui.Dynamic(func() {
				_ = streamRevSig.Get()
				ui.Untrack(func() struct{} {
					wantScroll, anim := c.renderMessageStreamBody(pal, fullscreen, chrome, msgScroll, scrollWrapHSig, dockHSig, &anchor)
					if wantScroll {
						if anchor.Valid() {
							anchor.ScrollIntoView(ui.ScrollIntoViewOptions{
								Align:     style.End,
								Animation: anim,
							})
						} else {
							initScrollBottom = true
							initScrollAnim = anim
						}
					}
					return struct{}{}
				})
			})
			anchor = ui.Box().Key("ai-chat-bottom").Style(style.Height(0))
			if initScrollBottom && anchor.Valid() {
				anchor.ScrollIntoView(ui.ScrollIntoViewOptions{
					Align:     style.End,
					Animation: initScrollAnim,
				})
			}
			if convID != 0 {
				firstMaxY := true
				ui.Watch(func() float32 {
					return msgScroll.MaxY()
				}, func(curMaxY, prevMaxY float32) {
					if firstMaxY {
						firstMaxY = false
						return
					}
					if curMaxY <= prevMaxY+0.5 || !anchor.Valid() {
						return
					}
					c.mu.RLock()
					follow := c.currentID == convID && c.scrollToBottom
					stCur := c.runStateLocked(convID)
					isStream := stCur != nil && stCur.streaming
					c.mu.RUnlock()
					if !follow {
						return
					}
					var scrollAnim *ui.Animation
					if isStream {
						scrollAnim = streamingScrollAnimation()
					}
					anchor.ScrollIntoView(ui.ScrollIntoViewOptions{
						Align:     style.End,
						Animation: scrollAnim,
					})
				})
			}
		})
	})
}

func (c *Controller) renderMessageStreamBody(pal theme.Palette, fullscreen bool, chrome *streamChromeState, msgScroll *ui.ScrollState, scrollWrapHSig *ui.Signal[float32], dockHSig *ui.Signal[float32], anchorPtr *ui.Element) (bool, *ui.Animation) {
	cUI := ui.Current()
	glassShell := theme.GlassShellEnabled()
	glassEdges := glassShell && !theme.GlassUsesOpaqueSurface(cUI.Preferences())
	c.mu.Lock()
	if c.streamCache == nil {
		c.streamCache = newChatStreamCache()
	}
	prevConvID := c.streamCache.convID
	found := c.findConvLocked(c.currentID)
	hasConv := found != nil
	pluginMode := c.isCurrentPluginModeLocked()
	c.streamCache.syncLocked(found)
	turns := c.streamCache.turns
	turnHeights := c.streamCache.turnHeights
	panelW := c.panelWidth
	if !fullscreen && c.renderWidth > 0 {
		panelW = c.renderWidth
	} else if glassShell && fullscreen {
		winW, _ := bui.WindowSize(cUI)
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
	if convID != 0 && prevConvID == convID {
		y, maxY := msgScroll.Y(), msgScroll.MaxY()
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
	scrollWrapH := c.scrollWrapH
	if scrollWrapH <= 0 {
		scrollWrapH = c.panelBox.H
	}
	if scrollWrapH <= 0 {
		_, scrollWrapH = bui.WindowSize(cUI)
	}
	expandedSnap := make(map[string]bool, len(turns))
	for i := range turns {
		k := turns[i].key
		if c.expandedProcess[k] {
			expandedSnap[k] = true
		}
	}
	c.activeStreamMounted = false
	c.activeThinkMounted = false
	c.mu.Unlock()

	scrollH := scrollWrapH
	if needScrollBottom && scrollH <= 0 {
		c.bumpStreamRev()
	}
	overscan := max(scrollH*1.5, 600)
	skipScrollBottom := false
	contentH := float32(0)
	m := chatMetricsFor(fullscreen)
	basePadBottom := m.padBottom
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
	outerAttrs := []style.Attr{style.Width(style.Fill), style.Gap(0)}
	if glassEdges && !emptyCentered {
		padTop, padX, padBase := m.padTop, m.padX, basePadBottom
		outerAttrs = append(outerAttrs, style.Dynamic(func() style.Attr {
			dh := dockHSig.Get()
			if dh <= 0 {
				dh = 124
			}
			return style.Padding(padTop, padX, padBase+dh, padX)
		}))
	} else {
		outerAttrs = append(outerAttrs, style.Padding(m.padTop, m.padX, m.padBottom, m.padX))
	}
	if fullscreen {
		outerAttrs = append(outerAttrs, style.MaxWidth(theme.AIChatColumnMax), style.Margin(0, style.AutoMargin))
	}
	outer := ui.Column().Style(outerAttrs...).Selectable()
	bui.InputEditMenu(outer)
	outer.Children(func() {
		if !hasConv || (len(turns) == 0 && !streaming) {
			padTop, padBase := m.padTop, basePadBottom
			ui.Dynamic(func() {
				sh := scrollWrapHSig.Get()
				if sh <= 0 {
					sh = scrollH
				}
				pb := padBase
				if glassEdges && !emptyCentered {
					dh := dockHSig.Get()
					if dh <= 0 {
						dh = 124
					}
					pb += dh
				}
				if pluginMode {
					c.renderPluginEmptyState(pal, fullscreen, max(sh-padTop-pb, 0))
				} else {
					c.renderEmptySuggestions(pal, fullscreen, max(sh-padTop-pb, 0))
				}
			})
			return
		}

		const virtualizeThreshold = 8
		contentW := panelW - 2*m.padX
		if fullscreen {
			winW, _ := bui.WindowSize(cUI)
			contentW = min(winW, theme.AIChatColumnMax) - 2*m.padX
		}
		turnTop := make([]float32, len(turns))
		turnPhH := make([]float32, len(turns))
		curY := m.padTop
		for ti := range turns {
			t := &turns[ti]
			h := turnHeights[t.key]
			if h <= 0 {
				h = t.estimateHeight(m, contentW)
			}
			turnTop[ti] = curY
			turnPhH[ti] = h
			curY += h
		}
		contentH = curY

		renderTurnSlice := func(visStart, visEnd int, virtActive bool) {
			for ti := range turns {
				t := &turns[ti]
				isLastTurn := ti == len(turns)-1
				turnStreaming := streaming && isLastTurn

				h := turnHeights[t.key]
				canVirtualize := virtActive &&
					ti < len(turns)-2 &&
					!turnStreaming &&
					!t.hasInteractive &&
					!expandedSnap[t.key] &&
					(h > 0 || ti < len(turns)-4)
				if canVirtualize && (ti < visStart || ti > visEnd) {
					ui.Box().Key("ai-turn-ph-"+t.key).Style(style.Width(style.Fill), style.Height(turnPhH[ti]))
					continue
				}

				hasCopyRow := !turnStreaming && !t.hasPendingPlan && len(t.replies) > 0
				turnPadBottom := m.turnGap
				if hasCopyRow {
					turnPadBottom = max(m.turnGap-turnCopyRowHeight, 0)
				}
				turnWrap := ui.Column().Key("ai-turn-"+t.key).Style(style.Width(style.Fill), style.Gap(m.innerGap), style.Padding(0, 0, turnPadBottom, 0))
				turnWrap.Children(func() {
					if t.hasUser {
						c.renderUserMessage(pal, m, convID, t.startIdx, t.userText, t.userAttachments, t.userAttachmentsSeparate)
					}

					if skin := theme.ActiveSkin(); skin != nil && skin.AIIndicator != nil && isLastTurn && (turnStreaming || indicatorGlintProg > 0) {
						renderSkinAIIndicator(pal, skin.AIIndicator, turnStreaming, indicatorGlintProg)
					}

					steps := t.steps
					notes := t.notes
					if turnStreaming {
						steps, notes = appendStreamingProcess(steps, notes, partial, partialSteps)
					}
					thinkText := ""
					var thinkSig *ui.Signal[string]
					if turnStreaming {
						thinkText = partialThink
						thinkSig = c.streamThinkSignal()
						if thinkSig.Peek() != thinkText {
							bui.PostSignalSet(cUI, thinkSig, thinkText)
						}
					}
					if len(steps) > 0 || (turnStreaming && strings.TrimSpace(thinkText) != "") {
						if turnStreaming && strings.TrimSpace(partial) == "" && strings.TrimSpace(thinkText) != "" {
							c.mu.Lock()
							c.activeThinkMounted = true
							c.activeThinkConvID = convID
							c.activeThinkSteps = len(partialSteps)
							c.mu.Unlock()
						}
						if c.renderProcessCard(pal, t.key, t.outcome, steps, notes, turnStreaming, partial, thinkText, thinkSig, chrome) {
							skipScrollBottom = true
						}
					}

					if len(t.cards) > 0 {
						renderCards := func() {
							for _, card := range t.cards {
								if card.plan != nil {
									c.renderPlanCard(pal, m, convID, card.msgIdx, card.plan)
								}
								if card.question != nil {
									c.renderQuestionCard(pal, m, convID, card.msgIdx, card.question)
								}
								if card.approval != nil {
									c.renderApprovalCard(pal, m, convID, card.msgIdx, card.approval)
								}
								if card.pluginCard != nil {
									c.renderPluginCard(pal, m, convID, card.msgIdx, card.pluginCard)
								}
							}
						}
						if glassShell && len(t.cards) > 1 {
							ui.Column().Style(style.Width(style.Fill), style.Gap(theme.GlassGroupGap)).Children(renderCards)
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
							c.renderAssistantReply(pal, fullscreen, convID, rep.replyIdx, rep.content, showCopy, isLastTurn, turnCopyText, false, chrome)
							nextReplyIdx = rep.replyIdx + 1
						}
						if turnStreaming && strings.TrimSpace(partial) != "" {
							c.renderAssistantReply(pal, fullscreen, convID, nextReplyIdx, partial, false, isLastTurn, "", true, chrome)
							c.mu.Lock()
							c.activeStreamReplyKey = replySigKey{convID: convID, replyIdx: nextReplyIdx}
							c.activeStreamMounted = true
							c.mu.Unlock()
						}
					}

				})
				turnKey := t.key
				turnWrap.DrawOver(func(_ *ui.Painter, r ui.Rect) {
					if r.H > 0 {
						c.mu.Lock()
						if c.streamCache != nil && c.streamCache.convID == convID {
							c.streamCache.turnHeights[turnKey] = r.H
						}
						c.mu.Unlock()
					}
				})
			}
		}

		if len(turns) > virtualizeThreshold && scrollH > 0 {
			type aiVirtWin struct{ start, end int }
			ui.DynamicOn(func() aiVirtWin {
				scrollY := min(msgScroll.Y(), msgScroll.MaxY())
				if scrollY < 0 {
					scrollY = 0
				}
				visTop := scrollY - overscan
				visBot := scrollY + scrollH + overscan
				first, last := len(turns)-1, 0
				for ti := range turns {
					yTop := turnTop[ti]
					yBot := yTop + turnPhH[ti]
					if yBot >= visTop && yTop <= visBot {
						if ti < first {
							first = ti
						}
						if ti > last {
							last = ti
						}
					}
				}
				if first > last {
					first, last = 0, len(turns)-1
				}
				return aiVirtWin{start: first, end: last}
			}, func(w aiVirtWin) {
				renderTurnSlice(w.start, w.end, true)
			})
		} else {
			renderTurnSlice(0, len(turns)-1, false)
		}
	})
	if needScrollBottom && !skipScrollBottom {
		revealing := chrome != nil && chrome.lastReplyRevealing
		sigChanged := !lastScrollSigValid || lastScrollSig != scrollSig
		revealHeightChanged := revealing && (contentH > lastScrollContentH+0.5 || contentH < lastScrollContentH-0.5)
		if forceScrollBottom || sigChanged || revealHeightChanged {
			var scrollAnim *ui.Animation
			if (streaming || revealing) && !forceScrollBottom {
				scrollAnim = streamingScrollAnimation()
			}
			c.mu.Lock()
			if c.streamCache != nil && c.streamCache.convID == convID {
				c.streamCache.lastScrollSig = scrollSig
				c.streamCache.lastScrollSigValid = true
				c.streamCache.lastScrollContentH = contentH
			}
			c.mu.Unlock()
			_ = anchorPtr
			return true, scrollAnim
		}
	}
	return false, nil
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

func (c *Controller) renderUserMessage(pal theme.Palette, m chatMetrics, convID uint64, idx int, text string, atts []model.Attachment, separate bool) {
	cUI := ui.Current()
	ais := pal.AISurface()
	cleanText := displayUserMessageText(text, atts, separate)
	hasText := strings.TrimSpace(cleanText) != ""
	ui.Row().Key(fmt.Sprintf("user-row-%d-%d", convID, idx)).Style(style.Width(style.Fill), style.Justify(style.End), bui.CascadeItemTransition(idx, true)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Align(style.End), style.Gap(theme.Space6)).Children(func() {
			if len(atts) > 0 {
				c.renderUserMessageAttachments(pal, convID, idx, atts, !hasText)
			}
			if hasText || len(atts) == 0 {
				bubbleAttrs := []style.Attr{style.MaxWidth(style.Percent(theme.AIChatBubbleMaxPct)), style.Padding(theme.Space8, theme.Space12)}
				if !theme.GlassShellEnabled() {
					bubbleAttrs = append(bubbleAttrs, style.Radius(theme.RadiusXL), style.Background(ais.UserBubbleBG))
				}
				bubble := ui.Box().Style(bubbleAttrs...)
				if theme.GlassShellEnabled() {
					bui.GlassUserBubbleSurface(bubble)
					if theme.GlassUsesOpaqueSurface(cUI.Preferences()) {
						bubble.Style(style.Background(pal.Glass(false).AIUserBubbleBG.Over(pal.Sidebar)))
					}
				}
				bubble.Children(func() {
					lineHeight := float32(20.0 / 14.0)
					if theme.GlassShellEnabled() {
						lineHeight = m.lineHeight()
					}
					ui.Text(cleanText).Style(style.FontSize(m.font), style.LineHeight(lineHeight), style.TextColor(pal.Text))
				})
			}
		})
	})
}

func (c *Controller) renderAssistantReply(pal theme.Palette, fullscreen bool, convID uint64, replyIdx int, text string, copyable bool, alwaysShowCopy bool, copyText string, isStreaming bool, chrome *streamChromeState) {
	cUI := ui.Current()
	boxKey := fmt.Sprintf("reply-%d-%d", convID, replyIdx)
	wrapAttrs := []style.Attr{style.Width(style.Fill), style.Gap(4)}
	if !isStreaming {
		wrapAttrs = append(wrapAttrs, bui.CascadeItemTransition(replyIdx, false))
	}
	wrap := ui.Column().Key(boxKey).Style(wrapAttrs...)
	focusedWrap := wrap.FocusWithin()
	mdOpts := c.markdownOptions(pal, fullscreen, convID, replyIdx, chrome)
	entry := c.ensureReplySignals(cUI, convID, replyIdx, text, !isStreaming)

	wrap.Children(func() {
		msgBox := ui.Box().Key(boxKey + "-md").Style(style.Width(style.Fill))
		var mdEl *markdown.ViewElement
		msgBox.Children(func() {
			if isStreaming {
				mdEl = markdown.Stream(entry.textSig, entry.doneSig, mdOpts)
			} else {
				mdEl = markdown.View(entry.textSig, mdOpts)
			}
		})
		mdRevealed := mdEl == nil || mdEl.Revealed().Peek()
		if chrome != nil && !streamInstantSettle() && !mdRevealed {
			chrome.lastReplyRevealing = true
		}
		if copyable {
			renderCopyRow := func(revealed bool) {
				revealTarget := float32(0)
				if revealed {
					revealTarget = 1
				}
				revealAlpha := bui.RevealTo(wrap, "ai-msg-copy-reveal", revealTarget)
				copyID := fmt.Sprintf("ai-msg-copy-%d", replyIdx)
				ui.Row().Style(style.Width(style.Fill), style.Height(22), style.Justify(style.Start), style.Align(style.Center)).Children(func() {
					copyBtn := bui.IconButton(icons.Copy, bui.IconButtonOptions{
						ID:       copyID,
						Label:    theme.Tr("复制回复", "Copy reply"),
						Tooltip:  theme.Tr("复制", "Copy"),
						Size:     22,
						IconSize: 14,
						Disabled: !revealed,
					})
					op := float32(0)
					if revealed {
						if alwaysShowCopy || focusedWrap {
							op = 1
						} else {
							op = 0.72
						}
						op *= revealAlpha
					}
					copyBtn.Style(ui.LiveOpacity(op), style.Hover(style.Opacity(1)))
					if revealed {
						copyBtn.OnClick(func() {
							c.mu.Lock()
							c.cancelPendingClipboardLocked()
							c.mu.Unlock()
							cUI.WriteClipboard(copyText)
						})
					}
				})
			}
			if mdEl != nil && !streamInstantSettle() {
				revReader := mdEl.Revealed()
				ui.DynamicOn(revReader.Get, renderCopyRow)
			} else {
				renderCopyRow(true)
			}
		}
	})
}

func (c *Controller) markdownOptions(pal theme.Palette, fullscreen bool, convID uint64, replyIdx int, chrome *streamChromeState) *markdown.Options {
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
	if c.mdOpts.LoadImage == nil {
		c.mdOpts.LoadImage = c.loadMarkdownImage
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
	return &markdown.Options{
		Theme:          c.mdOpts.Theme,
		Reveal:         c.mdOpts.Reveal,
		ShareSelection: c.mdOpts.ShareSelection,
		OnLink:         c.mdOpts.OnLink,
		LoadImage:      c.mdOpts.LoadImage,
		CodeBlock: func(b *markdown.CodeBlockView) {
			c.renderAICodeBlock(b, convID, replyIdx, chrome)
		},
	}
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

func (c *Controller) renderProcessCard(pal theme.Palette, turnKey string, outcome string, steps []model.ProcessStep, notes []string, streaming bool, partial string, partialThink string, thinkSig *ui.Signal[string], chrome *streamChromeState) bool {
	cUI := ui.Current()
	c.mu.RLock()
	expanded := c.expandedProcess[turnKey]
	c.mu.RUnlock()
	localScroll := false

	processLive := streaming && strings.TrimSpace(partial) == ""
	activelyThinking := processLive && (strings.TrimSpace(partialThink) != "" ||
		(len(steps) > 0 && steps[len(steps)-1].Kind == model.ToolKindThink && steps[len(steps)-1].ID != "streaming" && !steps[len(steps)-1].Done))
	thinkSecs := updateThinkTiming(chrome, turnKey, cUI.Now(), activelyThinking)
	headline, toolTags := formatProcessHeadline(steps, outcome, thinkSecs)

	liveThinkPreview := partialThink
	if activelyThinking && strings.TrimSpace(liveThinkPreview) == "" && len(steps) > 0 {
		last := steps[len(steps)-1]
		if last.Kind == model.ToolKindThink && !last.Done {
			liveThinkPreview = last.Detail
		}
	}

	finishedCount := len(steps)
	if processLive {
		if activelyThinking {
			if len(steps) > 0 {
				last := steps[len(steps)-1]
				if !last.Done && (last.Kind == model.ToolKindThink || last.ID == "streaming") {
					finishedCount = len(steps) - 1
				}
			}
		} else if len(steps) > 0 {
			finishedCount = len(steps) - 1
		}
	}
	liveExpanded := processLive && expanded && finishedCount > 0

	card := ui.Column().Key("ai-process-card-"+turnKey).Style(style.Width(style.Fill), style.Gap(theme.Space2), bui.CascadeItemTransition(0, false))
	bui.RevealOnExpand(card, expanded)

	card.Children(func() {
		if processLive {
			if liveExpanded {
				if c.renderProcessTrailButton(pal, turnKey, finishedCount, true) {
					localScroll = true
				}
			} else if activelyThinking {
				if finishedCount > 0 {
					ui.Column().Key("ai-process-live-think-group-"+turnKey).Style(style.Width(style.Fill), style.Gap(0)).Children(func() {
						renderThinkingLive(pal, turnKey, liveThinkPreview, thinkSig, thinkSecs)
						trailRail := ui.Column().Key("ai-process-trail-rail-"+turnKey).
							Style(style.AlignSelf(style.Stretch), style.MinWidth(0), style.Margin(0, 0, 0, theme.Space6), style.BorderColor(pal.Hairline), style.Padding(theme.Space2, 0, theme.Space2, theme.Space8), style.BorderWidth(0, 0, 0, 1.5))
						trailRail.Children(func() {
							if c.renderProcessTrailButton(pal, turnKey, finishedCount, false) {
								localScroll = true
							}
						})
					})
				} else {
					renderThinkingLive(pal, turnKey, liveThinkPreview, thinkSig, thinkSecs)
				}
			} else if c.renderProcessLive(pal, turnKey, steps, false) {
				localScroll = true
			}
		} else {
			toggleBtn := ui.ButtonBase().Key("ai-process-toggle-"+turnKey).
				Style(
					style.AlignSelf(style.Start), style.MaxWidth(style.Percent(100)), style.MinHeight(theme.HeightCompact),
					style.Padding(0, theme.Space6, 0, theme.Space6), style.Gap(theme.Space6), style.Align(style.Center),
					style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer),
					style.Hover(style.Background(pal.Hover)),
					style.Pressed(style.Background(pal.Hover)),
				).Label(headline)
			bui.AnimateSurfaceColors(toggleBtn, style.Transparent, style.Transparent, true)
			if !expanded && len(toolTags) > 0 {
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
					bui.RichTooltip(toggleBtn, bui.TooltipSpec{
						Placement: bui.TooltipAbove,
						Rows: []bui.TooltipRow{
							{Trigger: headline},
							{Chips: chips},
						},
					})
				}
			}
			toggleBtn.Children(func() {
				leadGlyph := icons.ToolThinkDot
				leadCol := pal.TextSecondary
				if outcome == "failed" {
					leadGlyph = icons.Close
					leadCol = pal.Danger
				}
				icons.DrawStroke(leadGlyph, theme.IconInline, leadCol)

				ui.Text(headline).Key("ai-process-headline-"+turnKey).
					Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.TextSecondary), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))

				chev := icons.ChevronRight
				if expanded {
					chev = icons.ChevronDown
				}
				icons.DrawStroke(chev, theme.IconMicro, pal.Placeholder)
			})
			toggleBtn.OnClick(func() {
				c.mu.Lock()
				next := !c.expandedProcess[turnKey]
				c.expandedProcess[turnKey] = next
				if next {
					c.scrollToBottom = false
					c.scrollToBottomForce = false
				}
				c.mu.Unlock()
				c.bumpStreamRev()
			})
		}

		showStepsRail := (!processLive && expanded) || liveExpanded
		if showStepsRail {
			stepsWrap := ui.Column().Key("ai-process-steps-"+turnKey).
				Style(style.AlignSelf(style.Stretch), style.MinWidth(0), style.Margin(0, 0, 0, theme.Space12), style.BorderColor(pal.Hairline), style.Padding(theme.Space4, 0, theme.Space4, theme.Space8), style.Gap(theme.Space4), style.BorderWidth(0, 0, 0, 1.5))
			stepsWrap.Children(func() {
				listLen := len(steps)
				if processLive {
					listLen = finishedCount
				}
				lastToolStepIdx := -1
				hasIncompleteTool := false
				for i := 0; i < listLen; i++ {
					if steps[i].Kind == model.ToolKindThink {
						continue
					}
					lastToolStepIdx = i
					if !steps[i].Done {
						hasIncompleteTool = true
					}
				}
				toolIdx := 0
				for i := 0; i < listLen; i++ {
					st := steps[i]
					if st.Kind == model.ToolKindThink {
						c.renderProcessThinkBlock(pal, turnKey, i, st)
						continue
					}
					curToolIdx := toolIdx
					toolIdx++
					inferredFail := outcome == "failed" && !hasIncompleteTool && i == lastToolStepIdx
					if c.renderProcessToolRow(pal, turnKey, outcome, inferredFail, i, curToolIdx, st) {
						localScroll = true
					}
				}

				if liveExpanded {
					if activelyThinking {
						renderThinkingLiveInner(pal, turnKey, liveThinkPreview, thinkSig, thinkSecs, true)
					} else if len(steps) > 0 {
						liveIdx := len(steps) - 1
						renderProcessLiveRow(pal, turnKey, liveIdx, steps[liveIdx], true)
					}
				}

				if len(notes) > 0 {
					renderProcessNotesRow(pal, turnKey, notes)
				}
			})
		}
	})
	return localScroll
}

func thinkParagraphs(raw string) []string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	var paras []string
	for _, ln := range strings.Split(raw, "\n") {
		if trimmed := strings.TrimSpace(ln); trimmed != "" {
			paras = append(paras, trimmed)
		}
	}
	return paras
}

func isGenericThinkTitle(title string) bool {
	switch strings.ToLower(strings.TrimSpace(title)) {
	case "", "思考过程", "思考", "正在思考", "正在思考…", "thinking", "thinking...", "thinking…", "thought", "reasoning":
		return true
	}
	return false
}

func truncateThinkPreview(paras []string, maxLines, maxRunes int) string {
	n := min(len(paras), maxLines)
	joined := strings.Join(paras[:n], "\n")
	if utf8.RuneCountInString(joined) > maxRunes {
		var b strings.Builder
		count := 0
		for _, r := range joined {
			if count >= maxRunes {
				break
			}
			b.WriteRune(r)
			count++
		}
		return strings.TrimRight(b.String(), " \t\n") + "…"
	}
	if len(paras) > maxLines {
		return joined + "…"
	}
	return joined
}

func (c *Controller) renderProcessThinkBlock(pal theme.Palette, turnKey string, idx int, st model.ProcessStep) {
	paras := thinkParagraphs(st.Detail)
	title := strings.TrimSpace(st.Title)
	showTitle := title != "" && (!isGenericThinkTitle(title) || len(paras) == 0)
	if !showTitle && len(paras) == 0 {
		return
	}

	thinkKey := fmt.Sprintf("ai-process-think-%s-%d", turnKey, idx)
	thinkBox := ui.Column().Key(thinkKey).
		Style(style.Width(style.Fill), style.Padding(theme.Space2, theme.Space6), style.Gap(theme.Space4))
	c.mu.RLock()
	fullExpanded := c.thinkFullExpand[thinkKey]
	c.mu.RUnlock()

	thinkBox.Children(func() {
		if showTitle {
			ui.Text(title).
				Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
					theme.WeightControl)), style.TextColor(pal.TextSecondary), style.Width(style.Fill))
		}
		if len(paras) > 0 {
			fullText := strings.Join(paras, "\n")
			collapsible := len(paras) > 4 || utf8.RuneCountInString(fullText) > 220
			displayText := fullText
			if collapsible && !fullExpanded {
				displayText = truncateThinkPreview(paras, 3, 180)
			}
			ui.Text(displayText).
				Style(style.FontSize(theme.FontSmall), style.LineHeight(1.55), style.TextColor(pal.TextSecondary.Alpha(0.84)), style.Width(style.Fill))

			if collapsible {
				moreLabel := theme.Tr("展开完整思考", "Show full thinking")
				if fullExpanded {
					moreLabel = theme.Tr("收起", "Collapse")
				}
				moreBtn := ui.ButtonBase().Key(fmt.Sprintf("ai-process-think-more-%s-%d", turnKey, idx)).
					Style(style.AlignSelf(style.Start), style.MinHeight(theme.HeightMicro), style.Padding(0, theme.Space4, 0, 0), style.Align(style.Center), style.Radius(theme.RadiusXS), style.Cursor(style.CursorPointer)).Label(moreLabel)
				moreBtn.Children(func() {
					ui.Text(moreLabel).
						Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.Placeholder), style.Hover(style.TextColor(pal.Text)), style.SingleLine(true), style.NoShrink(true))
				})
				moreBtn.OnClick(func() {
					c.mu.Lock()
					if c.thinkFullExpand == nil {
						c.thinkFullExpand = make(map[string]bool)
					}
					c.thinkFullExpand[thinkKey] = !fullExpanded
					c.mu.Unlock()
					c.bumpStreamRev()
				})
			}
		}
	})
}

func (c *Controller) renderProcessToolRow(pal theme.Palette, turnKey string, outcome string, inferredFail bool, stepIdx int, curToolIdx int, st model.ProcessStep) bool {
	localScroll := false
	// 按步骤 ID 记展开状态：流式中新步骤插在实时行之前，按下标会串位。
	stepKey := fmt.Sprintf("%s#%d", turnKey, stepIdx)
	if st.ID != "" {
		stepKey = turnKey + "#id:" + st.ID
	}
	c.mu.RLock()
	detailOpen := c.expandedStepDetails[stepKey]
	c.mu.RUnlock()

	stepFailed := (outcome == "failed" && !st.Done) || inferredFail
	stepStopped := outcome == "stopped" && !st.Done

	chipID := fmt.Sprintf("ai-process-tool-chip-%d", curToolIdx)
	rowAttrs := []style.Attr{
		style.Width(style.Fill), style.MinHeight(theme.HeightCompact), style.Padding(0, theme.Space6, 0, theme.Space6),
		style.Gap(theme.Space8), style.Align(style.Center), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer),
		bui.CascadeItemTransition(stepIdx, false),
		style.Hover(style.Background(pal.Hover)),
		style.Pressed(style.Background(pal.Selected)),
	}
	row := ui.ButtonBase().Key(chipID + "-" + turnKey).Style(rowAttrs...).Label(st.Title)
	bg := style.Transparent
	if detailOpen {
		bg = pal.Hover
	}
	bui.AnimateSurfaceColors(row, bg, style.Transparent, true)

	row.Children(func() {
		iconCol := pal.TextSecondary
		if stepFailed {
			iconCol = pal.Danger
		} else if detailOpen {
			iconCol = pal.Text
		}
		if st.ID == "streaming" && !st.Done {
			bui.ThinkOrbitLoader(theme.IconInline, iconCol)
		} else {
			icons.DrawStroke(processStepIcon(st), theme.IconInline, iconCol)
		}

		// The streaming row's detail is already plain (latestStreamLine);
		// stripping it again would eat stars that sat in code.
		detail := strings.TrimSpace(st.Detail)
		if p := plainInline(st.Detail, nil, false); st.ID != "streaming" && p != "" {
			detail = p
		}

		titleCol := pal.Text
		if stepFailed {
			titleCol = pal.Danger
		}
		if live := st.ID == "streaming" && !st.Done; live && detail != "" {
			ui.Text(detail).
				Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
		} else {
			titleAttrs := []style.Attr{
				style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody),
				style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(titleCol),
				style.SingleLine(true),
			}
			if detail == "" {
				titleAttrs = append(titleAttrs, style.Grow(1), style.MinWidth(0), style.Ellipsis("…"))
			} else {
				titleAttrs = append(titleAttrs, style.NoShrink(true))
			}
			ui.Text(st.Title).Style(titleAttrs...)
			if detail != "" {
				ui.Text(detail).
					Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.TextSecondary), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			}
		}

		chev := icons.ChevronRight
		if detailOpen {
			chev = icons.ChevronDown
		}
		chevCol := pal.Placeholder
		if detailOpen {
			chevCol = pal.TextSecondary
		}
		icons.DrawStroke(chev, theme.IconMicro, chevCol)
	})
	row.OnClick(func() {
		c.mu.Lock()
		next := !c.expandedStepDetails[stepKey]
		c.expandedStepDetails[stepKey] = next
		if next {
			c.scrollToBottom = false
			c.scrollToBottomForce = false
		}
		c.mu.Unlock()
		c.bumpStreamRev()
	})

	c.mu.Lock()
	if c.stepDetailReveal == nil {
		c.stepDetailReveal = make(map[string]bool)
	}
	prevOpen, seen := c.stepDetailReveal[stepKey]
	c.stepDetailReveal[stepKey] = detailOpen
	c.mu.Unlock()
	justOpenedDetail := seen && detailOpen && !prevOpen

	if detailOpen {
		detID := fmt.Sprintf("ai-process-tool-detail-%d", curToolIdx)
		detBG := pal.Hover
		if stepFailed {
			detBG = pal.Danger.Alpha(0.10)
		}
		detBox := ui.Column().Key(detID+"-"+turnKey).
			Style(style.AlignSelf(style.Stretch), style.MinWidth(0), style.Margin(0, 0, 0, theme.Space24+theme.Space4), style.Background(detBG), style.Radius(theme.RadiusSM), style.Padding(theme.Space8, theme.Space10), style.Gap(theme.Space6))
		if justOpenedDetail {
			localScroll = true
			detBox.ScrollIntoView(ui.ScrollIntoViewOptions{
				Animation: bui.JumpScrollAnimation(true),
			})
		}
		detBox.Children(func() {
			rawDetail := strings.TrimSpace(st.Detail)
			if rawDetail != "" {
				ui.Text(rawDetail).
					Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.Width(style.Fill))
			}

			statusBase := theme.Tr("执行中…", "Running…")
			statusTextCol := pal.TextSecondary
			if stepFailed {
				statusBase = theme.Tr("执行未完成", "Did not finish")
				statusTextCol = pal.Danger
			} else if stepStopped {
				statusBase = theme.Tr("已停止", "Stopped")
			} else if st.Done {
				statusBase = theme.Tr("已完成", "Completed")
			}
			statusLabel := statusBase
			if toolName := strings.TrimSpace(st.ToolName); toolName != "" {
				statusLabel = statusBase + " · " + toolName
			} else if rawDetail == "" && strings.TrimSpace(st.Title) != "" {
				statusLabel = statusBase + " · " + strings.TrimSpace(st.Title)
			}

			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.Space6), style.Align(style.Start)).Children(func() {
				ui.Box().Style(style.Width(theme.IconMicro), style.Height(theme.LineSmall), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
					switch {
					case stepFailed:
						icons.DrawStroke(icons.Close, theme.IconMicro, pal.Danger)
					case stepStopped:
						icons.DrawStroke(icons.Close, theme.IconMicro, pal.TextSecondary)
					case st.Done:
						icons.DrawStroke(icons.Check, theme.IconMicro, pal.Success)
					default:
						bui.ThinkOrbitLoader(theme.IconMicro, pal.TextSecondary)
					}
				})
				ui.Text(statusLabel).
					Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(statusTextCol), style.Grow(1), style.MinWidth(0))
			})
		})
	}
	return localScroll
}

func renderProcessNotesRow(pal theme.Palette, turnKey string, notes []string) {
	ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(theme.Space2, theme.Space6, 0, theme.Space6), style.Align(style.Center), style.Gap(theme.Space6), style.Wrap(true)).Children(func() {
		ui.Text(theme.Tr("引用", "Refs")).
			Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.Placeholder), style.SingleLine(true), style.NoShrink(true))
		for i, n := range notes {
			if i >= 6 {
				break
			}
			ui.Row().Key("ai-process-note-"+turnKey+"-"+n).
				Style(
					style.MaxWidth(style.Percent(100)), style.MinWidth(0), style.Background(pal.Hover),
					style.Radius(theme.RadiusSM), style.Padding(theme.Space2, theme.Space6), style.Gap(theme.Space4),
					style.Align(style.Center), bui.LiveTrailItemTransition(),
				).
				Children(func() {
					icons.DrawStroke(icons.Note, theme.IconMicro, pal.TextSecondary)
					ui.Text(n+".md").
						Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).TruncateMiddle()
				})
		}
	})
}

func renderProcessLiveRow(pal theme.Palette, turnKey string, liveIdx int, live model.ProcessStep, inRail bool) {
	liveID := live.ID
	if liveID == "" {
		liveID = fmt.Sprintf("#%d", liveIdx)
	}
	slot := ui.Box().Key("ai-process-live-"+turnKey).Style(style.Width(style.Fill), style.Height(theme.HeightCompact), style.Overflow(style.ClipY))
	slot.Children(func() {
		// 按步骤身份换 key：新步骤进来时旧行上滑淡出、新行自下滑入；同一步内容增长不重播动画。
		padX := float32(0)
		if inRail {
			padX = theme.Space6
		}
		row := ui.Row().Key(fmt.Sprintf("ai-process-live-row-%s-%d-%s", turnKey, liveIdx, liveID)).
			Style(
				style.Width(style.Fill), style.Height(theme.HeightCompact), style.Padding(0, padX),
				style.Gap(theme.Space8), style.Align(style.Center), bui.LiveStepSwapTransition(),
			)
		row.Children(func() {
			if live.ID == "streaming" || live.Kind == model.ToolKindThink {
				bui.ThinkOrbitLoader(theme.IconInline, pal.TextSecondary)
			} else {
				icons.DrawStroke(processStepIcon(live), theme.IconInline, pal.TextSecondary)
			}
			bui.ShimmerText(live.Title, theme.FontBody, theme.WeightControl, pal.TextSecondary, pal.Text).
				Style(style.Shrink(1), style.MinWidth(0), style.Overflow(style.Clip))
			detail := strings.TrimSpace(live.Detail)
			if p := plainInline(live.Detail, nil, false); live.ID != "streaming" && p != "" {
				detail = p
			}
			if detail != "" {
				ui.Text(detail).
					Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.TextSecondary), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			}
		})
	})
}

func (c *Controller) renderProcessTrailButton(pal theme.Palette, turnKey string, finishedCount int, expanded bool) bool {
	var trailLabel string
	chev := icons.ChevronRight
	if expanded {
		trailLabel = theme.Tr("收起过程", "Hide steps")
		chev = icons.ChevronDown
	} else if !theme.IsEn() {
		trailLabel = fmt.Sprintf("已完成 %d 步", finishedCount)
	} else if finishedCount == 1 {
		trailLabel = "1 finished step"
	} else {
		trailLabel = fmt.Sprintf("%d finished steps", finishedCount)
	}

	trail := ui.ButtonBase().Key("ai-process-trail-"+turnKey).
		Style(
			style.AlignSelf(style.Start), style.MinHeight(theme.HeightMicro), style.Align(style.Center),
			style.Gap(theme.Space4), style.Padding(0, theme.Space6, 0, theme.Space6), style.Radius(theme.RadiusSM),
			style.Cursor(style.CursorPointer),
			style.Hover(style.Background(pal.Hover)),
			style.Pressed(style.Background(pal.Selected)),
		).Label(trailLabel)
	bui.AnimateSurfaceColors(trail, style.Transparent, style.Transparent, true)
	trail.Children(func() {
		ui.Text(trailLabel).
			Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.NoShrink(true))
		icons.DrawStroke(chev, theme.IconMicro, pal.Placeholder)
	})
	trail.OnClick(func() {
		c.mu.Lock()
		next := !c.expandedProcess[turnKey]
		c.expandedProcess[turnKey] = next
		if next {
			c.scrollToBottom = false
			c.scrollToBottomForce = false
		}
		c.mu.Unlock()
		c.bumpStreamRev()
	})
	return false
}

// renderProcessLive draws a running turn with the active step on a single top line
// and a lightweight trail toggle on the shared rail for finished steps.
func (c *Controller) renderProcessLive(pal theme.Palette, turnKey string, steps []model.ProcessStep, expanded bool) bool {
	if len(steps) == 0 {
		return false
	}
	liveIdx := len(steps) - 1
	renderProcessLiveRow(pal, turnKey, liveIdx, steps[liveIdx], false)
	if liveIdx == 0 {
		return false
	}
	var toggled bool
	// TODO(mygo 1.0): .BorderColor(pal.Hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	trailRail := ui.Column().Key("ai-process-trail-rail-"+turnKey).
		Style(style.AlignSelf(style.Stretch), style.MinWidth(0), style.Margin(0, 0, 0, theme.Space6), style.BorderColor(pal.Hairline), style.Padding(theme.Space2, 0, theme.Space2, theme.Space8), style.BorderWidth(0, 0, 0, 1.5))
	trailRail.Children(func() {
		toggled = c.renderProcessTrailButton(pal, turnKey, liveIdx, expanded)
	})
	return toggled
}

func processStepIcon(st model.ProcessStep) icons.Icon {
	name := strings.ToLower(strings.TrimSpace(st.ToolName))
	for _, prefix := range []string{"mcp__block__", "mcp_block_", "block/", "block:", "block-", "block_"} {
		if strings.HasPrefix(name, prefix) {
			name = strings.TrimSpace(strings.TrimPrefix(name, prefix))
			break
		}
	}
	if name != "" {
		switch name {
		case "websearch", "web_search", "search_web", "internet_search":
			return icons.ToolWeb
		case "webfetch", "web_fetch", "fetch_url", "fetch":
			return icons.LinkOpen
		case "searchnotes", "search_notes", "grep", "glob", "find", "search":
			return icons.FindSearch
		case "listpages", "listnotebookfiles", "listnotebooks", "ls", "list_dir":
			return icons.Folder
		case "readpage", "readnote", "read", "read_file", "view_file":
			return icons.Note
		case "executebatchplan", "filechange", "write", "edit", "write_file", "edit_file", "multiedit", "notebookedit":
			return icons.ToolWrite
		case "loadskill", "load_skill", "skill", "agent", "task":
			return icons.ToolSkill
		case "askuserquestion", "askquestion":
			return icons.MessageSquare
		case "bash", "commandexecution", "shell", "run_command", "runcheck", "terminal":
			return icons.ToolTerminal
		default:
			return icons.Plug
		}
	}
	switch st.Kind {
	case model.ToolKindThink:
		return icons.ToolThinkDot
	case model.ToolKindWrite:
		return icons.ToolWrite
	case model.ToolKindRun:
		return icons.ToolTerminal
	default:
		return icons.Note
	}
}
