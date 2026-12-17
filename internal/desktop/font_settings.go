package desktop

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/Ericwyn/goto/internal/desktop/uikit"
)

type fontCatalog struct {
	families []ui.FontFamily
	names    map[string]string
}

func newFontCatalog(families []ui.FontFamily) fontCatalog {
	catalog := fontCatalog{names: map[string]string{}}
	for _, f := range families {
		f.Name = strings.TrimSpace(f.Name)
		key := strings.ToLower(f.Name)
		if f.Name == "" {
			continue
		}
		if _, ok := catalog.names[key]; ok {
			continue
		}
		catalog.names[key] = f.Name
		catalog.families = append(catalog.families, f)
	}
	slices.SortFunc(catalog.families, func(a, b ui.FontFamily) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return catalog
}

// MyGo caches the OS enumeration too. Keep our normalized index so rendering
// editors never enumerates/copies hundreds of families per text node or frame.
var installedFontCatalog = sync.OnceValue(func() fontCatalog { return newFontCatalog(ui.FontFamilies()) })

func (f fontCatalog) resolve(name, fallback string) string {
	if name = strings.TrimSpace(name); name != "" {
		if resolved, ok := f.names[strings.ToLower(name)]; ok {
			return resolved
		}
	}
	return fallback
}

func (f fontCatalog) choices(code bool, defaultLabel string) []string {
	out := []string{defaultLabel}
	if code {
		for _, family := range f.families {
			if family.Monospaced {
				out = append(out, family.Name)
			}
		}
	}
	for _, family := range f.families {
		if !code || !family.Monospaced {
			out = append(out, family.Name)
		}
	}
	return out
}

var interfaceFontSizes = []int{11, 12, 13, 14, 15, 16, 18, 20}

func (s *configStore) interfaceFontSize() int {
	if s == nil || !slices.Contains(interfaceFontSizes, s.cfg.InterfaceFontSize) {
		return int(uikit.DefaultUIFontSize())
	}
	return s.cfg.InterfaceFontSize
}
func (s *configStore) setInterfaceFontSize(size int) error {
	if size != 0 && !slices.Contains(interfaceFontSizes, size) {
		return fmt.Errorf("invalid interface font size: %d", size)
	}
	previous := s.cfg.InterfaceFontSize
	s.cfg.InterfaceFontSize = size
	if err := s.save(); err != nil {
		s.cfg.InterfaceFontSize = previous
		return err
	}
	if s.onFontsChanged != nil {
		s.onFontsChanged()
	}
	return nil
}

func (s *configStore) interfaceFont() string {
	if s == nil || strings.TrimSpace(s.cfg.InterfaceFont) == "" {
		return ""
	}
	return installedFontCatalog().resolve(s.cfg.InterfaceFont, "")
}
func (s *configStore) codeFont() string {
	if s == nil || strings.TrimSpace(s.cfg.CodeFont) == "" {
		return "monospace"
	}
	return installedFontCatalog().resolve(s.cfg.CodeFont, "monospace")
}

// Keep the requested name if a font disappears: use the default now and apply
// it again when the user reinstalls it, without rewriting their preference.
func (s *configStore) setFontFamily(code bool, name string) error {
	name = strings.TrimSpace(name)
	if name != "" {
		canonical := installedFontCatalog().resolve(name, "")
		if canonical == "" {
			return fmt.Errorf("font family %q is unavailable", name)
		}
		name = canonical
	}
	previous := s.cfg
	if code {
		s.cfg.CodeFont = name
	} else {
		s.cfg.InterfaceFont = name
	}
	if err := s.save(); err != nil {
		s.cfg = previous
		return err
	}
	if s.onFontsChanged != nil {
		s.onFontsChanged()
	}
	return nil
}

func (a *App) codeFont() string {
	if a == nil || a.mgr == nil {
		return "monospace"
	}
	return a.mgr.cfg.codeFont()
}
func (a *App) applyCodeFont(ed *editor.State) {
	if ed == nil {
		return
	}
	ed.Font.Family = a.codeFont()
	if a != nil && a.mgr != nil {
		ed.Font.Size = float32(a.mgr.workspacePrefs().fontSize())
	}
}
func (a *App) applyDiffFont(d *editor.DiffState) {
	if d == nil {
		return
	}
	d.Font.Family = a.codeFont()
	if a != nil && a.mgr != nil {
		d.Font.Size = float32(a.mgr.workspacePrefs().fontSize())
	}
}

type fontMessages struct{ Section, Interface, Code, Default, SearchHint, Note, Missing, SampleUI, SampleCode string }

func fontMessagesFor(l language) fontMessages {
	if l == langEnglish {
		return fontMessages{"Fonts", "Interface font", "Code font", "System default", "Type a font name to filter", "Installed fonts on this device only. Code fonts list monospaced families first. Newly installed fonts appear after restart.", "Unavailable: %s — using system default", "GoTo · Request settings · 请求设置", "const status = 200; // 字体预览"}
	}
	return fontMessages{"字体", "界面字体", "代码字体", "系统默认", "输入字体名称筛选", "仅使用本机已安装字体；代码字体优先列出等宽字体。新安装的字体重启后显示。", "字体不可用：%s，当前使用系统默认", "GoTo · 请求设置 · Request settings", "const status = 200; // 字体预览"}
}

func fontSettingsGroup(c *ui.Context, p uikit.Palette, cfg *configStore, setStatus func(string)) {
	m := fontMessagesFor(cfg.language())
	catalog := installedFontCatalog()
	settingsGroup(c, p, m.Section, func() {
		for _, code := range []bool{false, true} {
			label, key, requested, family := m.Interface, "interface-font-select", cfg.cfg.InterfaceFont, cfg.interfaceFont()
			if code {
				label, key, requested, family = m.Code, "code-font-select", cfg.cfg.CodeFont, cfg.codeFont()
			}
			ui.Column(c).Key(key).FillWidth().Gap(4).Children(func() {
				choice := requested
				if choice == "" {
					choice = m.Default
				}
				settingsRow(c, p, label, func(caption ui.Element) {
					picker := ui.Combobox(c, &choice, catalog.choices(code, m.Default)).FillWidth().Height(uikit.ControlHeight(c)).
						Label(key).LabelledBy(caption).Tooltip(m.SearchHint)
					if picker.Changed() {
						name := choice
						if name == m.Default {
							name = ""
						}
						if err := cfg.setFontFamily(code, name); err != nil {
							if setStatus != nil {
								setStatus(err.Error())
							}
						} else {
							c.Invalidate()
						}
					}
				})
				if requested != "" && catalog.resolve(requested, "") == "" {
					settingsNote(c, p, fmt.Sprintf(m.Missing, requested)).TextColor(p.Warning)
				}
				sample, previewSize := m.SampleUI, uikit.UIFontSize(c, uikit.TypeBody)
				if code {
					sample, previewSize = m.SampleCode, 13
				}
				ui.Text(c, sample).Font(family).FontSize(previewSize).FillWidth().Label(key + "-preview").TextColor(p.Muted)
			})
		}
		sizeLabel := "界面字号"
		hint := "仅调整界面文字，不改变整体缩放或代码字号。"
		if cfg.language() == langEnglish {
			sizeLabel = "Interface font size"
			hint = "Changes interface text only, independently of zoom and code font size."
		}
		options := []string{m.Default}
		for _, size := range interfaceFontSizes {
			options = append(options, strconv.Itoa(size)+" px")
		}
		choice := m.Default
		if cfg.cfg.InterfaceFontSize != 0 {
			choice = strconv.Itoa(cfg.interfaceFontSize()) + " px"
		}
		settingsRow(c, p, sizeLabel, func(caption ui.Element) {
			if settingsMenu(c, &choice, options, uikit.SameIcon(uikit.IconType)).Label("interface-font-size").DescribedBy(caption).Changed() {
				size := 0
				if choice != m.Default {
					size, _ = strconv.Atoi(strings.TrimSuffix(choice, " px"))
				}
				if err := cfg.setInterfaceFontSize(size); err != nil {
					if setStatus != nil {
						setStatus(err.Error())
					}
				} else {
					c.Invalidate()
				}
			}
		})
		settingsNote(c, p, hint)
		settingsNote(c, p, m.Note)
	})
}
