package ui

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/dcaceresc/esquema/internal/config"
)

func TestCrashRecoveryRestoresCheckpoint(t *testing.T) {
	const childPathEnv = "ESQUEMA_TEST_RECOVERY_CONFIG"
	const original = "SELECT 1;"
	const draft = "SELECT 'ñ';"
	if path := os.Getenv(childPathEnv); path != "" {
		u := New(path, config.Config{})
		u.app.SetScreen(tcell.NewSimulationScreen("UTF-8"))
		done := make(chan error, 1)
		go func() { done <- u.Run() }()
		u.app.QueueUpdate(func() {
			u.dismiss()
			tab := u.active()
			tab.Path, tab.Saved = filepath.Join(filepath.Dir(path), "draft.sql"), original
			if err := tab.Editor.SetText(draft); err != nil {
				t.Error(err)
			}
			u.leaderMenu()
			dispatchModified(u, tcell.KeyRune, 'u', 0)
			dispatchModified(u, tcell.KeyDown, 0, 0)
			dispatchModified(u, tcell.KeyDown, 0, 0)
			dispatchModified(u, tcell.KeyEnter, 0, 0)
			dispatchModified(u, tcell.KeyTab, 0, 0)
			dispatchModified(u, tcell.KeyRune, ' ', 0)
			dispatchModified(u, tcell.KeyCtrlS, 0, 0)
			if u.dialogContent != nil || !u.cfg.DraftRecoveryEnabled() {
				t.Error("settings did not enable draft recovery")
			}
		})
		t.Fatalf("UI returned before the test process was killed: %v", <-done)
	}

	dir := t.TempDir()
	path, file := filepath.Join(dir, "config.json"), filepath.Join(dir, "draft.sql")
	if err := os.WriteFile(file, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCrashRecoveryRestoresCheckpoint$")
	child.Env = append(os.Environ(), childPathEnv+"="+path)
	child.Stdout, child.Stderr = os.Stdout, os.Stderr
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- child.Wait() }()
	t.Cleanup(func() {
		_ = child.Process.Kill()
		<-done
	})

	poll := time.NewTicker(20 * time.Millisecond)
	defer poll.Stop()
	for {
		var checkpoint cachedWorkspace
		err := readCache(path+".workspace.json", &checkpoint)
		if err == nil && len(checkpoint.Tabs) == 1 && checkpoint.Tabs[0].Text == draft {
			break
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
			t.Fatal("workspace checkpoint did not reach disk")
		case <-poll.C:
		}
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil {
		t.Error("test process exited normally")
	}
	close(done)

	cfg, err := config.Load(path)
	if err != nil || !cfg.DraftRecoveryEnabled() {
		t.Fatalf("saved settings did not enable draft recovery: %v", err)
	}
	u := New(path, cfg)
	defer u.cancel()
	tab := u.active()
	if tab.Editor.Area.GetText() != draft || tab.Path != file || tab.Saved != original || tab.Session != nil {
		t.Fatal("checkpoint did not restore the unsaved draft as disconnected")
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != original {
		t.Fatalf("checkpoint changed the SQL file: %q, %v", got, err)
	}
}
