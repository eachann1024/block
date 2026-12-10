package ai

import (
	"fmt"
	"path/filepath"
	"strings"

	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (c *Controller) renderPluginCard(pal theme.Palette, m chatMetrics, convID uint64, msgIdx int, cardModel *model.PluginInstallCard) {
	if cardModel == nil {
		return
	}
	c.mu.RLock()
	bridge := c.pluginBridge
	c.mu.RUnlock()

	pluginID := strings.TrimSpace(cardModel.PluginID)
	displayName := strings.TrimSpace(cardModel.DisplayName)
	summary := strings.TrimSpace(cardModel.Summary)
	installed := cardModel.Installed
	awaiting := cardModel.AwaitingConfirm
	if bridge != nil && pluginID != "" {
		live := bridge.PluginCardState(pluginID)
		if strings.TrimSpace(live.DisplayName) != "" {
			displayName = strings.TrimSpace(live.DisplayName)
		}
		if strings.TrimSpace(live.Summary) != "" {
			summary = strings.TrimSpace(live.Summary)
		}
		if live.Installed {
			installed = true
			awaiting = false
		}
	}
	if displayName == "" {
		displayName = pluginID
	}

	statusLabel := theme.Tr("已准备", "Ready")
	statusCol := pal.TextSecondary
	if installed {
		statusLabel = theme.Tr("已安装", "Installed")
		statusCol = pal.Success
	} else if awaiting {
		statusLabel = theme.Tr("待确认", "Pending")
		statusCol = pal.Accent
	}

	cardID := fmt.Sprintf("plugin-card-%d-%d-%s", convID, msgIdx, pluginID)
	cardAttrs := []s.Attr{s.Width(s.Fill), s.Padding(theme.Space12), s.Gap(theme.Space8), s.Overflow(s.Clip), probeSafeTransition(bui.CascadeItemTransition(msgIdx, false))}
	if !theme.GlassShellEnabled() {
		cardAttrs = append(cardAttrs, s.Radius(theme.RadiusLG), s.Background(pal.Paper), s.BorderWidth(1), s.BorderColor(pal.Hairline))
	}
	card := ui.Column().Key(cardID).Style(cardAttrs...)
	if theme.GlassShellEnabled() {
		bui.GroupCardSurface(card)
	}
	bui.Probe(card, "ai-plugin-card")

	card.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Space8), s.Align(s.Center)).Children(func() {
			icons.Draw(icons.Package, theme.IconRow, pal.DuoIconColors(pal.Accent)).Style(s.NoShrink(true))
			ui.Text(displayName).
				Style(s.FontSize(m.font), s.FontWeight(s.Weight(
					theme.WeightTitle)), s.TextColor(pal.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
			ui.Text(statusLabel).
				Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.FontWeight(s.Weight(
					theme.WeightControl)), s.TextColor(statusCol), s.SingleLine(true), s.NoShrink(true))
		})

		if summary != "" {
			ui.Text(summary).
				Style(s.FontSize(theme.FontSmall), s.FixedLineHeight(theme.LineSmall), s.TextColor(pal.TextSecondary), s.Width(s.Fill), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
		}

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End)).Children(func() {
			openIc := icons.ArrowRight
			disabled := bridge == nil || pluginID == ""
			btn := bui.ActionButton(fmt.Sprintf("plugin-card-open-%d", msgIdx), theme.Tr("查看插件", "View Plugin"), &openIc, bui.ButtonAccentOutline, disabled)
			if !disabled {
				btn.OnClick(func() {
					bridge.OpenPluginSettings(pluginID)
				})
			}
		})
	})
}

func (c *Controller) renderPlanCard(pal theme.Palette, m chatMetrics, convID uint64, msgIdx int, plan *model.BatchPlan) {
	cardID := fmt.Sprintf("plan-op-%d-0", msgIdx)
	cardAttrs := []s.Attr{s.Width(s.Fill), s.Padding(theme.Space12), s.Gap(theme.Space8), s.Overflow(s.Clip), probeSafeTransition(bui.CascadeItemTransition(msgIdx, false))}
	if !theme.GlassShellEnabled() {
		cardAttrs = append(cardAttrs, s.Radius(theme.RadiusLG), s.Background(pal.Paper), s.BorderWidth(1), s.BorderColor(pal.Hairline))
	}
	card := ui.Column().Key(cardID).Style(cardAttrs...)
	if theme.GlassShellEnabled() {
		bui.GroupCardSurface(card)
	}
	bui.Probe(card, "ai-plan-card")

	pending := plan.Status == "pending"
	title := plan.Summary
	if len(plan.Ops) > 0 {
		if name, err := noteFilename(plan.Ops[0].Page); err == nil {
			title = filepath.ToSlash(name)
		}
	}
	isCreate := len(plan.Ops) > 0 && plan.Ops[0].Kind == model.PlanOpCreateNote

	badge := theme.Tr("待审阅", "Pending review")
	badgeCol := pal.Accent
	switch plan.Status {
	case "applied":
		badge = theme.Tr("已应用", "Applied")
		badgeCol = pal.Success
	case "rejected":
		badge = theme.Tr("已拒绝", "Rejected")
		badgeCol = pal.TextSecondary
	case "undone":
		badge = theme.Tr("已撤回", "Undone")
		badgeCol = pal.TextSecondary
	case "undo_conflict":
		badge = theme.Tr("撤回冲突", "Undo conflict")
		badgeCol = pal.Danger
	}

	ais := pal.AISurface()
	card.Children(func() {
		topBtn := ui.ButtonBase().Key("plan-open-"+cardID).Style(
			s.Width(s.Fill), s.Padding(theme.Space2, 0), s.Gap(theme.Space6), s.Radius(theme.RadiusSM),
			s.Direction(s.Vertical), s.Align(s.Start), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(ais.HoverBG)),
			s.Pressed(s.Background(ais.SelectedBG)),
		).Label(title)
		bui.AnimateSurfaceColors(topBtn, s.Transparent, s.Transparent, false)
		bui.Probe(topBtn, cardID)
		topBtn.Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Space8), s.Align(s.Center)).Children(func() {
				ui.Text(title).Style(s.FontSize(m.font), s.FontWeight(s.Weight(theme.WeightTitle)), s.TextColor(pal.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
				if isCreate && pending {
					ui.Text(theme.Tr("新建预览", "Create preview")).Style(s.FontSize(theme.FontSmall), s.TextColor(pal.TextSecondary), s.NoShrink(true))
				}
				ui.Text(badge).Style(s.FontSize(theme.FontBody), s.FontWeight(s.Weight(theme.WeightControl)), s.TextColor(badgeCol), s.NoShrink(true))
			})
			if plan.Summary != "" {
				ui.Text(plan.Summary).Style(s.FontSize(m.font), s.TextColor(pal.TextSecondary), s.Width(s.Fill), s.MinWidth(0))
			}
		})
		topBtn.OnClick(func() {
			var linkedPlan *model.BatchPlan
			var host model.WorkspaceHost
			c.mu.Lock()
			if pending {
				linkedPlan = c.linkPlanLocked(convID, msgIdx)
			} else if plan.Status == "applied" && len(plan.Ops) > 0 && c.host != nil {
				host = c.host
			}
			c.mu.Unlock()
			c.previewPlanInEditor(linkedPlan)
			if host != nil {
				if path, exists, err := LocatePlanNote(host, plan.Root, plan.Ops[0].Page); err == nil && exists {
					_ = host.OpenNote(path, 0)
				}
			}
		})

		if plan.Status == "pending" || plan.Status == "applied" {
			ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Space8), s.Align(s.Center), s.Justify(s.End)).Children(func() {
				switch plan.Status {
				case "pending":
					rejIc := icons.Close
					bui.ActionButton(fmt.Sprintf("plan-reject-%d", msgIdx), theme.Tr("拒绝", "Reject"), &rejIc, bui.ButtonSecondary, false).OnClick(func() {
						_ = c.RejectPlan(convID, msgIdx)
					})
					accIc := icons.Check
					bui.ActionButton(fmt.Sprintf("plan-accept-%d", msgIdx), theme.Tr("接受", "Accept"), &accIc, bui.ButtonPrimary, false).OnClick(func() {
						_ = c.AcceptPlan(convID, msgIdx)
					})
				case "applied":
					undoIc := icons.TbReset
					bui.ActionButton(fmt.Sprintf("plan-undo-%d", msgIdx), theme.Tr("撤销", "Undo"), &undoIc, bui.ButtonSecondary, false).OnClick(func() {
						_ = c.UndoPlan(convID, msgIdx)
					})
				}
			})
		}
	})
}

func (c *Controller) renderQuestionCard(pal theme.Palette, m chatMetrics, convID uint64, msgIdx int, qcard *model.QuestionCard) {
	if len(qcard.Questions) == 0 {
		return
	}
	qKey := fmt.Sprintf("q-%d-%d", convID, msgIdx)
	c.mu.Lock()
	st := c.questionUI[qKey]
	if st == nil {
		st = &questionUIState{
			answers:    make(map[int]map[int]bool),
			customText: make(map[int]string),
		}
		c.questionUI[qKey] = st
	}
	if qcard.Submitted {
		st.submitted = true
	}
	qi := st.qi
	if qi >= len(qcard.Questions) {
		qi = len(qcard.Questions) - 1
	}
	st.qi = qi
	dismissed := st.dismissed
	c.mu.Unlock()

	if qcard.Submitted {
		done := ui.Row().Key("ai-q-done-" + qKey).Style(s.Width(s.Fill)).Children(func() {
			ui.Text(theme.Tr("已提交选择", "Response submitted")).Style(s.FontSize(theme.FontBody), s.TextColor(pal.TextSecondary), s.Width(s.Fill), s.MinWidth(0))
		})
		bui.Probe(done, "ai-question-card-done")
		return
	}

	if dismissed {
		qIc := icons.HelpCircle
		bui.ActionButton("ai-question-reopen", theme.Tr("展开待确认问题", "Open question"), &qIc, bui.ButtonSecondary, false).OnClick(func() {
			c.mu.Lock()
			st.dismissed = false
			c.mu.Unlock()
			c.requestRedraw()
		})
		return
	}

	q := qcard.Questions[qi]
	total := len(qcard.Questions)
	last := qi+1 >= total

	cardAttrs := []s.Attr{s.Width(s.Fill), s.Padding(theme.Space12), s.Gap(theme.Space8), probeSafeTransition(bui.CascadeItemTransition(0, false))}
	if !theme.GlassShellEnabled() {
		cardAttrs = append(cardAttrs, s.Radius(theme.RadiusLG), s.Background(pal.Paper), s.BorderWidth(1), s.BorderColor(pal.Hairline))
	}
	card := ui.Column().Key("ai-question-card-"+qKey).Style(cardAttrs...)
	if theme.GlassShellEnabled() {
		bui.GroupCardSurface(card)
	}
	bui.Probe(card, "ai-question-card")

	card.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Space8), s.Align(s.Start)).Children(func() {
			ui.Text(q.Prompt).Style(s.FontSize(m.font), s.FontWeight(s.Weight(theme.WeightTitle)), s.TextColor(pal.Text), s.Grow(1), s.MinWidth(0))
			bui.IconButton(icons.Close, bui.IconButtonOptions{
				ID:       "ai-question-dismiss",
				Label:    theme.Tr("收起问题", "Dismiss question"),
				Size:     theme.IconButtonBox,
				IconSize: theme.IconButtonGlyph,
			}).OnClick(func() {
				c.mu.Lock()
				st.dismissed = true
				c.mu.Unlock()
				c.requestRedraw()
			})
		})

		c.mu.RLock()
		pickedMap := st.answers[qi]
		customVal := st.customText[qi]
		c.mu.RUnlock()

		ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Space4)).Children(func() {
			for idx, opt := range q.Options {
				optID := fmt.Sprintf("ai-question-opt-%d-%d", qi, idx)
				on := pickedMap != nil && pickedMap[idx]
				rowAttrs := []s.Attr{
					s.Width(s.Fill), s.MinHeight(theme.HeightControl), s.Padding(theme.Space6, theme.Space8),
					s.Gap(theme.Space8), s.Align(s.Center), s.Radius(theme.RadiusSM), s.Cursor(s.CursorPointer),
				}
				bg := s.Transparent
				bd := s.Transparent
				if on {
					bg = pal.Selected
					bd = pal.SelectedBorder
				} else {
					rowAttrs = append(rowAttrs, s.Hover(s.Background(pal.Hover)), s.Pressed(s.Background(pal.Selected)))
				}
				row := ui.ButtonBase().Key(optID+"-"+qKey).Style(rowAttrs...).Label(opt.Label)
				bui.AnimateSurfaceColors(row, bg, bd, true)
				bui.TactileCard(row, false, false, on, false)
				bui.Probe(row, optID)
				row.Children(func() {
					indRad := theme.RadiusPill
					if q.MultiSelect {
						indRad = theme.RadiusXS
					}
					indAttrs := []s.Attr{s.Width(16), s.Height(16), s.NoShrink(true), s.Radius(indRad), s.BorderWidth(1), s.BorderColor(pal.BtnBorder), s.Align(s.Center), s.Justify(s.Center)}
					if on {
						indAttrs = append(indAttrs, s.BorderColor(pal.Text), s.Background(pal.Text))
					}
					ind := ui.Box().Style(indAttrs...)
					if on {
						ind.Children(func() {
							if q.MultiSelect {
								icons.DrawAnimated(icons.Check, 12, pal.MinimalIconColors(pal.Paper), on)
							} else {
								ui.Box().Key("qdot-"+optID).Style(s.Width(6), s.Height(6), s.Radius(theme.RadiusPill), s.Background(pal.Paper))
							}
						})
					}
					fg := pal.TextSecondary
					if on {
						fg = pal.Text
					}
					ui.Text(opt.Label).Style(s.FontSize(m.font), s.TextColor(fg), s.Grow(1), s.MinWidth(0))
				})
				optIdx := idx
				row.OnClick(func() {
					c.mu.Lock()
					if st.answers[qi] == nil {
						st.answers[qi] = make(map[int]bool)
					}
					if q.MultiSelect {
						if st.answers[qi][optIdx] {
							delete(st.answers[qi], optIdx)
						} else {
							st.answers[qi][optIdx] = true
						}
					} else {
						st.answers[qi] = map[int]bool{optIdx: true}
						st.customText[qi] = ""
					}
					c.mu.Unlock()
					c.requestRedraw()
				})
			}

			custom := customVal
			frame, _ := bui.TextInput(&custom, bui.TextInputOptions{
				ID:          fmt.Sprintf("ai-q-custom-%s-%d", qKey, qi),
				Placeholder: theme.Tr("其他补充…", "Something else…"),
				Height:      theme.HeightControl,
				OnChange: func(v string) {
					c.mu.Lock()
					st.customText[qi] = v
					if !q.MultiSelect && strings.TrimSpace(v) != "" {
						st.answers[qi] = nil
					}
					c.mu.Unlock()
					c.requestRedraw()
				},
			})
			frame.Style(s.Width(s.Fill), s.Radius(theme.RadiusMD))
			bui.Probe(frame, "ai-question-custom")
		})

		hasAnswer := len(pickedMap) > 0 || strings.TrimSpace(customVal) != ""
		// Wraps in a narrow panel, where the pager and English labels do not share a line.
		footer := ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Space8), s.Align(s.Center), s.Wrap(true))
		footer.Children(func() {
			if total > 1 {
				ui.Row().Style(s.Gap(theme.Space6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					prevBtn := bui.IconButton(icons.ChevronUp, bui.IconButtonOptions{
						ID:       "ai-question-prev",
						Label:    theme.Tr("上一题", "Previous question"),
						Size:     theme.IconButtonBox,
						IconSize: theme.IconButtonGlyph,
						Disabled: qi == 0,
					})
					if qi > 0 {
						prevBtn.OnClick(func() {
							c.mu.Lock()
							st.qi = qi - 1
							c.mu.Unlock()
							c.requestRedraw()
						})
					}
					ui.Textf("%d / %d", qi+1, total).Style(s.FontSize(theme.FontBody), s.TextColor(pal.TextSecondary))
					nextBtn := bui.IconButton(icons.ChevronDown, bui.IconButtonOptions{
						ID:       "ai-question-next",
						Label:    theme.Tr("下一题", "Next question"),
						Size:     theme.IconButtonBox,
						IconSize: theme.IconButtonGlyph,
						Disabled: last,
					})
					if !last {
						nextBtn.OnClick(func() {
							c.mu.Lock()
							st.qi = qi + 1
							c.mu.Unlock()
							c.requestRedraw()
						})
					}
				})
			}

			ui.Row().Style(s.Gap(theme.Space8), s.NoShrink(true), s.Margin(0, 0, 0, s.AutoMargin)).Children(func() {
				bui.BtnSkip("ai-question-skip", bui.PresetOptions{}).OnClick(func() {
					c.mu.Lock()
					delete(st.answers, qi)
					st.customText[qi] = ""
					c.mu.Unlock()
					if !last {
						c.mu.Lock()
						st.qi = qi + 1
						c.mu.Unlock()
						c.requestRedraw()
					} else {
						c.SubmitQuestion(convID, msgIdx, true)
					}
				})
				contLabel := theme.Tr("继续", "Continue")
				contIc := icons.ArrowRight
				if last {
					contLabel = theme.Tr("发送", "Send")
					contIc = icons.Send
				}
				contBtn := bui.ActionButton("ai-question-continue", contLabel, &contIc, bui.ButtonPrimary, !hasAnswer)
				if hasAnswer {
					contBtn.OnClick(func() {
						if !last {
							c.mu.Lock()
							st.qi = qi + 1
							c.mu.Unlock()
							c.requestRedraw()
						} else {
							c.SubmitQuestion(convID, msgIdx, false)
						}
					})
				}
			})
		})
	})
}

func (c *Controller) renderApprovalCard(pal theme.Palette, m chatMetrics, convID uint64, msgIdx int, cardModel *model.ApprovalCard) {
	aKey := fmt.Sprintf("a-%d-%d", convID, msgIdx)
	c.mu.Lock()
	st := c.approvalUI[aKey]
	if st == nil {
		st = &approvalUIState{}
		c.approvalUI[aKey] = st
	}
	if cardModel.Decision != model.ApprovalPending && !cardModel.Failed {
		st.choice = cardModel.Decision
		st.submitted = true
	}
	choice := st.choice
	submitted := st.submitted
	c.mu.Unlock()

	cardAttrs := []s.Attr{s.Width(s.Fill), s.Padding(theme.Space12), s.Gap(theme.Space8), probeSafeTransition(bui.CascadeItemTransition(0, false))}
	if !theme.GlassShellEnabled() {
		cardAttrs = append(cardAttrs, s.Radius(theme.RadiusLG), s.Background(pal.Paper), s.BorderWidth(1), s.BorderColor(pal.Hairline))
	}
	card := ui.Column().Key("ai-approval-card-"+aKey).Style(cardAttrs...)
	if theme.GlassShellEnabled() {
		bui.GroupCardSurface(card)
	}
	bui.Probe(card, "ai-approval-card")

	card.Children(func() {
		ui.Text(cardModel.ToolName).Style(s.FontSize(m.font), s.FontWeight(s.Weight(theme.WeightTitle)), s.TextColor(pal.Text), s.Width(s.Fill), s.MinWidth(0))
		if cardModel.Command != "" {
			ui.Text(cardModel.Command).Style(s.Font(aiResolvedCodeFont()), s.FontSize(theme.FontBody), s.TextColor(pal.TextSecondary), s.Width(s.Fill), s.MinWidth(0))
		}
		if cardModel.Reason != "" {
			ui.Text(cardModel.Reason).Style(s.FontSize(m.font), s.TextColor(pal.TextSecondary), s.Width(s.Fill), s.MinWidth(0))
		}

		renderOpt := func(id, label string, dec model.ApprovalDecision) {
			selected := choice == dec
			rowAttrs := []s.Attr{
				s.Width(s.Fill), s.MinHeight(theme.HeightControl), s.Padding(theme.Space6, theme.Space8),
				s.Gap(theme.Space8), s.Align(s.Center), s.Radius(theme.RadiusSM), s.Cursor(s.CursorPointer),
			}
			bg := s.Transparent
			bd := s.Transparent
			if selected {
				bg = pal.Selected
				bd = pal.SelectedBorder
			} else if !submitted {
				rowAttrs = append(rowAttrs, s.Hover(s.Background(pal.Hover)), s.Pressed(s.Background(pal.Selected)))
			}
			row := ui.ButtonBase().Key(id+"-"+aKey).Style(rowAttrs...).Label(label)
			bui.AnimateSurfaceColors(row, bg, bd, true)
			bui.TactileCard(row, false, false, selected, submitted)
			bui.Probe(row, id)
			if selected {
				bui.Probe(row, "ai-approval-selected-"+string(dec))
			}
			row.Children(func() {
				dotAttrs := []s.Attr{s.Width(16), s.Height(16), s.NoShrink(true), s.Radius(theme.RadiusPill), s.BorderWidth(1), s.BorderColor(pal.BtnBorder), s.Align(s.Center), s.Justify(s.Center)}
				if selected {
					dotAttrs = append(dotAttrs, s.BorderColor(pal.Text), s.Background(pal.Text))
				}
				dot := ui.Box().Style(dotAttrs...)
				if selected {
					dot.Children(func() {
						ui.Box().Style(s.Width(6), s.Height(6), s.Radius(theme.RadiusPill), s.Background(pal.Paper))
					})
				}
				fg := pal.TextSecondary
				if selected {
					fg = pal.Text
				}
				ui.Text(label).Style(s.FontSize(m.font), s.TextColor(fg), s.Grow(1), s.MinWidth(0))
			})
			if !submitted {
				row.OnClick(func() {
					c.mu.Lock()
					st.choice = dec
					c.mu.Unlock()
					c.requestRedraw()
				})
			}
		}

		ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Space4)).Children(func() {
			renderOpt("ai-approval-option-allow", theme.Tr("允许一次", "Allow once"), model.ApprovalAllow)
			renderOpt("ai-approval-option-deny", theme.Tr("拒绝", "Deny"), model.ApprovalDeny)
		})

		if cardModel.Failed && cardModel.ErrorText != "" {
			ui.Text(cardModel.ErrorText).Style(s.FontSize(theme.FontBody), s.TextColor(pal.Danger), s.Width(s.Fill), s.MinWidth(0))
		}

		enabled := choice != model.ApprovalPending && !submitted
		ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Space8), s.Align(s.Center), s.Justify(s.End)).Children(func() {
			skipBtn := bui.BtnSkip("ai-approval-skip", bui.PresetOptions{Disabled: submitted})
			if !submitted {
				skipBtn.OnClick(func() {
					c.mu.Lock()
					st.choice = model.ApprovalSkip
					st.submitted = true
					c.mu.Unlock()
					c.RespondApproval(convID, msgIdx, model.ApprovalDeny)
				})
			}
			var contBtn ui.Element
			if cardModel.Failed {
				contBtn = bui.BtnRetry("ai-approval-continue", bui.PresetOptions{
					Disabled: !enabled,
					Style:    bui.StyleRef(bui.ButtonPrimary),
				})
			} else {
				contIc := icons.ArrowRight
				contBtn = bui.ActionButton("ai-approval-continue", theme.Tr("继续", "Continue"), &contIc, bui.ButtonPrimary, !enabled)
			}
			if !enabled {
				bui.Probe(contBtn, "ai-approval-continue-disabled")
			}
			if enabled {
				contBtn.OnClick(func() {
					c.mu.Lock()
					st.submitted = true
					c.mu.Unlock()
					c.RespondApproval(convID, msgIdx, choice)
				})
			}
		})
	})
}

func (c *Controller) renderTurnError(pal theme.Palette, fullscreen bool) {
	c.mu.RLock()
	st := c.runStateLocked(c.currentID)
	var errText string
	var needSettings bool
	if st != nil {
		errText = st.turnError
		needSettings = st.turnErrorSettings
	}
	c.mu.RUnlock()
	if errText == "" {
		return
	}

	m := chatMetricsFor(fullscreen)
	boxAttrs := []s.Attr{s.Width(s.Fill), s.Padding(theme.Space10, m.padX), s.Gap(theme.Space8), s.Align(s.Start)}
	if fullscreen {
		boxAttrs = append(boxAttrs, s.MaxWidth(theme.AIChatColumnMax), s.Margin(0, s.AutoMargin))
	}
	box := ui.Row().Key("ai-turn-error").Style(boxAttrs...).PassThrough(true)
	box.Children(func() {
		errRadius := theme.RadiusLG
		if theme.GlassShellEnabled() {
			errRadius = theme.RadiusMenuG
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(theme.Space10, theme.Space12), s.Gap(theme.Space6), s.Radius(errRadius), s.Background(pal.DangerSurface), s.BorderWidth(1), s.BorderColor(pal.Danger.Alpha(0.35))).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Space8), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text(theme.Tr("本轮失败原因", "Request failed")).Style(s.FontSize(theme.FontBody), s.FontWeight(s.Weight(theme.WeightTitle)), s.TextColor(pal.Danger), s.Grow(1), s.MinWidth(0))
				bui.IconButton(icons.Close, bui.IconButtonOptions{
					ID:       "ai-chat-error-close",
					Label:    theme.Tr("关闭错误提示", "Dismiss error"),
					Size:     theme.IconButtonBox,
					IconSize: theme.IconButtonGlyph,
				}).OnClick(func() {
					c.mu.Lock()
					c.clearTurnErrorLocked(c.currentID)
					c.mu.Unlock()
					c.requestRedraw()
				})
			})
			ui.Text(errText).Style(s.FontSize(theme.FontBody), s.TextColor(pal.Text), s.Width(s.Fill), s.MinWidth(0))
			if needSettings && c.host != nil {
				slIc := icons.Sliders
				bui.ActionButton("ai-chat-settings", theme.Tr("打开 AI Agent 设置", "Open AI Agent settings"), &slIc, bui.ButtonSecondary, false).OnClick(func() {
					c.host.OpenSettings("ai")
				})
			}
		})
	})
}

func (c *Controller) renderDeferredDraftBanner(pal theme.Palette, fullscreen bool) {
	c.mu.RLock()
	canRestore := !c.isConvStreamingLocked(c.currentID) && c.composerDraftEmptyLocked()
	hasDeferred := false
	for _, d := range c.deferredDrafts {
		if d.Conversation == c.currentID || (c.currentID == 0 && c.hasConvInActiveNotebookLocked(d.Conversation)) {
			hasDeferred = true
			break
		}
	}
	c.mu.RUnlock()
	if !hasDeferred {
		return
	}

	m := chatMetricsFor(fullscreen)
	rowAttrs := []s.Attr{s.Width(s.Fill), s.Padding(theme.Space4, m.padX), s.Gap(theme.Space8), s.Align(s.Center)}
	if fullscreen {
		rowAttrs = append(rowAttrs, s.MaxWidth(theme.AIChatColumnMax), s.Margin(0, s.AutoMargin))
	}
	row := ui.Row().Key("ai-deferred-banner").Style(rowAttrs...).PassThrough(true)
	renderContents := func() {
		ui.Text(theme.Tr("上一条未完成的草稿可恢复。", "An unfinished draft can be restored.")).
			Style(s.FontSize(theme.FontBody), s.TextColor(pal.TextSecondary), s.Grow(1), s.MinWidth(0))
		histIc := icons.History
		btn := bui.ActionButton("ai-restore-draft", theme.Tr("恢复草稿", "Restore draft"), &histIc, bui.ButtonSecondary, !canRestore)
		if !canRestore {
			bui.Tooltip(btn, theme.Tr("回复结束且输入框清空后可恢复。", "Restore when the response ends and the composer is empty."))
		}
		if canRestore {
			btn.OnClick(func() {
				c.restoreDeferredDraft()
			})
		}
	}
	row.Children(func() {
		if theme.GlassShellEnabled() {
			card := ui.Row().Key("ai-deferred-draft-card").Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(theme.Space8), s.Gap(theme.Space8), s.Align(s.Center))
			bui.GroupCardSurface(card).Children(renderContents)
		} else {
			renderContents()
		}
	})
}

func (c *Controller) restoreDeferredDraft() {
	c.mu.Lock()
	if c.isConvStreamingLocked(c.currentID) || !c.composerDraftEmptyLocked() {
		c.mu.Unlock()
		return
	}
	idx := -1
	for i, d := range c.deferredDrafts {
		if d.Conversation == c.currentID || (c.currentID == 0 && c.hasConvInActiveNotebookLocked(d.Conversation)) {
			idx = i
			break
		}
	}
	if idx < 0 {
		c.mu.Unlock()
		return
	}
	d := c.deferredDrafts[idx]
	c.deferredDrafts = append(c.deferredDrafts[:idx], c.deferredDrafts[idx+1:]...)
	if c.currentID == 0 && c.hasConvInActiveNotebookLocked(d.Conversation) {
		c.currentID = d.Conversation
	}
	c.draftText = d.Text
	c.draftRefs = append([]string(nil), d.Refs...)
	c.draftSkills = append([]string(nil), d.Skills...)
	c.draftAttachments = append([]model.Attachment(nil), d.Attachments...)
	c.retryDraft = &d
	c.composerEpoch++
	c.composerSelectEnd = true
	c.saveTabDraftLocked()
	c.persistFailedDraftsLocked()
	c.persistActiveDraftLocked()
	c.mu.Unlock()
	c.requestRedraw()
}
