package uikit

import (
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// SelectIconFunc picks the icon shown beside an option. Returning nil uses the
// shared neutral chevron, so an option never renders a blank icon slot.
type SelectIconFunc func(option string) *ui.SVG

// IconMap returns a SelectIconFunc backed by a label→icon map. Labels missing
// from the map get the neutral icon.
func IconMap(icons map[string]*ui.SVG) SelectIconFunc {
	return func(option string) *ui.SVG { return icons[option] }
}

// SameIcon returns a SelectIconFunc that gives every option ic.
func SameIcon(ic *ui.SVG) SelectIconFunc {
	return func(string) *ui.SVG { return ic }
}

type selectOpenKey struct{}

type cachedMenuIcon struct{ icon *mygo.MenuIcon }

// Select caches the rasterized template menu icons. The SVG constants are
// process-lifetime values, so building each native menu icon once avoids doing
// image work whenever a menu opens.
var selectMenuIcons sync.Map

func menuIcon(svg *ui.SVG) *mygo.MenuIcon {
	if svg == nil {
		svg = IconChevron
	}
	if cached, ok := selectMenuIcons.Load(svg); ok {
		return cached.(cachedMenuIcon).icon
	}
	icon, _ := mygo.NewMenuIconSVG(svg, true)
	selectMenuIcons.LoadOrStore(svg, cachedMenuIcon{icon: icon})
	return icon
}

// Select is GoTo's themed single-choice control. Its trigger keeps the shared
// 30-DIP menu-button geometry and chevron motion, while the popup is MyGo's
// built-in in-window menu: keyboard navigation, type-ahead, focus restoration,
// edge flipping, submenu handling and accessibility all come from one native
// implementation.
//
// The function keeps the historical call shape (selected pointer, option list,
// icon lookup) and the trigger's Changed signal. Callers can still chain Width,
// FillWidth, Grow, Label, Cursor and Disabled exactly as before.
func Select(c *ui.Context, selected *string, options []string, iconFor SelectIconFunc) ui.Element {
	p := PaletteFor(c.Theme())
	trigger := ActionCursor(ui.ButtonBase(c))
	open := ui.Local(trigger, selectOpenKey{}, func() bool { return false })

	disabled := trigger.IsDisabled()
	bg := p.Sidebar
	textColor, iconColor := p.Text, p.Muted
	switch {
	case disabled:
		textColor, iconColor = p.Faint, p.Faint
	case trigger.Pressed():
		bg = p.Press
	case trigger.Hovered():
		bg = p.Hover
	}

	trigger.Height(30).Padding(0, 10).Gap(6).Radius(8).AlignItems(ui.Center).
		Background(bg).BorderWidth(1).BorderColor(p.Hairline).
		Justify(ui.SpaceBetween)
	trigger.Children(func() {
		ui.Text(c, *selected).FontSize(UIFontSize(c, 13)).TextColor(textColor).SingleLine().
			Grow(1).MinWidth(0).Ellipsis("…")
		dropdownChevron(c, *open, iconColor)
	})

	build := func(m *ui.Menu) {
		m.MaxWidth(360)
		for _, option := range options {
			icon := IconChevron
			if iconFor != nil {
				if got := iconFor(option); got != nil {
					icon = got
				}
			}
			if m.Item(option).ID(option).Radio(option == *selected).Icon(menuIcon(icon)).Chosen() {
				if *selected != option {
					*selected = option
					trigger.SetChanged()
				}
			}
		}
	}
	return withMenuOptions(c, trigger, build, menuButtonOptions(p, open))
}
