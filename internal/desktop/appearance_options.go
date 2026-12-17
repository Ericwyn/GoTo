package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/desktop/uikit"
)

var interfaceScales = [...]float32{1, 1.1, 1.2, 1.3, 1.4, 1.5, 2}

func normalizedInterfaceScale(v float32) float32 {
	for _, allowed := range interfaceScales {
		if v == allowed {
			return v
		}
	}
	return 1
}

func (s *configStore) interfaceScale() float32 {
	if s == nil {
		return 1
	}
	return normalizedInterfaceScale(s.cfg.InterfaceScale)
}

func (s *configStore) setInterfaceScale(v float32) {
	s.cfg.InterfaceScale = normalizedInterfaceScale(v)
	_ = s.save()
	if s.onScaleChanged != nil {
		s.onScaleChanged()
	}
}

func (s *configStore) separateTitleBar() bool {
	return s != nil && s.cfg.SeparateTitleBar
}

func (s *configStore) setSeparateTitleBar(v bool) {
	s.cfg.SeparateTitleBar = v
	_ = s.save()
}

func interfaceScaleLabel(v float32) string { return fmt.Sprintf("%g×", v) }

func interfaceScaleChoices() []string {
	choices := make([]string, len(interfaceScales))
	for i, v := range interfaceScales {
		choices[i] = interfaceScaleLabel(v)
	}
	return choices
}

func appearanceExtraSettings(c *ui.Context, p uikit.Palette, m *messages, cfg *configStore) {
	choice := interfaceScaleLabel(cfg.interfaceScale())
	if settingsSelect(c, p, m.InterfaceScaleLabel, &choice, interfaceScaleChoices(), uikit.SameIcon(uikit.IconMonitor)).Changed() {
		for _, v := range interfaceScales {
			if interfaceScaleLabel(v) == choice {
				cfg.setInterfaceScale(v)
				// Rebuild at the new logical size in this frame.
				c.SetZoom(v)
				break
			}
		}
	}
	settingsNote(c, p, m.InterfaceScaleHint)
	ui.Divider(c).Background(p.Hairline)
	ui.Row(c).Gap(uikit.GapRelated).FillWidth().AlignItems(ui.Center).Children(func() {
		enabled := cfg.separateTitleBar()
		toggle := uikit.Switch(c, &enabled).Label(m.SeparateTitleBarToggle)
		label := ui.Text(c, m.SeparateTitleBarToggle).FontSize(uikit.UIFontSize(c, uikit.TypeBody)).TextColor(p.Text).Grow(1).MinWidth(0)
		if toggle.LabelledBy(label).Changed() {
			cfg.setSeparateTitleBar(enabled)
		}
	})
	settingsNote(c, p, m.SeparateTitleBarHint)
}

// Invalidate, rather than rebuild windows: each keeps its buffers, selections
// and unsaved edits. Update also works with lifecycle test doubles.
func (m *Manager) invalidateWindows() {
	for _, a := range m.workspaces {
		if a.win != nil && !a.win.IsDestroyed() {
			a.win.Update(func() {})
		}
	}
	if m.welcome != nil && m.welcome.win != nil && !m.welcome.win.IsDestroyed() {
		m.welcome.win.Update(func() {})
	}
}
