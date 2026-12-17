package desktop

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/desktop/uikit"
	"github.com/Ericwyn/goto/internal/legal"
)

// appearanceDark resolves whether the frame should use the dark palette. An
// explicit Light/Dark choice wins; otherwise it follows the desktop's current
// appearance, read from the theme the frame started with.
func appearanceDark(c *ui.Context, cfg *configStore) bool {
	dark := false
	if th := c.Theme(); th != nil && th.Dark {
		dark = true
	}
	switch cfg.appearance() {
	case "Light":
		dark = false
	case "Dark":
		dark = true
	}
	return dark
}

// applyAppearance applies the stored appearance preference for the frame. When
// the preference is System (or unset) the frame keeps the system theme. The
// stored value stays a stable English token ("System"/"Light"/"Dark") so an
// existing config keeps working; only its display label is localized.
func applyAppearance(c *ui.Context, cfg *configStore) {
	dark := appearanceDark(c, cfg)
	p := uikit.PaletteFor(&ui.Theme{Dark: dark})
	theme := uikit.Theme(p, dark)
	theme.Font = cfg.interfaceFont()
	theme.FontSize = float32(cfg.interfaceFontSize())
	c.SetTheme(theme)
}

// renderSettings shows the native settings sheet over any window (welcome or
// project) while *open is true. It exposes configuration that actually works —
// appearance, interface language and the startup restore preference — plus real
// application info. The update controller is nil for callers that do not have
// one (existing tests); the Updates pane then states that checking is
// unavailable instead of pretending to work.
func renderSettings(c *ui.Context, t *ui.Theme, cfg *configStore, prefs *workspacePrefsStore, open *bool, setStatus func(string)) {
	renderSettingsWithUpdates(c, t, cfg, prefs, nil, nil, open, setStatus)
}

func renderSettingsWithUpdates(c *ui.Context, t *ui.Theme, cfg *configStore, prefs *workspacePrefsStore,
	up *updateController, host window, open *bool, setStatus func(string)) {
	renderSettingsWithExtras(c, t, cfg, prefs, up, host, open, setStatus, settingsExtras{})
}

// settingsExtras carries what only a project window can supply to the shared
// settings sheet. The project chooser passes the zero value.
type settingsExtras struct {
	// network draws the Network & TLS pane; nil shows a hint instead.
	network func()
	// jump, when it holds category+1, selects that category on the next
	// frame and is reset to 0 (used by the "Network & TLS..." shortcuts).
	jump *int
}

func renderSettingsWithExtras(c *ui.Context, t *ui.Theme, cfg *configStore, prefs *workspacePrefsStore,
	up *updateController, host window, open *bool, setStatus func(string), extras settingsExtras) {
	if !*open {
		return
	}
	uikit.Modal(c, open, func() {
		settingsBody(c, t, cfg, prefs, up, host, open, setStatus, extras)
	})
}

// settingsSelectionKey identifies each window's chosen settings category so the
// left-rail choice persists across frames without widening renderSettings' or
// settingsBody's signature.
type settingsSelectionKey struct{}

const (
	// The shared modal reserves 40 DIPs of outer margin, 40 of padding and
	// a 2-DIP border. Match DialogSize so neither axis overflows at high zoom.
	settingsWindowInset = 82
	settingsModalChrome = 40
	// A roomier settings sheet, without returning to an almost full-window
	// panel. Category changes never alter these dimensions.
	settingsMaxContentHeight    = 500
	settingsMinContentHeight    = 240
	settingsTargetPanelFraction = 0.72
	settingsMaxSheetWidth       = 720
	settingsMinSheetWidth       = 200
	settingsRailMinWidth        = 120
	settingsRailMaxWidth        = 180
	settingsRailWidthFraction   = 0.34
)

// settingsGeometry is the sheet's size for one window. It is a pure function
// of the window size: the height never depends on the selected category or on
// how tall its content is, so switching categories cannot make the sheet jump.
type settingsGeometry struct {
	width  float32
	height float32
	leftW  float32
}

func settingsGeometryFor(winW, winH float32) settingsGeometry {
	width := min(float32(settingsMaxSheetWidth), max(float32(settingsMinSheetWidth), winW-settingsWindowInset))
	width = min(width, max(float32(1), winW-settingsWindowInset))
	leftW := width * settingsRailWidthFraction
	if leftW < settingsRailMinWidth {
		leftW = settingsRailMinWidth
	}
	if leftW > settingsRailMaxWidth {
		leftW = settingsRailMaxWidth
	}

	// Available content height inside the modal panel.
	room := max(float32(1), winH-settingsWindowInset)
	// Prefer 72% of the window including padding; cap tall windows and
	// keep shorter windows usable with independent scrolling panes.
	height := winH*settingsTargetPanelFraction - settingsModalChrome
	if height > settingsMaxContentHeight {
		height = settingsMaxContentHeight
	}
	if height < settingsMinContentHeight {
		height = settingsMinContentHeight
	}
	// A window shorter than the preferred floor must still contain the sheet;
	// never let a hard minimum push Done out of the window.
	if height > room {
		height = room
	}
	return settingsGeometry{width: width, height: height, leftW: leftW}
}

// settingsBody draws the two-pane settings sheet (FIX05): a left rail of
// categories and a right pane showing only the chosen category's settings.
// FIX06 gives the root column a fixed, capped height derived only from the
// window. The two-pane row takes the remaining space through Grow, so a
// larger title or Done button (theme / enlarged text) shrinks the scrollable
// panes instead of pushing Done out of the window. Both panes scroll
// independently and Done lives outside them, always visible.
func settingsBody(c *ui.Context, t *ui.Theme, cfg *configStore, prefs *workspacePrefsStore,
	up *updateController, host window, open *bool, setStatus func(string), extras settingsExtras) {
	m := messagesFor(cfg.language())
	p := uikit.PaletteFor(t)
	titles := settingsCategoryTitles(cfg.language())

	winW, winH := c.Size()
	g := settingsGeometryFor(winW, winH)

	compact := winH < 280
	gap := float32(12)
	if compact {
		// At 2× the minimum chooser is only 180 logical DIPs tall.
		// Share the title/Done row and use the available viewport height;
		// navigation joins the scroll below when it cannot fit separately.
		g.height = max(float32(1), winH-settingsWindowInset)
		gap = 6
	}
	root := ui.Column(c).Gap(gap).Width(g.width).Height(g.height).Label("settings-sheet-content")
	selected := ui.Local(root, settingsSelectionKey{}, func() int { return int(settingsCategoryAppearance) })
	// The update dialog's Settings button asks for About, where updates live.
	if up != nil && host != nil && up.aboutHost == host {
		up.aboutHost = nil
		*selected = int(settingsCategoryAbout)
	}
	if r := extras.jump; r != nil && *r > 0 {
		if *r <= int(settingsCategoryCount) {
			*selected = *r - 1
		}
		*r = 0
	}
	doneButton := func() {
		done := uikit.ActionCursor(uikit.PrimaryButton(c, ""))
		done.Label(m.Done)
		done.Children(func() {
			if settingsIconDone != nil {
				ui.Icon(c, settingsIconDone).FontSize(14).TextColor(p.OnAccent).Shrink(0)
			}
			ui.Text(c, m.Done).TextColor(p.OnAccent).SingleLine()
		})
		if done.Clicked() {
			*open = false
		}
	}
	root.Children(func() {
		if compact {
			ui.Row(c).Gap(8).FillWidth().AlignItems(ui.Center).Shrink(0).Children(func() {
				uikit.DialogTitle(c, m.SettingsTitle).TextColor(p.Text).Grow(1).SingleLine()
				doneButton()
			})
		} else {
			uikit.DialogTitle(c, m.SettingsTitle).TextColor(p.Text).Shrink(0)
		}

		categoryChoice := func() {
			choice := titles[*selected]
			if settingsMenu(c, &choice, titles, nil).Changed() {
				for i, title := range titles {
					if title == choice {
						*selected = i
						break
					}
				}
			}
		}
		narrow := g.width < 420
		// On the smallest windows a fixed selector would leave no usable
		// viewport. Let it scroll with the form, but never scroll Done away.
		scrollChoice := narrow && compact
		content := func() {
			scroll := ui.Scroll(c).Grow(1).MinWidth(0).MinHeight(0).FillHeight().FillWidth().Label("settings-content-scroll")
			// Do not carry a long page's scroll position into a different category.
			position := ui.Local(root, settingsCategory(*selected), func() ui.ScrollState { return ui.ScrollState{} })
			scroll.TrackScroll(position).Children(func() {
				ui.Column(c).Gap(uikit.GapFields).FillWidth().Padding(0, 16, 4, 2).Children(func() {
					if scrollChoice {
						categoryChoice()
					}
					uikit.TabContent(c, *selected, func(index int) {
						ui.Column(c).Key(index).Gap(uikit.GapFields).FillWidth().Children(func() {
							settingsCategoryContentWithExtras(c, p, m, settingsCategory(index), cfg, prefs, up, host, setStatus, extras)
						})
					})
				})
			})
		}
		if narrow {
			if !scrollChoice {
				categoryChoice()
			}
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Clip().Children(content)
		} else {
			ui.Row(c).Gap(uikit.GapFields).FillWidth().Grow(1).MinHeight(0).Clip().Children(func() {
				settingsCategoryRail(c, p, titles, selected, g.leftW)
				content()
			})
		}

		if !compact {
			ui.Row(c).Gap(8).Justify(ui.End).Shrink(0).Children(doneButton)
		}
	})
}

// settingsCategoryRail draws the left category list inside a scrollable card.
// The card keeps its FIX05 look; only its list scrolls, so a long category
// list (or a short window / larger text) keeps every category reachable
// instead of clipping the ones past the bottom. Each row is a focusable
// ButtonBase, so Tab reaches the categories and Enter/Space chooses one; its
// icon and label share the selected, hover and pressed colors.
func settingsCategoryRail(c *ui.Context, p uikit.Palette, titles []string, selected *int, width float32) {
	rail := ui.Column(c).Width(width).FillHeight().Radius(10).Background(p.Sidebar).
		BorderWidth(1).BorderColor(p.Hairline).Padding(6).Clip()
	rail.Children(func() {
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).Gap(2).FillWidth().Children(func() {
				for i, title := range titles {
					i := i
					row := uikit.ActionCursor(ui.ButtonBase(c).FillWidth().MinHeight(30).Radius(7).
						AlignItems(ui.Center).Padding(5, 8).Gap(7))
					row.Label(title)
					bg := ui.Transparent
					textColor := p.Text
					iconColor := p.Muted
					switch {
					case i == *selected:
						bg = p.Accent
						textColor = p.OnAccent
						iconColor = p.OnAccent
					case row.Pressed():
						bg = p.Press
						iconColor = p.Text
					case row.Hovered():
						bg = p.Hover
						iconColor = p.Text
					}
					row.Background(bg)
					row.Children(func() {
						if ic := settingsCategoryIcon(settingsCategory(i)); ic != nil {
							ui.Icon(c, ic).FontSize(14).TextColor(iconColor).Shrink(0)
						}
						ui.Text(c, title).FontSize(uikit.UIFontSize(c, 13)).TextColor(textColor).Grow(1).MinWidth(0)
					})
					if row.Clicked() {
						*selected = i
					}
				}
			})
		})
	})
}

// settingsCategoryContent draws the settings belonging to one category. It
// preserves every control's original read/write behaviour and status feedback;
// only the surrounding layout changed. The update controller is nil for
// callers that do not own one; the Updates pane handles that explicitly.
func settingsCategoryContent(c *ui.Context, p uikit.Palette, m *messages, cat settingsCategory, cfg *configStore, prefs *workspacePrefsStore, setStatus func(string)) {
	settingsCategoryContentWithUpdates(c, p, m, cat, cfg, prefs, nil, nil, setStatus)
}

func settingsCategoryContentWithUpdates(c *ui.Context, p uikit.Palette, m *messages, cat settingsCategory,
	cfg *configStore, prefs *workspacePrefsStore, up *updateController, host window, setStatus func(string)) {
	settingsCategoryContentWithExtras(c, p, m, cat, cfg, prefs, up, host, setStatus, settingsExtras{})
}

func settingsCategoryContentWithExtras(c *ui.Context, p uikit.Palette, m *messages, cat settingsCategory,
	cfg *configStore, prefs *workspacePrefsStore, up *updateController, host window, setStatus func(string), extras settingsExtras) {
	switch cat {
	case settingsCategoryAppearance:
		settingsGroup(c, p, m.AppearanceLabel, func() {
			choice := appearanceDisplay(m, cfg.appearance())
			if settingsSelect(c, p, m.ThemeLabel, &choice, appearanceChoices(m), uikit.IconMap(map[string]*ui.SVG{
				m.AppearanceSystem: uikit.IconMonitor,
				m.AppearanceLight:  uikit.IconSun,
				m.AppearanceDark:   uikit.IconMoon,
			})).Changed() {
				cfg.setAppearance(appearanceCanonical(m, choice))
				if setStatus != nil {
					setStatus(translate(m.AppearanceStatus, appearanceDisplay(m, cfg.appearance())))
				}
			}
			appearanceExtraSettings(c, p, m, cfg)
		})

		fontSettingsGroup(c, p, cfg, setStatus)

	case settingsCategoryLanguage:
		settingsGroup(c, p, m.LanguageLabel, func() {
			choice := languageLabel(cfg.language())
			if settingsSelect(c, p, m.InterfaceLanguageLabel, &choice, []string{languageLabelChinese, languageLabelEnglish}, uikit.SameIcon(uikit.IconGlobe)).Changed() {
				cfg.setLanguage(languageFromLabel(choice))
				if setStatus != nil {
					langMsgs := messagesFor(cfg.language())
					setStatus(translate(langMsgs.LanguageStatus, languageLabel(cfg.language())))
				}
			}
		})

	case settingsCategoryStartup:
		settingsGroup(c, p, m.StartupLabel, func() {
			restore := cfg.restoreLastEnabled()
			if settingsCheck(c, &restore, m.RestoreLast, false).Changed() {
				cfg.setRestoreLast(restore)
				if setStatus != nil {
					if restore {
						setStatus(m.StartupOn)
					} else {
						setStatus(m.StartupOff)
					}
				}
			}
			tabs := cfg.restoreTabsEnabled()
			if settingsCheck(c, &tabs, m.RestoreTabs, false).Changed() {
				cfg.setRestoreTabs(tabs)
			}
			settingsNote(c, p, m.RestoreTabsNote).PaddingStart(24)
			ui.Divider(c).Background(p.Hairline)
			quit := cfg.quitOnProjectCloseEnabled()
			if settingsCheck(c, &quit, m.QuitOnProjectClose, false).Changed() {
				cfg.setQuitOnProjectClose(quit)
				if setStatus != nil {
					if quit {
						setStatus(m.QuitOnProjectCloseOn)
					} else {
						setStatus(m.QuitOnProjectCloseOff)
					}
				}
			}
		})

	case settingsCategoryNetwork:
		if extras.network != nil {
			extras.network()
		} else {
			settingsGroup(c, p, settingsCategoryTitles(cfg.language())[settingsCategoryNetwork], func() {
				settingsNote(c, p, m.NetworkNeedsProject)
			})
		}

	case settingsCategoryWorkspace:
		if prefs != nil {
			prefs.settingsGroups(c, p, m, setStatus)
		}

	case settingsCategoryMarkdown:
		if prefs != nil {
			prefs.markdownSettingsGroup(c, p, cfg.language(), setStatus)
		}

	case settingsCategoryHistory:
		settingsGroup(c, p, m.HistorySettingsLabel, func() {
			full := cfg.historyFullCapture()
			snap := cfg.historySaveSnapshots()
			snapCB := settingsCheck(c, &snap, m.HistorySaveSnapshots, full)
			if !full && snapCB.Changed() {
				cfg.setHistorySaveSnapshots(snap)
				if !snap {
					// Bodies cannot be captured when snapshots are off.
					cfg.setHistorySaveBodies(false)
				}
			}
			bodies := cfg.historySaveBodies()
			cb := settingsCheck(c, &bodies, m.HistorySaveBodies, full || !snap)
			if !full && snap && cb.Changed() {
				cfg.setHistorySaveBodies(bodies)
			}
			if settingsCheck(c, &full, m.HistoryFullCapture, false).Changed() {
				cfg.setHistoryFullCapture(full)
				if setStatus != nil {
					if full {
						setStatus(m.HistoryFullCaptureOn)
					} else {
						setStatus(m.HistoryFullCaptureOff)
					}
				}
			}
			if full {
				settingsNote(c, p, m.HistoryFullCaptureNote).TextColor(p.Warning)
			}
			ui.Divider(c).Background(p.Hairline)
			counts := historyMaxRecordChoices()
			labels := make([]string, len(counts))
			choice := ""
			for i, n := range counts {
				labels[i] = translate(m.HistoryMaxRecordsFmt, n)
				if n == cfg.historyMaxRecords() {
					choice = labels[i]
				}
			}
			if settingsSelect(c, p, m.HistoryMaxRecordsLabel, &choice, labels, uikit.SameIcon(uikit.IconClock)).Changed() {
				for i, l := range labels {
					if l == choice {
						cfg.setHistoryMaxRecords(counts[i])
					}
				}
			}
			choices := historyRetentionChoices(m)
			retention := historyRetentionLabel(m, cfg.historyRetentionDays())
			if settingsSelect(c, p, m.HistoryRetentionLabel, &retention, choices, uikit.SameIcon(uikit.IconClock)).Changed() {
				cfg.setHistoryRetentionDays(historyRetentionValue(choices, retention))
			}
			settingsNote(c, p, m.HistorySettingsNote)
		})

	case settingsCategoryAbout:
		settingsAbout(c, p, m, cfg, host, up, setStatus)
	}
}

// settingsAbout draws the application information, the developer/project
// facts and the update controls (version, automatic checks, manual check).
func settingsAbout(c *ui.Context, p uikit.Palette, m *messages, cfg *configStore,
	host window, up *updateController, setStatus func(string)) {
	lang := cfg.language()
	titles := settingsCategoryTitles(lang)
	at := aboutTextsFor(lang)
	version := installedVersionLabel(lang)
	if up != nil {
		version = up.versionLabel(lang)
	}
	settingsGroup(c, p, titles[settingsCategoryAbout], func() {
		infoRow := func(label, value, link string) {
			settingsRow(c, p, label, func(caption ui.Element) {
				caption.TextColor(p.Muted)
				if link != "" {
					ui.Link(c, value, link).FontSize(uikit.UIFontSize(c, uikit.TypeBody)).FillWidth().Tooltip(link)
				} else {
					ui.Text(c, value).FontSize(uikit.UIFontSize(c, uikit.TypeBody)).FillWidth().TextColor(p.Text).Selectable()
				}
			})
		}
		infoRow(m.VersionLabel, version, "")
		infoRow(at.Developer, aboutDeveloperName, "")
		infoRow(at.Contact, aboutContactEmail, "mailto:"+aboutContactEmail)
		infoRow(at.Project, aboutProjectURL, aboutProjectURL)
		infoRow(at.Upstream, "GoRequest · Flyinsky2004", aboutUpstreamURL)
		infoRow(m.PlatformLabel, runtime.GOOS+"/"+runtime.GOARCH, "")
		infoRow(m.GoLabel, runtime.Version(), "")
		infoRow(m.ConfigFileLabel, configLocation(m, cfg), "")
		infoRow(m.RecentProjectsLabel, fmt.Sprintf("%d", len(cfg.recent())), "")
	})
	settingsGroup(c, p, "", func() {
		settingsNote(c, p, at.Attribution)
		settingsNote(c, p, at.Warranty)
		link := ui.Link(c, at.Source, correspondingSourceURL()).FontSize(uikit.UIFontSize(c, uikit.TypeBody))
		licenseOpen := ui.Local(link, "about-license-open", func() bool { return false })
		disclosure := ui.CollapsibleBase(c, licenseOpen)
		uikit.ActionCursor(disclosure.Trigger).FillWidth().Gap(6).MinHeight(28).Label(at.License).Children(func() {
			ui.Icon(c, uikit.IconChevron).FontSize(14).Rotate(90*disclosure.Progress() - 90).TextColor(p.Muted).Shrink(0)
			ui.Text(c, at.License).FontSize(uikit.UIFontSize(c, uikit.TypeBody)).TextColor(p.Text).Grow(1).MinWidth(0)
		})
		disclosure.Panel(func() {
			settingsNote(c, p, legal.Notice).TextColor(p.Text)
			settingsNote(c, p, legal.License).TextColor(p.Text)
		})
	})
	settingsGroup(c, p, at.Updates, func() {
		settingsUpdateContent(c, p, lang, host, up, setStatus)
	})
}

// appearanceChoices returns the localized appearance options in display order.
func appearanceChoices(m *messages) []string {
	return []string{m.AppearanceSystem, m.AppearanceLight, m.AppearanceDark}
}

// appearanceDisplay maps a stored appearance token to its localized label.
func appearanceDisplay(m *messages, v string) string {
	switch v {
	case "Light":
		return m.AppearanceLight
	case "Dark":
		return m.AppearanceDark
	default:
		return m.AppearanceSystem
	}
}

// appearanceCanonical maps a localized appearance label back to the stable
// stored token, so the persisted value is language-independent.
func appearanceCanonical(m *messages, label string) string {
	switch label {
	case m.AppearanceLight:
		return "Light"
	case m.AppearanceDark:
		return "Dark"
	default:
		return "System"
	}
}

// configLocation returns the config path shown in settings, or a note when the
// platform provides none.
func configLocation(m *messages, cfg *configStore) string {
	if cfg.path == "" {
		return m.InMemoryConfig
	}
	return displayPath(cfg.path)
}

// historyRetentionChoices returns the localized retention options in display
// order; historyRetentionValues is the parallel canonical value list.
func historyRetentionChoices(m *messages) []string {
	return []string{m.HistoryRetention30, m.HistoryRetention90, m.HistoryRetention365, m.HistoryRetentionForever}
}

// historyMaxRecordChoices are the per-project history caps, in display order.
func historyMaxRecordChoices() []int { return []int{100, 500, 1000} }

func historyRetentionValues() []int { return []int{30, 90, 365, -1} }

// historyRetentionLabel maps the stored days value to its localized label,
// falling back to the 90-day label for an unknown value.
func historyRetentionLabel(m *messages, days int) string {
	for i, v := range historyRetentionValues() {
		if v == days {
			return historyRetentionChoices(m)[i]
		}
	}
	return m.HistoryRetention90
}

// historyRetentionValue maps a chosen label back to its canonical days value.
func historyRetentionValue(choices []string, choice string) int {
	values := historyRetentionValues()
	for i, label := range choices {
		if label == choice {
			return values[i]
		}
	}
	return 90
}

// correspondingSourceURL prefers the exact source revision recorded by Go.
// Dirty/development builds cannot claim a public commit is their exact source.
func correspondingSourceURL() string {
	if validSourceRevision(buildSourceRevision) {
		return aboutProjectURL + "/tree/" + buildSourceRevision
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		var rev string
		modified := false
		for _, setting := range bi.Settings {
			switch setting.Key {
			case "vcs.revision":
				rev = setting.Value
			case "vcs.modified":
				modified = setting.Value == "true"
			}
		}
		if !modified && validSourceRevision(rev) {
			return aboutProjectURL + "/tree/" + rev
		}
	}
	return aboutProjectURL
}

func validSourceRevision(rev string) bool {
	return len(rev) == 40 && strings.Trim(rev, "0123456789abcdef") == ""
}
