package ui

import (
	"maps"
	"slices"

	"github.com/gdamore/tcell/v2"
)

type resultView struct {
	source       string
	cursor       gridPoint
	scrollOffset gridPoint
}

func (u *UI) canOpenResultsTab() bool {
	t := u.active()
	return t.Editor != nil && len(t.Results) > 0 && !t.Busy && !u.resultPreviewLocked()
}

func (u *UI) openResultsTab() {
	if !u.canOpenResultsTab() {
		return
	}
	source := u.active()
	row, col := u.table.GetSelection()
	top, left := u.table.GetOffset()
	tab := &Tab{
		resultView:      &resultView{source: u.queryName(source), cursor: gridPoint{row, col}, scrollOffset: gridPoint{top, left}},
		Results:         slices.Clone(source.Results),
		Messages:        slices.Clone(source.Messages),
		SelectedSet:     source.SelectedSet,
		Order:           slices.Clone(source.Order),
		SortDescription: source.SortDescription,
		ColumnWidths:    maps.Clone(source.ColumnWidths),
		CopyAnchor:      source.CopyAnchor,
		gridSelection:   source.gridSelection,
	}
	if source.Execution != nil {
		execution := *source.Execution
		execution.SQL, execution.EditorSQL = "", ""
		if execution.Source != "" {
			tab.resultView.source = execution.Source
		}
		tab.Execution = &execution
	}
	u.current++
	u.tabs = slices.Insert(u.tabs, u.current, tab)
	u.showTab()
}

// Cada pestaña posee una referencia a sus conjuntos. Solo el bucle de la UI
// cambia esas referencias; al salir, todos los trabajos terminan antes de liberarlas.
func (u *UI) releaseResults(t *Tab) {
	stores := t.Results
	t.Results = nil
	for _, store := range stores {
		if !slices.ContainsFunc(u.tabs, func(tab *Tab) bool { return slices.Contains(tab.Results, store) }) {
			store.Close()
		}
	}
}

func (u *UI) rememberResultView() {
	if u.gridTab != nil && u.gridTab.resultView != nil {
		view := u.gridTab.resultView
		view.cursor.row, view.cursor.col = u.table.GetSelection()
		view.scrollOffset.row, view.scrollOffset.col = u.table.GetOffset()
	}
}

func (u *UI) resultTabKey(k *tcell.EventKey) *tcell.EventKey {
	if u.customKey(k) {
		return nil
	}
	switch k.Key() {
	case tcell.KeyF1:
		u.showHelp()
	case tcell.KeyF2, tcell.KeyF3, tcell.KeyF4, tcell.KeyF5, tcell.KeyCtrlO, tcell.KeyCtrlS, tcell.KeyCtrlSpace:
		u.message(u.tr("Switch to a SQL tab with Ctrl+J or Ctrl+K"))
	case tcell.KeyCtrlC:
		u.copyGridSelection()
	case tcell.KeyRune:
		if k.Rune() != ' ' || k.Modifiers() != tcell.ModNone {
			return k
		}
		u.openLeader(u.table, 'r')
	default:
		return k
	}
	return nil
}
