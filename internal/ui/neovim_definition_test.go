package ui

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

// Algunos terminales entregan Ctrl+. con Shift añadido; basta con que el
// modificador Ctrl esté presente para reconocer el atajo de definición.
func TestNeovimUICtrlDotWithShiftReachesGoToDefinition(t *testing.T) {
	u := runningNeovimUI(t)
	u.app.QueueUpdateDraw(func() {
		if u.app.GetFocus() != u.active().Editor.Area {
			t.Fatalf("focus left the editor: %T", u.app.GetFocus())
		}
		dispatchModified(u, tcell.KeyRune, '.', tcell.ModCtrl|tcell.ModShift)
		if u.active().Status != "Connect first" {
			t.Errorf("Ctrl+Shift+. status=%q, want goToDefinition notice", u.active().Status)
		}
	})
}

// gd es el alias independiente de la terminal para ir a la definición: debe
// llegar a goToDefinition sin cambiar el texto ni la posición del cursor.
func TestNeovimUIGoToDefinitionMappingKeepsBufferAndCursor(t *testing.T) {
	u := runningNeovimUI(t)
	const text = "SELECT 1;\n"
	u.app.QueueUpdateDraw(func() {
		e := u.active().Editor
		if err := e.SetText(text); err != nil {
			t.Error(err)
			return
		}
		dispatchModified(u, tcell.KeyRune, 'g', 0)
		dispatchModified(u, tcell.KeyRune, 'd', 0)
	})
	waitUI(t, u, func() bool { return u.active().Status == "Connect first" })
	u.app.QueueUpdateDraw(func() {
		e := u.active().Editor
		if e.Area.GetText() != text || e.Cursor() != 0 {
			t.Errorf("gd changed the buffer: text=%q cursor=%d", e.Area.GetText(), e.Cursor())
		}
	})
}
