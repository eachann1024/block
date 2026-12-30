package ai

import (
	"strconv"
	"strings"

	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

type agentPickerState struct {
	index                 agentIndex
	query                 string
	directory             bool
	source                registryAgent
	command, args, access string
	consent               bool
	scroll                ui.ScrollState
}

func (c *Controller) agentLabel(k model.BackendKind) string {
	c.mu.RLock()
	name := strings.TrimSpace(c.backendsCfg.Adapters[string(k)].Name)
	c.mu.RUnlock()
	if name != "" {
		return name
	}
	return backendLabel(k)
}

func (c *Controller) editAgent(k model.BackendKind, src registryAgent) {
	c.mu.Lock()
	p := &c.agentPicker
	opt := c.backendsCfg.Adapters[string(k)]
	p.source = src
	p.consent = false
	p.access = opt.Access
	if p.access == "" && supportsRestrictedACP(k) && !opt.Added {
		p.access = "chat"
	}
	if p.access == "" || !supportsRestrictedACP(k) {
		p.access = "full"
	}
	p.command, p.args = opt.BinaryPath, strings.Join(opt.ACPArgs, "\n")
	c.addAgentKind = k
	c.addAgentName = opt.Name
	if k == "" {
		p.command, p.args = src.draft()
		c.addAgentName = src.Name
	} else if strings.TrimSpace(opt.Name) == "" {
		c.addAgentName = backendLabel(k)
	}
	c.addAgentStatus, c.addAgentHasStatus = c.backendStatuses[k]
	if st, ok := c.statusOverrides[k]; ok {
		c.addAgentStatus, c.addAgentHasStatus = st, true
	}
	c.addAgentModalOpen = true
	c.addAgentProbe = nil
	c.addAgentStep = 2
	c.addAgentErr = ""
	c.addAgentCopiedCmd = ""
	probe := !c.mockResponder && k != "" && !isCustomACP(k)
	c.mu.Unlock()
	if probe {
		c.runAddAgentProbeAsync()
	}
	c.requestRedraw()
}

func (c *Controller) agentDirectory(open bool) {
	p := &c.agentPicker
	p.directory = open
	p.query = ""
	p.scroll = ui.ScrollState{}
	if open {
		c.loadAgentIndex(false)
	}
	c.requestRedraw()
}

func (c *Controller) renderAgentCatalog(u *ui.Context, pal theme.Palette, cfg model.AIBackendsConfig, open *bool) {
	p := &c.agentPicker
	c.mu.RLock()
	index := p.index
	mock := c.mockResponder
	var installed, others []model.BackendKind
	if !p.directory || strings.TrimSpace(p.query) != "" {
		for _, k := range model.AllBackends {
			if k == model.BackendBuiltin || isCustomACP(k) {
				continue
			}
			if c.isCLIDetectedLocked(k) {
				installed = append(installed, k)
			} else {
				others = append(others, k)
			}
		}
	}
	c.mu.RUnlock()
	ui.Row(u).FillWidth().AlignItems(ui.Center).Gap(theme.Space6).Children(func() {
		title := theme.Tr("添加 Agent", "Add agent")
		if p.directory {
			title = theme.Tr("更多 Agent", "More agents")
			if bui.IconButton(u, icons.ChevronLeft, bui.IconButtonOptions{ID: "agent-directory-back", Label: theme.Tr("返回", "Back"), Variant: bui.IconPlain}).Clicked() {
				c.agentDirectory(false)
			}
		}
		ui.Text(u, title).FontSize(theme.FontHeading).FontWeight(theme.WeightTitle).TextColor(pal.Text).Grow(1).MinWidth(0)
		term := icons.ToolTerminal
		if bui.ActionButton(u, "agent-manual", theme.Tr("手动添加", "Add manually"), &term, bui.ButtonGhost, false).Clicked() {
			c.editAgent("", registryAgent{})
		}
		if bui.IconButton(u, icons.Close, bui.IconButtonOptions{ID: "ai-add-agent-close", Label: theme.Tr("关闭", "Close"), Variant: bui.IconPlain}).Clicked() {
			*open = false
		}
	})
	placeholder := theme.Tr("搜索本机和 ACP 目录", "Search local and ACP agents")
	well, in := bui.InputWell(u, "agent-search-well", theme.Space12, theme.Space12, func() ui.Element {
		icons.Draw(u, icons.FindSearch, theme.IconRow, pal.DuoIconColors(pal.TextSecondary))
		return ui.TextInputBase(u.Key("agent-search"), &p.query).Label(placeholder).Placeholder(placeholder).FontSize(theme.FontBody).TextColor(pal.Text).PlaceholderColor(pal.Placeholder).OnTextKey(bui.TakeHostChord)
	})
	bui.StyleInputFrame(well.FillWidth().Height(36).Gap(theme.Space8).Radius(theme.RadiusMD), in, theme.RadiusMenuG)
	bui.InputEditMenu(in)
	if in.Changed() {
		p.scroll = ui.ScrollState{}
		if strings.TrimSpace(p.query) != "" && !index.failed {
			c.loadAgentIndex(false)
		}
	}
	q := strings.ToLower(strings.TrimSpace(p.query))
	matches := func(label string) bool { return strings.Contains(strings.ToLower(label), q) }
	width, height := u.Size()
	columns := 2
	if width < 570 {
		columns = 1
	}
	showMore := !p.directory && q == ""
	maxHeight := min(float32(530), max(150, height-170))
	if showMore {
		maxHeight -= 74
	}
	bui.Scroll(u.Key("agent-results"), &p.scroll).FillWidth().MaxHeight(maxHeight).Children(func() {
		ui.Column(u).FillWidth().Gap(theme.Space16).Children(func() {
			count := 0
			heading := func(name string, n int, refresh bool, registry bool) {
				ui.Row(u).FillWidth().Gap(theme.Space6).AlignItems(ui.Center).Children(func() {
					ui.Text(u, name).FontSize(theme.FontBody).FontWeight(theme.WeightTitle).TextColor(pal.Text)
					bui.CountTag(u, strconv.Itoa(n), false)
					ui.Box(u).Grow(1)
					if refresh {
						icon := icons.Refresh
						id, label := "ai-add-agent-rescan", theme.Tr("重检", "Rescan")
						if registry {
							id, label = "agent-directory-refresh", theme.Tr("刷新", "Refresh")
						}
						if bui.SettingsTextAction(u, id, label, &icon).Clicked() {
							if registry {
								c.loadAgentIndex(true)
							} else if !mock {
								c.probeAllBackendsAsync()
							}
						}
					}
				})
			}
			section := func(ks []model.BackendKind, title string, detected bool) {
				filtered := ks[:0]
				for _, k := range ks {
					alias := string(k) + " " + backendLabel(k) + " " + cfg.Adapters[string(k)].Name
					if k == model.BackendCursor {
						alias += " cursor grok xai"
					}
					if matches(alias) {
						filtered = append(filtered, k)
					}
				}
				if len(filtered) == 0 {
					return
				}
				count += len(filtered)
				ui.Column(u).FillWidth().Gap(theme.Space8).Children(func() {
					heading(title, len(filtered), detected || len(installed) == 0, false)
					for i := 0; i < len(filtered); i += columns {
						ui.Row(u).FillWidth().Gap(theme.Space10).Children(func() {
							for j := 0; j < columns; j++ {
								if i+j >= len(filtered) {
									ui.Box(u).Grow(1).Basis(0)
									continue
								}
								k := filtered[i+j]
								added := cfg.Adapters[string(k)].Added
								id := "ai-agent-driver-" + backendProbeSuffix(k)
								btn := ui.ButtonBase(u.Key(id)).Grow(1).Basis(0).MinWidth(0).Height(48).PaddingX(theme.Space12).Gap(theme.Space10).AlignItems(ui.Center).Radius(theme.RadiusLG).Label(backendLabel(k)).Cursor(ui.CursorPointer)
								bg, bd := pal.Paper, pal.Hairline
								if btn.Hovered() {
									bg = pal.Paper.Mix(pal.Accent, .05)
									bd = pal.Accent
								}
								if btn.Pressed() {
									bg = pal.Selected
								}
								bui.AnimateSurfaceColors(btn, bg, bd, true)
								bui.Probe(btn, id)
								btn.Children(func() {
									tint := pal.AgentMark(string(k))
									icons.Brand(u, k, 20, tint)
									bui.FadeText(u, backendLabel(k)).Grow(1).MinWidth(0).TextColor(pal.Text).FontSize(theme.FontBody).FontWeight(theme.WeightControl)
									ui.Row(u).AlignItems(ui.Center).Gap(theme.Space4).Children(func() {
										status, col := theme.Tr("安装", "Install"), pal.TextSecondary
										if added {
											status = theme.Tr("已添加", "Added")
											icons.Draw(u, icons.Check, theme.IconMicro, pal.DuoIconColors(pal.Success))
										} else if detected {
											status = theme.Tr("添加", "Add")
											col = pal.Accent
											icons.Draw(u, icons.Plus, theme.IconMicro, pal.DuoIconColors(col))
										}
										ui.Text(u, status).SingleLine().FontSize(theme.FontSmall).TextColor(col)
									})
								})
								if btn.Clicked() {
									c.editAgent(k, registryAgent{})
								}
							}
						})
					}
				})
			}
			section(installed, theme.Tr("已安装", "Installed"), true)
			section(others, theme.Tr("其他 Agent", "Other agents"), false)
			if showMore {
				return
			}
			var results []registryAgent
			for _, a := range index.entries {
				if matches(a.Name + " " + a.ID + " " + a.Description) {
					results = append(results, a)
				}
			}
			if p.directory || len(results) > 0 || index.failed || index.loading {
				ui.Column(u).FillWidth().Gap(theme.Space6).Children(func() {
					heading("ACP Registry", len(results), true, true)
					if status := agentIndexStatus(index); status != "" {
						ui.Text(u, status).FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
					}
					for _, a := range results {
						row := ui.ButtonBase(u.Key("registry-"+a.ID)).FillWidth().MinHeight(52).Padding(theme.Space6, theme.Space8).AlignItems(ui.Center).Gap(theme.Space12).Radius(theme.RadiusMD).Label(a.Name).Cursor(ui.CursorPointer)
						bui.ChoiceRowSurface(row, false, row.Hovered(), row.Pressed(), false)
						row.Children(func() {
							icons.RegistryMark(u, a.ID, 20, pal.AgentMark(a.ID))
							ui.Column(u).Grow(1).MinWidth(0).Gap(theme.Space2).Children(func() {
								bui.FadeText(u, a.Name).FillWidth().FontSize(theme.FontBody).FontWeight(theme.WeightControl).TextColor(pal.Text)
								bui.FadeText(u, a.Description).FillWidth().FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
							})
							ui.Text(u, theme.Tr("查看", "View")).FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
							icons.Draw(u, icons.ChevronRight, theme.IconMicro, pal.DuoIconColors(pal.TextSecondary))
						})
						if row.Clicked() {
							c.editAgent("", a)
						}
					}
				})
			}
			if count+len(results) == 0 && !index.loading && !index.failed {
				bui.EmptyList(u, theme.Tr("无匹配项", "No matches"), 64)
			}
		})
	})
	if showMore {
		more := ui.ButtonBase(u.Key("agent-directory")).FillWidth().MinHeight(62).Padding(theme.Space10, theme.Space12).Radius(theme.RadiusLG).Gap(theme.Space12).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(theme.Tr("更多 Agent", "More agents"))
		bg := pal.AISurface().RailBG
		if more.Hovered() {
			bg = pal.Selected
		}
		more.Background(bg)
		bui.Probe(more, "agent-directory")
		more.Children(func() {
			ui.Row(u).AlignItems(ui.Center).Children(func() {
				for _, id := range []string{"gemini", "kiro", "minimax-code"} {
					ui.Box(u).Size(28, 28).Center().Margin(0, -theme.Space4, 0, 0).Radius(theme.RadiusPill).Border(1, pal.Hairline).Background(pal.Paper).Children(func() { icons.RegistryMark(u, id, 16, pal.AgentMark(id)) })
				}
			})
			ui.Column(u).Grow(1).MinWidth(0).Gap(theme.Space2).Children(func() {
				ui.Text(u, theme.Tr("更多 Agent", "More agents")).FontSize(theme.FontBody).TextColor(pal.Text).FontWeight(theme.WeightTitle)
				ui.Text(u, theme.Tr("ACP 第三方目录", "Third-party ACP registry")).FontSize(theme.FontSmall).TextColor(pal.TextSecondary)
			})
			icons.Draw(u, icons.ChevronRight, theme.IconAction, pal.DuoIconColors(pal.TextSecondary))
		})
		if more.Clicked() {
			c.agentDirectory(true)
		}
	}

}

func (c *Controller) renderAgentAccess(u *ui.Context, pal theme.Palette, k model.BackendKind) {
	p := &c.agentPicker
	ui.Column(u).FillWidth().Gap(theme.Space8).Children(func() {
		ui.Text(u, theme.Tr("权限", "Access")).FontSize(theme.FontBody).FontWeight(theme.WeightTitle).TextColor(pal.Text)
		limited := supportsRestrictedACP(k)
		if limited {
			for _, item := range []struct{ key, label, hint string }{
				{"chat", theme.Tr("仅对话", "Chat only"), theme.Tr("可发附件，禁用笔记工具。", "Attachments allowed. No note tools.")},
				{"notes", theme.Tr("当前笔记本", "This notebook"), theme.Tr("可搜索、读取和直接修改笔记。", "Search, read and edit notes.")},
				{"full", theme.Tr("本机完整权限", "Full local access"), theme.Tr("也可访问其他文件和终端。", "Also grants file and terminal access outside this notebook.")},
			} {
				selected := p.access == item.key
				id := "agent-access-" + item.key
				row, activated := bui.ChoiceRow(u, bui.ChoiceRowOptions{
					ID: id, Label: item.label, Selected: selected, Radio: true,
				}, func(_ bool) {
					ui.Column(u).Grow(1).MinWidth(0).Gap(theme.Space2).Children(func() {
						ui.Text(u, item.label).FontSize(theme.FontBody).FontWeight(theme.WeightControl).TextColor(pal.Text)
						ui.Text(u, item.hint).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary)
					})
				})
				row.MinHeight(54).Gap(theme.Space12).Padding(theme.Space8, theme.Space12).Radius(theme.RadiusLG)
				if !selected {
					row.Border(1, pal.Hairline)
				}
				if activated {
					p.access = item.key
					p.consent = false
				}
			}
		} else {
			ui.Text(u, theme.Tr("Agent 不受 Block 限制，可读写笔记本外文件、执行命令和联网。", "Unrestricted. Can read and write outside this notebook, run commands and go online.")).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary)
		}
		if p.access == "full" {
			bui.Checkbox(u, "agent-consent", theme.Tr("我信任并授予完整本机权限", "I trust this app with full local access"), &p.consent, false)
		}
	})
}

func (c *Controller) renderManualCommand(u *ui.Context, pal theme.Palette) {
	p := &c.agentPicker
	if p.source.ID != "" {
		ui.Row(u).FillWidth().AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
			icons.RegistryMark(u, p.source.ID, 20, pal.AgentMark(p.source.ID))
			bui.FadeText(u, p.source.Name).Grow(1).MinWidth(0).FontSize(theme.FontBody).FontWeight(theme.WeightTitle).TextColor(pal.Text)
			link := icons.LinkOpen
			if bui.SettingsTextAction(u, "agent-source", theme.Tr("来源", "Source"), &link).Clicked() {
				c.openAIExternalURL(p.source.source())
			}
		})
	}
	hint := theme.Tr("本机 ACP 命令。参数勿加引号或密钥。", "Local ACP command. No quotes or keys in arguments.")
	if p.command == "npx" {
		hint = theme.Tr("npx 将下载并运行第三方包，请先核对来源和版本。", "Verify source and version before npx downloads and runs this third-party package.")
	} else if p.source.ID != "" {
		hint = theme.Tr("先安装并登录，再核对命令。", "Install, sign in, then check the command.")
	}
	ui.Text(u, hint).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary)
	ui.Column(u).FillWidth().Gap(theme.Space6).Children(func() {
		label := theme.Tr("可执行文件", "Executable")
		ui.Text(u, label).FontSize(theme.FontBody).TextColor(pal.TextSecondary)
		frame, in := bui.TextInput(u, &p.command, bui.TextInputOptions{ID: "agent-command", Label: label, Placeholder: theme.Tr("命令或绝对路径", "Command or absolute path"), Height: theme.HeightControl})
		frame.FillWidth().MinWidth(0)
		if in.Changed() {
			p.consent = false
		}
	})
	ui.Column(u).FillWidth().Gap(theme.Space6).Children(func() {
		label := theme.Tr("参数（每行一个）", "Arguments (one per line)")
		ui.Text(u, label).FontSize(theme.FontBody).TextColor(pal.TextSecondary)
		in := bui.TextArea(u, &p.args, bui.TextAreaOptions{ID: "agent-args", Label: label, Placeholder: "acp", Height: 80}).FillWidth().MinWidth(0)
		if in.Changed() {
			p.consent = false
		}
	})
}
