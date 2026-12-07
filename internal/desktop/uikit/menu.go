package uikit

import "github.com/egoist/mygo/ui"

// MenuButton is the single drop-down entry point of the workbench. Its trigger
// follows the palette like every other control — the sidebar face at rest, the
// hover/press washes, the hairline ring, the muted chevron — and its menu is
// drawn inside the window by MyGo (ui.PopoverMenuButton) instead of asking the
// system for a native menu. The header's "+" new menu, the project and
// environment switchers, the tab overflow menu, and the runner, mock, identity
// and document menus all come through here, so every drop-down shares one
// surface, one keyboard model and one dismissal model.
//
// The build function is the same one a native ui.MenuButton takes, so every
// item, separator, Disabled, Checked, Radio, Shortcut and Submenu is preserved.
// The keyboard, focus, Escape, click-outside and window-edge flipping behavior
// comes from the drawn menu itself: Enter/Space/Down open it on the first item,
// the arrows move among the choosable items, Right/Left open and close
// submenus, Escape closes the top level, and a press outside closes it.
//
// This wrapper owns only the trigger and the GoTo palette. MyGo owns the menu
// surface, item rows, placement, focus, type-ahead and dismissal, so callers
// should not attach PopoverMenuButton directly outside this package.
func MenuButton(c *ui.Context, label string, build func(m *ui.Menu)) ui.Element {
	return MenuButtonWithPalette(c, PaletteFor(c.Theme()), label, build)
}

// MenuButtonWithPalette is MenuButton for a view that already resolved the
// palette from its theme, as the workspace header does.
func MenuButtonWithPalette(c *ui.Context, p Palette, label string, build func(m *ui.Menu)) ui.Element {
	e := ActionCursor(ui.ButtonBase(c)).Height(30).Padding(0, 10).Gap(6).
		Radius(8).AlignItems(ui.Center).BorderWidth(1).BorderColor(p.Hairline)
	textColor, iconColor := p.Text, p.Muted
	switch {
	case e.IsDisabled():
		textColor, iconColor = p.Faint, p.Faint
		e.Background(p.Sidebar)
	case e.Pressed():
		e.Background(p.Press)
	case e.Hovered():
		e.Background(p.Hover)
	default:
		e.Background(p.Sidebar)
	}
	e.Label(label)
	e.Children(func() {
		ui.Text(c, label).FontSize(UIFontSize(c, 13)).TextColor(textColor).SingleLine().MinWidth(0).Shrink(1)
		ui.Icon(c, IconChevron).FontSize(11).TextColor(iconColor).Shrink(0)
	})
	return withMenuOptions(c, e, build, menuButtonOptions(p, nil))
}

// WithMenu attaches one of MyGo's in-window menus to an existing control. It is
// the shared entry point for styled triggers that are not the standard menu
// button, such as the Send split arrow or an icon-only header action.
func WithMenu(c *ui.Context, e ui.Element, build func(m *ui.Menu)) ui.Element {
	return WithMenuWithPalette(c, PaletteFor(c.Theme()), e, build)
}

// WithMenuWithPalette is WithMenu for a view that already resolved its palette.
func WithMenuWithPalette(c *ui.Context, p Palette, e ui.Element, build func(m *ui.Menu)) ui.Element {
	return withMenuOptions(c, e, build, menuButtonOptions(p, nil))
}

// WithContextMenu attaches one of MyGo's in-window context menus and styles its
// panel and item rows with the same palette as every other GoTo menu.
func WithContextMenu(c *ui.Context, e ui.Element, build func(m *ui.Menu)) ui.Element {
	p := PaletteFor(c.Theme())
	syncInputTheme(c)
	options := ui.PopoverMenuOptions{
		Panel: func(panel ui.Element) { styleMenuPanel(panel, p) },
		Item:  func(item ui.Element) { styleMenuItem(item) },
	}
	return e.PopoverMenu(build, options)
}

func withMenuOptions(c *ui.Context, e ui.Element, build func(m *ui.Menu), options ui.PopoverMenuButtonOptions) ui.Element {
	syncInputTheme(c)
	return e.PopoverMenuButton(build, options)
}

func menuButtonOptions(p Palette, open *bool) ui.PopoverMenuButtonOptions {
	return ui.PopoverMenuButtonOptions{
		Open:  open,
		Panel: func(panel ui.Element) { styleMenuPanel(panel, p) },
		Item:  func(item ui.Element) { styleMenuItem(item) },
	}
}

func styleMenuPanel(panel ui.Element, p Palette) {
	panel.Padding(4).Gap(1).Radius(10).Background(p.BG).BorderWidth(1).BorderColor(p.Hairline).
		Shadow(0, 6, 20, 0, p.CardShade)
}

func styleMenuItem(item ui.Element) {
	item.Padding(6, 8).Radius(8)
}
