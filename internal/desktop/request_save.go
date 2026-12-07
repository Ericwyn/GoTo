package desktop

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/desktop/uikit"
)

// requestSaveControl stays visible for clean requests too: Save As must always
// be reachable. Its neutral split face matches Send without competing
// with that primary action; unsaved changes accent only the Save label.
func (a *App) requestSaveControl(c *ui.Context, p uikit.Palette, tab *Tab) {
	if tab == nil || tab.Kind != "request" {
		return
	}
	m := a.msg()
	ui.Row(c).Height(uikit.SendButtonHeight).Shrink(0).AlignItems(ui.Center).Label("request-save-split").Children(func() {
		main := headerActionBase(c, p).Height(uikit.SendButtonHeight).Radius(8, 0, 0, 8).Label(m.Save + " ⌘S").Tooltip(m.Save + " ⌘S")
		color := p.Text
		if tab.Dirty {
			color = p.Accent
		}
		main.Children(func() { ui.Text(c, m.Save).FontSize(uikit.UIFontSize(c, 13)).TextColor(color).SingleLine() })
		if main.Clicked() {
			a.saveActiveWithFeedback()
		}
		menu := headerActionBase(c, p).Height(uikit.SendButtonHeight).Width(28).Padding(0).Center().Radius(0, 8, 8, 0).
			BorderWidth(1, 1, 1, 0).Label(m.SaveOptions).Tooltip(m.SaveOptions)
		menu.Children(func() { ui.Icon(c, uikit.IconChevron).FontSize(11).TextColor(p.Muted) })
		uikit.WithMenuWithPalette(c, p, menu, func(mm *ui.Menu) {
			if mm.Item(m.SaveAs).Chosen() {
				a.openRequestSaveAs(tab)
			}
		})
	})
}

type requestSaveAs struct {
	project           *projectState
	tab               *Tab
	open              bool
	name, folder, err string
}

func (a *App) openRequestSaveAs(tab *Tab) {
	if tab == nil || tab.Kind != "request" || tab.Entry == nil || a.ps == nil {
		return
	}
	name := tab.Entry.Request.Name + " copy"
	folder := collectionRelOf(filepath.ToSlash(filepath.Dir(tab.Entry.RelPath)))
	if tab.Unsaved {
		name = tab.Title
		folder = tab.DraftFolder
	}
	a.saveAs = &requestSaveAs{project: a.ps, tab: tab, open: true,
		name: name, folder: folder}
}

func (a *App) submitRequestSaveAs() {
	st := a.saveAs
	if st == nil || st.project != a.ps || st.tab == nil {
		return
	}
	if strings.TrimSpace(st.name) == "" {
		st.err = a.msg().ErrEnterRequestName
		return
	}
	if st.tab.Unsaved {
		if err := st.project.persistDraft(st.tab, st.folder, st.name); err != nil {
			st.err = err.Error()
			return
		}
		st.open = false
		a.status = translate(a.msg().Saved, st.tab.Entry.RelPath)
		a.notifySuccess(a.feedbackMsg().SaveSuccess)
		a.requestTreeRepaint()
		return
	}
	request, err := requestFromTab(st.tab)
	if err != nil {
		st.err = err.Error()
		return
	}
	entry, err := st.project.project.SaveRequestAs(request, st.folder, st.name)
	if err != nil {
		st.err = err.Error()
		return
	}
	st.project.expandChain(filepath.ToSlash(filepath.Dir(entry.RelPath)))
	st.project.openRequest(entry)
	st.project.activeTab().ImportedSecrets = st.tab.ImportedSecrets
	st.project.sel = "req:" + entry.Request.ID
	st.open = false
	a.status = translate(a.msg().Created, entry.RelPath)
	a.notifySuccess(a.feedbackMsg().SaveSuccess)
	a.requestTreeRepaint()
}

func (a *App) requestSaveAsModal(c *ui.Context, t *ui.Theme) {
	st := a.saveAs
	if st == nil || !st.open {
		return
	}
	if st.project != a.ps {
		st.open = false
		return
	}
	m := a.msg()
	uikit.Modal(c, &st.open, func() {
		ui.Column(c).Width(min(float32(420), uikit.DialogWidth(c))).Gap(uikit.GapFields).Children(func() {
			uikit.DialogTitle(c, m.SaveAs)
			ui.Text(c, m.NameLabel).TextColor(t.TextMuted)
			if uikit.TextInput(c, &st.name).FillWidth().Label("save-as-name").Submitted() {
				a.submitRequestSaveAs()
			}
			ui.Text(c, translate(m.TargetFolder, folderLabel(st.folder))).TextColor(t.TextMuted)
			uikit.MenuButton(c, folderLabel(st.folder), func(mm *ui.Menu) {
				for _, folder := range folderChoices(st.project.project) {
					if mm.Item(folder).Chosen() {
						st.folder = folder
						if folder == "(root)" {
							st.folder = ""
						}
					}
				}
			})
			if st.err != "" {
				ui.Text(c, st.err).TextColor(t.Danger)
			}
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if uikit.Button(c, m.Cancel).Clicked() {
					st.open = false
				}
				if uikit.PrimaryButton(c, m.Save).Label("confirm-save-as").Clicked() {
					a.submitRequestSaveAs()
				}
			})
		})
	})
}
