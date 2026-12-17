package desktop

import (
	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/desktop/uikit"
)

// Keep group titles, fields and notes on the same inset in every category.
func settingsGroup(c *ui.Context, p uikit.Palette, title string, body func()) {
	ui.Column(c).FillWidth().Gap(uikit.GapRelated).Padding(uikit.GapFields).
		Radius(10).Border(1, p.Hairline).Background(p.BG).Children(func() {
		if title != "" {
			uikit.SectionTitle(c, title).FillWidth()
		}
		body()
	})
}

// The label and value share the available width, not the window width. A
// separate flex line gives each the full row when two columns would not fit
// (including when the interface font grows). Never wrap across field pairs.
func settingsRow(c *ui.Context, p uikit.Palette, label string, value func(caption ui.Element)) {
	basis := max(float32(144), uikit.UIFontSize(c, 150))
	ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).GapX(uikit.GapFields).GapY(4).Children(func() {
		caption := ui.Text(c, label).FontSize(uikit.UIFontSize(c, uikit.TypeBody)).TextColor(p.Text).
			Basis(basis).Grow(1).MinWidth(0)
		ui.Column(c).Basis(basis + 24).Grow(1).MinWidth(0).Children(func() { value(caption) })
	})
}

func settingsMenu(c *ui.Context, selected *string, choices []string, icons uikit.SelectIconFunc) ui.Element {
	return uikit.Select(c, selected, choices, icons).FillWidth().Height(uikit.ControlHeight(c)).Value(*selected).Tooltip(*selected)
}

func settingsSelect(c *ui.Context, p uikit.Palette, label string, selected *string, choices []string, icons uikit.SelectIconFunc) ui.Element {
	var trigger ui.Element
	settingsRow(c, p, label, func(caption ui.Element) {
		trigger = settingsMenu(c, selected, choices, icons).LabelledBy(caption)
	})
	return trigger
}

func settingsCheck(c *ui.Context, checked *bool, label string, disabled bool) ui.Element {
	return uikit.ActionCursor(ui.Checkbox(c, checked, label).FillWidth().MinHeight(24).Disabled(disabled))
}

func settingsNote(c *ui.Context, p uikit.Palette, text string) ui.Element {
	return ui.Text(c, text).FillWidth().FontSize(uikit.UIFontSize(c, uikit.TypeCaption)).TextColor(p.Muted)
}

// A dialog action can span lines at large text sizes. Use the standard
// control height as a floor, not a hard cap on a single-line button label.
func settingsAction(c *ui.Context, p uikit.Palette, label string, icon *ui.SVG) ui.Element {
	button := uikit.ActionCursor(ui.Button(c, "")).AlignSelf(ui.Start).MaxWidthPercent(100).
		Padding(5, 12).MinHeight(uikit.ControlHeight(c)).Radius(uikit.RadiusControl).Label(label)
	button.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(14).TextColor(p.Text).Shrink(0)
		}
		ui.Text(c, label).MinWidth(0).FontSize(uikit.UIFontSize(c, uikit.TypeBody)).TextColor(p.Text)
	})
	return button
}

// Caption association makes the label focus its own input even after wrapping.
func settingsInput(c *ui.Context, p uikit.Palette, label string, value *string, placeholder string) ui.Element {
	var field ui.Element
	settingsRow(c, p, label, func(caption ui.Element) {
		field = uikit.TextInput(c, value).FillWidth().MinWidth(0).Font("monospace").Placeholder(placeholder).LabelledBy(caption)
	})
	return field
}

func settingsMode(c *ui.Context, p uikit.Palette, label string, index *int, options []string) bool {
	choice := options[*index]
	if !settingsSelect(c, p, label, &choice, options, nil).Changed() {
		return false
	}
	for i, option := range options {
		if choice == option {
			*index = i
			return true
		}
	}
	return false
}
