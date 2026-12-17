package desktop

import (
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
	"github.com/Ericwyn/goto/internal/desktop/uikit"
)

// BuildInteropProjectMenuItems appends B08 Import / Export / Undo items to the
// project dropdown menu.
func (a *App) BuildInteropProjectMenuItems(c *ui.Context, mm *ui.Menu) {
	if a == nil || a.ps == nil || mm == nil {
		return
	}
	im := a.interopMsg()
	mm.Separator()
	if mm.Item(im.ImportMenuLabel).Chosen() {
		a.OpenImportModal(ImportSourcePostman)
	}
	if mm.Item(im.ImportCURLMenuLabel).Chosen() {
		a.OpenImportCURLModal()
	}
	if mm.Item(im.ExportMenuLabel).Chosen() {
		a.OpenExportModal(ExportKindPortableProj)
	}
	st := a.peekInteropState()
	hasUndo := st != nil && st.LastReceipt != nil
	if mm.Item(im.UndoLastImportMenu).Disabled(!hasUndo).Chosen() {
		a.RollbackLastImport()
	}
}

// BuildInteropNewMenuItems appends B08 Import items to the top-bar "+" menu.
func (a *App) BuildInteropNewMenuItems(mm *ui.Menu) {
	if a == nil || a.ps == nil || mm == nil {
		return
	}
	im := a.interopMsg()
	mm.Separator()
	if mm.Item(im.ImportCURLMenuLabel).Chosen() {
		a.OpenImportCURLModal()
	}
	if mm.Item(im.ImportMenuLabel).Chosen() {
		a.OpenImportModal(ImportSourcePostman)
	}
}

// InteropModals renders the B08 Import and Export modals when open. When both
// modals are closed, it returns immediately without allocating UI nodes or
// requesting frames.
func (a *App) InteropModals(c *ui.Context, t *ui.Theme) {
	st := a.peekInteropState()
	if st == nil {
		return
	}
	if st.ImportOpen {
		a.importModal(c, t, st)
	}
	if st.ExportOpen && st.ExportKind == ExportKindCURL {
		a.codeModal(c, t, st)
	} else if st.ExportOpen {
		a.exportModal(c, t, st)
	}
}

// InteropView wraps a.View(c) and renders a.InteropModals(c, c.Theme()) so
// headless UI tests can exercise the full B08 workflow even when shared files
// are reverted to baseline.
func (a *App) InteropView(c *ui.Context) {
	a.View(c)
	a.InteropModals(c, c.Theme())
}

func (a *App) importModal(c *ui.Context, t *ui.Theme, st *InteropState) {
	if st.ImportSourceKind == ImportSourceCURL {
		a.curlDraftImportModal(c, t, st)
		return
	}
	im := a.interopMsg()
	p := uikit.PaletteFor(t)

	uikit.Modal(c, &st.ImportOpen, func() {
		uikit.DialogContentAuto(c, 780, 660).Children(func() {
			// Header row
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
				uikit.DialogTitle(c, im.ImportModalTitle).TextColor(p.Text).Grow(1).MinWidth(0).SingleLine().Tooltip(im.ImportModalTitle)
				ui.Box(c).Grow(1)
				if st.LastReceipt != nil {
					if uikit.ActionCursor(uikit.Button(c, im.UndoLastImportButton)).Clicked() {
						a.RollbackLastImport()
					}
				}
				if uikit.Button(c, im.CloseButton).Shrink(0).Label("tool-dialog-close").Clicked() {
					st.ImportOpen = false
				}
			})

			ui.Scroll(c).FillWidth().MinHeight(0).Label("tool-dialog-scroll").Children(func() {
				ui.Column(c).FillWidth().Gap(uikit.GapFields).Children(func() {
					// Source selector + Conflict strategy selector
					ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Column(c).Grow(1).Gap(4).Children(func() {
							ui.Text(c, im.SourceLabel).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
							sourceLabels := []string{im.SourceCURL, im.SourcePostman, im.SourcePortableBundle}
							if _, changed := uikit.FormSegmented(c, p, &st.ImportSourceKind, sourceLabels); changed {
								st.ConflictPolicyIdx = defaultConflictPolicyIdx(st.ImportSourceKind)
								st.StagedPlan = nil
								st.ImportErr = ""
							}
						})
						ui.Column(c).Grow(1).Gap(4).Children(func() {
							ui.Text(c, im.ConflictPolicyLabel).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
							policyLabels := []string{im.PolicyFail, im.PolicyRename, im.PolicyOverwrite, im.PolicySkip}
							if _, changed := uikit.FormSegmented(c, p, &st.ConflictPolicyIdx, policyLabels); changed && st.StagedPlan != nil {
								a.StageImportPreview()
							}
						})
					})

					// Target Folder + Target Environment inputs
					ui.Row(c).FillWidth().Gap(12).Children(func() {
						ui.Column(c).Grow(1).Gap(4).Children(func() {
							ui.Text(c, im.TargetFolderLabel).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
							uikit.TextInput(c, &st.ImportTargetFolder).FillWidth().Placeholder(im.RootFolderPlaceholder)
						})
						ui.Column(c).Grow(1).Gap(4).Children(func() {
							ui.Text(c, im.TargetEnvLabel).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
							uikit.TextInput(c, &st.ImportTargetEnv).FillWidth().Placeholder("dev")
						})
					})

					// Source input (cURL text vs file path)
					if st.ImportSourceKind == ImportSourceCURL {
						ui.Text(c, im.CURLInputLabel).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
						uikit.TextArea(c, &st.CURLInput).FillWidth().Height(150).Font(a.codeFont()).FontSize(12).
							Placeholder(im.CURLPlaceholder).Label("curl-import-input")
					} else {
						ui.Text(c, im.FilePathLabel).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
							if uikit.TextInput(c, &st.ImportFilePath).Grow(1).Placeholder(im.FilePathPlaceholder).Submitted() {
								a.StageImportPreview()
							}
							if uikit.ActionCursor(uikit.Button(c, im.BrowseFileButton)).Clicked() {
								a.pickLocalFileDialog(func(chosen string) {
									st.ImportFilePath = chosen
									a.StageImportPreview()
								})
							}
						})
					}

					// Error / Notice banner
					if st.ImportErr != "" {
						ui.Text(c, a.displayImportError(st.ImportErr)).FontSize(uikit.UIFontSize(c, 12)).TextColor(t.Danger)
					}
					if st.ImportNotice != "" {
						ui.Text(c, a.displayImportNotice(st.ImportNotice)).FontSize(uikit.UIFontSize(c, 12)).TextColor(t.Success)
					}

					// Preview panel
					ui.Text(c, im.PreviewSectionTitle).FontSize(uikit.UIFontSize(c, 13)).FontWeight(600).TextColor(p.Text)
					ui.Scroll(c).FillWidth().MinHeight(96).MaxHeight(320).Padding(12).
						Background(p.Sidebar).Radius(8).BorderWidth(1).BorderColor(p.Hairline).Children(func() {
						ui.Column(c).FillWidth().Gap(8).Children(func() {
							if st.StagedPlan == nil {
								ui.Text(c, im.NoPreviewYet).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
								return
							}
							prev := st.StagedPlan.Preview()
							badgeText := im.CanApplyBadge
							badgeColor := t.Success
							if !prev.CanApply {
								badgeText = im.BlockedBadge
								badgeColor = t.Danger
							}
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
								ui.Text(c, "["+badgeText+"]").FontSize(uikit.UIFontSize(c, 12)).FontWeight(600).TextColor(badgeColor)
								ui.Text(c, fmt.Sprintf("%s (%s)", prev.Format, prev.FormatVersion)).Font("monospace").FontSize(12).TextColor(p.Muted)
							})
							ui.Text(c, a.displayImportSummary(prev)).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Text)

							// Conflicts
							if len(prev.Conflicts) > 0 {
								ui.Text(c, im.ConflictsHeading).FontSize(uikit.UIFontSize(c, 12)).FontWeight(600).TextColor(t.Danger)
								for _, cf := range prev.Conflicts {
									ui.Text(c, "• "+a.displayConflict(cf)).FontSize(uikit.UIFontSize(c, 12)).TextColor(t.Danger)
								}
							}

							// Staged file changes
							if len(prev.Changes) > 0 {
								ui.Text(c, fmt.Sprintf("%s (%d)", im.ChangesHeading, len(prev.Changes))).FontSize(uikit.UIFontSize(c, 12)).FontWeight(600).TextColor(p.Text)
								for _, ch := range prev.Changes {
									ui.Text(c, a.displayChangeLine(ch)).Font("monospace").FontSize(11).TextColor(p.Text)
								}
							}

							// ID Mappings
							if len(prev.IDMappings) > 0 {
								ui.Text(c, fmt.Sprintf("%s (%d)", im.IDMappingsHeading, len(prev.IDMappings))).FontSize(uikit.UIFontSize(c, 12)).FontWeight(600).TextColor(p.Text)
								for _, mp := range prev.IDMappings {
									ui.Text(c, a.displayIDMappingLine(mp)).Font("monospace").FontSize(11).TextColor(p.Muted)
								}
							}

							// Variables, Secrets, Local File Slots
							if len(prev.Variables) > 0 || len(prev.SecretBindings) > 0 || len(prev.LocalFileSlots) > 0 {
								ui.Text(c, im.SecretsVarsHeading).FontSize(uikit.UIFontSize(c, 12)).FontWeight(600).TextColor(p.Text)
								for _, v := range prev.Variables {
									ui.Text(c, a.displayVariableLine(v)).Font("monospace").FontSize(11).TextColor(p.Muted)
								}
								for _, slot := range prev.LocalFileSlots {
									ui.Text(c, a.displayLocalFileSlot(slot)).Font("monospace").FontSize(11).TextColor(t.Warning)
								}
							}

							// Losses & Warnings
							if len(prev.Losses) > 0 {
								ui.Text(c, fmt.Sprintf("%s (%d)", im.LossesHeading, len(prev.Losses))).FontSize(uikit.UIFontSize(c, 12)).FontWeight(600).TextColor(t.Warning)
								for _, l := range prev.Losses {
									col := p.Muted
									switch l.Severity {
									case core.LossBlocked:
										col = t.Danger
									case core.LossWarning, core.LossUnsupported, core.LossSecurityScrubbed:
										col = t.Warning
									}
									ui.Text(c, a.displayLossLine(l)).FontSize(uikit.UIFontSize(c, 12)).TextColor(col)
								}
							}
						})
					})

				})
			})
			// Footer action buttons
			ui.Row(c).FillWidth().Gap(8).Justify(ui.End).AlignItems(ui.Center).Wrap().Shrink(0).Children(func() {
				if uikit.ActionCursor(uikit.Button(c, im.PreviewButton)).Clicked() {
					a.StageImportPreview()
				}
				canApply := st.StagedPlan != nil && st.StagedPlan.Preview().CanApply
				applyBtn := uikit.PrimaryButton(c, im.ConfirmApplyButton)
				if !canApply {
					applyBtn.Disabled(true)
				}
				if uikit.ActionCursor(applyBtn).Clicked() && canApply {
					a.ConfirmAndApplyImport()
				}
			})
		})
	})
}

type exportFormatEntry struct {
	kind  int
	label string
	group string
}

func exportFormatEntries(im *interopMessages) []exportFormatEntry {
	return []exportFormatEntry{
		{ExportKindPortableReq, im.ExportKindPortableReq, im.ExportGroupSingle},
		{ExportKindPortableFolder, im.ExportKindPortableFolder, im.ExportGroupBulk},
		{ExportKindPortableProj, im.ExportKindPortableProj, im.ExportGroupBulk},
		{ExportKindPostmanCol, im.ExportKindPostmanCol, im.ExportGroupBulk},
		{ExportKindPostmanEnv, im.ExportKindPostmanEnv, im.ExportGroupEnvironment},
	}
}

func exportKindLabel(im *interopMessages, kind int) string {
	for _, e := range exportFormatEntries(im) {
		if e.kind == kind {
			return e.label
		}
	}
	return im.ExportKindPortableProj
}

func exportScopeNote(im *interopMessages, kind int) string {
	switch kind {
	case ExportKindPortableReq:
		return im.ExportScopeRequestBundle
	case ExportKindPortableFolder:
		return im.ExportScopeFolder
	case ExportKindPortableProj, ExportKindPostmanCol:
		return im.ExportScopeProject
	case ExportKindPostmanEnv:
		return im.ExportScopeEnvironment
	default:
		return ""
	}
}

// exportFormatRow is the export dialog's left navigation item. It is a quiet
// list row with a selected wash instead of another segmented control, keeping
// the focus on the code/manifest preview on the right.
func exportFormatRow(c *ui.Context, p uikit.Palette, st *InteropState, label string, kind int, refresh func()) {
	selected := st.ExportKind == kind
	row := uikit.ActionCursor(ui.ButtonBase(c)).Key("export-kind:"+label).FillWidth().Height(32).
		Padding(0, 10).Radius(6).Label(label).AlignItems(ui.Center)
	switch {
	case selected:
		row.Background(p.Hover)
	case row.Hovered():
		row.Background(p.Hover)
	}
	row.Children(func() {
		color := p.Muted
		weight := 400
		if selected {
			color, weight = p.Text, 600
		}
		ui.Text(c, label).FontSize(uikit.UIFontSize(c, uikit.TypeBody)).FontWeight(weight).
			TextColor(color).SingleLine()
	})
	if row.Clicked() {
		if st.ExportKind != kind {
			st.ExportKind = kind
			refresh()
		}
	}
}

func (a *App) exportFormatList(c *ui.Context, p uikit.Palette, st *InteropState, entries []exportFormatEntry) {
	last := ""
	for _, e := range entries {
		if e.group != last {
			if last != "" {
				ui.Box(c).Height(8).Shrink(0)
			}
			ui.Text(c, e.group).FontSize(uikit.UIFontSize(c, 11)).FontWeight(600).
				TextColor(p.Faint).Padding(0, 8).Shrink(0)
			last = e.group
		}
		exportFormatRow(c, p, st, e.label, e.kind, a.RefreshExportPreview)
	}
}

// exportTargetRow keeps scope selection visible only where the user can
// meaningfully adjust it. cURL and request bundles follow the request that
// opened the dialog, so they do not repeat a redundant path field.
func (a *App) exportTargetRow(c *ui.Context, p uikit.Palette, im *interopMessages, st *InteropState) {
	switch st.ExportKind {
	case ExportKindPortableReq:
		if entry := a.resolveExportRequestEntry(st.ExportTargetReqRel); entry != nil && entry.Request != nil {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, im.RequestLabel).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted)
				ui.Text(c, entry.RelPath).Font(a.codeFont()).FontSize(11).TextColor(p.Muted).
					SingleLine().Grow(1).MinWidth(0).Tooltip(entry.RelPath)
			})
		}
	case ExportKindPortableFolder:
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, im.TargetFolderLabel+im.LabelColon).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
			if uikit.TextInput(c, &st.ExportTargetFolder).Grow(1).Placeholder("collections/folder").Submitted() {
				a.RefreshExportPreview()
			}
		})
	case ExportKindPostmanEnv:
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, im.TargetEnvLabel+im.LabelColon).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
			if uikit.TextInput(c, &st.ExportTargetEnvID).Grow(1).Placeholder("dev").Submitted() {
				a.RefreshExportPreview()
			}
		})
	}
}

func selectedPreviewRange(text string, start, end int) string {
	runes := []rune(text)
	if start > end {
		start, end = end, start
	}
	start = max(0, min(start, len(runes)))
	end = max(0, min(end, len(runes)))
	return string(runes[start:end])
}

func (a *App) exportToFileFromDialog(st *InteropState) {
	if st == nil {
		return
	}
	if st.ExportKind != ExportKindCURL {
		a.ExecuteExportToFile()
		return
	}
	preview := st.ExportCURL
	if preview == nil {
		return
	}
	win := a.win
	nw, ok := win.(nativeWindower)
	if !ok || nw.nativeWindow() == nil {
		st.ExportErr = a.msg().WindowNotReady
		return
	}
	// Save (not Open) allows a new filename and prompts before replacement.
	opts := mygo.SaveDialogOptions{Parent: nw.nativeWindow(), Title: a.interopMsg().SaveToFileButton,
		DefaultPath: "request.curl", ButtonLabel: a.msg().Save}
	go func() {
		path, err := mygo.Dialog.Save(opts)
		win.Update(func() {
			if a.closed || win.IsDestroyed() || !st.ExportOpen || st.ExportCURL != preview {
				return
			}
			if err != nil {
				st.ExportErr = err.Error()
			} else if path != "" {
				a.saveCURLPreview(st, path)
			}
		})
	}()
}

// codeModal is intentionally separate from package export. It generates code
// for the current request only, defaulting to runnable cURL with an optional
// redaction switch. More language targets can be added here without mixing in
// collection or project export concerns.
func (a *App) codeModal(c *ui.Context, t *ui.Theme, st *InteropState) {
	im := a.interopMsg()
	p := uikit.PaletteFor(t)
	var selectedText string

	uikit.Modal(c, &st.ExportOpen, func() {
		uikit.DialogContent(c, 820, 620).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
				uikit.DialogTitle(c, im.CodeModalTitle).TextColor(p.Text).Grow(1).MinWidth(0).SingleLine().Tooltip(im.CodeModalTitle)
				if b := uikit.IconButton(c, p, uikit.IconClose, im.CloseButton).Label("code-close").Size(24, 24); b.Clicked() {
					st.ExportOpen = false
				}
			})

			if entry := a.resolveExportRequestEntry(st.ExportTargetReqRel); entry != nil && entry.Request != nil {
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, im.RequestLabel).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted)
					label := entry.RelPath
					if label == "" {
						label = entry.Request.Name
					}
					ui.Text(c, label).Font(a.codeFont()).FontSize(11).TextColor(p.Muted).
						SingleLine().Grow(1).MinWidth(0).Tooltip(label)
				})
			}

			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Text(c, im.CodeLanguageLabel).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
				if uikit.CompactSegmented(c, p, &st.ExportCURLShell, "Bash / zsh", "CMD", "PowerShell 7.3+").Label("curl-shell").Changed() {
					a.RefreshExportPreview()
				}
			})
			hint := im.CodeScopeCURL
			switch core.CURLShell(st.ExportCURLShell) {
			case core.CURLCMD:
				hint = im.CodeCMDHint
			case core.CURLPowerShell:
				hint = im.CodePowerShellHint
			}
			ui.Text(c, hint).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Muted).Shrink(0)

			if st.ExportCURL != nil {
				note, noteColor := im.ExportRawCredentialNote, p.Warning
				if st.ExportCURLRedact {
					note, noteColor = im.ExportRedactedCURLNote, p.Muted
				}
				ui.Text(c, note).FontSize(uikit.UIFontSize(c, 12)).TextColor(noteColor).Shrink(0)
			}

			ui.Row(c).FillWidth().Height(28).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Text(c, im.ExportKindCURL).FontSize(uikit.UIFontSize(c, 13)).FontWeight(600).
					TextColor(p.Text).Grow(1).SingleLine()
				if uikit.ActionCursor(ui.Checkbox(c, &st.ExportCURLRedact, im.RedactCURL)).Label("export-redact-curl").Changed() {
					a.RefreshExportPreview()
				}
				if b := uikit.IconButton(c, p, uikit.IconRetry, im.RefreshPreviewButton).Label("export-refresh").Size(24, 24); b.Clicked() {
					a.RefreshExportPreview()
				}
				copyButton := uikit.IconButton(c, p, uikit.IconCopy, im.CopyClipboardButton).
					Label(im.CopyClipboardButton).Size(24, 24).Disabled(st.ExportCURL == nil)
				if uikit.ActionCursor(copyButton).Clicked() {
					a.CopyExportPreviewToClipboard(c)
				}
			})

			ui.Box(c).Grow(1).MinHeight(200).FillWidth().Padding(8).Radius(8).
				Background(p.Sidebar).BorderWidth(1).BorderColor(p.Hairline).Clip().Children(func() {
				if st.ExportCURL == nil {
					ui.Text(c, a.displayExportError(st.ExportErr)).FontSize(uikit.UIFontSize(c, 12)).TextColor(t.Danger)
					return
				}
				previewArea := ui.TextAreaBase(c, &st.ExportPreviewText).ReadOnly(true).Grow(1).FillWidth().
					Font(a.codeFont()).FontSize(12).Padding(2).Label("export-preview-text")
				if start, end := previewArea.TextSelection(); start != end {
					selectedText = selectedPreviewRange(st.ExportPreviewText, start, end)
				}
			})
			if st.ExportCURL != nil {
				ui.Text(c, im.ExportSelectionHint).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Faint).Shrink(0)
			}
			if st.ExportCURL != nil && st.ExportErr != "" {
				ui.Text(c, a.displayExportError(st.ExportErr)).FontSize(uikit.UIFontSize(c, 12)).TextColor(t.Danger)
			}
			if st.ExportNotice != "" {
				ui.Text(c, a.displayExportNotice(st.ExportNotice)).FontSize(uikit.UIFontSize(c, 12)).TextColor(t.Success)
			}
			if len(st.ExportLosses) > 0 {
				ui.Scroll(c).FillWidth().MaxHeight(72).Shrink(0).Children(func() {
					ui.Column(c).FillWidth().Gap(3).Children(func() {
						ui.Text(c, fmt.Sprintf("%s (%d)", im.LossesHeading, len(st.ExportLosses))).
							FontSize(uikit.UIFontSize(c, 11)).FontWeight(600).TextColor(t.Warning)
						for _, l := range st.ExportLosses {
							ui.Text(c, a.displayLossLine(l)).FontSize(uikit.UIFontSize(c, 11)).TextColor(t.Warning).SingleLine()
						}
					})
				})
			}

			ui.Row(c).FillWidth().Gap(8).Justify(ui.End).AlignItems(ui.Center).Wrap().Shrink(0).Children(func() {
				if selectedText != "" {
					if uikit.ActionCursor(uikit.PrimaryButton(c, im.CopySelectionButton)).Clicked() {
						if a.copyToClipboard(c, selectedText) {
							st.ExportNotice = a.msg().Copied
						}
					}
				}
				if uikit.ActionCursor(uikit.Button(c, im.SaveToFileButton).Disabled(st.ExportCURL == nil)).Clicked() {
					a.exportToFileFromDialog(st)
				}
				if uikit.ActionCursor(uikit.Button(c, im.CloseButton)).Clicked() {
					st.ExportOpen = false
				}
			})
		})
	})
}

func (a *App) exportModal(c *ui.Context, t *ui.Theme, st *InteropState) {
	im := a.interopMsg()
	p := uikit.PaletteFor(t)
	entries := exportFormatEntries(im)

	uikit.Modal(c, &st.ExportOpen, func() {
		uikit.DialogContent(c, 920, 640).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
				uikit.DialogTitle(c, im.ExportModalTitle).TextColor(p.Text).Grow(1).MinWidth(0).SingleLine().Tooltip(im.ExportModalTitle)
				if b := uikit.IconButton(c, p, uikit.IconClose, im.CloseButton).Label("export-close").Size(24, 24); b.Clicked() {
					st.ExportOpen = false
				}
			})

			ui.Text(c, im.ExportSecurityNote).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted).Shrink(0)

			var previewArea ui.Element
			var selectedText string
			ui.Row(c).Grow(1).MinHeight(0).Gap(18).Children(func() {
				width, _ := c.Size()
				sidebarWidth := float32(190)
				if width < 820 {
					sidebarWidth = 146
				}
				ui.Scroll(c).Width(sidebarWidth).FillHeight().Shrink(0).Label("export-format-list").Children(func() {
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						a.exportFormatList(c, p, st, entries)
					})
				})

				ui.Column(c).Grow(1).FillHeight().MinWidth(0).MinHeight(0).Gap(8).Children(func() {
					a.exportTargetRow(c, p, im, st)

					ui.Row(c).FillWidth().Height(28).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, exportKindLabel(im, st.ExportKind)).FontSize(uikit.UIFontSize(c, 13)).FontWeight(600).
							TextColor(p.Text).Grow(1).SingleLine()
						if b := uikit.IconButton(c, p, uikit.IconRetry, im.RefreshPreviewButton).Label("export-refresh").Size(24, 24); b.Clicked() {
							a.RefreshExportPreview()
						}
						if b := uikit.IconButton(c, p, uikit.IconCopy, im.CopyClipboardButton).Label(im.CopyClipboardButton).Size(24, 24); b.Clicked() {
							a.CopyExportPreviewToClipboard(c)
						}
					})
					ui.Text(c, exportScopeNote(im, st.ExportKind)).FontSize(uikit.UIFontSize(c, 11)).
						TextColor(p.Muted).Shrink(0)

					ui.Box(c).Grow(1).MinHeight(160).FillWidth().Padding(8).Radius(8).
						Background(p.Sidebar).BorderWidth(1).BorderColor(p.Hairline).Clip().Children(func() {
						previewArea = ui.TextAreaBase(c, &st.ExportPreviewText).ReadOnly(true).Grow(1).FillWidth().
							Font(a.codeFont()).FontSize(12).Padding(2).Label("export-preview-text")
					})
					if start, end := previewArea.TextSelection(); start != end {
						selectedText = selectedPreviewRange(st.ExportPreviewText, start, end)
					}

					ui.Text(c, im.ExportSelectionHint).FontSize(uikit.UIFontSize(c, 11)).TextColor(p.Faint).Shrink(0)

					if st.ExportErr != "" {
						ui.Text(c, a.displayExportError(st.ExportErr)).FontSize(uikit.UIFontSize(c, 12)).TextColor(t.Danger)
					}
					if st.ExportNotice != "" {
						ui.Text(c, a.displayExportNotice(st.ExportNotice)).FontSize(uikit.UIFontSize(c, 12)).TextColor(t.Success)
					}

					if len(st.ExportLosses) > 0 {
						ui.Scroll(c).FillWidth().MaxHeight(82).Shrink(0).Children(func() {
							ui.Column(c).FillWidth().Gap(3).Children(func() {
								ui.Text(c, fmt.Sprintf("%s (%d)", im.LossesHeading, len(st.ExportLosses))).
									FontSize(uikit.UIFontSize(c, 11)).FontWeight(600).TextColor(t.Warning)
								for _, l := range st.ExportLosses {
									ui.Text(c, a.displayLossLine(l)).FontSize(uikit.UIFontSize(c, 11)).TextColor(t.Warning).SingleLine()
								}
							})
						})
					}

					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Shrink(0).Children(func() {
						ui.Text(c, im.OutputPathLabel+im.LabelColon).FontSize(uikit.UIFontSize(c, 12)).TextColor(p.Muted)
						uikit.TextInput(c, &st.ExportOutputPath).Grow(1).Placeholder(im.OutputPathPlaceholder)
						if uikit.ActionCursor(uikit.Button(c, im.BrowseFileButton)).Clicked() {
							a.pickLocalFileDialog(func(chosen string) {
								st.ExportOutputPath = chosen
							})
						}
						uikit.ActionCursor(ui.Checkbox(c, &st.ExportOverwrite, im.AllowOverwriteLabel))
					})
				})
			})

			ui.Row(c).FillWidth().Gap(8).Justify(ui.End).AlignItems(ui.Center).Wrap().Shrink(0).Children(func() {
				if selectedText != "" {
					if uikit.ActionCursor(uikit.PrimaryButton(c, im.CopySelectionButton)).Clicked() {
						if a.copyToClipboard(c, selectedText) {
							st.ExportNotice = a.msg().Copied
						}
					}
				}
				if uikit.ActionCursor(uikit.Button(c, im.SaveToFileButton)).Clicked() {
					a.exportToFileFromDialog(st)
				}
				if uikit.ActionCursor(uikit.Button(c, im.CloseButton)).Clicked() {
					st.ExportOpen = false
				}
			})
		})
	})
}
