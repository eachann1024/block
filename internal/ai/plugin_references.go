package ai

import (
	"encoding/json"
	"slices"
	"strings"

	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

// Refs travel together through tab drafts, retry, notebook switches and chat
// history. NUL cannot start a file name, so older readers fail closed.
const pluginRefPrefix = "\x00plugin-reference:"

func pluginReference(value string) (model.PluginReference, bool) {
	var r model.PluginReference
	data, ok := strings.CutPrefix(value, pluginRefPrefix)
	if !ok || json.Unmarshal([]byte(data), &r) != nil || r.PluginID == "" || r.ID == "" || r.Title == "" || r.Preview == "" {
		return model.PluginReference{}, false
	}
	return r, true
}

func hasReference(refs []string, ref model.PluginReference) bool {
	for _, value := range refs {
		if r, ok := pluginReference(value); ok && r.PluginID == ref.PluginID && r.ID == ref.ID {
			return true
		}
	}
	return false
}

type referenceMenu struct {
	revision     uint64
	conversation uint64
	epoch        int
	items        []model.PluginReference
	scroll       ui.ScrollState
	focus        ui.Handle
}

func (c *Controller) renderReferenceMenu(u *ui.Context, pal theme.Palette, busy bool, refs []string) {
	c.mu.RLock()
	source, ok := c.pluginBridge.(interface {
		AIReferences() []model.PluginReference
	})
	menu := c.referenceMenu
	valid := menu != nil && c.currentID == menu.conversation && c.composerEpoch == menu.epoch
	c.mu.RUnlock()
	var revision uint64
	if revisions, ok := source.(interface{ AIReferenceRevision() uint64 }); ok {
		revision = revisions.AIReferenceRevision()
	}
	var items []model.PluginReference
	if ok {
		items = source.AIReferences()
	}
	closeMenu := func() {
		c.mu.Lock()
		c.referenceMenu = nil
		c.mu.Unlock()
	}
	if menu != nil && (busy || !valid || menu.revision != revision || !slices.Equal(menu.items, items)) {
		closeMenu()
		if valid && menu.focus.FocusWithin(u) {
			c.composerHandle.Focus()
		}
		menu = nil
	}
	if len(items) == 0 {
		return
	}
	label := theme.Tr("引用", "Reference")
	btn := bui.IconButton(u, icons.Quote, bui.IconButtonOptions{
		ID: "ai-plugin-reference", Label: label, Tooltip: label, TooltipAbove: true,
		Size: theme.AIComposerActionSize, IconSize: theme.IconInline, Active: menu != nil, Disabled: busy,
	})
	if btn.Clicked() && !busy {
		c.mu.Lock()
		if menu == nil {
			menu = &referenceMenu{revision: revision, conversation: c.currentID, epoch: c.composerEpoch, items: items}
			c.deckOpen, c.historyOpen, c.pickerDismissed = false, false, true
		} else {
			menu = nil
		}
		c.referenceMenu = menu
		c.mu.Unlock()
	}
	if menu == nil {
		return
	}
	bui.FloatingMenuPanel(u, bui.FloatingMenuPanelOptions{
		ID: "ai-plugin-reference-menu", Spec: bui.PlaceAbove(btn.Bounds()).WithAlignX(bui.AlignX{Kind: bui.AlignRight}),
		Width: bui.MenuPx(theme.AIPanelDefaultWidth), MaxHeightCap: bui.MenuPx(320), Role: ui.RoleMenu,
		Focusable: true, AutoFocus: true, OnClose: func() {
			closeMenu()
			c.composerHandle.Focus()
		},
	}, func(panel ui.Element, layout bui.FloatingMenuLayout) {
		panel.Bind(&menu.focus)
		panel.Children(func() {
			bui.Scroll(u, &menu.scroll).FillWidth().MaxHeight(layout.InnerMaxHeight).Children(func() {
				ui.Column(u).FillWidth().Gap(theme.Space2).Children(func() {
					selectedRefs := make(map[[2]string]bool, len(refs))
					for _, value := range refs {
						if ref, ok := pluginReference(value); ok {
							selectedRefs[[2]string{ref.PluginID, ref.ID}] = true
						}
					}
					for _, ref := range menu.items {
						key := "ai-ref-" + ref.PluginID + "/" + ref.ID
						selected := selectedRefs[[2]string{ref.PluginID, ref.ID}]
						row := ui.ButtonBase(u.Key(key)).FillWidth().Padding(theme.Space8, theme.Space12).Gap(theme.Space6).
							Disabled(selected).Label(ref.Title).Description(ref.PluginID + "\n" + ref.Preview)
						bui.ListRowSurface(row, selected, row.Hovered())
						bui.Probe(row, key)
						row.Children(func() {
							ui.Column(u).Grow(1).MinWidth(0).Gap(theme.Space2).Children(func() {
								ui.Text(u, ref.Title).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).FontWeight(theme.WeightControl).TextColor(pal.Text)
								ui.Text(u, ref.PluginID+"/"+ref.ID).FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).TextColor(pal.TextSecondary)
								ui.Text(u, ref.Preview).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).TextColor(pal.Text)
							})
							if selected {
								bui.MenuCheck(u, pal.Paper)
							}
						})
						if row.Clicked() && !selected && slices.Contains(source.AIReferences(), ref) {
							c.addPluginReference(menu, ref)
						}
					}
				})
			})
		})
	})
}

func (c *Controller) addPluginReference(menu *referenceMenu, ref model.PluginReference) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.referenceMenu != menu || menu.conversation != c.currentID || menu.epoch != c.composerEpoch ||
		!slices.Contains(menu.items, ref) || hasReference(c.draftRefs, ref) {
		return
	}
	data, err := json.Marshal(ref)
	if err != nil {
		return
	}
	c.draftRefs = append(c.draftRefs, pluginRefPrefix+string(data))
	c.referenceMenu = nil
	c.saveTabDraftLocked()
	c.persistActiveDraftLocked()
	c.composerHandle.Focus()
}
