package ui

import (
	"context"
	"os"
	"testing"

	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/db"
	"github.com/dcaceresc/esquema/internal/history"
	"github.com/dcaceresc/esquema/internal/result"
)

func TestHistoryKeepsSubmissionOrderAcrossTabs(t *testing.T) {
	u := runningUI(t, config.Config{History: true})
	gate := make(chan struct{})
	var first, second *Tab
	u.app.QueueUpdate(func() {
		u.historyDone = gate
		first = u.active()
		u.run(first, "SELECT 1", func(context.Context, func(db.Event)) error { return nil })
		u.newTab(nil)
		second = u.active()
		u.run(second, "SELECT 2", func(context.Context, func(db.Event)) error { return nil })
		if !first.Busy || !second.Busy || first.Execution != nil || second.Execution != nil {
			t.Error("executions should wait for history while allowing navigation")
		}
		close(gate)
	})
	waitUI(t, u, func() bool { return !first.Busy && !second.Busy })
	entries, err := history.Load(u.historyPath())
	if err != nil || len(entries) != 2 || entries[0].SQL != "SELECT 1" || entries[1].SQL != "SELECT 2" {
		t.Fatalf("unordered history: %v (%v)", entries, err)
	}
}

func TestHistoryWriteFailurePreservesPreviousResults(t *testing.T) {
	u := runningUI(t, config.Config{History: true})
	if err := os.WriteFile(u.historyPath(), []byte("{invalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := result.New([]string{"previous"})
	if err != nil {
		t.Fatal(err)
	}
	var tab *Tab
	previous := &execution{ID: 42, Phase: "Completed"}
	u.app.QueueUpdate(func() {
		tab = u.active()
		tab.Results = []*result.Store{store}
		tab.Execution = previous
		u.run(tab, "SELECT 2", func(context.Context, func(db.Event)) error {
			t.Error("query dispatched despite history failure")
			return nil
		})
	})
	waitUI(t, u, func() bool { return !tab.Busy })
	u.app.QueueUpdate(func() {
		if tab.Execution != previous || len(tab.Results) != 1 || tab.Results[0] != store || u.dialogContent == nil {
			t.Error("history failure displaced the previous result or lost the error notice")
		}
	})
}
