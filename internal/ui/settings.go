package ui

import (
	"slices"

	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/diagnostic"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type settingsSection int

const (
	settingsAppearance settingsSection = iota
	settingsEditor
	settingsSession
	settingsExecution
	settingsLocalData
)

var settingsSections = [...]string{"Appearance", "Editor", "Session and drafts", "SQL execution", "Local data"}

var settingsDescriptions = [...]string{
	"Choose the interface theme and language.",
	"Adjust how SQL is displayed.",
	"Choose what to keep between sessions.",
	"Choose when to review the destination of an F5 execution.",
	"Control what information is stored on this computer.",
}

type settingsValues struct {
	theme, language, confirmation string
	diagnostics                   diagnostic.LogMode
	wrap, numbers                 bool
	restore, recover, history     bool
}

func readSettings(c config.Config) settingsValues {
	return settingsValues{
		theme: resolveTheme(c.Theme).ID, language: settingsLanguage(c.Language), confirmation: c.ConfirmExecution,
		diagnostics: settingsLogMode(c.DiagnosticLog), wrap: c.Editor.WordWrap, numbers: lineNumbersEnabled(c.Editor),
		restore: c.WorkspaceEnabled(), recover: c.DraftRecoveryEnabled(), history: c.History,
	}
}

func settingsLanguage(id string) string {
	if id == "es" {
		return "es"
	}
	return "en"
}

func settingsLogMode(mode diagnostic.LogMode) diagnostic.LogMode {
	if mode == "" {
		return diagnostic.LogSummary
	}
	return mode
}

type settingsPanel struct {
	*tview.Flex
	ui                                                 *UI
	menu                                               *tview.List
	body, nav, detail                                  *tview.Flex
	form                                               *settingsFields
	sectionTitle, description, caption, note, feedback *tview.TextView
	header, footer                                     *tview.Box
	menuTitle                                          *tview.TextView
	section                                            settingsSection
	original, draft                                    settingsValues
	menuWidth                                          int
}

func (u *UI) openSettings() {
	values := readSettings(u.cfg)
	p := &settingsPanel{
		Flex: tview.NewFlex().SetDirection(tview.FlexRow), ui: u,
		menu: tview.NewList().ShowSecondaryText(false).SetHighlightFullLine(true).SetSelectedFocusOnly(false).SetUseStyleTags(true, false),
		body: tview.NewFlex(), nav: tview.NewFlex().SetDirection(tview.FlexRow), detail: tview.NewFlex().SetDirection(tview.FlexRow),
		header: tview.NewBox(), footer: tview.NewBox(),
		menuTitle:    tview.NewTextView().SetText("  " + u.tr("Categories")),
		sectionTitle: tview.NewTextView().SetDynamicColors(true), description: tview.NewTextView().SetWordWrap(true),
		caption: tview.NewTextView().SetText(u.tr("Editor preview")),
		note:    tview.NewTextView().SetWordWrap(true), feedback: tview.NewTextView().SetWordWrap(true),
		original: values, draft: values,
	}
	p.nav.AddItem(p.menuTitle, 2, 0, false).AddItem(p.menu, 0, 1, true)
	p.menu.SetBorderPadding(0, 0, 1, 1)
	for _, name := range settingsSections {
		label := u.tr(name)
		p.menuWidth = max(p.menuWidth, tview.TaggedStringWidth(label)+4)
		p.menu.AddItem("  "+label, "", 0, nil)
	}
	selectSection := func(index int, _, _ string, _ rune) {
		if p.section != settingsSection(index) {
			p.showSection(settingsSection(index))
		}
	}
	p.menu.SetChangedFunc(selectSection)
	p.menu.SetSelectedFunc(func(index int, main, secondary string, shortcut rune) {
		selectSection(index, main, secondary, shortcut)
		p.enterSection()
	})
	p.showSection(settingsAppearance)
	p.body.AddItem(p.nav, p.menuWidth, 0, true).AddItem(p.detail, 0, 1, false)
	p.AddItem(p.header, 3, 0, false).AddItem(p.body, 0, 1, true).AddItem(p.footer, 3, 0, false)
	u.showDialog(p, nil, pickerNone)
	u.dialogCancel = func() {
		saved := resolveTheme(u.cfg.Theme).ID
		if u.palette.ID != saved {
			u.applyTheme(saved)
		}
	}
}

func (p *settingsPanel) key(event *tcell.EventKey) *tcell.EventKey {
	for index := 0; index < p.form.GetFormItemCount(); index++ {
		if field, ok := p.form.GetFormItem(index).(*tview.DropDown); ok && field.IsOpen() && field.HasFocus() {
			if event.Key() == tcell.KeyEscape {
				// La lista abierta consume Esc y devuelve el foco a su campo.
				p.ui.app.GetFocus().InputHandler()(event, func(item tview.Primitive) { p.ui.app.SetFocus(item) })
				return nil
			}
			return event
		}
	}
	switch event.Key() {
	case tcell.KeyEscape:
		if p.form.HasFocus() {
			p.ui.app.SetFocus(p.menu)
		} else {
			p.ui.dismiss()
		}
		return nil
	case tcell.KeyCtrlS:
		p.save()
		return nil
	case tcell.KeyTab, tcell.KeyRight:
		if p.menu.HasFocus() {
			p.enterSection()
			return nil
		}
	}
	return event
}

func (p *settingsPanel) enterSection() {
	p.ui.app.SetFocus(p.form)
}

func (p *settingsPanel) showSection(section settingsSection) {
	p.section = section
	u := p.ui
	p.form = &settingsFields{Form: tview.NewForm(), ui: u}
	p.form.SetBorderPadding(0, 0, 0, 0)
	p.sectionTitle.SetText("[::b]" + u.tr(settingsSections[section]))
	p.description.SetText(u.tr(settingsDescriptions[section]))
	p.detail.Clear()
	p.note.SetText("").SetDynamicColors(false)
	draft := &p.draft
	switch section {
	case settingsAppearance:
		ids := make([]string, 0, len(palettes))
		labels := make([]string, 0, len(palettes))
		for _, palette := range palettes {
			ids = append(ids, palette.ID)
			labels = append(labels, palette.Name)
		}
		p.choice("Theme", labels, slices.Index(ids, draft.theme), func(i int) {
			draft.theme = ids[i]
			if u.palette.ID != draft.theme {
				u.applyTheme(draft.theme)
			}
		})
		p.choice("Language", []string{"English", "Español"}, slices.Index(settingsLanguages, draft.language), func(i int) { draft.language = settingsLanguages[i] })
	case settingsEditor:
		p.checkbox("Word wrap", &draft.wrap)
		p.checkbox("Line numbers", &draft.numbers)
	case settingsSession:
		restore := p.checkbox("Restore tabs and drafts at startup", &draft.restore)
		recover := p.checkbox("Recover drafts after a crash", &draft.recover)
		p.updateRecovery(recover)
		restore.SetChangedFunc(func(enabled bool) {
			draft.restore = enabled
			p.updateRecovery(recover)
			// Deshabilitar una casilla puede mover el foco del formulario.
			u.app.SetFocus(p.form.SetFocus(0))
			p.changed()
		})
	case settingsExecution:
		p.choice("Confirmation", executionConfirmationLabels, slices.Index(executionConfirmationValues, draft.confirmation), func(i int) { draft.confirmation = executionConfirmationValues[i] })
		p.note.SetText(u.tr("Detection of likely writes in PROD is heuristic."))
	case settingsLocalData:
		p.checkbox("SQL history", &draft.history)
		p.choice("Error log", []string{"Summary", "Full", "Off"}, slices.Index(settingsLogModes, draft.diagnostics), func(i int) { draft.diagnostics = settingsLogModes[i] })
		p.note.SetText(u.tr("SQL history and full error logs may contain sensitive data."))
	}
	p.form.AddButton(u.tr("Save"), p.save).AddButton(u.tr("Cancel"), u.dismiss)
	p.detail.AddItem(p.sectionTitle, 1, 0, false).AddItem(p.description, 2, 0, false).
		AddItem(p.form, 0, 0, true).AddItem(p.caption, 0, 0, false).AddItem(p.note, 0, 0, false)
	u.style(p.detail)
	p.styleLayout()
}

var (
	settingsLanguages           = []string{"en", "es"}
	settingsLogModes            = []diagnostic.LogMode{diagnostic.LogSummary, diagnostic.LogFull, diagnostic.LogOff}
	executionConfirmationValues = []string{"", "production", "all"}
	executionConfirmationLabels = []string{"Off", "Likely writes in PROD", "Every F5 execution"}
)

func (p *settingsPanel) choice(label string, labels []string, current int, change func(int)) {
	translated := make([]string, len(labels))
	for i, text := range labels {
		translated[i] = p.ui.tr(text)
	}
	p.form.AddFormItem(tview.NewDropDown().SetLabel(p.ui.tr(label)).SetTextOptions(" ", " ", " ", " ▾", "").SetOptions(translated, nil).
		SetCurrentOption(max(0, current)).SetSelectedFunc(func(_ string, index int) {
		change(index)
		p.changed()
	}))
}

func (p *settingsPanel) checkbox(label string, value *bool) *tview.Checkbox {
	box := tview.NewCheckbox().SetLabel(p.ui.tr(label)).SetChecked(*value).
		SetCheckedString("● " + p.ui.tr("Yes")).SetUncheckedString("○ " + p.ui.tr("No"))
	box.SetChangedFunc(func(checked bool) {
		*value = checked
		p.changed()
	})
	p.form.AddFormItem(box)
	return box
}

func (p *settingsPanel) updateRecovery(recover *tview.Checkbox) {
	note := "Local copies may contain sensitive SQL."
	if !p.draft.restore {
		recover.SetChecked(false)
		p.draft.recover = false
		note = "Restore tabs and drafts to enable recovery."
	}
	recover.SetDisabled(!p.draft.restore)
	p.note.SetText(p.ui.tr(note))
}

func (p *settingsPanel) changed() {
	if p.hasPreview() {
		p.previewTheme()
	}
	if p.draft != p.original {
		p.feedback.SetText(p.ui.tr("Unsaved changes"))
	} else {
		p.feedback.SetText("")
	}
}

func (p *settingsPanel) openConnections() {
	if p.draft != p.original {
		p.feedback.SetText(p.ui.tr("Save or cancel changes before opening connections."))
		return
	}
	p.ui.dismiss()
	p.ui.chooseConnection()
}

func (p *settingsPanel) save() {
	u := p.ui
	before, after := p.original, p.draft
	if before == after {
		u.dismiss()
		return
	}
	next := u.cfg
	if before.theme != after.theme {
		next.Theme = after.theme
	}
	if before.language != after.language {
		next.Language = after.language
	}
	if before.diagnostics != after.diagnostics {
		next.DiagnosticLog = after.diagnostics
	}
	if before.numbers != after.numbers {
		next.Editor.LineNumbers = &after.numbers
	}
	if before.restore != after.restore {
		next.SaveWorkspace = &after.restore
	}
	if before.recover != after.recover || before.restore != after.restore {
		next.RecoverDrafts = after.recover
	}
	next.Editor.WordWrap = after.wrap
	next.ConfirmExecution = after.confirmation
	next.History = after.history
	if err := config.Save(u.configPath, next); err != nil {
		p.feedback.SetText(u.tr("Could not save settings") + " · " + err.Error())
		return
	}
	u.cfg = next
	if before.recover && !after.recover {
		u.stopWorkspaceCheckpoint()
		u.workspaceCheckpoint.changed = false
		u.workspaceCheckpoint.failed = false
	} else if !before.recover {
		u.scheduleWorkspaceCheckpoint()
	}
	if before.wrap != after.wrap || before.numbers != after.numbers {
		u.applyEditorOptions()
	}
	if before.language != after.language {
		u.refreshLanguage()
	}
	u.dismiss()
}
