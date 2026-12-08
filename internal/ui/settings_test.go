package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/dcaceresc/esquema/internal/config"
)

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
	for _, key := range "us" {
		dispatchModified(u, tcell.KeyRune, key, 0)
	}
	panel, ok := u.dialogContent.(*tview.Flex)
	if !ok {
		t.Fatal("settings did not open from the preferences menu")
	}
	u.app.ForceDraw()
	var rendered strings.Builder
	for y := 0; y < 18; y++ {
		for x := 0; x < 60; x++ {
			r, _, _, _ := screen.GetContent(x, y)
			rendered.WriteRune(r)
		}
		rendered.WriteByte('\n')
	}
	for _, text := range []string{"Configuración · Sesión y borradores", "Recuperar borradores tras un cierre forzado", "Guardar", "Cancelar"} {
		if !strings.Contains(rendered.String(), text) {
			t.Errorf("small terminal did not display %q", text)
		}
	}
	form := panel.GetItem(0).(*tview.Form)
	restore := form.GetFormItem(0).(*tview.Checkbox)
	recover := form.GetFormItem(1).(*tview.Checkbox)
	if !restore.IsChecked() || !recover.IsChecked() || u.app.GetFocus() != restore {
		t.Fatal("settings did not display active values or focus the first control")
	}
	dispatchModified(u, tcell.KeyRune, ' ', 0)
	if recover.IsChecked() || !u.cfg.DraftRecoveryEnabled() {
		t.Fatal("the dependent option stayed checked or changes were applied before saving")
	}
	dispatchModified(u, tcell.KeyEscape, 0, 0)
	if u.dialogContent != nil || !u.cfg.DraftRecoveryEnabled() || u.app.GetFocus() != u.active().Editor.Area {
		t.Fatal("cancel did not preserve the settings and editor focus")
	}
	if _, err := os.Stat(u.configPath); !os.IsNotExist(err) {
		t.Fatalf("cancel wrote the configuration file: %v", err)
	}

	u.workspaceSettings()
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
	u.workspaceSettings()
	dispatchModified(u, tcell.KeyTab, 0, 0)
	dispatchModified(u, tcell.KeyRune, ' ', 0)
	dispatchModified(u, tcell.KeyTab, 0, 0)
	dispatchModified(u, tcell.KeyEnter, 0, 0)
	panel, ok := u.dialogContent.(*tview.Flex)
	if !ok || u.cfg.DraftRecoveryEnabled() {
		t.Fatal("failed save closed the form or applied the setting")
	}
	if feedback := panel.GetItem(2).(*tview.TextView).GetText(false); !strings.Contains(feedback, "Could not save settings") {
		t.Fatalf("missing save failure feedback: %q", feedback)
	}
	u.configPath = validPath
	dispatchModified(u, tcell.KeyEnter, 0, 0)
	if u.dialogContent != nil || !u.cfg.DraftRecoveryEnabled() {
		t.Fatal("retry did not save the pending option")
	}
}
