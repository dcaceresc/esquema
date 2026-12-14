package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestLeaderRetainsEditorFocus(t *testing.T) {
	u := runningNeovimUI(t)
	u.app.QueueUpdateDraw(func() {
		e := u.active().Editor
		e.SetText("SELECT 1;")
		for _, key := range []rune{' ', 'w'} {
			dispatchModified(u, tcell.KeyRune, key, 0)
			if u.dialogContent != nil || u.app.GetFocus() != e.Area || e.Cursor() != 0 || e.Area.GetText() != "SELECT 1;" || e.Mode != "NORMAL" {
				t.Errorf("%q must preserve editor focus/text/cursor without modal: dialog=%T", key, u.dialogContent)
				return
			}
		}
		dispatchModified(u, tcell.KeyEscape, 0, 0)
		if u.app.GetFocus() != e.Area || e.Area.GetText() != "SELECT 1;" {
			t.Fatal("Escape must preserve editor")
		}
	})
}

func TestLeaderNativeActionInteractions(t *testing.T) {
	u := runningNeovimUI(t)
	u.app.QueueUpdateDraw(func() {
		e := u.active().Editor
		e.SetText("SELECT 1;")
		send := func(sequence string) {
			for _, r := range sequence {
				dispatchModified(u, tcell.KeyRune, r, 0)
			}
		}
		send("l")
		position := e.Cursor()
		send(" w")
		dispatchModified(u, tcell.KeyBackspace2, 0, 0)
		dispatchModified(u, tcell.KeyEscape, 0, 0)
		if e.Cursor() != position || e.Area.GetText() != "SELECT 1;" || u.app.GetFocus() != e.Area || u.leaderPanel != nil {
			t.Error("leader navigation changed editor state")
		}
		for _, key := range []string{" ca", " cc", " cs"} {
			send(key)
			if e.Area.GetText() != "SELECT 1;" || u.leaderPanel == nil || u.dialogContent != nil || u.app.GetFocus() != e.Area {
				t.Errorf("%q must leave SQL, focus, and menu unchanged: %q", key, e.Area.GetText())
			}
			dispatchModified(u, tcell.KeyEscape, 0, 0)
		}
		previouslyEnabled := u.cfg.Editor.LineNumbers == nil || *u.cfg.Editor.LineNumbers
		send(" ul")
		if u.cfg.Editor.LineNumbers == nil || *u.cfg.Editor.LineNumbers == previouslyEnabled || u.dialogContent != nil || u.leaderPanel != nil {
			t.Error("line numbers did not toggle in place")
		}
		send(" ui")
		if u.dialogContent == nil || u.app.GetFocus() == e.Area || u.leaderPanel != nil {
			t.Error("language action did not focus its dialog")
		}
		dispatchModified(u, tcell.KeyEscape, 0, 0)
		if u.app.GetFocus() != e.Area {
			t.Error("dialog dismissal did not restore editor focus")
		}
		send(" us")
		if u.dialogContent == nil || u.app.GetFocus() == e.Area || u.leaderPanel != nil {
			t.Error("settings action did not focus its dialog")
		}
		dispatchModified(u, tcell.KeyEscape, 0, 0)
		send(" cm")
		if !u.editorFullscreen || u.app.GetFocus() != e.Area || u.leaderPanel != nil {
			t.Error("full editor did not keep editor focus")
		}
		send(" so")
		if u.editorFullscreen || !u.catalogOpen || u.app.GetFocus() != u.search || u.leaderPanel != nil {
			t.Error("catalog search did not restore the split and transfer focus")
		}
		u.app.SetFocus(e.Area)
		send(" ")
		u.app.SetFocus(u.search)
		send("z")
		if u.search.GetText() != "z" || u.leaderPanel != nil {
			t.Error("leader intercepted input after focus transfer")
		}
		u.app.SetFocus(e.Area)
		if u.leaderPanel != nil {
			t.Error("leader reappeared")
		}
	})
}

func TestLeaderGlobalHelpShortcut(t *testing.T) {
	u := runningNeovimUI(t)
	u.app.QueueUpdateDraw(func() {
		dispatchModified(u, tcell.KeyRune, ' ', 0)
		dispatchModified(u, tcell.KeyF1, 0, 0)
		if u.leaderPanel != nil || u.dialogContent == nil {
			t.Error("F1 must close the command hints and open help")
		}
	})
}

func TestLeaderRendersVerticallyAndAdaptsToResize(t *testing.T) {
	u, screen := modeTestUI(t)
	u.app.SetFocus(u.active().Editor.Area)
	u.leaderMenu()
	for _, size := range [][2]int{{80, 24}, {30, 16}, {40, 9}, {120, 40}} {
		screen.SetSize(size[0], size[1])
		u.app.ForceDraw()
		x, y, width, height := u.leaderPanel.GetRect()
		if x <= 1 || x+width != size[0]-1 || y+height != size[1]-2 || y < 0 {
			t.Fatalf("%v: unexpected panel bounds (%d, %d, %d, %d)", size, x, y, width, height)
		}
		rows := strings.Split(screenText(screen), "\n")
		for i, label := range []string{"c  +Editor", "r  +Results", "d  +Connections", "s  +Catalog"} {
			if !strings.Contains(rows[y+1+i], label) {
				t.Errorf("%v: missing %q on command row %d", size, label, i+1)
			}
		}
		if size[1] < 12 {
			if !strings.Contains(rows[y+height-1], "↓") || strings.Contains(screenText(screen), "q  Quit") {
				t.Errorf("%v: expected remaining commands below the viewport", size)
			}
			for i := 0; i < 4; i++ {
				dispatchModified(u, tcell.KeyDown, 0, 0)
			}
			u.app.ForceDraw()
			rows = strings.Split(screenText(screen), "\n")
			if !strings.Contains(rows[y+height-2], "q  Quit") || !strings.Contains(rows[y+height-1], "↑") {
				t.Errorf("%v: expected the last command after scrolling", size)
			}
			dispatchModified(u, tcell.KeyUp, 0, 0)
			u.app.ForceDraw()
			if !strings.Contains(strings.Split(screenText(screen), "\n")[y+1], "d  +Connections") {
				t.Errorf("%v: Up did not scroll towards the first command", size)
			}
		} else if !strings.Contains(rows[y+8], "q  Quit") {
			t.Errorf("%v: expected Quit on command row 8", size)
		}
		if u.dialogContent != nil || u.app.GetFocus() != u.active().Editor.Area {
			t.Errorf("%v: expected editor focus", size)
		}
	}
}
