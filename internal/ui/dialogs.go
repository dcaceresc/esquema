package ui

import (
	"fmt"
	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/db"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"strconv"
	"strings"
)

type pickerKind uint8

const (
	pickerNone pickerKind = iota
	pickerConnections
	pickerDatabase
)

func (u *UI) popup(p tview.Primitive, width, height int) {
	u.showPopup(p, width, height, pickerNone)
}

func (u *UI) showPopup(p tview.Primitive, width, height int, picker pickerKind) {
	inner := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(nil, 0, 1, false).AddItem(p, height, 0, true).AddItem(nil, 0, 1, false)
	frame := &centered{Flex: tview.NewFlex().AddItem(nil, 0, 1, false).AddItem(inner, width, 0, true).AddItem(nil, 0, 1, false), inner: inner, child: p, width: width, height: height}
	frame.SetInputCapture(func(k *tcell.EventKey) *tcell.EventKey {
		if k.Key() == tcell.KeyEscape {
			if !u.clearSelectorSearch() {
				u.dismiss()
			}
			return nil
		}
		return k
	})
	u.showDialog(p, frame, picker)
}

func (u *UI) showDialog(p tview.Primitive, frame *centered, picker pickerKind) {
	u.dialogRevision++
	u.leaderPanel = nil
	previous := u.dialogContent
	if previous == nil {
		u.dialogReturn = u.app.GetFocus()
	}
	u.hideSuggestions()
	if u.dialogCancel != nil {
		cancel := u.dialogCancel
		u.dialogCancel = nil
		cancel()
	}
	u.picker = picker
	u.dialogContent = p
	if frame == nil {
		u.pages.AddAndSwitchToPage("dialog", p, true)
		u.style(p)
	} else {
		u.pages.AddPage("dialog", frame, true, true)
		if _, fullscreen := previous.(*settingsPanel); fullscreen {
			u.pages.ShowPage("main")
		}
		u.style(frame)
	}
	u.app.SetFocus(p)
}

type centered struct {
	*tview.Flex
	inner         *tview.Flex
	child         tview.Primitive
	width, height int
}

func (u *UI) dialogContains(x, y int) bool {
	if u.dialogContent == nil {
		return false
	}
	left, top, width, height := u.dialogContent.GetRect()
	return x >= left && x < left+width && y >= top && y < top+height
}

func (c *centered) Draw(screen tcell.Screen) {
	x, y, w, h := c.GetRect()
	// Cover the workspace behind dialogs while keeping the destination line and
	// bottom shortcuts visible. Otherwise underlying borders look like nested
	// modal borders, particularly on 80-column terminals.
	style := tcell.StyleDefault.Background(c.GetBackgroundColor())
	for row := y + 1; row < y+h-1; row++ {
		for col := x; col < x+w; col++ {
			screen.SetContent(col, row, ' ', nil, style)
		}
	}
	c.Flex.ResizeItem(c.inner, min(c.width, max(1, w-2)), 0)
	c.inner.ResizeItem(c.child, min(c.height, max(1, h-2)), 0)
	c.Flex.Draw(screen)
}
func (u *UI) dismiss() {
	u.dialogRevision++
	previous := u.dialogReturn
	u.dialogReturn = nil
	u.dialogContent = nil
	u.picker = pickerNone
	if u.dialogCancel != nil {
		cancel := u.dialogCancel
		u.dialogCancel = nil
		cancel()
	}
	u.pages.RemovePage("dialog")
	if previous == nil {
		previous = u.table
		if e := u.active().Editor; e != nil {
			previous = e.Area
		}
	}
	u.app.SetFocus(previous)
	u.refreshBars()
}
func (u *UI) canPresent(t *Tab, revision uint64) bool {
	return u.active() == t && u.dialogContent == nil && u.dialogRevision == revision
}
func (u *UI) notice(title, text string) {
	v := tview.NewTextView().SetText(text).SetWrap(true).SetScrollable(true)
	v.SetBorder(true).SetTitle(u.tr(" ") + title + " · Esc close ")
	u.popup(v, 100, 24)
}
func (u *UI) confirm(text string, yes func()) {
	m := tview.NewModal().SetText(text).AddButtons([]string{"Cancel", "Confirm"}).SetDoneFunc(func(_ int, label string) {
		u.dismiss()
		if label == "Confirm" {
			yes()
		}
	})
	u.popup(m, 80, 12)
}
func (u *UI) prompt(title, initial string, secret bool, done func(string)) {
	f := tview.NewForm()
	f.SetBorder(true).SetTitle(u.tr(" ") + title + " ")
	mask := rune(0)
	if secret {
		mask = '*'
	}
	if secret {
		f.AddPasswordField(u.tr("Value"), initial, 60, mask, nil)
	} else {
		f.AddInputField(u.tr("Value"), initial, 60, nil, nil)
	}
	f.AddButton(u.tr("OK"), func() { s := f.GetFormItem(0).(*tview.InputField).GetText(); u.dismiss(); done(s) }).AddButton(u.tr("Cancel"), u.dismiss)
	u.popup(f, 90, 9)
}
func (u *UI) chooseConnection() {
	u.connectionBrowser()
}
func (u *UI) pickProfileEdit() {
	l := tview.NewList()
	l.SetBorder(true).SetTitle(u.tr(" Edit profile "))
	for i, p := range u.cfg.Profiles {
		idx := i
		l.AddItem(p.DisplayName(), "", 0, func() { u.dismiss(); u.profileForm(idx) })
	}
	u.popup(l, 70, 16)
}
func (u *UI) password(p config.Profile, done func(string)) {
	password, ok, err := u.resolvePassword(p)
	if err != nil {
		u.notice(u.tr("Saved password"), err.Error())
		return
	}
	if ok {
		if p.CredentialID == "" {
			if err = u.rememberPassword(p, password); err != nil {
				u.notice(u.tr("Save password"), err.Error())
				return
			}
		}
		done(password)
		return
	}
	title := "Password for " + p.DisplayName()
	if p.PasswordEnv != "" {
		title += " (environment variable not set)"
	}
	u.prompt(title, "", true, func(password string) {
		if err := u.rememberPassword(p, password); err != nil {
			u.notice(u.tr("Save password"), err.Error())
			return
		}
		done(password)
	})
}
func (u *UI) profileForm(index int) {
	p := config.Profile{Engine: "sqlserver", TLS: "verify"}
	p.Folder = u.connectionFolder
	if index >= 0 {
		p = u.cfg.Profiles[index]
	}
	engines := []string{"sqlserver", "mysql", "postgres"}
	ei := 0
	for i, x := range engines {
		if x == p.Engine {
			ei = i
		}
	}
	f := tview.NewForm().SetItemPadding(0)
	f.SetBorder(true).SetTitle(u.tr(" Connection profile · Tab next "))
	f.AddInputField(u.tr("Name"), p.Name, 45, nil, nil).AddDropDown("Engine", engines, ei, nil).AddInputField(u.tr("Host"), p.Host, 45, nil, nil).AddInputField(u.tr("Port"), strconv.Itoa(p.EffectivePort()), 7, tview.InputFieldInteger, nil).AddInputField(u.tr("Database"), p.Database, 45, nil, nil).AddInputField(u.tr("User"), p.User, 45, nil, nil).AddPasswordField(u.tr("Password"), "", 45, '*', nil).AddCheckbox(u.tr("Encrypt connection"), p.TLSMode() != "disable", nil).AddCheckbox(u.tr("Trust server certificate"), p.TLSMode() == "insecure", nil)
	f.AddInputField(u.tr("Folder"), p.Folder, 45, nil, nil)
	f.GetFormItem(9).(*tview.InputField).SetPlaceholder("DEV, QA, PROD or DEV/Project")
	f.GetFormItem(4).(*tview.InputField).SetPlaceholder("Optional - choose a database after connecting")
	testState := &Tab{}
	testResult := tview.NewTextView().SetWrap(true).SetScrollable(true)
	testResult.SetLabel(u.tr("Test")).SetSize(2, 45)
	testResult.SetText(u.tr("Not tested"))
	environments := []string{u.tr("From folder"), "DEV", "QA", "PROD"}
	environment := 0
	for i := 1; i < len(environments); i++ {
		if p.Environment == environments[i] {
			environment = i
		}
	}
	f.AddFormItem(testResult)
	f.AddDropDown(u.tr("Environment"), environments, environment, nil)
	previousEngine := p.Engine
	f.GetFormItem(1).(*tview.DropDown).SetSelectedFunc(func(engine string, _ int) {
		portField := f.GetFormItem(3).(*tview.InputField)
		text := strings.TrimSpace(portField.GetText())
		if text == "" || text == "0" || text == strconv.Itoa(config.DefaultPort(previousEngine)) {
			portField.SetText(strconv.Itoa(config.DefaultPort(engine)))
		}
		previousEngine = engine
	})
	if p.CredentialID != "" {
		f.GetFormItem(6).(*tview.InputField).SetPlaceholder("Saved - leave blank to keep")
	}
	f.AddButton(u.tr("Save"), func() {
		get := func(i int) string { return strings.TrimSpace(f.GetFormItem(i).(*tview.InputField).GetText()) }
		_, engine := f.GetFormItem(1).(*tview.DropDown).GetCurrentOption()
		encrypt := f.GetFormItem(7).(*tview.Checkbox).IsChecked()
		trust := f.GetFormItem(8).(*tview.Checkbox).IsChecked()
		secret := f.GetFormItem(6).(*tview.InputField).GetText()
		port := config.DefaultPort(engine)
		var e error
		if raw := get(3); raw != "" {
			port, e = strconv.Atoi(raw)
		}
		if e != nil {
			f.SetTitle(u.tr(" Invalid port "))
			return
		}
		if port == 0 {
			port = config.DefaultPort(engine)
		}
		folder, e := config.NormalizeFolder(get(9))
		if e != nil {
			f.SetTitle(u.tr(" ") + e.Error() + " ")
			return
		}
		environment, value := f.GetFormItem(11).(*tview.DropDown).GetCurrentOption()
		if environment == 0 {
			value = ""
		}
		p := config.Profile{Name: get(0), Folder: folder, Environment: value, Engine: engine, Host: get(2), Port: port, Database: get(4), User: get(5), CredentialID: p.CredentialID, PasswordEnv: p.PasswordEnv, Encrypt: &encrypt, TrustServerCertificate: trust, CAFile: p.CAFile}
		if e = p.Validate(); e != nil {
			f.SetTitle(u.tr(" ") + e.Error() + " ")
			return
		}
		for i, x := range u.cfg.Profiles {
			if i != index && x.Name == p.Name && x.Folder == p.Folder {
				f.SetTitle(u.tr(" Duplicate profile name in folder "))
				return
			}
		}
		if e = u.persistProfile(index, p, secret, secret != "" || (p.CredentialID == "" && p.PasswordEnv == "")); e != nil {
			f.SetTitle(u.tr(" ") + e.Error() + " ")
			return
		}
		u.dismiss()
		u.chooseConnection()
	})
	f.AddButton(u.tr("Test connection"), func() {
		if testState.Busy {
			if testState.Cancel != nil {
				testState.Cancel()
			}
			return
		}
		profile, secret, err := testProfileFromForm(f, p)
		if err != nil {
			testResult.SetText(u.tr(err.Error()))
			return
		}
		u.testConnection(f, testResult, testState, profile, secret)
	})
	if index >= 0 {
		f.AddButton(u.tr("Delete"), func() {
			u.confirm(u.tr("Delete connection profile ")+p.Name+"?", func() {
				next := u.cfg
				next.Profiles = append([]config.Profile(nil), u.cfg.Profiles...)
				next.Profiles = append(next.Profiles[:index], next.Profiles[index+1:]...)
				if e := config.Save(u.configPath, next); e != nil {
					u.message(e.Error())
					return
				}
				u.cfg = next
				if p.CredentialID != "" {
					if err := u.vault.Delete(p.CredentialID); err != nil {
						u.notice(u.tr("Credential cleanup"), "Profile deleted, but the saved credential could not be removed: "+err.Error())
						return
					}
				}
				u.chooseConnection()
			})
		})
	}
	f.AddButton(u.tr("Cancel"), u.dismiss)
	u.popup(f, 88, 27)
	u.dialogCancel = func() {
		if testState.Cancel != nil {
			testState.Cancel()
		}
	}
}
func (u *UI) connectionFailure(p config.Profile, err error) {
	title := "Connection failed"
	detail := err.Error()
	if db.IsCertificateError(err) {
		title = "TLS certificate verification failed"
		detail = "The server certificate could not be verified.\n\nIf this is your expected server:\n1. Choose Edit profile.\n2. Enable Trust server certificate.\n3. Keep Encrypt connection enabled.\n\nSave and select the connection again.\n\n" + detail
	}
	f := tview.NewForm().AddTextView("", detail, 74, 14, false, true)
	f.SetBorder(true).SetTitle(u.tr(" ") + title + " ")
	for i, profile := range u.cfg.Profiles {
		if profile.Name == p.Name && profile.Folder == p.Folder {
			index := i
			f.AddButton(u.tr("Edit profile"), func() { u.dismiss(); u.profileForm(index) })
			break
		}
	}
	f.AddButton(u.tr("Close"), u.dismiss)
	u.popup(f, 88, 22)
}
func (u *UI) showHelp() {
	u.searchableHelp()
}

func (u *UI) legacyHelp() string {
	return fmt.Sprintf(`F2 connections/folders     F3 choose database     F4 open catalog
F5 execute SQL     Tab / Shift+Tab switch panes
Ctrl+N new session
Ctrl+J / Ctrl+K or Space b j / Space b k: previous / next tab     Ctrl+O open     Ctrl+S save in place
Files: terminal folder browser; Tab/Shift+Tab fields, Enter selects, Esc cancels.
Space f e opens the file browser; Space b n starts a new session.
Ctrl+Shift+S or Space f S: choose another folder and file name.
If the terminal cannot distinguish Ctrl+Shift+S from Ctrl+S, Ctrl+S saves in place.
IntelliSense: automatic while typing; Ctrl+Space opens suggestions.
Ctrl+. opens the table, procedure, function, or view under the cursor in a new tab without executing the SQL.
If the terminal does not recognize Ctrl+., use Space s j in NORMAL.
SQL Server: EXEC procedure + space lists parameter names/types; @ filters; Tab/Enter inserts @name = .
Up/Down or Ctrl+N/P select; Tab/Enter accept; Esc closes and returns NORMAL.
Ex commands are disabled in the editor. F1 opens help. Space b d closes the current tab; Space q quits and keeps SQL tabs for next launch. Ctrl+C copies selected SQL in editor, copies the highlighted selection in results,
or closes a dialog. Without an editor selection it shows a notice and keeps the clipboard.
Esc closes dialogs / returns to NORMAL.

Editor: isolated Neovim (nvim 0.11+ in PATH); i/a/I/A/o insert; Esc normal.
v selects characters inclusively; V selects lines. Personal LazyVim config is not loaded.
V selects whole logical lines; j/k extend. gg goes to file start; ggVG selects the whole file.
h/j/k/l, w/b, 0/$, G move. yy/dd copy/cut line; y/d copy/cut visual selection;
Ctrl+C keeps the current mode and selection; y/d return NORMAL;
x delete; p paste; u undo; Ctrl+R redo; / search forward.
Ctrl+C copies literal selected SQL to the system clipboard, even during query execution.
It preserves SQL, selection and undo; NUL is escaped as \0 in clipboard text only.
gcc toggles the current line in NORMAL; gc followed by a motion toggles a range; gc in VISUAL toggles the selected lines.
Selection is kept for repeated toggling. Full-line -- comments use the theme's muted color.
Space in the focused NORMAL editor opens hierarchical commands. INSERT Space keeps typing.
Groups: c editor, r results, d connections, s catalog, f files, b tabs.
Space c m toggles full editor; F1 opens help; Space x cancels an operation from the NORMAL editor or Results; Space q quits.
Backspace returns to the parent group; Esc cancels without executing an action.
Space u opens full-screen Settings. Choose a theme or language under Appearance. Space d b also opens the database picker.
Connections: Enter connect/expand, a add profile, n new folder,
e edit selection, f toggle favorite, r edit folder, d delete empty folder, / search.
Folder editor: Name, Parent group (or Root), and Color.

Results: [ / ] previous/next result set; click focuses a data cell; Enter marks a cell, column or row; clicking a column header or row number marks it too; m messages;
/ search rows; s sort selected column ascending; S descending; e export.
Shift+arrows or drag marks a rectangle. Moving focus clears only mouse rectangles. Ctrl+A marks all data; Esc clears the mark.
e defaults to Selection when a selection is active, or Entire result otherwise. CSV, JSON and XLSX follow the displayed order.
v marks a full-row range; use arrows to extend it. Ctrl+C/y copy without headers
from the selection or the focused cell, row or column. Y copies the same scope
with headers. Space in the focused grid opens the Results menu without changing
selection; Esc or Backspace closes it. In the menu, Y copies with headers, h copies
only headers, and v toggles the row range. From the NORMAL editor, use Space r.
r/R copy the current row;
c copies the current cell. Copy shortcuts and CSV default to spreadsheet-safe
text. The export menu offers a literal CSV option with an untrusted-data warning.
Clipboard rows are TSV in displayed order. JSON remains literal and unchanged.
Sorting is lexical, NULL first ascending. Export uses displayed order and offers Selection or Entire result when data is marked.
Excel (.xlsx) stores headers and values as text, not formulas, and leaves NULL blank.
The file browser opens in the last successful export folder.

SQL Server: GO separates batches. MySQL: DELIMITER for routine scripts.
PostgreSQL: dollar-quoted function bodies are supported.
Blank Database: choose from the Catalog (F4) or press F3 before executing SQL.
Connection form: Test connection uses unsaved fields and does not save them.
Changing engine, host, port or user requires entering the password again before testing or saving.
Each tab owns a connection. Queries run with the server's transaction rules;
use BEGIN / COMMIT / ROLLBACK explicitly when needed.
History is opt-in (Space c h). Passwords are never saved in profiles.

Config: %s`, u.configPath)
}
