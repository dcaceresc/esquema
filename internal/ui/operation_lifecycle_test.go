package ui

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/db"
)

func TestTerminalFailureCancelsWorkerAndReturns(t *testing.T) {
	u := New(filepath.Join(t.TempDir(), "config.json"), config.Config{})
	screen := tcell.NewSimulationScreen("UTF-8")
	u.app.SetScreen(screen)
	stopped := make(chan error, 1)
	go func() { stopped <- u.Run() }()
	started := make(chan struct{})
	applied, discarded := false, false
	u.app.QueueUpdate(func() {
		u.taskWithDiscard(u.active(), "Test task", func(ctx context.Context) (func() bool, func(), error) {
			close(started)
			<-ctx.Done()
			return func() bool { applied = true; return true }, func() { discarded = true }, nil
		})
	})
	<-started
	u.app.QueueEvent(tcell.NewEventPaste(true))
	pending := make(chan bool, 1)
	u.updates.enqueue(uiUpdate{apply: func() { applied = true }, done: pending})
	terminalErr := errors.New("terminal disconnected")
	u.app.QueueEvent(tcell.NewEventError(terminalErr))
	select {
	case err := <-stopped:
		if err == nil || err.Error() != terminalErr.Error() || applied || !discarded {
			t.Fatalf("Run returned %v, worker update applied = %v, resources discarded = %v", err, applied, discarded)
		}
		select {
		case accepted := <-pending:
			if accepted {
				t.Error("update queued during paste was applied on the stopped terminal")
			}
		default:
			t.Error("shutdown failed to release a queued update")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not return after terminal failure")
	}
}

func TestQueuedUpdateSurvivesBracketedPaste(t *testing.T) {
	u := runningUI(t, config.Config{})
	u.app.QueueEvent(tcell.NewEventPaste(true))
	u.app.QueueEvent(tcell.NewEventKey(tcell.KeyRune, 'x', 0))
	applied := make(chan bool, 1)
	u.updates.enqueue(uiUpdate{apply: func() {}, done: applied})
	u.app.QueueEvent(u.updates.wake)
	u.app.QueueEvent(tcell.NewEventPaste(false))
	select {
	case ok := <-applied:
		if !ok {
			t.Fatal("update was discarded")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("queued update blocked after paste")
	}
}

func TestNativeDefinitionNotificationDoesNotTargetAnotherTab(t *testing.T) {
	u := runningNeovimUI(t)
	notified := make(chan struct{})
	u.app.QueueUpdateDraw(func() {
		source := u.active()
		source.Session = &db.Session{Adapter: db.NewAdapter("sqlserver")}
		notify := source.Editor.OnGoDefinition
		go func() {
			notify()
			close(notified)
		}()
		u.newTab(nil)
		u.active().Status = "Replacement tab"
	})
	select {
	case <-notified:
	case <-time.After(3 * time.Second):
		t.Fatal("native notification did not return")
	}
	u.post(func() {
		if got := u.active().Status; got != "Replacement tab" {
			t.Errorf("native definition changed another tab's status to %q", got)
		}
	})
}

type databaseListAdapter struct{ db.Adapter }

func (databaseListAdapter) Databases(context.Context, *sql.Conn) ([]string, error) {
	return []string{"db"}, nil
}

func TestDatabaseListDoesNotReplaceAnotherDialog(t *testing.T) {
	u := runningUI(t, config.Config{})
	var dialog tview.Primitive
	u.app.QueueUpdateDraw(func() {
		u.active().Session = &db.Session{Adapter: databaseListAdapter{db.NewAdapter("sqlserver")}}
		u.switchDatabase()
		u.notice("Another dialog", "Keep this open")
		dialog = u.dialogContent
	})
	waitUI(t, u, func() bool { return !u.active().Busy })
	u.app.QueueUpdate(func() {
		if u.dialogContent != dialog {
			t.Error("database list replaced an unrelated dialog")
		}
	})
}

func TestCatalogDefinitionKeepsEditsDuringLoad(t *testing.T) {
	u := runningUI(t, config.Config{})
	const edit = "SELECT 42;"
	u.app.QueueUpdateDraw(func() {
		tab := u.active()
		tab.Session = &db.Session{Adapter: objectDefinitionAdapter{Adapter: db.NewAdapter("sqlserver"), text: "SELECT 1;"}}
		u.openObject(db.Object{Kind: "procedure", Schema: "dbo", Name: "fixture"})
		if err := tab.Editor.SetText(edit); err != nil {
			t.Error(err)
		}
	})
	waitUI(t, u, func() bool { return !u.active().Busy })
	u.app.QueueUpdate(func() {
		if tab := u.active(); tab.Editor.Area.GetText() != edit || tab.Saved != "" {
			t.Errorf("definition replaced the pending edit: %q (saved %q)", tab.Editor.Area.GetText(), tab.Saved)
		}
	})
}
