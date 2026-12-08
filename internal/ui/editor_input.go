package ui

import (
	"slices"

	"github.com/gdamore/tcell/v2"
)

func (u *UI) scheduleEditorInput(t *Tab, work func() func()) {
	if u.closing || !slices.Contains(u.tabs, t) {
		return
	}
	if t.editorInputBusy {
		t.editorInputQueue = append(t.editorInputQueue, func() { u.scheduleEditorInput(t, work) })
		return
	}
	t.editorInputBusy = true
	generation := t.editorGeneration
	u.wg.Add(1)
	go func() {
		defer u.wg.Done()
		apply := work()
		u.post(func() {
			if u.closing || t.editorGeneration != generation || !slices.Contains(u.tabs, t) {
				return
			}
			apply()
			t.editorInputBusy = false
			u.drainEditorInput(t)
		})
	}()
}

func (u *UI) drainEditorInput(t *Tab) {
	for !t.editorInputBusy && len(t.editorInputQueue) > 0 && !u.closing && slices.Contains(u.tabs, t) {
		next := t.editorInputQueue[0]
		t.editorInputQueue[0] = nil
		t.editorInputQueue = t.editorInputQueue[1:]
		next()
	}
	if len(t.editorInputQueue) == 0 {
		t.editorInputQueue = nil
	}
	if u.quitAfterEditorInput && !u.hasPendingEditorInput() {
		u.quitAfterEditorInput = false
		u.quit()
	}
}

func (u *UI) hasPendingEditorInput() bool {
	return slices.ContainsFunc(u.tabs, func(t *Tab) bool { return t.editorInputBusy || len(t.editorInputQueue) > 0 })
}

// afterEditorInput aplaza una acción de la pestaña hasta adoptar las teclas anteriores.
func (u *UI) afterEditorInput(t *Tab, action func()) bool {
	if !t.editorInputBusy {
		return false
	}
	view, dialog, document, session := u.viewRevision, u.dialogRevision, t.documentGeneration, t.Session
	t.editorInputQueue = append(t.editorInputQueue, func() {
		if u.active() == t && u.viewRevision == view && u.dialogRevision == dialog && t.documentGeneration == document && t.Session == session {
			action()
		}
	})
	return true
}

func (u *UI) queueEditorKey(k *tcell.EventKey) bool {
	if u.closing || u.workspaceSaving || u.dialogContent != nil || u.leaderPanel != nil || len(u.tabs) == 0 {
		return false
	}
	t := u.active()
	if !t.editorInputBusy || u.app.GetFocus() != t.Editor.Area {
		return false
	}
	switch k.Key() {
	case tcell.KeyF1, tcell.KeyF2, tcell.KeyF3, tcell.KeyF4:
		return false
	case tcell.KeyCtrlN:
		if u.suggestions == nil {
			return false
		}
	}
	view, dialog, document, session := u.viewRevision, u.dialogRevision, t.documentGeneration, t.Session
	t.editorInputQueue = append(t.editorInputQueue, func() {
		if t.documentGeneration != document {
			return
		}
		if u.active() == t && u.viewRevision == view && u.app.GetFocus() == t.Editor.Area && u.dialogRevision == dialog && session == t.Session {
			if key := u.dispatchKey(k); key != nil {
				t.Editor.Handle(key)
			}
		} else if nativeKeyAfterFocusChange(t, k) {
			t.Editor.Handle(k)
		}
	})
	return true
}

func nativeKeyAfterFocusChange(t *Tab, k *tcell.EventKey) bool {
	if k.Modifiers()&^tcell.ModShift != 0 {
		return false
	}
	switch k.Key() {
	case tcell.KeyRune:
		// Estas teclas tienen acciones propias de Esquema en NORMAL.
		switch k.Rune() {
		case ':', ' ':
			return t.Editor.Mode == "INSERT" || t.Editor.Mode == "REPLACE"
		}
		return true
	case tcell.KeyTab, tcell.KeyBacktab:
		return t.Editor.Mode == "INSERT" || t.Editor.Mode == "REPLACE"
	case tcell.KeyEnter, tcell.KeyEscape, tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyDelete,
		tcell.KeyLeft, tcell.KeyRight, tcell.KeyUp, tcell.KeyDown, tcell.KeyHome, tcell.KeyEnd:
		return true
	}
	return false
}
