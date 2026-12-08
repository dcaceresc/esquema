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

func TestLoadLanguage(t *testing.T) {
	for _, test := range []struct {
		name string
		json string
		want string
	}{
		{name: "missing file", want: "es"},
		{name: "missing language", json: `{}`, want: "es"},
		{name: "empty language", json: `{"language":""}`, want: "es"},
		{name: "explicit English", json: `{"language":"en"}`, want: "en"},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if test.json != "" {
				if err := os.WriteFile(path, []byte(test.json), 0600); err != nil {
					t.Fatal(err)
				}
			}
			cfg, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Language != test.want {
				t.Errorf("language = %q; want %q", cfg.Language, test.want)
			}
		})
	}
}
