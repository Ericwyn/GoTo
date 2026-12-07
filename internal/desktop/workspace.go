package desktop

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
	"github.com/Ericwyn/goto/internal/desktop/uikit"
)

// workspace draws the right side: the project/environment bar and the open tabs
// with their editor and response. A project window always has a loaded project.
func (a *App) workspace(c *ui.Context, t *ui.Theme) {
	ps := a.ps
	m := a.msg()
	p := uikit.PaletteFor(t)
	ui.Column(c).Grow(1).FillHeight().MinWidth(0).Background(p.BG).Children(func() {
		if ps == nil {
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, m.NoProjectLoaded).TextColor(p.Muted)
			})
			return
		}
		a.workspaceHeader(c, t, ps)
		a.tabsAndEditor(c, t, ps)
		a.fileSyncModal(c, t, ps)
	})
}

// workspaceHeader is the top bar (§2). It holds exactly three groups: the
// project name with its switch dropdown on the left; the environment selector in
// the middle-right; and the single new-entry drop-down at the far right. U26
// removed the separate "New Request" pill, so the icon-only new menu is the one
// creation entry; it still carries every original action and the ⌘T shortcut.
// The project path line and the old flat row of six buttons are gone — every
// secondary action now lives in a menu.
func (a *App) workspaceHeader(c *ui.Context, t *ui.Theme, ps *projectState) {
	m := a.msg()
	p := uikit.PaletteFor(t)
	left, right := windowDragInsets(c, a.sidebarHidden)
	ui.Row(c).Padding(8, right, 8, left).Gap(6).AlignItems(ui.Center).Height(a.workbenchHeaderHeight(c)+1).Shrink(0).Label("workspace-header").
		Background(p.BG).BorderWidth(0, 0, 1, 0).BorderColor(p.Hairline).Children(func() {
		// Left: project name + switch dropdown, followed immediately by the
		// active request/document path (U32). Fixed chrome controls refuse to
		// shrink so narrow windows truncate headerPath first.
		uikit.MenuButton(c, ps.name(), func(mm *ui.Menu) { a.buildProjectMenu(c, mm, ps) }).Shrink(0)
		a.headerPath(c, t, ps)
		windowDragSpacer(c, 8)
		// Export precedes the environment selector so it reads as a project
		// action rather than a trailing control wedged beside the new menu.
		if tab := ps.activeTab(); tab != nil && tab.Kind == "request" && tab.Entry != nil && !isWebSocketTab(tab) {
			im := a.interopMsg()
			if headerActionButton(c, p, im.ExportHeaderButton, im.ExportHeaderTooltip, false).Clicked() {
				a.OpenExportCURLForActiveRequest()
			}
		}
		// Environment area: a fixed single-line label (never wraps) + selector.
		// Saving lives beside Send in the editor.
		ui.Text(c, m.EnvLabel).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted).SingleLine().Width(32).Shrink(0)
		a.envMenu(c, ps)
		if !ps.canEditEnv() {
			ui.Text(c, m.SelectEnvHint).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Faint).SingleLine().Shrink(0)
		}
		// Far right: the one new-entry drop-down. The icon-only trigger keeps
		// the original menu, its keyboard model and its drawn popover; the
		// accessible name and the shortcut stay discoverable on hover.
		newMenuButton(c, p, m.NewRequest, m.NewRequest+" ⌘T",
			func(mm *ui.Menu) { a.buildNewMenu(mm, ps) }).Shrink(0)
	})
}

// buildProjectMenu fills the project switcher menu (§2).
func (a *App) buildProjectMenu(c *ui.Context, mm *ui.Menu, ps *projectState) {
	m := a.msg()
	if mm.Item(m.OpenProject).Chosen() {
		a.openProjectPicker()
	}
	if mm.Item(m.NewDoc).Chosen() {
		if de, err := ps.newDoc(); err != nil {
			a.status = translate(m.NewDocFailed, err.Error())
		} else {
			a.status = translate(m.Created, de.RelPath)
		}
	}
	tab := ps.activeTab()
	canMove := tab != nil && tab.Kind == "request"
	if mm.Item(m.MoveEllipsis).Disabled(!canMove).Chosen() {
		a.openMove(tab)
	}
	a.BuildInteropProjectMenuItems(c, mm)
	a.BuildSnippetProjectMenuItems(mm)
	a.BuildSDKProjectMenuItems(mm)
	a.BuildOpenAPIProjectMenuItems(c, mm)
	a.BuildRunnerProjectMenuItems(mm)
	a.BuildMockProjectMenuItems(mm)
	a.BuildPerformanceProjectMenuItems(mm)
	mm.Separator()
	a.BuildIdentityManagementMenuItems(mm, tab)
	mm.Separator()
	if mm.Item(m.CopyProjectPath).Chosen() {
		a.copyToClipboard(c, ps.root)
	}
	mm.Separator()
	if mm.Item(m.CloseProject).Danger().Chosen() {
		a.closeWindow()
	}
}

// buildNewMenu fills the "+" new menu (§2): request / folder / document /
// environment.
func (a *App) buildNewMenu(mm *ui.Menu, ps *projectState) {
	m := a.msg()
	if mm.Item(m.NewRequest).Chosen() {
		a.openNewRequest()
	}
	if mm.Item(a.wsWorkspaceMsg().NewWebSocket).Chosen() {
		a.openNewWebSocket()
	}
	if mm.Item(a.gqlMsg().NewGraphQL).Chosen() {
		a.openNewGraphQL()
	}
	if mm.Item(m.NewFolder).Chosen() {
		a.openNewFolder()
	}
	if mm.Item(m.NewDoc).Chosen() {
		if de, err := ps.newDoc(); err != nil {
			a.status = translate(m.NewDocFailed, err.Error())
		} else {
			a.status = translate(m.Created, de.RelPath)
		}
	}
	if mm.Item(m.NewEnv).Chosen() {
		a.openNewEnvironment()
	}
	a.BuildInteropNewMenuItems(mm)
}

// openNewWebSocket creates a protocol: websocket request in the selected
// folder (or the root) and opens its main-workspace tab. The tab can be renamed
// in place like any request tab.
func (a *App) openNewWebSocket() {
	ps := a.ps
	if ps == nil {
		return
	}
	ps.openNewRequestDraft(ps.selectedFolder(), a.wsWorkspaceMsg().NewWebSocketDefaultName, core.ProtocolWebSocket)
}

// envMenu draws the environment selector. Its menu previews the current
// environment's variables and offers switching plus edit/new entries (§2). The
// menu is drawn inside the window by headerMenuButton, not by the system.
func (a *App) envMenu(c *ui.Context, ps *projectState) {
	p := uikit.PaletteFor(c.Theme())
	label := ps.envSel
	if label == "" {
		label = "(none)"
	}
	headerMenuButton(c, p, label, func(mm *ui.Menu) {
		m := a.msg()
		if ps.currentEnv() != "" {
			if env := ps.project.Environments[ps.currentEnv()]; env != nil {
				keys := env.SortedVariableKeys()
				for i, k := range keys {
					if i >= 4 {
						break
					}
					mm.Item(fmt.Sprintf("%s = %s", k, env.Variables[k])).Disabled(true)
				}
				if len(keys) > 4 {
					mm.Item(fmt.Sprintf("… (%d)", len(keys))).Disabled(true)
				}
				mm.Separator()
			}
		}
		opts := append([]string{"(none)"}, ps.project.EnvOrder...)
		for _, id := range opts {
			if mm.Item(id).Checked(ps.envSel == id).Chosen() {
				ps.envSel = id
				a.status = translate(m.SwitchedTo, id)
			}
		}
		mm.Separator()
		if mm.Item(m.EditEnv).Disabled(!ps.canEditEnv()).Chosen() {
			a.openEditEnvironment()
		}
		if mm.Item(m.NewEnv).Chosen() {
			a.openNewEnvironment()
		}
	}).Shrink(0)
}

func (a *App) tabsAndEditor(c *ui.Context, t *ui.Theme, ps *projectState) {
	if len(ps.tabs) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, a.msg().ChooseRequestOrDoc).TextColor(t.TextMuted)
		})
		return
	}
	if ps.active >= len(ps.tabs) {
		ps.active = len(ps.tabs) - 1
	}
	if ps.active < 0 {
		ps.active = 0
	}
	ui.Column(c).Grow(1).FillHeight().Children(func() {
		a.tabBar(c, t, ps)
		tab := ps.activeTab()
		if tab == nil {
			return // The final tab may have been closed by the tab bar this frame.
		}
		uikit.TabContent(c, ps.active, func(int) {
			ui.Column(c).Grow(1).FillHeight().Children(func() {
				a.fileSyncTabBanner(c, t, ps, tab)
				a.applyEditorPrefs(tab)
				switch {
				case isWebSocketTab(tab):
					a.wsTabView(c, t, tab)
				case isGraphQLTab(tab):
					a.gqlTabView(c, t, tab)
				case tab.Kind == "request":
					a.requestView(c, t, tab)
				default:
					a.docView(c, t, tab)
				}
			})
		}).Grow(1).FillHeight()
	})
}

func (a *App) requestView(c *ui.Context, t *ui.Theme, tab *Tab) {
	m := a.msg()
	p := uikit.PaletteFor(t)
	ps := tab.Owner
	if ps == nil {
		ps = a.ps
	}
	// §9 shortcuts: ⌘↩ sends the active request from anywhere in the request
	// area; ⌘S saves it.
	c.OnShortcut(ui.Cmd, ui.KeyEnter, func() {
		if tb := tab.Owner.activeTab(); tb != nil && tb.Kind == "request" {
			a.trySend(tb)
		}
	})
	c.OnShortcut(ui.Cmd, ui.KeyS, func() { a.saveActiveWithFeedback() })
	ui.Column(c).Grow(1).FillHeight().Padding(12, 16).Gap(10).Children(func() {
		if len(tab.ImportNotes) > 0 {
			notes := make([]string, 0, len(tab.ImportNotes))
			for _, note := range tab.ImportNotes {
				notes = append(notes, a.displayLossLine(note))
			}
			ui.Text(c, a.interopMsg().CURLDraftNotes).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted).SingleLine().Tooltip(strings.Join(notes, "\n"))
		}
		a.urlGroup(c, t, tab)

		// Build underline tabs (§3): Params / Auth / Headers / Body / Scripts /
		// Tests, with counts on Params and Headers. Timeout and network options
		// live in the project menu's Network & TLS dialog, not in a tab here.
		labels := []string{m.ParamsTab, m.AuthTab, m.HeadersTab, m.BodyTab, m.ScriptsTab, m.TestsTab}
		badges := make([]string, len(labels))
		if n := kvCount(tab.QueryRows); n > 0 {
			badges[0] = badgeCount(n)
		}
		if n := kvCount(tab.HeaderRows); n > 0 {
			badges[2] = badgeCount(n)
		}
		uikit.UnderlineTabs(c, p, &tab.Section, labels, badges)

		// §7 split. The splitter receives a per-frame effective share: the
		// stored preference, reduced only when the window is too short to keep
		// the response pane readable. MyGo's SplitVerticalPercent has no
		// minimum-response-height option, so the guard is applied here.
		splitHeight := ps.splitRef.Bounds(c).H
		eff := clampBuildPctForHeight(ps.buildPct, splitHeight)
		ps.layoutPct = eff
		split := ui.SplitVerticalPercent(c, &ps.layoutPct, func() {
			uikit.TabContent(c, tab.Section, func(int) {
				ui.Column(c).Grow(1).FillWidth().Gap(4).Children(func() {
					switch tab.Section {
					case 0:
						a.kvForm(c, t, tab, kvQuery)
					case 1:
						a.authEditor(c, t, tab)
					case 2:
						a.kvForm(c, t, tab, kvHeader)
					case 3:
						a.bodyEditor(c, t, tab)
					case 4:
						a.emptyTabHint(c, p, m.NoScriptsHint)
					case 5:
						a.emptyTabHint(c, p, m.NoTestsHint)
					}
				})
			}).Grow(1)
		}, func() {
			ui.Column(c).Grow(1).FillHeight().Bind(&ps.respRef).Children(func() {
				a.responseView(c, t, tab)
			})
		}).Grow(1).FillWidth().Bind(&ps.splitRef)

		// The splitter writes layoutPct only on a user move. Fold that move
		// into the preference and persist it; a height clamp (eff != buildPct)
		// is never written back. §7: double-click restores the 55:45 default.
		if moved := ps.layoutPct; moved != eff {
			ps.buildPct = applyBuildPctMove(ps.buildPct, eff, moved)
			a.mgr.cfg.setBuildPct(ps.buildPct)
		}
		if split.DoubleClicked() {
			ps.buildPct = defaultBuildPct
			ps.layoutPct = defaultBuildPct
			a.mgr.cfg.setBuildPct(defaultBuildPct)
		}
	})
}

// urlGroup is the joined request line (§3): a method selector (108 wide) and a
// monospace URL input in one rounded group, with Send and Save split buttons
// as separate controls to its right.
func (a *App) urlGroup(c *ui.Context, t *ui.Theme, tab *Tab) {
	m := a.msg()
	p := uikit.PaletteFor(t)
	ui.Column(c).Gap(4).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			// The group owns the single border, colored by the last send's
			// outcome. MyGo's TextInput paints its own border with the theme
			// Accent (a red-orange) whenever it has focus, so after a send the
			// URL field looked permanently red even after a success. The
			// look-less base input below has no border of its own; the group
			// supplies the status color and a separate focus ring.
			grp := ui.Row(c).Grow(1).Height(40).Radius(10).BorderWidth(1).
				BorderColor(urlStatusBorderColor(urlSendStateOf(tab), p)).
				Background(p.BG).AlignItems(ui.Center).Clip().Label("request URL group")
			var urlInput ui.Element
			grp.Children(func() {
				a.b03MethodPicker(c, p, tab)
				// A short inset separator divides method and URL without
				// joining the outer frame. The input has its own breathing room.
				ui.Box(c).Width(1).Height(24).Shrink(0).Background(methodURLDividerColor(p)).
					Label("method separator")
				urlBox := ui.Row(c).Grow(1).MinWidth(0).Height(28).Padding(0, 10).Margin(0, 8).AlignItems(ui.Center).
					Radius(6).Background(p.Sidebar).Label("request URL surface")
				urlBox.Children(func() {
					urlInput = ui.TextInputBase(c, &tab.URL).Grow(1).Font(a.codeFont()).Label("request URL")
					urlInput.OnShortcut(0, ui.KeyEnter, func() { a.trySend(tab) })
					if urlInput.Changed() {
						tab.Dirty = true
					}
					if tab.focusURL {
						urlInput.Focus()
						tab.focusURL = false
					}
				})
				copyURLTip := a.feedbackMsg().CopyURLTooltip
				if b := uikit.IconButton(c, p, uikit.IconCopy, copyURLTip).Label(copyURLTip); b.Clicked() {
					a.copyToClipboard(c, tab.URL)
				}
			})
			// Focus stays visible independently of the status color. The ring
			// uses the palette's neutral Muted step rather than the theme's
			// accent focus color: the accent is the same red-orange that caused
			// the bug, and a red halo around a successful (green) field would
			// still read as an error.
			grp.DrawOver(func(painter *ui.Painter, r ui.Rect) {
				if urlInput.Focused() {
					const ring = float32(2)
					painter.Stroke(ui.Rect{
						X: r.X - ring - 1, Y: r.Y - ring - 1,
						W: r.W + 2*ring + 2, H: r.H + 2*ring + 2,
					}, p.Muted, 12, ring)
				}
			})
			if n := len(a.undefinedFor(tab)); n > 0 && !tab.Sending {
				ui.Text(c, translate(m.UndefinedVars, n)).FontSize(uikit.UIFontSize(c, 12)).
					TextColor(uikit.MethodColor("DELETE", p)).SingleLine()
			}
			// Send is a split button: the main part sends (or cancels), the
			// chevron opens other ways to send, such as batch send.
			bm := a.batchMsg()
			label := m.Send
			if tab.Sending {
				label = m.CancelRequest
			}
			if _, clicked := uikit.SendSplitButton(c, p, tab.Sending, label, bm.SendOptions, bm.EntryTip, func(mm *ui.Menu) {
				if mm.Item(bm.MenuItem).Shortcut(ui.Cmd|ui.Shift, ui.KeyEnter).Disabled(isWebSocketTab(tab)).Chosen() {
					a.openBatch(tab)
				}
			}); clicked {
				if tab.Sending {
					if tab.cancel != nil {
						tab.cancel()
					}
				} else {
					a.trySend(tab)
				}
			}
			a.requestSaveControl(c, p, tab)
		})
		a.b03URLPreview(c, t, tab)
	})
}

// methodURLDividerColor is the method/URL boundary color. It reuses the
// palette's Faint neutral step: the Hairline token (7% alpha) is too close to
// the URL input's surface to read as a boundary on a real display.
func methodURLDividerColor(p uikit.Palette) ui.Color { return p.Faint }

// methodPicker draws the colored HTTP-method selector (§5, D6): the method in
// its functional color as a pop-up button whose menu lists every method with a
// check on the current one.
func (a *App) methodPicker(c *ui.Context, p uikit.Palette, tab *Tab) { a.b03MethodPicker(c, p, tab) }

// saveControl is the dirty document's manual save entry in its editor toolbar.
// Requests use requestSaveControl beside Send instead. Both preserve the
// shared file-sync and conflict handling path used by the save shortcut.
func (a *App) saveControl(c *ui.Context, p uikit.Palette, tab *Tab) {
	if tab == nil || !tab.Dirty {
		return
	}
	m := a.msg()
	btn := headerActionButton(c, p, m.Save, m.Save+" ⌘S", true)
	if btn.Clicked() {
		a.saveActiveWithFeedback()
	}
}

// emptyTabHint shows a centered faint line for a build tab with no content yet.
func (a *App) emptyTabHint(c *ui.Context, p uikit.Palette, msg string) {
	ui.Column(c).Grow(1).FillWidth().Center().Children(func() {
		ui.Text(c, msg).FontSize(uikit.UIFontSize(c, 13)).TextColor(p.Muted)
	})
}

// kvCount counts the meaningful (non-blank) rows of a KV table for the tab
// badges.
func kvCount(rows []*KVRow) int {
	n := 0
	for _, r := range rows {
		if r != nil && !r.isBlank() {
			n++
		}
	}
	return n
}

// badgeCount renders a tab's count badge like "(3)".
func badgeCount(n int) string { return "(" + strconv.Itoa(n) + ")" }

func (a *App) bodyEditor(c *ui.Context, t *ui.Theme, tab *Tab) {
	a.renderBodyEditor(c, t, tab)
}

func (a *App) authEditor(c *ui.Context, t *ui.Theme, tab *Tab) {
	a.renderAuthEditor(c, t, tab)
}

func (a *App) docView(c *ui.Context, t *ui.Theme, tab *Tab) {
	a.docWorkspaceView(c, t, tab)
}
