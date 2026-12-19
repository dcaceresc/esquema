package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/diagnostic"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func enterSettingsSection(t *testing.T, u *UI, section settingsSection) *settingsPanel {
	t.Helper()
	panel, ok := u.dialogContent.(*settingsPanel)
	if !ok || !panel.menu.HasFocus() {
		t.Fatal("settings category list does not have focus")
	}
	dispatchModified(u, tcell.KeyHome, 0, 0)
	for i := settingsSection(0); i < section; i++ {
		dispatchModified(u, tcell.KeyDown, 0, 0)
	}
	dispatchModified(u, tcell.KeyEnter, 0, 0)
	if panel.section != section || !panel.form.HasFocus() {
		t.Fatal("settings section did not open or receive focus")
	}
	return panel
}

func TestWorkspaceSettingsSaveAndCancelWithKeyboard(t *testing.T) {
	u, screen := modeTestUI(t)
	screen.SetSize(60, 18)
	u.cfg.Language = "es"
	u.cfg.ConfirmExecution = "all"
	u.cfg.RecoverDrafts = true
	u.running = true
	defer u.stopWorkspaceCheckpoint()
	u.scheduleWorkspaceCheckpoint()
	if u.workspaceCheckpoint.timer == nil {
		t.Fatal("expected a pending recovery write")
	}

	u.leaderMenu()
	dispatchModified(u, tcell.KeyRune, 'u', 0)
	panel := enterSettingsSection(t, u, settingsSession)
	u.app.ForceDraw()
	var rendered strings.Builder
	for y := 0; y < 18; y++ {
		for x := 0; x < 60; x++ {
			r, _, _, _ := screen.GetContent(x, y)
			rendered.WriteRune(r)
		}
		rendered.WriteByte('\n')
	}
	for _, text := range []string{"Configuración", "Sesión y borradores", "Recuperar borradores tras un cierre forzado", "Guardar", "Cancelar"} {
		if !strings.Contains(rendered.String(), text) {
			t.Errorf("small terminal did not display %q\n%s", text, rendered.String())
		}
	}
	restore := panel.form.GetFormItem(0).(*tview.Checkbox)
	recover := panel.form.GetFormItem(1).(*tview.Checkbox)
	if !restore.IsChecked() || !recover.IsChecked() || u.app.GetFocus() != restore {
		t.Fatal("settings did not display active values or focus the first control")
	}
	dispatchModified(u, tcell.KeyRune, ' ', 0)
	if recover.IsChecked() || !u.cfg.DraftRecoveryEnabled() {
		t.Fatal("the dependent option stayed checked or changes were applied before saving")
	}
	dispatchModified(u, tcell.KeyEscape, 0, 0)
	if u.dialogContent != panel || !panel.menu.HasFocus() {
		t.Fatal("Escape did not return to the category list")
	}
	dispatchModified(u, tcell.KeyEscape, 0, 0)
	if u.dialogContent != nil || !u.cfg.DraftRecoveryEnabled() || u.app.GetFocus() != u.active().Editor.Area {
		t.Fatal("cancel did not preserve the settings and editor focus")
	}
	if _, err := os.Stat(u.configPath); !os.IsNotExist(err) {
		t.Fatalf("cancel wrote the configuration file: %v", err)
	}

	u.openSettings()
	enterSettingsSection(t, u, settingsSession)
	dispatchModified(u, tcell.KeyRune, ' ', 0)
	dispatchModified(u, tcell.KeyTab, 0, 0)
	dispatchModified(u, tcell.KeyEnter, 0, 0)
	if u.dialogContent != nil || u.cfg.WorkspaceEnabled() || u.cfg.RecoverDrafts || u.workspaceCheckpoint.timer != nil {
		t.Fatal("saving did not disable restoration and stop the pending recovery write")
	}
	loaded, err := config.Load(u.configPath)
	if err != nil || loaded.WorkspaceEnabled() || loaded.RecoverDrafts || loaded.ConfirmExecution != "all" {
		t.Fatalf("saved config lost settings or unrelated fields: %+v, %v", loaded, err)
	}
}

func TestWorkspaceSettingsKeepChangesPendingWhenSaveFails(t *testing.T) {
	u, _ := modeTestUI(t)
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	validPath := u.configPath
	u.configPath = filepath.Join(blocked, "config.json")
	u.openSettings()
	panel := enterSettingsSection(t, u, settingsSession)
	dispatchModified(u, tcell.KeyTab, 0, 0)
	dispatchModified(u, tcell.KeyRune, ' ', 0)
	dispatchModified(u, tcell.KeyTab, 0, 0)
	dispatchModified(u, tcell.KeyEnter, 0, 0)
	if u.dialogContent != panel || u.cfg.DraftRecoveryEnabled() {
		t.Fatal("failed save closed the form or applied the setting")
	}
	if feedback := panel.feedback.GetText(false); !strings.Contains(feedback, "Could not save settings") {
		t.Fatalf("missing save failure feedback: %q", feedback)
	}
	u.configPath = validPath
	dispatchModified(u, tcell.KeyEnter, 0, 0)
	if u.dialogContent != nil || !u.cfg.DraftRecoveryEnabled() {
		t.Fatal("retry did not save the pending option")
	}
}

func TestSettingsApplyChangesAcrossSections(t *testing.T) {
	u, screen := modeTestUI(t)
	u.cfg.Keys = map[string]string{"run": "Ctrl-E"}
	u.openSettings()
	panel := enterSettingsSection(t, u, settingsAppearance)
	u.app.ForceDraw()
	if _, _, width, _ := panel.menu.GetRect(); width == 0 {
		t.Fatal("the wide layout did not show the categories next to the fields")
	}
	dispatchModified(u, tcell.KeyEnter, 0, 0)
	dispatchModified(u, tcell.KeyHome, 0, 0)
	dispatchModified(u, tcell.KeyDown, 0, 0)
	dispatchModified(u, tcell.KeyEnter, 0, 0)
	if panel.draft.theme != palettes[1].ID || u.palette.ID != palettes[1].ID || u.cfg.Theme != "" || panel.note.GetBackgroundColor() != palettes[1].Background {
		t.Fatal("theme preview did not restyle the interface without saving")
	}
	dispatchModified(u, tcell.KeyTab, 0, 0)
	dispatchModified(u, tcell.KeyEnter, 0, 0)
	dispatchModified(u, tcell.KeyDown, 0, 0)
	dispatchModified(u, tcell.KeyEscape, 0, 0)
	if panel.form.GetFormItem(1).(*tview.DropDown).IsOpen() || panel.draft.language != "en" || !panel.form.HasFocus() {
		t.Fatal("Escape did not close the language picker without changing its value")
	}
	dispatchModified(u, tcell.KeyEnter, 0, 0)
	dispatchModified(u, tcell.KeyEnd, 0, 0)
	dispatchModified(u, tcell.KeyEnter, 0, 0)
	dispatchModified(u, tcell.KeyEscape, 0, 0)
	enterSettingsSection(t, u, settingsEditor)
	dispatchModified(u, tcell.KeyRune, ' ', 0)
	dispatchModified(u, tcell.KeyTab, 0, 0)
	dispatchModified(u, tcell.KeyRune, ' ', 0)
	screen.SetSize(60, 18)
	u.app.ForceDraw()
	if _, _, width, _ := panel.menu.GetRect(); width != 0 || !panel.form.HasFocus() {
		t.Fatal("the narrow layout did not keep the focused settings visible")
	}
	dispatchModified(u, tcell.KeyEscape, 0, 0)
	u.app.ForceDraw()
	if _, _, width, _ := panel.detail.GetRect(); width != 0 || !panel.menu.HasFocus() {
		t.Fatal("the narrow layout did not return to the category list")
	}
	enterSettingsSection(t, u, settingsExecution)
	dispatchModified(u, tcell.KeyEnter, 0, 0)
	dispatchModified(u, tcell.KeyEnd, 0, 0)
	dispatchModified(u, tcell.KeyEnter, 0, 0)
	dispatchModified(u, tcell.KeyEscape, 0, 0)
	enterSettingsSection(t, u, settingsLocalData)
	dispatchModified(u, tcell.KeyRune, ' ', 0)
	dispatchModified(u, tcell.KeyTab, 0, 0)
	dispatchModified(u, tcell.KeyEnter, 0, 0)
	dispatchModified(u, tcell.KeyEnd, 0, 0)
	dispatchModified(u, tcell.KeyEnter, 0, 0)
	dispatchModified(u, tcell.KeyF2, 0, 0)
	if u.dialogContent != panel || u.cfg.History || u.active().Editor.WordWrap() {
		t.Fatal("pending settings were applied or discarded before saving")
	}
	dispatchModified(u, tcell.KeyCtrlS, 0, 0)
	if u.dialogContent != nil || u.palette.ID != palettes[1].ID || !u.active().Editor.WordWrap() || u.cfg.Language != "es" {
		t.Fatal("saved settings were not applied to the current workspace")
	}
	loaded, err := config.Load(u.configPath)
	if err != nil || loaded.Theme != palettes[1].ID || loaded.Language != "es" || !loaded.Editor.WordWrap || lineNumbersEnabled(loaded.Editor) ||
		loaded.ConfirmExecution != "all" || !loaded.History || loaded.DiagnosticLog != diagnostic.LogOff || loaded.Keys["run"] != "Ctrl-E" || loaded.SaveWorkspace != nil {
		t.Fatalf("unexpected saved settings: %+v, %v", loaded, err)
	}
	u.openSettings()
	dispatchModified(u, tcell.KeyF2, 0, 0)
	if u.picker != pickerConnections {
		t.Fatal("Connections did not open the existing browser")
	}
}

func TestSettingsThemePreviewRestoresSavedTheme(t *testing.T) {
	u, screen := modeTestUI(t)
	savedTheme := resolveTheme("rose-pine")
	u.cfg.Theme = savedTheme.ID
	u.applyTheme(savedTheme.ID)
	if err := config.Save(u.configPath, u.cfg); err != nil {
		t.Fatal(err)
	}
	u.openSettings()
	panel := enterSettingsSection(t, u, settingsAppearance)
	selectMocha := func() {
		dispatchModified(u, tcell.KeyEnter, 0, 0)
		dispatchModified(u, tcell.KeyEnd, 0, 0)
		dispatchModified(u, tcell.KeyUp, 0, 0)
		dispatchModified(u, tcell.KeyEnter, 0, 0)
	}
	selectMocha()
	u.app.ForceDraw()
	mocha := resolveTheme("catppuccin-mocha")
	_, _, headerStyle, _ := screen.GetContent(2, 0)
	_, accent, _ := headerStyle.Decompose()
	_, height := screen.Size()
	_, _, statusStyle, _ := screen.GetContent(2, height-2)
	_, chrome, _ := statusStyle.Decompose()
	_, editor, _ := u.active().Editor.Area.GetTextStyle().Decompose()
	if u.palette.ID != mocha.ID || accent.Hex() != 0x89b4fa || chrome.Hex() != 0x181825 || editor.Hex() != 0x1e1e2e || savedTheme.Accent.Hex() != 0xebbcba {
		t.Fatalf("unexpected preview colors: theme=%s accent=%x chrome=%x editor=%x", u.palette.ID, accent.Hex(), chrome.Hex(), editor.Hex())
	}
	loaded, err := config.Load(u.configPath)
	if err != nil || loaded.Theme != savedTheme.ID {
		t.Fatalf("preview changed the saved theme: %q, %v", loaded.Theme, err)
	}
	dispatchModified(u, tcell.KeyEscape, 0, 0)
	if u.dialogContent != panel || u.palette.ID != mocha.ID {
		t.Fatal("returning to the category list closed the preview")
	}
	dispatchModified(u, tcell.KeyEscape, 0, 0)
	if u.dialogContent != nil || u.palette.ID != savedTheme.ID || u.active().Editor.Area.GetBackgroundColor() != savedTheme.Background {
		t.Fatal("closing settings did not restore the saved theme")
	}
	u.openSettings()
	enterSettingsSection(t, u, settingsAppearance)
	selectMocha()
	dispatchModified(u, tcell.KeyCtrlS, 0, 0)
	loaded, err = config.Load(u.configPath)
	if err != nil || loaded.Theme != mocha.ID || u.palette.ID != mocha.ID || u.dialogContent != nil {
		t.Fatalf("saving did not keep the previewed theme: %q, %v", loaded.Theme, err)
	}
}

func TestSettingsMouseOpensTheClickedSection(t *testing.T) {
	u, screen := modeTestUI(t)
	screen.SetSize(40, 16)
	u.openSettings()
	u.app.ForceDraw()
	panel := u.dialogContent.(*settingsPanel)
	x, y, _, _ := panel.menu.GetInnerRect()
	u.pages.MouseHandler()(tview.MouseLeftClick, tcell.NewEventMouse(x+1, y+int(settingsSession), tcell.Button1, 0), func(p tview.Primitive) { u.app.SetFocus(p) })
	u.app.ForceDraw()
	recover := panel.form.GetFormItem(1).(*tview.Checkbox)
	if panel.section != settingsSession || !panel.form.HasFocus() || recover.GetLabel() != "Recover after a crash" {
		t.Fatal("clicking a category did not focus the compact section with short labels")
	}
}

func TestLeaderSettingsOccupyTheTerminal(t *testing.T) {
	u, screen := modeTestUI(t)
	canvas := u.active().Editor.Area
	u.active().Editor.SetText("SELECT 'WORKSPACE MARKER';")
	u.app.ForceDraw()
	u.leaderMenu()
	dispatchModified(u, tcell.KeyRune, 'u', 0)
	panel, ok := u.dialogContent.(*settingsPanel)
	if !ok || u.leaderPanel != nil || !panel.menu.HasFocus() {
		t.Fatal("Space u did not open the settings page immediately")
	}
	for _, size := range [][2]int{{144, 40}, {52, 19}} {
		screen.SetSize(size[0], size[1])
		u.app.ForceDraw()
		if x, y, width, height := panel.GetRect(); x != 0 || y != 0 || width != size[0] || height != size[1] {
			t.Fatalf("settings occupy (%d,%d) %dx%d on a %dx%d terminal", x, y, width, height, size[0], size[1])
		}
		if rendered := screenText(screen); strings.Contains(rendered, "WORKSPACE MARKER") || strings.Contains(rendered, "F2 Connections") {
			t.Fatal("the workspace is visible behind settings")
		}
	}
	dispatchModified(u, tcell.KeyEscape, 0, 0)
	u.app.ForceDraw()
	if name, _ := u.pages.GetFrontPage(); name != "main" || !canvas.HasFocus() || !strings.Contains(screenText(screen), "WORKSPACE MARKER") {
		t.Fatal("closing settings did not restore the workspace and editor focus")
	}
}

func TestSettingsUsesWorkspaceLayout(t *testing.T) {
	u, screen := modeTestUI(t)
	u.cfg.Language = "es"
	screen.SetSize(100, 30)
	u.openSettings()
	u.app.ForceDraw()
	panel := u.dialogContent.(*settingsPanel)
	rows := strings.Split(screenText(screen), "\n")
	_, _, _, headerHeight := panel.header.GetRect()
	_, _, _, footerHeight := panel.footer.GetRect()
	if headerHeight != 1 || footerHeight != 1 {
		t.Fatalf("expected one row per bar, got %d and %d", headerHeight, footerHeight)
	}
	if strings.TrimSpace(rows[0]) != "Esquema · Configuración" {
		t.Fatalf("unexpected settings header: %q", rows[0])
	}
	if !strings.Contains(rows[1], "> Categorías") || !strings.Contains(rows[1], "Apariencia") ||
		panel.nav.GetBorderColor() != u.palette.Accent || panel.detail.GetBorderColor() != u.palette.Border {
		t.Fatalf("expected the category panel to have the focus: %q", rows[1])
	}
	if panel.menu.GetItemCount() != 5 || strings.Contains(screenText(screen), "Conexiones") {
		t.Fatal("the settings category list should exclude Connections")
	}
	x, y, _, _ := panel.form.GetFormItem(0).GetRect()
	if label, value := strings.Index(rows[y], "Tema"), strings.Index(rows[y], "Dracula"); label < x || value < label+30 || !strings.Contains(rows[y-1], "─") {
		t.Fatalf("setting row does not separate the label and control: %q", rows[y])
	}
	if strings.TrimSpace(rows[28]) != "" || !strings.Contains(rows[29], "Ctrl+S Guardar") || !strings.Contains(rows[29], "Esc cerrar") || !strings.Contains(rows[29], "Cancelar") {
		t.Fatalf("unexpected status and shortcut rows: %q / %q", rows[28], rows[29])
	}
	for _, text := range []string{"Personaliza el tema y el idioma de la interfaz.", "Vista previa del editor", "ORDER BY created_at;"} {
		if !strings.Contains(strings.Join(rows, "\n"), text) {
			t.Errorf("missing settings content: %q", text)
		}
	}

	enterSettingsSection(t, u, settingsEditor)
	u.app.ForceDraw()
	if panel.nav.GetBorderColor() != u.palette.Border || panel.detail.GetBorderColor() != u.palette.Accent || !strings.Contains(screenText(screen), "> Editor") {
		t.Fatal("focus indication did not move to the details panel")
	}
	if !strings.Contains(panel.note.GetText(true), "1  SELECT") {
		t.Fatal("editor preview did not display line numbers")
	}
	dispatchModified(u, tcell.KeyTab, 0, 0)
	dispatchModified(u, tcell.KeyRune, ' ', 0)
	u.app.ForceDraw()
	rows = strings.Split(screenText(screen), "\n")
	if !strings.Contains(rows[28], "Cambios sin guardar") || !strings.Contains(rows[29], "Esc volver") || !strings.Contains(rows[29], "Ctrl+S Guardar") {
		t.Fatalf("expected feedback above the active shortcuts: %q / %q", rows[28], rows[29])
	}
	if strings.Contains(panel.note.GetText(true), "1  SELECT") {
		t.Fatal("editor preview did not reflect the pending line-number change")
	}
	x, y, _, _ = panel.back.GetRect()
	u.pages.MouseHandler()(tview.MouseLeftClick, tcell.NewEventMouse(x+1, y, tcell.Button1, 0), func(p tview.Primitive) { u.app.SetFocus(p) })
	if !panel.menu.HasFocus() {
		t.Fatal("the footer's Escape shortcut did not return focus to the categories")
	}
	u.app.ForceDraw()
	cancel := panel.form.GetButton(panel.form.GetButtonCount() - 1)
	x, y, _, _ = cancel.GetRect()
	u.pages.MouseHandler()(tview.MouseLeftClick, tcell.NewEventMouse(x+1, y, tcell.Button1, 0), func(p tview.Primitive) { u.app.SetFocus(p) })
	if u.dialogContent != nil || !lineNumbersEnabled(u.cfg.Editor) {
		t.Fatal("the footer did not cancel pending changes from the category list")
	}
}
