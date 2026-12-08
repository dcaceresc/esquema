package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dcaceresc/esquema/internal/diagnostic"
)

func TestPersistenceSettingsRetainDefaultsAndRespectOptOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	defaults, err := Load(path)
	if err != nil || !defaults.WorkspaceEnabled() || defaults.History || defaults.DiagnosticLog != "" {
		t.Fatalf("defaults = %#v, err = %v", defaults, err)
	}
	disabled := false
	if err := Save(path, Config{SaveWorkspace: &disabled, DiagnosticLog: diagnostic.LogOff}); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil || loaded.WorkspaceEnabled() || loaded.DiagnosticLog != diagnostic.LogOff {
		t.Fatalf("loaded = %#v, err = %v", loaded, err)
	}
	if err := os.WriteFile(path, []byte(`{"diagnostic_log":"invalid"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("accepted an unknown diagnostic log mode")
	}
}
