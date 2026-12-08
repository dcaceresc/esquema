package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const workspaceCheckpointDelay = 2 * time.Second

type workspaceCheckpoint struct {
	timer   *time.Timer
	done    <-chan struct{}
	changed bool
	failed  bool
}

type cachedQuery struct {
	Text  string `json:"text"`
	Path  string `json:"path,omitempty"`
	Saved string `json:"saved,omitempty"`
	CRLF  bool   `json:"crlf,omitempty"`
}

type cachedWorkspace struct {
	Tabs    []cachedQuery `json:"tabs"`
	Current int           `json:"current"`
}

func (u *UI) restoreWorkspace() {
	var workspace cachedWorkspace
	if !u.cfg.WorkspaceEnabled() || readCache(u.configPath+".workspace.json", &workspace) != nil || len(workspace.Tabs) == 0 {
		u.newTab(nil)
		return
	}
	for _, query := range workspace.Tabs {
		u.newTab(nil)
		tab := u.active()
		if query.Path != "" && strings.Contains(query.Saved, "\r\n") {
			// Los cachés anteriores podían contener los terminadores originales.
			query.CRLF = usesCRLF(query.Saved)
			query.Saved = strings.ReplaceAll(query.Saved, "\r\n", "\n")
			query.Text = strings.ReplaceAll(query.Text, "\r\n", "\n")
		}
		tab.Path, tab.Saved, tab.fileCRLF = query.Path, query.Saved, query.CRLF
		_ = tab.Editor.SetText(query.Text)
	}
	u.current = max(0, min(workspace.Current, len(u.tabs)-1))
	u.showTab()
}

func (u *UI) workspaceSnapshot() cachedWorkspace {
	workspace := cachedWorkspace{Tabs: make([]cachedQuery, 0, len(u.tabs))}
	for i, tab := range u.tabs {
		if tab.Editor == nil {
			continue
		}
		if i <= u.current {
			workspace.Current = len(workspace.Tabs)
		}
		workspace.Tabs = append(workspace.Tabs, cachedQuery{Text: tab.Editor.Area.GetText(), Path: tab.Path, Saved: tab.Saved, CRLF: tab.Path != "" && tab.fileCRLF})
	}
	return workspace
}

func (u *UI) scheduleWorkspaceCheckpoint() {
	if !u.running || !u.cfg.DraftRecoveryEnabled() || u.closing || u.workspaceSaving {
		return
	}
	checkpoint := &u.workspaceCheckpoint
	checkpoint.changed = true
	if checkpoint.timer != nil || checkpoint.done != nil {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(workspaceCheckpointDelay, func() {
		u.updates.enqueue(uiUpdate{apply: func() {
			if checkpoint.timer == timer {
				checkpoint.timer = nil
				u.writeWorkspaceCheckpoint()
			}
		}})
	})
	checkpoint.timer = timer
}

func (u *UI) stopWorkspaceCheckpoint() {
	checkpoint := &u.workspaceCheckpoint
	if checkpoint.timer != nil {
		checkpoint.timer.Stop()
		checkpoint.timer = nil
	}
}

func (u *UI) writeWorkspaceCheckpoint() {
	checkpoint := &u.workspaceCheckpoint
	checkpoint.changed = false
	workspace, path := u.workspaceSnapshot(), u.configPath+".workspace.json"
	done := make(chan struct{})
	checkpoint.done = done
	u.wg.Add(1)
	go func() {
		defer u.wg.Done()
		err := writeCache(path, workspace)
		close(done)
		u.post(func() {
			checkpoint.done = nil
			if u.closing || u.workspaceSaving || !u.cfg.DraftRecoveryEnabled() {
				return
			}
			checkpoint.failed = err != nil
			if checkpoint.changed {
				u.scheduleWorkspaceCheckpoint()
			}
			u.refreshBars()
		})
	}()
}

func readCache(path string, value any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}

func writeCache(path string, value any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".esquema-cache-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	writeErr := json.NewEncoder(file).Encode(value)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
