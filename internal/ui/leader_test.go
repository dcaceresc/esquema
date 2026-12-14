package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/dcaceresc/esquema/internal/result"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestLeaderRender(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		u, screen := modeTestUI(t)
		screen.SetSize(size[0], size[1])
		u.leaderMenu()
		for _, submenu := range []bool{false, true} {
			if submenu {
				u.leaderPanel.GetInputCapture()(tcell.NewEventKey(tcell.KeyRune, 'c', 0))
			}
			u.app.ForceDraw()
			var rendered strings.Builder
			for y := 0; y < size[1]; y++ {
				for x := 0; x < size[0]; x++ {
					r, _, _, _ := screen.GetContent(x, y)
					rendered.WriteRune(r)
				}
				rendered.WriteByte('\n')
			}
			want := "Files"
			if submenu {
				want = "Toggle full editor"
			}
			if !strings.Contains(rendered.String(), want) {
				t.Fatalf("%v submenu=%v: %s", size, submenu, rendered.String())
			}
			t.Logf("rendered %dx%d submenu=%v: %s visible", size[0], size[1], submenu, want)
		}
	}
}

func TestLeaderMaps(t *testing.T) {
	u, _ := modeTestUI(t)
	expected := map[rune]string{'c': "mhArtT", 'r': "oeyYhvm", 'd': "cbd", 's': "ordjiqg", 'f': "esS", 'b': "jknd", 'u': "Ciwlse"}
	groups := u.leaderGroups()
	if len(groups) != len(expected) {
		t.Fatalf("got %d groups, want %d", len(groups), len(expected))
	}
	for key, keys := range expected {
		var got strings.Builder
		for _, c := range groups[key] {
			got.WriteRune(c.Key)
			if c.Run == nil || c.Name == "" {
				t.Errorf("missing command %c/%c", key, c.Key)
			}
		}
		if got.String() != keys {
			t.Errorf("%c: %q want %q", key, got.String(), keys)
		}
	}
}

func TestF9AndLegacyInvocationAliasHaveNoGlobalAction(t *testing.T) {
	u, _ := modeTestUI(t)
	u.cfg.Keys = map[string]string{"invoke": "F12"}
	for _, key := range []tcell.Key{tcell.KeyF9, tcell.KeyF12} {
		event := tcell.NewEventKey(key, 0, tcell.ModNone)
		if got := u.key(event); got != event {
			t.Errorf("retired invocation key %v was consumed", key)
		}
	}
}

func TestLeaderAvailabilityAndCase(t *testing.T) {
	u, screen := modeTestUI(t)
	screen.SetSize(80, 24)
	groups := u.leaderGroups()
	for _, test := range []struct {
		group, key rune
		name       string
	}{{'f', 'e', "Open SQL"}, {'b', 'n', "New session"}, {'b', 'd', "Close tab"}, {'c', 'r', "Recover editor"}, {'s', 'r', "Refresh catalog"}, {'u', 'e', "Execution confirmations"}, {'u', 'w', "Word wrap"}, {'u', 'l', "Line numbers"}, {'u', 'C', "Themes"}, {'u', 'i', "Language / Idioma"}, {'f', 's', "Save SQL"}, {'f', 'S', "Save SQL as"}, {'c', 'A', "Apply definition"}, {'c', 't', "New routine template"}, {'c', 'T', "New table template"}} {
		found := false
		for _, c := range groups[test.group] {
			if c.Key == test.key {
				found = c.Name == test.name
			}
		}
		if !found {
			t.Errorf("%c/%c: want %s", test.group, test.key, test.name)
		}
	}
	u.leaderMenu()
	capture := u.leaderPanel.GetInputCapture()
	capture(tcell.NewEventKey(tcell.KeyRune, 's', 0))
	u.app.ForceDraw()
	x, y, _, _ := u.leaderPanel.GetRect()
	for _, hint := range []struct {
		row   int
		key   rune
		color tcell.Color
	}{{1, 'o', u.palette.Accent}, {2, 'r', u.palette.Muted}} {
		key, _, style, _ := screen.GetContent(x+2, y+hint.row)
		foreground, background, attributes := style.Decompose()
		if key != hint.key || foreground != hint.color || background != u.palette.Surface || attributes&tcell.AttrBold == 0 {
			t.Errorf("unexpected styling for %q: key=%q style=%v", hint.key, key, style)
		}
	}
	capture(tcell.NewEventKey(tcell.KeyRune, 'r', 0))
	if u.active().Busy {
		t.Fatal("unavailable catalog refresh ran")
	}
	if u.active().Status != "Unavailable in this context: Refresh catalog" {
		t.Fatalf("unavailable status: %q", u.active().Status)
	}
}

func TestLeaderExcludedModesAndPanes(t *testing.T) {
	u := runningNeovimUI(t)
	u.app.QueueUpdateDraw(func() {
		e := u.active().Editor
		for _, mode := range []string{"INSERT", "VISUAL", "V-LINE", "REPLACE"} {
			e.Mode = mode
			u.app.SetFocus(e.Area)
			u.key(tcell.NewEventKey(tcell.KeyRune, ' ', 0))
			if u.leaderPanel != nil {
				t.Errorf("Space opened menu in %s", mode)
			}
		}
		e.Mode = "NORMAL"
		for _, pane := range []tview.Primitive{u.objects, u.search, u.kind} {
			u.app.SetFocus(pane)
			u.key(tcell.NewEventKey(tcell.KeyRune, ' ', 0))
			if u.leaderPanel != nil {
				t.Errorf("Space opened menu in %T", pane)
			}
		}
		u.app.SetFocus(e.Area)
		u.key(tcell.NewEventKey(tcell.KeyRune, ' ', tcell.ModAlt))
		if u.leaderPanel != nil {
			t.Error("modified Space opened menu")
		}
	})
}

func TestLeaderResultsFromGrid(t *testing.T) {
	u, screen := modeTestUI(t)
	u.app.SetFocus(u.table)
	dispatchModified(u, tcell.KeyRune, ' ', tcell.ModAlt)
	if u.leaderPanel != nil {
		t.Fatal("modified Space opened the Results menu")
	}
	open := func() {
		t.Helper()
		dispatchModified(u, tcell.KeyRune, ' ', 0)
		u.app.ForceDraw()
		if u.leaderPanel == nil || u.dialogContent != nil || u.app.GetFocus() != u.table {
			t.Fatal("Space did not keep a nonmodal Results menu on the focused grid")
		}
		_, y, _, height := u.leaderPanel.GetRect()
		rows := strings.Split(screenText(screen), "\n")
		menu := strings.Join(rows[y:y+height], "\n")
		for _, label := range []string{"Space › Results", "b  +Tabs", "h  Copy Headers", "Y  Copy with Headers", "v  Toggle row range"} {
			if !strings.Contains(menu, label) {
				t.Errorf("Results menu is missing %q", label)
			}
		}
		if strings.Contains(menu, "f  +Files") || strings.Contains(menu, "Inspect cell") {
			t.Error("expected Results menu without the cell inspector")
		}
	}
	for _, cancel := range []tcell.Key{tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyEscape} {
		open()
		dispatchModified(u, tcell.KeyRune, 'r', 0)
		dispatchModified(u, cancel, 0, 0)
		if u.leaderPanel != nil || u.app.GetFocus() != u.table {
			t.Fatalf("%v did not cancel the Results menu in place", cancel)
		}
	}
	open()
	dispatchModified(u, tcell.KeyRune, 'b', 0)
	if got := u.leaderPanel.GetTitle(); got != " Space › Results › b Tabs " {
		t.Errorf("unexpected Tabs submenu title %q", got)
	}
	dispatchModified(u, tcell.KeyBackspace, 0, 0)
	if got := u.leaderPanel.GetTitle(); got != " Space › Results " {
		t.Errorf("unexpected Results menu title %q", got)
	}
	u.app.SetFocus(u.search)
	dispatchModified(u, tcell.KeyRune, 'h', 0)
	if u.leaderPanel != nil || u.search.GetText() != "h" {
		t.Fatal("Results menu captured input after focus moved")
	}
	u.app.SetFocus(u.table)
	open()
	u.app.SetFocus(u.search)
	u.app.ForceDraw()
	if u.leaderPanel != nil {
		t.Fatal("Results menu was not dismissed on redraw after focus moved")
	}
	t.Run("technical messages still copy", testTechnicalMessagesCopy)
}

func TestGridInspectorShortcutRemoved(t *testing.T) {
	u, _ := modeTestUI(t)
	s, err := result.New([]string{"value"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Append([]result.Cell{{Text: "original"}}); err != nil {
		t.Fatal(err)
	}
	u.active().Results = []*result.Store{s}
	u.showResults()
	u.app.SetFocus(u.table)
	status := u.active().Status
	check := func() {
		t.Helper()
		row, col := u.table.GetSelection()
		if u.dialogContent != nil || !u.table.HasFocus() || row != 1 || col != 1 || u.active().Status != status || u.active().Busy {
			t.Error("removed i changed dialog, focus, cell or execution state")
		}
	}
	dispatchModified(u, tcell.KeyRune, 'i', 0)
	check()
	if u.dialogContent != nil {
		dispatchModified(u, tcell.KeyEscape, 0, 0)
	}
	dispatchModified(u, tcell.KeyRune, ' ', 0)
	dispatchModified(u, tcell.KeyRune, 'i', 0)
	check()
	if u.leaderPanel == nil {
		t.Error("removed i consumed the Results menu")
	}
}

func TestLeaderFullEditorRestoresCatalogState(t *testing.T) {
	for _, catalogOpen := range []bool{false, true} {
		u, _ := modeTestUI(t)
		if catalogOpen {
			u.openCatalog(u.objects)
		}
		editor := u.active().Editor.Area
		u.app.SetFocus(editor)
		u.app.ForceDraw()

		toggle := func() {
			u.leaderMenu()
			sendWorkspaceKey(u, tcell.KeyRune, 'c', 0)
			sendWorkspaceKey(u, tcell.KeyRune, 'm', 0)
		}
		toggle()
		if !u.editorFullscreen || u.app.GetFocus() != editor || u.body.GetItemCount() != 1 || u.body.GetItem(0) != u.editorHost {
			t.Fatal("full editor did not occupy the workspace")
		}
		toggle()
		if u.editorFullscreen || u.catalogOpen != catalogOpen {
			t.Fatal("returning from full editor did not restore the split and catalog state")
		}
		toggle()
		checkWorkspaceFocus(t, u, tcell.KeyTab, tcell.ModNone, u.table)
		if u.editorFullscreen || u.catalogOpen != catalogOpen {
			t.Fatal("showing Results did not restore the split and catalog state")
		}
	}
}

func TestLeaderNavigationAndRemovedKeys(t *testing.T) {
	u, _ := modeTestUI(t)
	u.leaderMenu()
	root := u.leaderPanel
	capture := root.GetInputCapture()
	capture(tcell.NewEventKey(tcell.KeyRune, 'f', 0))
	if !strings.Contains(root.GetTitle(), "f Files") {
		t.Fatal(root.GetTitle())
	}
	before := slices.Clone(root.hints)
	capture(tcell.NewEventKey(tcell.KeyRune, 'z', 0))
	if !slices.Equal(root.hints, before) {
		t.Fatal("invalid key changed menu")
	}
	capture(tcell.NewEventKey(tcell.KeyBackspace2, 0, 0))
	if root.GetTitle() != " Space " {
		t.Fatal("missing root")
	}
	for _, key := range []tcell.Key{tcell.KeyF11, tcell.KeyCtrlP} {
		u.cfg.Keys = map[string]string{"help": tcell.KeyNames[key]}
		u.key(tcell.NewEventKey(key, 0, 0))
		if u.leaderPanel != root {
			t.Fatalf("removed key %v changed dialog", key)
		}
	}
	capture(tcell.NewEventKey(tcell.KeyEscape, 0, 0))
	if u.leaderPanel != nil {
		t.Fatal("Escape did not dismiss")
	}
	t.Run("editor menu still ignores shifted keys outside Results", func(t *testing.T) {
		u := runningNeovimUI(t)
		u.app.QueueUpdateDraw(func() {
			dispatchModified(u, tcell.KeyRune, ' ', 0)
			root := u.leaderPanel
			if root == nil {
				t.Error("Space did not open the editor menu")
				return
			}
			before := slices.Clone(root.hints)
			dispatchModified(u, tcell.KeyRune, 'Y', tcell.ModShift)
			if u.leaderPanel != root || !slices.Equal(root.hints, before) || u.dialogContent != nil {
				t.Error("Shift+Y changed the editor root menu")
			}
		})
	})
}
