package ui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gdamore/tcell/v2"
	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/db"
)

func runningAsyncEditorUI(t *testing.T) *UI {
	t.Helper()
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
	u.app.QueueUpdate(func() {
		u.dismiss()
		u.app.SetFocus(u.active().Editor.Area)
	})
	return u
}

func TestInteractiveEditorKeepsEarlierKeysOnTheirTab(t *testing.T) {
	u := runningAsyncEditorUI(t)
	gate := make(chan struct{})
	released := false
	defer func() {
		if !released {
			close(gate)
		}
	}()
	var first, other *Tab
	u.app.QueueUpdate(func() {
		first = u.active()
		schedule := first.Editor.ScheduleInput
		first.Editor.ScheduleInput = func(work func() func()) {
			schedule(func() func() {
				<-gate
				return work()
			})
		}
		for _, key := range "iSELECT ñ" {
			dispatchModified(u, tcell.KeyRune, key, 0)
		}
		dispatchModified(u, tcell.KeyCtrlN, 0, 0)
		other = u.active()
		if other == first || !first.editorInputBusy || first.Editor.Area.GetText() != "" {
			t.Error("terminal did not navigate while editor input was blocked")
		}
	})
	close(gate)
	released = true
	waitUI(t, u, func() bool { return !first.editorInputBusy && !other.editorStarting })
	u.app.QueueUpdate(func() {
		if u.active() != other || other.Editor.Area.GetText() != "" || first.Editor.Area.GetText() != "SELECT ñ" {
			t.Error("queued keys changed the active tab or went to the wrong editor")
		}
	})
}

func TestInteractiveEditorTabNavigationPreservesSQL(t *testing.T) {
	u := runningAsyncEditorUI(t)
	u.app.QueueUpdate(func() {
		for _, r := range "iSELECT 12" {
			dispatch(u, tcell.KeyRune, r)
		}
	})
	waitUI(t, u, func() bool { return !u.active().editorInputBusy })
	u.app.QueueUpdate(func() {
		e := u.active().Editor
		if e.Area.GetText() != "SELECT 12" || e.Mode != "INSERT" || !e.Area.HasFocus() {
			t.Errorf("numeric input changed the pane or was lost: %q in %s", e.Area.GetText(), e.Mode)
		}
		dispatch(u, tcell.KeyEscape, 0)
		dispatch(u, tcell.KeyTab, 0)
	})
	waitUI(t, u, func() bool { return !u.active().editorInputBusy })
	u.app.QueueUpdate(func() {
		if !u.table.HasFocus() || u.catalogOpen {
			t.Error("Tab did not focus Results with the Catalog closed")
		}
		dispatch(u, tcell.KeyBacktab, 0)
		if !u.active().Editor.Area.HasFocus() {
			t.Error("Shift+Tab did not return to the editor")
		}
	})
}

func TestInteractiveEditorRunsAndSavesTheConfirmedSnapshot(t *testing.T) {
	u := runningAsyncEditorUI(t)
	database, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	conn, err := database.Conn(context.Background())
	if err != nil {
		_ = database.Close()
		t.Fatal(err)
	}
	defer database.Close()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT 'ñ'")).WillReturnRows(sqlmock.NewRows([]string{"value"}).AddRow("ñ"))

	path := filepath.Join(t.TempDir(), "query.sql")
	var tab *Tab
	u.app.QueueUpdate(func() {
		tab = u.active()
		tab.Path = path
		tab.Profile = config.Profile{Engine: "postgres", Name: "test"}
		tab.Session = &db.Session{Conn: conn, Adapter: db.NewAdapter("postgres")}
		for _, key := range "iSELECT '" {
			dispatchModified(u, tcell.KeyRune, key, 0)
		}
		tab.Editor.Area.PasteHandler()("ñ", nil)
		dispatchModified(u, tcell.KeyRune, '\'', 0)
		dispatchModified(u, tcell.KeyRune, ';', 0)
		dispatchModified(u, tcell.KeyF5, 0, 0)
		dispatchModified(u, tcell.KeyCtrlS, 0, 0)
		if tab.Execution != nil || !tab.editorInputBusy {
			t.Error("query started before the queued input was adopted")
		}
	})
	waitUI(t, u, func() bool {
		return !tab.editorInputBusy && !tab.Busy && !tab.savingSQL && tab.Execution != nil
	})
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if saved, err := os.ReadFile(path); err != nil || string(saved) != "SELECT 'ñ';" {
		t.Fatalf("saved the wrong revision: %q (%v)", saved, err)
	}
}

func TestInteractiveEditorDoesNotRunStaleSQLAfterChildFailure(t *testing.T) {
	u := runningAsyncEditorUI(t)
	u.app.QueueUpdate(func() {
		tab := u.active()
		tab.Profile = config.Profile{Engine: "postgres"}
		tab.Session = &db.Session{Adapter: db.NewAdapter("postgres")}
		if err := tab.Editor.SetText("SELECT 1;"); err != nil {
			t.Error(err)
		}
		stop, schedule := tab.Editor.NeovimCloser(), tab.Editor.ScheduleInput
		tab.Editor.ScheduleInput = func(work func() func()) {
			schedule(func() func() {
				if err := stop(); err != nil {
					t.Error(err)
				}
				return work()
			})
		}
		dispatchModified(u, tcell.KeyRune, 'i', 0)
		dispatchModified(u, tcell.KeyF5, 0, 0)
	})
	waitUI(t, u, func() bool { return !u.active().editorInputBusy })
	u.app.QueueUpdate(func() {
		tab := u.active()
		if tab.Execution != nil || tab.Busy || tab.Editor.Err() == nil {
			t.Error("failed editor caused execution of a stale snapshot")
		}
	})
}
