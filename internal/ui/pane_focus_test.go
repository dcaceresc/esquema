package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/dcaceresc/esquema/internal/db"
)

func sendWorkspaceKey(u *UI, key tcell.Key, r rune, mods tcell.ModMask) {
	if event := u.app.GetInputCapture()(tcell.NewEventKey(key, r, mods)); event != nil {
		u.pages.InputHandler()(event, func(p tview.Primitive) { u.app.SetFocus(p) })
	}
	u.app.ForceDraw()
}

func checkWorkspaceFocus(t *testing.T, u *UI, key tcell.Key, mods tcell.ModMask, want tview.Primitive) {
	t.Helper()
	sendWorkspaceKey(u, key, 0, mods)
	if got := u.app.GetFocus(); got != want {
		t.Fatalf("%s: focus = %T (%p), want %T (%p)", tcell.NewEventKey(key, 0, mods).Name(), got, got, want, want)
	}
}

func TestControlTabNavigationAcrossWorkspacePanes(t *testing.T) {
	u, _ := modeTestUI(t)
	first := u.active()
	u.newTab(nil)
	second := u.active()
	results := &Tab{resultView: &resultView{}}
	u.tabs = append(u.tabs, results)

	u.openCatalog(u.objects)
	sendWorkspaceKey(u, tcell.KeyCtrlJ, 0, tcell.ModNone)
	if u.active() != first || !first.Editor.Area.HasFocus() {
		t.Fatal("Ctrl+J did not move left from the Catalog")
	}
	u.focusResults()
	sendWorkspaceKey(u, tcell.KeyCtrlJ, 0, tcell.ModCtrl)
	if u.active() != results || !u.table.HasFocus() {
		t.Fatal("Ctrl+J did not wrap to the dedicated results tab")
	}
	sendWorkspaceKey(u, tcell.KeyCtrlK, 0, tcell.ModNone)
	u.leaderMenu()
	for _, r := range "bk" {
		sendWorkspaceKey(u, tcell.KeyRune, r, tcell.ModNone)
	}
	if u.active() != second || !second.Editor.Area.HasFocus() {
		t.Fatal("Ctrl+K did not wrap or Space b k did not move to the next tab")
	}
}

func TestWorkspaceTabCyclesOpenPanels(t *testing.T) {
	for _, size := range []struct {
		name          string
		width, height int
	}{{"wide", 120, 35}, {"narrow", 80, 35}, {"short", 120, 24}} {
		t.Run(size.name, func(t *testing.T) {
			u, screen := modeTestUI(t)
			screen.SetSize(size.width, size.height)
			e := u.active().Editor
			e.SetText("SELECT 1;")
			u.app.ForceDraw()
			for _, key := range []tcell.Key{tcell.KeyTab, tcell.KeyBacktab} {
				checkWorkspaceFocus(t, u, key, tcell.ModNone, u.table)
				checkWorkspaceFocus(t, u, key, tcell.ModNone, e.Area)
				if u.catalogOpen || strings.Contains(screenText(screen), "Objects · Enter definition") {
					t.Fatal("panel navigation opened the catalog")
				}
			}

			checkWorkspaceFocus(t, u, tcell.KeyF4, tcell.ModNone, u.objects)
			for _, next := range []tview.Primitive{e.Area, u.table, u.objects} {
				checkWorkspaceFocus(t, u, tcell.KeyTab, tcell.ModNone, next)
			}
			for _, next := range []tview.Primitive{u.table, e.Area, u.objects} {
				checkWorkspaceFocus(t, u, tcell.KeyBacktab, tcell.ModShift, next)
			}
			checkWorkspaceFocus(t, u, tcell.KeyEscape, tcell.ModNone, e.Area)
			checkWorkspaceFocus(t, u, tcell.KeyBacktab, tcell.ModNone, u.table)
			if u.catalogOpen || e.Area.GetText() != "SELECT 1;" || e.Mode != "NORMAL" || len(u.tabs) != 1 {
				t.Fatal("panel navigation changed the catalog, SQL, mode, or session tabs")
			}
		})
	}
}

func TestCatalogKeyboardControlsPreserveSelection(t *testing.T) {
	u, _ := modeTestUI(t)
	u.active().Catalog = []db.Object{
		{Schema: "dbo", Name: "customers", Kind: "table"},
		{Schema: "dbo", Name: "customer_view", Kind: "view"},
	}
	u.filterObjects()
	checkWorkspaceFocus(t, u, tcell.KeyF4, tcell.ModNone, u.objects)
	sendWorkspaceKey(u, tcell.KeyRune, '/', 0)
	if !u.search.HasFocus() {
		t.Fatal("slash did not focus catalog search")
	}
	for _, r := range "view" {
		sendWorkspaceKey(u, tcell.KeyRune, r, 0)
	}
	checkWorkspaceFocus(t, u, tcell.KeyEnter, tcell.ModNone, u.objects)
	for index := range u.catalogRows {
		u.objects.SetCurrentItem(index)
	}
	checkWorkspaceFocus(t, u, tcell.KeyTab, tcell.ModNone, u.active().Editor.Area)
	checkWorkspaceFocus(t, u, tcell.KeyBacktab, tcell.ModNone, u.objects)
	if object, ok := u.selectedObject(); !ok || object.Name != "customer_view" {
		t.Fatal("returning to the catalog lost the selected object")
	}

	sendWorkspaceKey(u, tcell.KeyRune, 't', 0)
	if !u.kind.IsOpen() {
		t.Fatal("t did not open the type filter")
	}
	sendWorkspaceKey(u, tcell.KeyDown, 0, 0)
	checkWorkspaceFocus(t, u, tcell.KeyEnter, tcell.ModNone, u.objects)
	if index, _ := u.kind.GetCurrentOption(); index != 1 || u.kind.IsOpen() {
		t.Fatal("type filter did not commit the selected option")
	}
	checkWorkspaceFocus(t, u, tcell.KeyEscape, tcell.ModNone, u.active().Editor.Area)
	checkWorkspaceFocus(t, u, tcell.KeyF4, tcell.ModNone, u.objects)
	if u.search.GetText() != "view" || u.active().CatalogKind != 1 {
		t.Fatal("reopening the catalog lost its filters")
	}
}

func TestWorkspaceTabPreservesEditorAndModifiedKeys(t *testing.T) {
	u, _ := modeTestUI(t)
	e := u.active().Editor
	u.app.ForceDraw()
	capture := u.app.GetInputCapture()
	for _, key := range []tcell.Key{tcell.KeyTab, tcell.KeyBacktab} {
		for _, mods := range []tcell.ModMask{tcell.ModCtrl, tcell.ModAlt, tcell.ModMeta, tcell.ModShift | tcell.ModCtrl} {
			event := tcell.NewEventKey(key, 0, mods)
			if capture(event) != event || u.app.GetFocus() != e.Area {
				t.Errorf("pane navigation intercepted %s", event.Name())
				u.app.SetFocus(e.Area)
			}
		}
	}
	e.Mode = "INSERT"
	checkWorkspaceFocus(t, u, tcell.KeyTab, tcell.ModNone, e.Area)
	if e.Area.GetText() != "\t" || e.Mode != "INSERT" {
		t.Fatalf("INSERT Tab: text = %q, mode = %s", e.Area.GetText(), e.Mode)
	}
	event := tcell.NewEventKey(tcell.KeyBacktab, 0, tcell.ModNone)
	if capture(event) != event || u.app.GetFocus() != e.Area {
		t.Fatal("pane navigation intercepted INSERT Shift+Tab")
	}
}

func TestWorkspaceTabPreservesPopups(t *testing.T) {
	t.Run("explicit completion", func(t *testing.T) {
		u, _ := modeTestUI(t)
		e := u.active().Editor
		e.SetText("SE")
		e.Area.Select(2, 2)
		u.app.ForceDraw()
		for _, key := range []tcell.Key{tcell.KeyBacktab, tcell.KeyTab} {
			checkWorkspaceFocus(t, u, tcell.KeyCtrlSpace, tcell.ModNone, e.Area)
			if u.suggestions == nil {
				t.Fatal("Ctrl+Space did not open completion")
			}
			checkWorkspaceFocus(t, u, key, tcell.ModNone, e.Area)
			want := "SE"
			if key == tcell.KeyTab {
				want = "SELECT"
			}
			if e.Area.GetText() != want || e.Mode != "NORMAL" || u.suggestions != nil {
				t.Fatalf("completion: text = %q, mode = %s, open = %t", e.Area.GetText(), e.Mode, u.suggestions != nil)
			}
		}
	})
	t.Run("catalog type menu", func(t *testing.T) {
		u, _ := modeTestUI(t)
		checkWorkspaceFocus(t, u, tcell.KeyF4, tcell.ModNone, u.objects)
		for _, key := range []tcell.Key{tcell.KeyTab, tcell.KeyBacktab, tcell.KeyEscape, tcell.KeyF4} {
			sendWorkspaceKey(u, tcell.KeyRune, 't', 0)
			if !u.kind.IsOpen() || !u.kind.HasFocus() {
				t.Fatal("type menu did not open")
			}
			checkWorkspaceFocus(t, u, key, tcell.ModNone, u.objects)
			if u.kind.IsOpen() || !u.catalogOpen {
				t.Fatal("type menu did not close in the catalog")
			}
		}
	})
	t.Run("help dialog", func(t *testing.T) {
		u, _ := modeTestUI(t)
		u.app.ForceDraw()
		sendWorkspaceKey(u, tcell.KeyF1, 0, tcell.ModNone)
		sendWorkspaceKey(u, tcell.KeyTab, 0, tcell.ModNone)
		filter, ok := u.app.GetFocus().(*tview.InputField)
		if !ok || filter == u.search || filter.GetLabel() != "Search help: " {
			t.Fatalf("Tab did not reach the help filter: %T", u.app.GetFocus())
		}
		checkWorkspaceFocus(t, u, tcell.KeyEscape, tcell.ModNone, u.active().Editor.Area)
	})
}
