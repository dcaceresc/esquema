package ui

import (
	"strings"
	"testing"

	"github.com/dcaceresc/esquema/internal/db"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestCatalogFooterShowsDatabaseButtonOnlyWhenConnected(t *testing.T) {
	u, screen := modeTestUI(t)
	u.cfg.Language = "es"
	footerText := func() string {
		u.app.ForceDraw()
		return strings.Split(screenText(screen), "\n")[34]
	}
	if line := footerText(); strings.Contains(line, "F3") || !strings.Contains(line, "F2 Conexiones") || !strings.Contains(line, "F4 Catálogo") {
		t.Fatalf("disconnected footer = %q", line)
	}
	sendWorkspaceKey(u, tcell.KeyF3, 0, tcell.ModNone)
	if u.dialogContent != nil {
		t.Fatal("F3 opened a picker without a connection")
	}

	u.active().Session = &db.Session{}
	u.filterObjects()
	if line := footerText(); !strings.Contains(line, "F3 Base de datos") {
		t.Fatalf("connected footer = %q", line)
	}
	footer := u.layout.GetItem(3).(*tview.Flex)
	catalog := footer.GetItem(3).(*footerShortcut)
	x, y, _, _ := catalog.GetRect()
	mouse := tcell.NewEventMouse(x+1, y, tcell.Button1, 0)
	for _, action := range []tview.MouseAction{tview.MouseLeftDown, tview.MouseLeftClick} {
		u.pages.MouseHandler()(action, mouse, func(p tview.Primitive) { u.app.SetFocus(p) })
	}
	if !u.catalogOpen || !u.objects.HasFocus() || u.dialogContent != nil {
		t.Fatal("clicking F4 did not focus the Catalog")
	}
	if detail := u.objectDetail.GetText(true); detail != "Sin objetos" {
		t.Errorf("empty catalog detail = %q", detail)
	}
}

func TestConnectionPickerFooterOnlyShowsHelp(t *testing.T) {
	u, screen := modeTestUI(t)
	u.cfg.Language = "es"
	u.active().Session = &db.Session{}
	footerText := func() string {
		u.app.ForceDraw()
		return strings.Split(screenText(screen), "\n")[34]
	}

	sendWorkspaceKey(u, tcell.KeyF2, 0, tcell.ModNone)
	line := footerText()
	help, version, found := strings.Cut(line, "v"+Version)
	if !found || strings.TrimSpace(help) != "F1 Ayuda" || strings.TrimSpace(version) != "" {
		t.Fatalf("connection picker footer = %q", line)
	}

	sendWorkspaceKey(u, tcell.KeyEscape, 0, tcell.ModNone)
	if line := footerText(); !strings.Contains(line, "F4 Catálogo") || !strings.Contains(line, "F5 Ejecutar") {
		t.Fatalf("workspace footer after closing picker = %q", line)
	}
}

func TestDatabasePickerFooterHidesDatabaseAndRun(t *testing.T) {
	u, screen := modeTestUI(t)
	u.cfg.Language = "es"
	u.active().Session = &db.Session{}
	u.databaseSelector(u.active(), []string{"dev12"})
	u.app.ForceDraw()
	line := strings.Split(screenText(screen), "\n")[34]
	if strings.Contains(line, "F3") || strings.Contains(line, "F5") ||
		!strings.Contains(line, "F1 Ayuda") || !strings.Contains(line, "F2 Conexiones") || !strings.Contains(line, "F4 Catálogo") {
		t.Fatalf("database picker footer = %q", line)
	}
	for _, r := range "/12" {
		sendWorkspaceKey(u, tcell.KeyRune, r, tcell.ModNone)
	}
	if search, ok := u.app.GetFocus().(*selectorSearch); !ok || search.GetText() != "12" {
		t.Fatal("database search did not receive the digits")
	}
	sendWorkspaceKey(u, tcell.KeyEscape, 0, tcell.ModNone)
	sendWorkspaceKey(u, tcell.KeyEscape, 0, tcell.ModNone)
	if line := strings.Split(screenText(screen), "\n")[34]; !strings.Contains(line, "F3 Base de datos") || !strings.Contains(line, "F5 Ejecutar") {
		t.Fatalf("workspace footer after closing picker = %q", line)
	}
}

func TestWorkspacePaneTitlesWithoutNumbers(t *testing.T) {
	u, screen := modeTestUI(t)
	u.cfg.Language = "es"
	u.active().Session = &db.Session{}
	u.app.ForceDraw()
	lines := strings.Split(screenText(screen), "\n")
	_, editorRow, _, _ := u.active().Editor.Area.GetRect()
	_, resultsRow, _, _ := u.table.GetRect()
	if !strings.Contains(lines[editorRow], "Editor · NORMAL") || strings.Contains(lines[editorRow], "[1]") {
		t.Fatalf("editor title row = %q", lines[editorRow])
	}
	if !strings.Contains(lines[resultsRow], "Resultados") || strings.Contains(lines[resultsRow], "[2]") {
		t.Fatalf("results title row = %q", lines[resultsRow])
	}
	if line := lines[34]; strings.Contains(line, "[1]") || strings.Contains(line, "[2]") || !strings.Contains(line, "F1 Ayuda") {
		t.Fatalf("workspace footer = %q", line)
	}
}

func TestWorkspaceFooterShortcutsShareStyleAndFollowKeyOrder(t *testing.T) {
	u, screen := modeTestUI(t)
	u.cfg.Language = "es"
	u.active().Session = &db.Session{}
	screen.SetSize(80, 35)
	for _, theme := range []string{"nord", "dracula"} {
		u.applyTheme(theme)
		u.app.ForceDraw()
		line := []rune(strings.Split(screenText(screen), "\n")[34])
		next := 0
		for _, label := range []string{"F1 Ayuda", "F2 Conexiones", "F3 Base de datos", "F4 Catálogo", "F5 Ejecutar"} {
			index := strings.Index(string(line[next:]), label)
			if index < 0 {
				t.Fatalf("%s: missing or out-of-order %q in %q", theme, label, string(line))
			}
			column := next + len([]rune(string(line[next:])[:index]))
			_, _, style, _ := screen.GetContent(column, 34)
			foreground, background, _ := style.Decompose()
			if foreground != u.palette.Foreground || background != u.palette.Background {
				t.Errorf("%s: unexpected style for %q: %v", theme, label, style)
			}
			next = column + len([]rune(label))
		}
	}
}

func TestCatalogDistinguishesEmptyDatabaseFromFilteredObjects(t *testing.T) {
	u, _ := modeTestUI(t)
	sendWorkspaceKey(u, tcell.KeyF4, 0, 0)
	if detail := u.objectDetail.GetText(true); detail != "Connect first" {
		t.Fatalf("disconnected catalog detail = %q", detail)
	}
	tab := u.active()
	tab.Session = &db.Session{}
	tab.Catalog = []db.Object{{Kind: "table", Name: "customers", Schema: "public"}}
	u.search.SetText("orders")
	if detail := u.objectDetail.GetText(true); detail != "No matching objects" {
		t.Fatalf("filtered catalog detail = %q", detail)
	}
	tab.CatalogStatus = "Could not load catalog · Space s r Refresh catalog"
	u.filterObjects()
	if detail := u.objectDetail.GetText(true); detail != tab.CatalogStatus {
		t.Fatalf("catalog did not present the load error: %q", detail)
	}
}
