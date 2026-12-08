package ui

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dcaceresc/esquema/internal/config"
)

func TestSQLFileSaveDoesNotOverwriteWithoutConsent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "existing.sql")
	if err := os.WriteFile(path, []byte("previous SQL"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := writeSQLAtomic(path, "new SQL", false); !errors.Is(err, os.ErrExist) {
		t.Fatalf("write without overwrite consent: %v", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "previous SQL" {
		t.Fatalf("previous SQL changed: %q (%v)", got, err)
	}
	if err := writeSQLAtomic(path, "new SQL", true); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "new SQL" {
		t.Fatalf("replacement: %q (%v)", got, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary file left behind: %v (%v)", entries, err)
	}
}

func TestSQLFileSaveMarksOnlyItsCapturedTextAsSaved(t *testing.T) {
	u := runningUI(t, config.Config{})
	path := filepath.Join(t.TempDir(), "query.sql")
	var tab *Tab
	u.app.QueueUpdate(func() {
		tab = u.active()
		tab.Path = path
		_ = tab.Editor.SetText("SELECT 'snapshot';")
		u.saveFile()
		if !tab.savingSQL {
			t.Error("save did not start a worker")
		}
		_ = tab.Editor.SetText("SELECT 'latest';")
		u.newTab(nil)
	})
	waitUI(t, u, func() bool { return u.sqlSaves == 0 })
	if got, err := os.ReadFile(path); err != nil || string(got) != "SELECT 'snapshot';" {
		t.Fatalf("file: %q (%v)", got, err)
	}
	u.app.QueueUpdate(func() {
		if u.active() == tab || tab.Saved != "SELECT 'snapshot';" || tab.Editor.Area.GetText() != "SELECT 'latest';" {
			t.Errorf("save applied to the wrong document or marked later edits as saved")
		}
	})
}

func TestSQLSaveDoesNotAttachPathToReplacementDocument(t *testing.T) {
	u := runningUI(t, config.Config{})
	path := filepath.Join(t.TempDir(), "old-document.sql")
	u.app.QueueUpdate(func() {
		tab := u.active()
		_ = tab.Editor.SetText("SELECT 'saved';")
		u.saveSQLSnapshot(tab, path, false)
		_ = tab.replaceDocument("SELECT 'replacement';")
	})
	waitUI(t, u, func() bool { return u.sqlSaves == 0 })
	u.app.QueueUpdate(func() {
		tab := u.active()
		if tab.Path != "" || tab.Saved != "" || tab.Editor.Area.GetText() != "SELECT 'replacement';" {
			t.Error("save attached the previous document's path to its replacement")
		}
	})
}
