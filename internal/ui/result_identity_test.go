package ui

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/result"
)

func TestSortCompletionDoesNotChangeAnotherResultSet(t *testing.T) {
	u := runningUI(t, config.Config{})
	stores := make([]*result.Store, 2)
	for i, rows := range [][]string{{"b", "a"}, {"only"}} {
		store, err := result.New([]string{"value"})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(store.Close)
		stores[i] = store
		for _, value := range rows {
			if err := store.Append([]result.Cell{{Text: value}}); err != nil {
				t.Fatal(err)
			}
		}
	}
	u.app.QueueUpdateDraw(func() {
		u.active().Results = stores
		u.showResults()
		u.table.Select(1, 1)
		u.gridKey(tcell.NewEventKey(tcell.KeyRune, 's', 0))
		u.gridKey(tcell.NewEventKey(tcell.KeyRune, ']', 0))
	})
	waitUI(t, u, func() bool { return !u.active().Busy })
	u.app.QueueUpdate(func() {
		if tab, cell := u.active(), u.table.GetCell(1, 1); tab.SelectedSet != 1 || len(tab.Order) != 0 || cell.Text != "only" {
			t.Errorf("selected set = %d, order = %v, cell = %q", tab.SelectedSet, tab.Order, cell.Text)
		}
	})
}
