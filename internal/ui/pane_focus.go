package ui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func (u *UI) catalogHasFocus() bool {
	return u.objects.HasFocus() || u.search.HasFocus() || u.kind.HasFocus()
}

func (u *UI) openCatalog(target tview.Primitive) {
	u.catalogOpen = true
	u.editorFullscreen = false
	u.app.SetFocus(target)
}

func (u *UI) focusResults() {
	if u.active().Editor != nil {
		u.editorFullscreen = false
	}
	u.app.SetFocus(u.table)
}

func (u *UI) toggleFullEditor() {
	u.editorFullscreen = !u.editorFullscreen
	u.app.SetFocus(u.active().Editor.Area)
}

func (u *UI) catalogTypeKey(key tcell.Key) {
	u.kind.InputHandler()(tcell.NewEventKey(key, 0, 0), func(p tview.Primitive) {
		if p == u.kind {
			p = u.objects
		}
		u.app.SetFocus(p)
	})
}

func (u *UI) catalogKey(k *tcell.EventKey) bool {
	if !u.catalogOpen || !u.catalogHasFocus() {
		return false
	}
	if u.kind.IsOpen() && u.kind.HasFocus() {
		switch k.Key() {
		case tcell.KeyF2, tcell.KeyF3, tcell.KeyF4:
			u.catalogTypeKey(tcell.KeyEscape)
		case tcell.KeyEscape, tcell.KeyTab, tcell.KeyBacktab:
			if k.Modifiers()&^tcell.ModShift == 0 {
				u.catalogTypeKey(tcell.KeyEscape)
				return true
			}
		}
		return false
	}
	if k.Modifiers() != tcell.ModNone {
		return false
	}
	focus := u.app.GetFocus()
	switch k.Key() {
	case tcell.KeyEscape:
		if focus == u.objects {
			u.catalogOpen = false
			u.app.SetFocus(u.active().Editor.Area)
		} else {
			u.app.SetFocus(u.objects)
		}
		return true
	case tcell.KeyEnter:
		if focus == u.search {
			u.app.SetFocus(u.objects)
			return true
		}
	case tcell.KeyRune:
		if focus != u.objects {
			return false
		}
		switch k.Rune() {
		case '/':
			u.app.SetFocus(u.search)
			return true
		case 't':
			u.catalogTypeKey(tcell.KeyEnter)
			return true
		}
	}
	return false
}

func (u *UI) cycleWorkspaceFocus(k *tcell.EventKey) bool {
	step := 1
	switch {
	case k.Key() == tcell.KeyTab && k.Modifiers() == tcell.ModNone:
	case k.Key() == tcell.KeyBacktab && k.Modifiers()&^tcell.ModShift == 0:
		step = -1
	default:
		return false
	}

	e := u.active().Editor
	focus := u.app.GetFocus()
	if focus == e.Area && (e.Mode == "INSERT" || e.Mode == "REPLACE") || u.kind.IsOpen() && u.kind.HasFocus() {
		return false
	}
	panes := []tview.Primitive{e.Area, u.table}
	if u.catalogOpen {
		panes = append(panes, u.objects)
		if u.catalogHasFocus() {
			focus = u.objects
		}
	}
	for i, pane := range panes {
		if focus == pane {
			u.editorFullscreen = false
			u.app.SetFocus(panes[(i+step+len(panes))%len(panes)])
			return true
		}
	}
	return false
}
