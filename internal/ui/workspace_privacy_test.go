package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/dcaceresc/esquema/internal/config"
)

func TestDisabledWorkspaceDoesNotLoadOrOverwriteCachedQueries(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	cachePath := configPath + ".workspace.json"
	previous := []byte(`{"tabs":[{"text":"SELECT 'previous private value'"}],"current":0}`)
	if err := os.WriteFile(cachePath, previous, 0600); err != nil {
		t.Fatal(err)
	}
	off := false
	u := New(configPath, config.Config{SaveWorkspace: &off, RecoverDrafts: true})
	if got := u.active().Editor.Area.GetText(); got != "" {
		t.Fatalf("disabled workspace restored cached text: %q", got)
	}
	u.running = true
	if err := u.active().Editor.SetText("SELECT 'current draft'"); err != nil {
		t.Fatal(err)
	}
	if u.workspaceCheckpoint.timer != nil {
		t.Fatal("disabled workspace scheduled a recovery write")
	}
	u.quit()
	if u.closing || u.dialogContent == nil {
		t.Fatal("quit should confirm before discarding an unsaved draft")
	}
	if got, err := os.ReadFile(cachePath); err != nil || !bytes.Equal(got, previous) {
		t.Fatalf("disabled workspace changed existing cache: %q, err=%v", got, err)
	}
}
