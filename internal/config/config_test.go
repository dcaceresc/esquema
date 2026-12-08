package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProfilePersistence(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nested", "config.json")
	c := Config{Profiles: []Profile{{Name: "local", Folder: "DEV", Environment: "PROD", Engine: "postgres", Host: "localhost", User: "user", PasswordEnv: "ESQUEMA_TEST_PASSWORD", TLS: "verify"}}}
	t.Setenv("ESQUEMA_TEST_PASSWORD", "never-write-this")
	if e := Save(p, c); e != nil {
		t.Fatal(e)
	}
	got, e := Load(p)
	if e != nil {
		t.Fatal(e)
	}
	if got.Profiles[0].EffectiveEnvironment() != "PROD" || (Profile{Folder: "QA/Legacy"}).EffectiveEnvironment() != "QA" {
		t.Fatal("explicit and inherited environments did not resolve")
	}
	if password, ok := got.Profiles[0].Password(); !ok || password != "never-write-this" {
		t.Fatal("environment resolution failed")
	}
	b, _ := os.ReadFile(p)
	if strings.Contains(string(b), "never-write-this") {
		t.Fatal("persisted password")
	}
	c.History = true
	if e = Save(p, c); e != nil {
		t.Fatalf("cannot replace existing config: %v", e)
	}
	got, e = Load(p)
	if e != nil || !got.History {
		t.Fatal(got, e)
	}
}
func TestRejectDuplicateAndInvalidProfiles(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	profile := Profile{Name: "x", Engine: "mysql", Host: "localhost", User: "x"}
	Save(p, Config{Profiles: []Profile{profile, profile}})
	if _, e := Load(p); e == nil {
		t.Fatal("duplicate accepted")
	}
	profile.TLS = "trust-everything"
	if e := profile.Validate(); e == nil {
		t.Fatal("invalid TLS accepted")
	}
}
func TestConnectionOptionsAndLegacyProfiles(t *testing.T) {
	yes, no := true, false
	cases := []struct {
		p    Profile
		want string
	}{{Profile{}, "verify"}, {Profile{TrustServerCertificate: true}, "insecure"}, {Profile{Encrypt: &yes, TrustServerCertificate: true}, "insecure"}, {Profile{Encrypt: &yes, TLS: "insecure"}, "verify"}, {Profile{Encrypt: &no, TrustServerCertificate: true}, "disable"}, {Profile{TLS: "insecure"}, "insecure"}, {Profile{TLS: "disable"}, "disable"}}
	for _, c := range cases {
		if got := c.p.TLSMode(); got != c.want {
			t.Fatalf("mode %s want %s", got, c.want)
		}
	}
}
func TestDefaultPortsAndOverrides(t *testing.T) {
	for engine, want := range map[string]int{"sqlserver": 1433, "mysql": 3306, "postgres": 5432} {
		p := Profile{Engine: engine}
		if p.EffectivePort() != want || DefaultPort(engine) != want {
			t.Fatal(engine, "wrong default port")
		}
		p.Port = 15000
		if p.EffectivePort() != 15000 {
			t.Fatal(engine, "custom port overwritten")
		}
	}
}
func TestLegacyResultBlockSizeIsIgnored(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"history":true,"result_block_size":-1}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || !cfg.History {
		t.Fatalf("legacy configuration rejected: %v", err)
	}
	encoded, err := json.Marshal(cfg)
	if err != nil || strings.Contains(string(encoded), "result_block_size") {
		t.Fatalf("obsolete field still saved: %s (%v)", encoded, err)
	}
}

func TestConfigOptionalFolderColors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"folders":["PROD"],"confirm_execution":"production"}`), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil || len(c.Folders) != 1 || c.Folders[0] != "PROD" || c.FolderColors != nil || c.ConfirmExecution != "production" {
		t.Fatalf("legacy config changed: %#v, %v", c, err)
	}
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(text), `"folder_colors"`) {
		t.Fatalf("unset metadata was emitted: %s, %v", text, err)
	}
}

func TestFolderNormalizationAndDuplicateNames(t *testing.T) {
	normalized, err := NormalizeFolder(` DEV\ Project / QA `)
	if err != nil || normalized != "DEV/Project/QA" {
		t.Fatal(normalized, err)
	}
	for _, s := range []string{"DEV/../PROD", "DEV//QA", "DEV/\nQA"} {
		if _, err = NormalizeFolder(s); err == nil {
			t.Fatal("invalid folder accepted", s)
		}
	}
	path := filepath.Join(t.TempDir(), "config.json")
	dev := Profile{Name: "Shared", Folder: "DEV", Engine: "sqlserver", Host: "localhost", User: "u"}
	prod := dev
	prod.Folder = "PROD"
	c := Config{Theme: "nord", Folders: []string{"DEV", "PROD"}, Profiles: []Profile{dev, prod}}
	if err = Save(path, c); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil || loaded.Theme != "nord" || len(loaded.Profiles) != 2 {
		t.Fatal("names in different folders must coexist", err)
	}
	c.Profiles[1].Folder = "DEV"
	Save(path, c)
	if _, err = Load(path); err == nil {
		t.Fatal("duplicate within folder accepted")
	}
}
