package ui

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/db"
	"github.com/dcaceresc/esquema/internal/result"
)

func resultsTabStore(t *testing.T, values ...string) *result.Store {
	t.Helper()
	store, err := result.New([]string{"value"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	for _, value := range values {
		if err := store.Append([]result.Cell{{Text: value}}); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func TestResultsTabRetainsCancelledExecutionAfterRerunAndClose(t *testing.T) {
	u := runningUI(t, config.Config{})
	first := resultsTabStore(t, "zebra", "ant")
	second := resultsTabStore(t, "second set")
	replacement := resultsTabStore(t, "new execution")
	source := u.active()
	keys := func(sequence string) {
		for _, r := range sequence {
			dispatch(u, tcell.KeyRune, r)
		}
	}

	u.app.QueueUpdateDraw(func() {
		source.Profile = config.Profile{Name: "demo", Database: "reports"}
		u.run(source, "SELECT old", func(ctx context.Context, emit func(db.Event)) error {
			emit(db.Event{Kind: "columns", Store: first})
			emit(db.Event{Kind: "columns", Store: second})
			emit(db.Event{Kind: "rows"})
			<-ctx.Done()
			return ctx.Err()
		})
	})
	waitUI(t, u, func() bool { return source.Execution != nil && source.Execution.Phase == "Receiving rows" })
	u.app.QueueUpdateDraw(func() {
		dispatch(u, tcell.KeyTab, 0)
		keys(" o")
		if len(u.tabs) != 1 {
			t.Error("opened a results tab while rows were still arriving")
		}
		keys(" x")
	})
	waitUI(t, u, func() bool { return !source.Busy })

	var view *Tab
	copied := make(chan string, 1)
	u.app.QueueUpdateDraw(func() {
		source.SelectedSet = 1
		u.showResults()
		keys(" o")
		view = u.active()
		if view == source || view.Editor != nil || view.Session != nil || view.SelectedSet != 1 || view.selectedStore() != second {
			t.Error("did not open the selected results in an independent tab")
			return
		}
		u.app.ForceDraw()
		if !strings.Contains(u.table.GetTitle(), "Partial results") || !strings.Contains(u.tabsHeader.GetText(true), "reports") {
			t.Error("results tab lost execution provenance")
		}
		if u.body.GetItemCount() != 1 || u.body.GetItem(0) != u.resultsHost || !u.table.HasFocus() {
			t.Error("results tab did not fill the workspace with the focused grid")
		}
		keys("[s")
	})
	if t.Failed() {
		return
	}
	waitUI(t, u, func() bool { return !view.Busy })
	u.app.QueueUpdateDraw(func() {
		if view.selectedStore() != first || !slices.Equal(view.Order, []int{1, 0}) || source.Order != nil || source.SelectedSet != 1 {
			t.Error("sorting and selecting a set changed the source tab")
		}
		keys(" bj")
		if u.active() != source {
			t.Error("Space b j did not return to the SQL tab")
		}
		u.run(source, "SELECT new", func(_ context.Context, emit func(db.Event)) error {
			emit(db.Event{Kind: "columns", Store: replacement})
			return nil
		})
	})
	waitUI(t, u, func() bool { return !source.Busy })
	u.app.QueueUpdateDraw(func() {
		u.closeTabTarget(source)
		if u.active() != view || view.selectedStore() != first || len(view.Results) != 2 {
			t.Error("closing SQL discarded the captured execution")
			return
		}
		if workspace := u.workspaceSnapshot(); len(workspace.Tabs) != 0 {
			t.Error("the results tab was included in workspace recovery")
		}
		u.writeClipboard = func(text string) error { copied <- text; return nil }
		dispatch(u, tcell.KeyCtrlC, 0)
	})
	if t.Failed() {
		return
	}
	select {
	case text := <-copied:
		if text != "ant" {
			t.Errorf("detached sorted result copied %q, want ant", text)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("copy from the detached result did not finish")
	}
	if _, err := replacement.Row(0); !errors.Is(err, os.ErrClosed) {
		t.Errorf("closing the source left the replacement store open: %v", err)
	}

	waitUI(t, u, func() bool { return !view.Busy })
	u.app.QueueUpdateDraw(func() {
		keys(" d")
		if len(u.tabs) != 1 || u.active() == view || u.active().Editor == nil {
			t.Error("closing the final results tab did not restore a SQL tab")
		}
	})
	for _, store := range []*result.Store{first, second} {
		if _, err := store.Row(0); !errors.Is(err, os.ErrClosed) {
			t.Errorf("closing the final view left a result store open: %v", err)
		}
	}
}

func TestResultsTabFromNormalEditorStaysOutOfWorkspace(t *testing.T) {
	if testing.Short() {
		t.Skip("requires installed Neovim")
	}
	u := runningNeovimUI(t)
	store := resultsTabStore(t, "one")
	u.app.QueueUpdateDraw(func() {
		source := u.active()
		source.Results = []*result.Store{store}
		u.showResults()
		u.toggleFullEditor()
		for _, r := range " ro" {
			dispatch(u, tcell.KeyRune, r)
		}
		view := u.active()
		if view == source || view.Editor != nil || !u.editorFullscreen {
			t.Error("opening from the NORMAL editor changed the editor layout or did not open Results")
			return
		}
		if workspace := u.workspaceSnapshot(); len(workspace.Tabs) != 1 || workspace.Current != 0 {
			t.Errorf("workspace snapshot includes the results view: %+v", workspace)
		}
		dispatch(u, tcell.KeyF5, 0)
		if u.active() != view || view.Busy || view.Session != nil {
			t.Error("F5 started work from a results-only tab")
		}
		for _, r := range " d" {
			dispatch(u, tcell.KeyRune, r)
		}
		if u.active() != source || !u.editorFullscreen {
			t.Error("closing the results view changed the SQL layout")
		}
		if _, err := store.Row(0); err != nil {
			t.Errorf("closing the results view closed the source store: %v", err)
		}
	})
}
