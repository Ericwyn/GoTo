package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/desktop/uikit"
)

// This file draws the open-tab strip above the workspace and the "Open Tabs"
// menu that lists every open request/document for this project. Tabs keep direct
// click switching plus a per-tab close button; right-clicking a tab opens a
// VSCode-like close menu for that tab, and the menu offers a full list with
// switch/close and the close-current/others/all actions.

// tabDisplayLabel is the visible label of a tab: the request name, prefixed by
// its HTTP method when known. Dirty tabs add a visible marker.
func tabDisplayLabel(tab *Tab) string {
	if tab == nil {
		return ""
	}
	label := tab.Title
	if tab.Kind == "request" && tab.Method != "" {
		label = tab.Method + " " + tab.Title
	}
	if tab.Dirty {
		label += " •"
	}
	return label
}

// tabStripMethodColor colors the protocol tag. WebSocket tabs use the neutral
// text color instead of the unknown-method faint gray, so the WS tag stays
// readable beside HTTP method tags.
func tabStripMethodColor(tab *Tab, p uikit.Palette) ui.Color {
	if isWebSocketTab(tab) {
		return wsTabTagColor(p)
	}
	return uikit.MethodColor(tab.Method, p)
}

// tabBar draws the horizontally scrolling tab strip with a trailing "Open Tabs"
// menu, so a narrow window never squeezes the URL/editor area and the active tab
// stays reachable.
func (a *App) tabBar(c *ui.Context, t *ui.Theme, ps *projectState) {
	p := uikit.PaletteFor(t)
	stripHeight := uikit.TabHeight
	for _, tab := range ps.tabs {
		if tab.renaming {
			stripHeight = max(stripHeight, tabRenameHeight(c, tab)+2)
		}
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Padding(0, 8).
		Background(p.BG).BorderWidth(0, 0, 1, 0).BorderColor(p.Hairline).Children(func() {
		uikit.TabScroll(c, t, func() {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Role(ui.RoleTabList).Children(func() {
				for _, tab := range ps.tabs {
					a.tabItem(c, t, ps, tab)
				}
			})
		}, stripHeight)
		a.openedMenu(c, t, ps)
	})
}

// tabItem uses the shared themed tab while preserving protocol colors and
// the workspace's rename, close and context-menu behavior.
func (a *App) tabItem(c *ui.Context, t *ui.Theme, ps *projectState, tab *Tab) {
	p := uikit.PaletteFor(t)
	if tab.renaming {
		a.tabRenameField(c, p, tab)
		return
	}
	spec := uikit.TabSpec{Title: tab.Title, Active: ps.activeTab() == tab, Dirty: tab.Dirty}
	if tab.Kind == "request" {
		spec.Method = tab.Method
		color := tabStripMethodColor(tab, p)
		spec.MethodColor = &color
	}
	uikit.TabItemWithActions(c, p, "tab:"+tabIdentity(tab), spec,
		translate(a.msg().CloseTabTip, tabIdentity(tab)), uikit.TabItemActions{
			OnActivate: func() { ps.activateTab(tab) },
			OnClose:    func() { a.startClose(ps, []*Tab{tab}) },
			OnDoubleClick: func() {
				if err := beginTabRename(ps, tab); err != nil {
					a.status = err.Error()
				}
			},
			OnMiddleClick: func() { a.startClose(ps, []*Tab{tab}) },
			OnContextMenu: func(m *ui.Menu) { a.tabContextMenu(m, ps, tab) },
		})
}

// tabContextMenu fills a tab's right-click menu with the VSCode-like close
// actions. The menu targets tab explicitly instead of the active tab, so it
// stays correct when opened by keyboard on a tab that is not active; the
// pointer path already activates the tab before the menu opens. Actions that
// would do nothing are disabled rather than hidden, so the menu keeps a stable
// shape. Every close goes through startClose, so dirty tabs still pause for
// Save/Discard/Cancel.
func (a *App) tabContextMenu(m *ui.Menu, ps *projectState, tab *Tab) {
	ps.activateTab(tab)
	msgs := a.msg()
	i := ps.indexOfTab(tab)
	if tab.Kind == "request" && !isWebSocketTab(tab) {
		if m.Item(a.batchMsg().MenuItem).Chosen() {
			a.openBatch(tab)
		}
		m.Separator()
	}
	if m.Item(msgs.CloseTabMenu).Chosen() {
		a.startClose(ps, []*Tab{tab})
	}
	if m.Item(msgs.CloseOthers).Disabled(len(ps.tabs) <= 1).Danger().Chosen() {
		a.closeOthers()
	}
	if m.Item(msgs.CloseRight).Disabled(i < 0 || i >= len(ps.tabs)-1).Danger().Chosen() {
		a.closeRight(ps, tab)
	}
	if m.Item(msgs.CloseAll).Danger().Chosen() {
		a.closeAll()
	}
}

// tabRenameField draws the in-place rename editor over a tab: the method tag
// stays, the title becomes a text field bound to the tab's rename draft. Enter
// saves and Esc cancels; blur and pointer exit save after the full frame.
func (a *App) tabRenameField(c *ui.Context, p uikit.Palette, tab *Tab) {
	fontSize := uikit.UIFontSize(c, 13)
	height := tabRenameHeight(c, tab)
	ui.Row(c).Key("tab:"+tabIdentity(tab)).Height(max(uikit.TabHeight, height+2)).Radius(8).Padding(0, 6).Gap(4).
		AlignItems(ui.Center).MaxWidth(180).Background(p.BG).Children(func() {
		if tab.Kind == "request" && tab.Method != "" {
			ui.Text(c, tab.Method).Font("monospace").FontWeight(700).FontSize(11).
				TextColor(tabStripMethodColor(tab, p)).Width(38).SingleLine()
		}
		// Default TextInput padding overflows a 24 DIP tab field. Reserve
		// room for the actual font line and center it with explicit insets.
		in := ui.TextInput(c, &tab.renameText).Grow(1).MinWidth(0).Height(height).Padding(2, 6).FontSize(fontSize).AutoFocus().Bind(&tab.renameInput)
		if in.Changed() {
			tab.renameSaveAttempted = false
		}
		in.PointerPosition()
		in.Hovered()
		if in.Focused() && in.Pressed() {
			tab.renameSaveAttempted = false
		}
		in.Label(a.msg().Rename)
		in.OnShortcut(0, ui.KeyEscape, func() { cancelTabRename(tab) })
		if in.Submitted() {
			a.saveTabRename(tab)
		}
	})
}

// Measure the actual title with the input's font, not a fixed 24 DIP box or
// rich spans over a different base size. CJK fallback can have taller metrics.
func tabRenameHeight(c *ui.Context, tab *Tab) float32 {
	_, h := ui.ShapeText(tab.renameText+"Ag中文", ui.Font{Family: c.Theme().Font, Size: uikit.UIFontSize(c, 13)}, 0).Size()
	return max(float32(24), h+6)
}

// openedMenu draws the "Open Tabs" menu button. It lists each open tab with
// Switch/Close and the bulk close actions, and also provides a discoverable
// home for closing when many tabs are open. With only one or two tabs the strip
// itself reaches everything, so the menu is not rendered at all.
func (a *App) openedMenu(c *ui.Context, t *ui.Theme, ps *projectState) {
	if len(ps.tabs) <= 2 {
		return
	}
	labels := uniqueTabLabels(ps)
	msgs := a.msg()
	uikit.MenuButton(c, fmt.Sprintf(msgs.OpenTabsMenu, len(ps.tabs)), func(m *ui.Menu) {
		for i, tab := range ps.tabs {
			label := labels[i]
			activeTab := ps.tabs[ps.active]
			m.Submenu(label, func(sm *ui.Menu) {
				if sm.Item(msgs.SwitchTab).Checked(tab == activeTab).Chosen() {
					ps.activateTab(tab)
				}
				if sm.Item(msgs.CloseTabMenu).Chosen() {
					a.startClose(ps, []*Tab{tab})
				}
			})
		}
		m.Separator()
		if m.Item(msgs.CloseCurrent).Chosen() {
			a.closeCurrent()
		}
		if m.Item(msgs.CloseOthers).Danger().Chosen() {
			a.closeOthers()
		}
		if m.Item(msgs.CloseAll).Danger().Chosen() {
			a.closeAll()
		}
	})
}

// uniqueTabLabels returns one menu label per tab, disambiguating duplicate
// names with a numeric suffix so every menu entry can be chosen unambiguously.
func uniqueTabLabels(ps *projectState) []string {
	labels := make([]string, len(ps.tabs))
	seen := map[string]int{}
	for i, tab := range ps.tabs {
		base := tabDisplayLabel(tab)
		seen[base]++
		if n := seen[base]; n > 1 {
			base = fmt.Sprintf("%s (%d)", base, n)
		}
		labels[i] = base
	}
	return labels
}

// saveTabRename makes errors visible without retrying a failed disk write on
// every frame. Re-entering or editing the input permits another attempt.
func (a *App) saveTabRename(tab *Tab) {
	tab.renameSaveAttempted = true
	if err := a.ps.commitTabRename(tab); err != nil {
		a.status = err.Error()
	} else {
		a.status = ""
	}
}

// finishTabRenames runs after overlays and later-built content have updated
// focus. Pointer-only exits are intentional, but a drag selection or an active
// input-method composition must finish before the editor can disappear.
func (a *App) finishTabRenames(c *ui.Context) {
	if a.ps == nil {
		return
	}
	for _, tab := range a.ps.tabs {
		if !tab.renaming {
			continue
		}
		in := c.Resolve(tab.renameInput)
		if !in.Valid() {
			continue
		}
		focused := tab.renameInput.Focused(c)
		if focused && !tab.renameHadFocus {
			tab.renameHadFocus = true
		}
		if focused && in.Hovered() && !tab.renameExitPending {
			tab.renameSaveAttempted = false
		}
		x, y, over := in.PointerPosition()
		// Local coordinates change when the tab strip resizes during editing.
		// Compare window positions so layout alone never masquerades as a move.
		x, y = in.LocalToWindow(x, y)
		moved := tab.renamePointerKnown && (x != tab.renamePointerX || y != tab.renamePointerY)
		tab.renamePointerKnown, tab.renamePointerX, tab.renamePointerY = true, x, y
		if !tab.renameHadFocus {
			continue
		}
		if !focused || in.PressedOutside() || moved && !over {
			tab.renameExitPending = true
		}
		if over && focused && !in.PressedOutside() {
			tab.renameExitPending = false
		}
		_, _, dragging := in.Dragged()
		if !tab.renameExitPending || in.Composing() || dragging || tab.renameSaveAttempted {
			continue
		}
		a.saveTabRename(tab)
		c.Invalidate()
	}
}
