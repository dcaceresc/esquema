package ui

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/nvim"
)

func TestRecoverNeovimKeepsTheDraftAndOtherTabFocus(t *testing.T) {
	u := runningAsyncEditorUI(t)
	const sql = "SELECT 'ñ';\nSELECT 2;"
	const cursor = len("SELECT 'ñ';\n")
	var failed, other *Tab
	u.app.QueueUpdateDraw(func() {
		failed = u.active()
		if err := failed.Editor.SetText(sql); err != nil {
			t.Error(err)
		}
		dispatchModified(u, tcell.KeyRune, 'j', 0)
	})
	waitUI(t, u, func() bool { return !failed.editorInputBusy && failed.Editor.Cursor() == cursor })
	u.app.QueueUpdateDraw(func() {
		for _, key := range "ZQ" {
			dispatchModified(u, tcell.KeyRune, key, 0)
		}
		dispatchModified(u, tcell.KeyCtrlN, 0, 0)
		other = u.active()
	})
	waitUI(t, u, func() bool {
		return !failed.editorInputBusy && !other.editorStarting && errors.Is(failed.Editor.Err(), nvim.ErrExited)
	})
	u.app.QueueUpdateDraw(func() {
		if other == failed || !other.Editor.IsNeovim() || other.Editor.Err() != nil {
			t.Error("another native editor did not start while the first exited")
		}
		if err := other.Editor.SetText("SELECT 'other';"); err != nil {
			t.Error(err)
		}
		u.current = 0
		u.showTab()
		for _, key := range " cr" {
			u.key(tcell.NewEventKey(tcell.KeyRune, key, tcell.ModNone))
		}
		if !failed.editorStarting {
			t.Error("recovery did not start in the background")
		}
		u.current = 1
		u.showTab()
	})
	waitUI(t, u, func() bool { return !failed.editorStarting })
	u.app.QueueUpdate(func() {
		if u.active() != other || u.app.GetFocus() != other.Editor.Area || other.Editor.Area.GetText() != "SELECT 'other';" {
			t.Error("recovery changed another tab or its focus")
		}
		if err := failed.Editor.Err(); err != nil || failed.Editor.Area.GetText() != sql || failed.Editor.Cursor() != cursor || failed.Saved != "" {
			t.Errorf("recovered editor lost its draft or cursor: text=%q cursor=%d err=%v", failed.Editor.Area.GetText(), failed.Editor.Cursor(), err)
		}
	})
}

func TestWorkspaceWriteFailureOffersExplicitExit(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	u := runningUIAtPath(t, filepath.Join(blocked, "config.json"), config.Config{})
	u.app.QueueUpdate(func() {
		_ = u.active().Editor.SetText("SELECT 'keep me';")
		u.quit()
		if !u.workspaceSaving || u.closing || u.dialogContent != nil {
			t.Error("workspace persistence did not start outside the UI loop")
		}
	})
	waitUI(t, u, func() bool { return !u.workspaceSaving && u.dialogContent != nil })
	u.app.QueueUpdate(func() {
		fileDialogKey(u, tcell.KeyEnter)
		if u.closing || u.dialogContent != nil || u.active().Editor.Area.GetText() != "SELECT 'keep me';" {
			t.Error("canceling quit did not preserve the draft")
		}
	})
}

func TestRunningUIStartsNewNativeTabInBackground(t *testing.T) {
	if _, err := exec.LookPath("nvim"); err != nil {
		t.Skip("Neovim is not installed")
	}
	u, err := NewWithNeovim(filepath.Join(t.TempDir(), "config.json"), config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	u.app.SetScreen(tcell.NewSimulationScreen("UTF-8"))
	done := make(chan error, 1)
	go func() { done <- u.Run() }()
	t.Cleanup(func() {
		u.app.QueueUpdate(func() { u.quit() })
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("UI did not close")
		}
	})
	const cursor = 3
	var created *Tab
	u.app.QueueUpdate(func() {
		u.dismiss()
		u.newTab(nil)
		created = u.active()
		if !created.editorStarting || created.Editor.IsNeovim() {
			t.Error("new tab started Neovim on the terminal loop")
		}
		if err := created.Editor.SetText("SELECT 'typed before startup';"); err != nil {
			t.Error(err)
		}
		created.Editor.Area.Select(cursor, cursor)
	})
	waitUI(t, u, func() bool { return !created.editorStarting })
	u.app.QueueUpdate(func() {
		if !created.Editor.IsNeovim() || created.Editor.Err() != nil {
			t.Errorf("new editor did not start: %v", created.Editor.Err())
		}
		if got := created.Editor.Area.GetText(); got != "SELECT 'typed before startup';" {
			t.Errorf("startup replaced the draft with %q", got)
		}
		if got := created.Editor.Cursor(); got != cursor {
			t.Errorf("startup moved the cursor to %d, want %d", got, cursor)
		}
	})
}
