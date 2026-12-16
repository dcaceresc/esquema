package ui

import (
	"context"
	"errors"
	"fmt"
	"github.com/atotto/clipboard"
	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/credentials"
	"github.com/dcaceresc/esquema/internal/db"
	"github.com/dcaceresc/esquema/internal/diagnostic"
	"github.com/dcaceresc/esquema/internal/editor"
	"github.com/dcaceresc/esquema/internal/result"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"path/filepath"
	"sync"
	"time"
)

type Tab struct {
	Editor              *editor.Editor
	resultView          *resultView
	Session             *db.Session
	SessionLost         bool
	SessionContext      db.SessionContext
	definitionMoved     bool
	Profile             config.Profile
	Password            string
	Path, Saved, Status string
	fileCRLF            bool
	documentRevision    uint64
	documentGeneration  uint64
	savingSQL           bool
	editorGeneration    uint64
	editorStarting      bool
	editorInputBusy     bool
	editorInputQueue    []func()
	Original            string
	Object              *db.Object
	Catalog             []db.Object
	Columns             map[db.Object][]string
	catalogGeneration   uint64
	Databases           []string
	SelectingDatabase   bool
	Results             []*result.Store
	Messages            []string
	SelectedSet         int
	Order               []int
	Busy                bool
	Cancel              context.CancelFunc
	Execution           *execution
	SortDescription     string
	CatalogStatus       string
	CatalogSelection    string
	CatalogFilter       string
	CatalogKind         int
	Collapsed           map[string]bool
	ColumnWidths        map[int]int
	CopyAnchor          int
	gridSelection       gridSelection
}
type UI struct {
	app                                *tview.Application
	pages                              *tview.Pages
	layout                             *tview.Flex
	editorHost                         *tview.Flex
	body, center, sidebar, resultsHost *tview.Flex
	tabsHeader, objectDetail           *tview.TextView
	headerHits                         []tabHeaderHit
	headerPress                        tabHeaderHit
	catalogRows                        map[int]db.Object
	dialogReturn                       tview.Primitive
	lastWidth, lastHeight              int
	lastLayout                         string
	catalogOpen, editorFullscreen      bool
	nextExecution                      int
	restoringCatalog                   bool
	status, footerHint                 *tview.TextView
	objects                            *tview.List
	search                             *tview.InputField
	kind                               *tview.DropDown
	table                              *tview.Table
	gridTab                            *Tab
	cfg                                config.Config
	vault                              credentials.Store
	openSession                        func(context.Context, config.Profile, string) (*db.Session, error)
	writeClipboard                     func(string) error
	readClipboard                      func() (string, error)
	copyingSQL                         bool
	palette                            Palette
	dialogCancel                       func()
	leaderPanel                        *leaderOverlay
	dialogContent                      tview.Primitive
	picker                             pickerKind
	dialogRevision                     uint64
	connectionFolder                   string
	lastExportDir                      string
	lastSavedSQLDir                    string
	configPath                         string
	tabs                               []*Tab
	current                            int
	viewRevision                       uint64
	closing                            bool
	running                            bool
	workspaceSaving                    bool
	workspaceCheckpoint                workspaceCheckpoint
	sqlSaves                           int
	sqlSaveTail                        <-chan struct{}
	quitAfterSQLSaves                  bool
	quitAfterEditorInput               bool
	historyDone                        <-chan struct{}
	nativeEditors                      bool
	editorCredentialEnv                []string
	nativeWG                           sync.WaitGroup
	updates                            uiUpdates
	suggestions                        *suggestionState
	suppressSuggestions                bool
	skipSuggestionMove                 bool
	suggestionRequest                  *suggestionRequest
	suggestionTimer                    *time.Timer
	suggestionAnalysisBusy             bool
	wg                                 sync.WaitGroup
	ctx                                context.Context
	cancel                             context.CancelFunc
}

func New(path string, cfg config.Config) *UI {
	ctx, cancel := context.WithCancel(context.Background())
	u := &UI{app: tview.NewApplication(), cfg: cfg, configPath: path, ctx: ctx, cancel: cancel, vault: credentials.System{}}
	u.updates.wake = tcell.NewEventKey(tcell.KeyNUL, 0, tcell.ModNone)
	u.openSession = func(ctx context.Context, profile config.Profile, password string) (*db.Session, error) {
		session, err := db.Connect(ctx, profile, password)
		return session, diagnostic.Redact(err, password)
	}
	u.writeClipboard = clipboard.WriteAll
	u.readClipboard = clipboard.ReadAll
	if u.cfg.Folders == nil {
		u.cfg.Folders = []string{"DEV", "QA", "PROD"}
	}
	u.palette = resolveTheme(cfg.Theme)
	u.tabsHeader = tview.NewTextView().SetDynamicColors(true).SetWrap(false).SetScrollable(false)
	u.tabsHeader.SetMouseCapture(func(action tview.MouseAction, event *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		if x, y := event.Position(); u.tabsHeader.InRect(x, y) {
			return tview.MouseConsumed, nil
		}
		return action, event
	})
	u.objectDetail = tview.NewTextView()
	u.status = tview.NewTextView().SetDynamicColors(true)
	u.footerHint = tview.NewTextView().SetWrap(false)
	const versionText = " v" + Version
	version := tview.NewTextView().SetWrap(false).SetTextAlign(tview.AlignRight).SetText(versionText)
	help := u.footerButton(tcell.KeyF1)
	connections := u.footerButton(tcell.KeyF2)
	databases := u.footerButton(tcell.KeyF3)
	catalog := u.footerButton(tcell.KeyF4)
	run := u.footerButton(tcell.KeyF5)
	footer := tview.NewFlex().AddItem(help, 0, 0, false).AddItem(connections, 0, 0, false).
		AddItem(databases, 0, 0, false).AddItem(catalog, 0, 0, false).AddItem(run, 0, 0, false).
		AddItem(u.footerHint, 0, 1, false).AddItem(version, len(versionText), 0, false)
	u.search = tview.NewInputField().SetLabel(u.tr("Find: ")).SetChangedFunc(func(string) { u.filterObjects() })
	u.kind = tview.NewDropDown().SetLabel(u.tr("Type: ")).SetOptions(u.kindOptions(), func(string, int) { u.filterObjects() }).SetCurrentOption(0)
	u.objects = tview.NewList().ShowSecondaryText(false)
	u.objects.SetChangedFunc(func(i int, _, _ string, _ rune) {
		if o, ok := u.catalogRows[i]; ok && len(u.tabs) > 0 {
			u.active().CatalogSelection = o.Kind + " " + o.Label()
			u.objectDetail.SetText(o.Label())
		}
	})
	u.objects.SetBorder(true).SetTitle(u.tr(" Objects · Enter definition "))
	left := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(u.search, 1, 0, false).AddItem(u.kind, 1, 0, false).AddItem(u.objects, 0, 1, false)
	left.AddItem(u.objectDetail, 1, 0, false)
	u.sidebar = left
	u.editorHost = tview.NewFlex()
	u.table = tview.NewTable().SetFixed(1, 1).SetSelectable(true, true)
	u.table.SetBorder(true).SetTitle(u.tr(" Results "))
	u.table.SetInputCapture(u.gridKey)
	u.table.SetSelectionChangedFunc(u.gridFocusChanged)
	u.table.SetSeparator('│')
	u.resultsHost = tview.NewFlex().SetDirection(tview.FlexRow).AddItem(u.table, 0, 1, true)
	center := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(u.editorHost, 0, 2, true).AddItem(u.resultsHost, 0, 1, false)
	u.center = center
	body := tview.NewFlex().AddItem(center, 0, 1, true)
	u.body = body
	u.layout = tview.NewFlex().SetDirection(tview.FlexRow).AddItem(u.tabsHeader, 1, 0, false).AddItem(body, 0, 1, true).AddItem(u.status, 1, 0, false).AddItem(footer, 1, 0, false)
	u.pages = tview.NewPages().AddPage("main", u.layout, true, true)
	u.app.SetRoot(u.pages, true).EnableMouse(true).EnablePaste(true).SetInputCapture(u.key)
	gridMouse := u.gridMouseCapture()
	u.app.SetMouseCapture(func(event *tcell.EventMouse, action tview.MouseAction) (*tcell.EventMouse, tview.MouseAction) {
		if u.workspaceSaving || u.closing {
			return nil, action
		}
		if _, ok := u.dialogContent.(*settingsPanel); ok {
			return event, action
		}
		if u.tabHeaderMouse(event, action) {
			return nil, action
		}
		if u.dialogContent != nil && (action == tview.MouseLeftDown || action == tview.MouseMiddleDown || action == tview.MouseRightDown) {
			if x, y := event.Position(); !u.dialogContains(x, y) {
				u.dismiss()
			}
		}
		if state := u.suggestions; state != nil {
			if x, y := event.Position(); state.List.InRect(x, y) {
				consumed, _ := state.List.MouseHandler()(action, event, func(tview.Primitive) {})
				if consumed {
					return nil, action
				}
			}
		}
		if u.resultPreviewLocked() && (action == tview.MouseScrollDown || action == tview.MouseScrollUp || action == tview.MouseScrollLeft || action == tview.MouseScrollRight) && u.table.InRect(event.Position()) {
			return nil, action
		}
		return gridMouse(event, action)
	})
	// tview holds its application lock while drawing. These hooks use widget
	// focus flags, never Application.GetFocus/SetFocus.
	u.app.SetBeforeDrawFunc(func(screen tcell.Screen) bool {
		width, height := screen.Size()
		footer.ResizeItem(version, min(width, len(versionText)), 0)
		sqlTab := len(u.tabs) != 0 && u.active().Editor != nil
		remaining := max(0, width-len(versionText))
		for _, item := range []struct {
			button  *footerShortcut
			label   string
			visible bool
		}{
			{help, "F1 Help", len(u.tabs) != 0},
			{connections, "F2 Connections", sqlTab && u.picker != pickerConnections},
			{databases, "F3 Database", sqlTab && u.picker == pickerNone && u.active().Session != nil},
			{catalog, "F4 Catalog", sqlTab && u.picker != pickerConnections},
			{run, "F5 Run", sqlTab && u.picker == pickerNone && u.active().Cancel == nil && !u.table.HasFocus() && !u.catalogHasFocus()},
		} {
			label := u.tr(item.label)
			size := tview.TaggedStringWidth(label) + 2
			if !item.visible || size > remaining {
				size = 0
			}
			item.button.SetLabel(label).SetDisabled(size == 0)
			footer.ResizeItem(item.button, size, 0)
			remaining -= size
		}
		u.updates.attach(screen)
		u.adaptLayout(width, height)
		if u.resultPreviewLocked() {
			// tview activa el seguimiento del final al dibujar una tabla corta.
			// Restablecer el desplazamiento evita que salte al crecer el resultado.
			u.table.SetOffset(0, 0)
		}
		u.status.SetRect(0, max(0, height-2), width, 1)
		u.refreshBars()
		u.drawTabHeader(width)
		return false
	}).SetAfterDrawFunc(func(screen tcell.Screen) {
		u.updateCursor(screen)
		u.drawLeader(screen)
	})
	_ = readCache(u.configPath+".export-dir.json", &u.lastExportDir)
	u.restoreWorkspace()
	u.applyTheme(cfg.Theme)
	return u
}
func (u *UI) Run() error {
	u.running = true
	for _, t := range u.tabs {
		u.bindEditorInput(t)
	}
	u.chooseConnection()
	err := u.app.Run()
	u.stopWorkspaceCheckpoint()
	u.hideSuggestions()
	u.updates.stop()
	u.cancel()
	u.wg.Wait()
	for _, t := range u.tabs {
		u.dispose(t)
	}
	u.nativeWG.Wait()
	return err
}
func (u *UI) active() *Tab { return u.tabs[u.current] }
func (u *UI) newTab(from *Tab) {
	t := &Tab{Editor: editor.New(), Columns: map[db.Object][]string{}, Status: "Disconnected"}
	if len(u.tabs) == 0 {
		t.Status = "Welcome to Esquema"
	}
	u.configureEditor(t)
	t.Editor.Area.SetBorder(true)
	u.style(t.Editor.Area)
	t.Editor.Area.SetChangedFunc(func() {
		t.documentRevision++
		u.scheduleWorkspaceCheckpoint()
		u.refreshBars()
	})
	t.Editor.Area.SetMovedFunc(func() {
		u.refreshBars()
		if u.active() == t {
			u.updateSuggestions(false)
		}
	})
	t.Editor.OnMode = func(mode string) {
		u.refreshBars()
		if u.active() == t && mode != "INSERT" {
			u.hideSuggestions()
		}
	}
	if from != nil {
		t.Profile = from.Profile
		t.Password = from.Password
	}
	u.tabs = append(u.tabs, t)
	u.current = len(u.tabs) - 1
	if u.nativeEditors {
		if u.running {
			u.startEditor(t)
		} else if err := u.activateNeovim(t); err != nil {
			t.Status = fmt.Sprintf("Neovim: %v", err)
		}
	}
	u.showTab()
	if from != nil && !from.SessionLost && t.Profile.Name != "" {
		p := t.Profile
		if from.SelectingDatabase {
			p.Database = ""
		} else if from.SessionContext.Known {
			p.Database = from.SessionContext.Database
		}
		u.connect(t, p, t.Password)
	}
}
func (u *UI) showTab() {
	u.rememberResultView()
	u.viewRevision++
	u.scheduleWorkspaceCheckpoint()
	u.hideSuggestions()
	t := u.active()
	u.gridTab = t
	if view := t.resultView; view != nil {
		u.editorHost.Clear()
		u.setGridContent(t, t.selectedStore())
		u.table.Select(view.cursor.row, view.cursor.col).SetOffset(view.scrollOffset.row, view.scrollOffset.col)
		u.app.SetFocus(u.table)
		u.refreshBars()
		return
	}
	u.editorHost.Clear().AddItem(t.Editor.View, 0, 1, true)
	u.restoringCatalog = true
	u.search.SetText(t.CatalogFilter)
	u.kind.SetCurrentOption(t.CatalogKind)
	u.restoringCatalog = false
	u.filterObjects()
	u.showResults()
	u.refreshBars()
	u.app.SetFocus(t.Editor.Area)
}
func (u *UI) refreshBars() {
	if len(u.tabs) == 0 {
		return
	}
	t := u.active()
	_, _, width, _ := u.status.GetInnerRect()
	if width == 0 {
		width = 80
	}
	message := u.tr(t.Status)
	if t.Status == "Connected" || t.Status == "Disconnected" {
		message = ""
	}
	if t.editorStarting {
		message = u.tr("Starting Neovim…")
	}
	if t.savingSQL {
		message = u.tr("Saving SQL file…")
	}
	if u.workspaceSaving {
		message = u.tr("Saving SQL tabs…")
	}
	if u.workspaceCheckpoint.failed && !u.workspaceSaving && !u.closing {
		if message != "" {
			message += " · "
		}
		message += u.tr("Could not save recovery draft")
	}
	mode := u.tr("Results")
	if t.Editor != nil {
		mode = t.Editor.Mode
	}
	u.status.SetText(modeStatus(u.palette, mode, message, t.Execution.elapsedText(), width))
	u.refreshWorkspace()
	u.refreshModeBorders()
}
func (u *UI) message(s string) { u.active().Status = s; u.refreshBars() }
func (u *UI) post(f func()) bool {
	done := make(chan bool, 1)
	u.updates.enqueue(uiUpdate{apply: f, done: done})
	return <-done
}

// Each tab permits one connection operation. Other tabs can work independently.
func (u *UI) task(t *Tab, label string, work func(context.Context) (func(), error)) {
	u.taskWithDiscard(t, label, func(ctx context.Context) (func() bool, func(), error) {
		apply, err := work(ctx)
		return func() bool {
			if apply != nil {
				apply()
			}
			return true
		}, nil, err
	})
}

// La tarea conserva la propiedad de sus recursos hasta que la UI acepta el resultado.
func (u *UI) taskWithDiscard(t *Tab, label string, work func(context.Context) (apply func() bool, discard func(), err error)) {
	if t.Busy || u.closing {
		u.message(u.tr("Session busy; cancel or wait"))
		return
	}
	t.Busy = true
	t.Status = u.tr(label)
	ctx, cancel := context.WithCancel(u.ctx)
	t.Cancel = cancel
	u.refreshBars()
	password, session, logMode := t.Password, t.Session, u.cfg.DiagnosticLog
	u.wg.Add(1)
	go func() {
		defer u.wg.Done()
		defer cancel()
		apply, discard, err := work(ctx)
		var failure *db.ExecutionError
		lost := err != nil && session != nil && !errors.As(err, &failure) && session.Lost()
		if lost {
			session.Close()
		}
		if err != nil {
			_ = diagnostic.LogError(u.configPath, label, logMode, err, password)
		}
		accepted := false
		u.post(func() {
			t.Busy = false
			t.Cancel = nil
			if u.closing {
				return
			}
			if lost && t.Session == session {
				u.detachLostSession(t)
				u.refreshBars()
				return
			}
			if err != nil {
				t.Status = err.Error()
			} else {
				t.Status = u.tr("Completed") + ": " + u.tr(label)
			}
			accepted = apply == nil || apply()
			u.refreshBars()
		})
		if !accepted && discard != nil {
			discard()
		}
	}()
}
func (u *UI) closeEditor(t *Tab) {
	if close := t.Editor.NeovimCloser(); close != nil {
		u.nativeWG.Add(1)
		go func() { defer u.nativeWG.Done(); _ = close() }()
	}
}
func (u *UI) dispose(t *Tab) {
	if t.Editor != nil {
		u.closeEditor(t)
	}
	u.releaseResults(t)
	if t.Session != nil {
		t.Session.Close()
	}
	t.Password = ""
}
func (u *UI) quit() {
	if u.closing || u.workspaceSaving {
		return
	}
	if u.hasPendingEditorInput() {
		u.quitAfterEditorInput = true
		u.message(u.tr("Waiting for Neovim input…"))
		return
	}
	if u.sqlSaves != 0 {
		u.quitAfterSQLSaves = true
		u.message(u.tr("Waiting for SQL saves before quitting…"))
		return
	}
	finish := func() {
		u.closing = true
		u.cancel()
		u.message(u.tr("Closing sessions…"))
		go func() { u.wg.Wait(); u.post(func() { u.app.Stop() }) }()
	}
	if !u.cfg.WorkspaceEnabled() {
		for _, tab := range u.tabs {
			if tab.Editor != nil && tab.Editor.Area.GetText() != tab.Saved {
				u.confirm(u.tr("Workspace saving is disabled. Quit and discard unsaved SQL?"), finish)
				return
			}
		}
		finish()
		return
	}
	workspace, path := u.workspaceSnapshot(), u.configPath+".workspace.json"
	u.stopWorkspaceCheckpoint()
	pending := u.workspaceCheckpoint.done
	focus := u.app.GetFocus()
	u.workspaceSaving = true
	// Suspende la edición hasta que termine el guardado de la copia.
	u.app.SetFocus(nil)
	u.refreshBars()
	u.wg.Add(1)
	go func() {
		defer u.wg.Done()
		if pending != nil {
			<-pending
		}
		err := writeCache(path, workspace)
		u.post(func() {
			u.workspaceSaving = false
			if err != nil {
				u.app.SetFocus(focus)
				u.confirm(u.tr("Could not cache SQL tabs")+": "+tview.Escape(err.Error())+"\n"+u.tr("Quit without updating the SQL cache?"), finish)
				return
			}
			finish()
		})
	}()
}
func (u *UI) closeTab() { u.closeTabTarget(u.active()) }

func (u *UI) closeTabTarget(t *Tab) {
	if t.editorInputBusy {
		t.editorInputQueue = append(t.editorInputQueue, func() { u.closeTabTarget(t) })
		return
	}
	// A tab with a running (non-paused) statement is refused before any unsaved
	// SQL prompt, as before. A paused read is released first and closed after.
	if t.Busy {
		u.message(u.tr("Cancel execution before closing this tab"))
		return
	}
	var closeIt func()
	closeIt = func() {
		if t.Busy {

			u.message(u.tr("Cancel execution before closing this tab"))
			return
		}
		// The release defers this removal past further input, so the tab is
		// located by identity instead of the index that is active now.
		index := -1
		for i, tab := range u.tabs {
			if tab == t {
				index = i
				break
			}
		}
		if index < 0 {
			return
		}
		u.dispose(t)
		u.tabs = append(u.tabs[:index], u.tabs[index+1:]...)
		if len(u.tabs) == 0 {
			u.newTab(nil)
			return
		}
		if index < u.current {
			u.current--
		}
		u.current = min(u.current, len(u.tabs)-1)
		u.showTab()
	}
	if t.Editor != nil && t.Editor.Area.GetText() != t.Saved {
		u.confirm(u.tr("Discard unsaved SQL in this tab?"), closeIt)
	} else {
		closeIt()
	}
}
func saveAsShortcut(k *tcell.EventKey) bool {
	modifiers := k.Modifiers()
	if k.Key() == tcell.KeyCtrlS {
		return modifiers == tcell.ModShift || modifiers == tcell.ModCtrl|tcell.ModShift
	}
	return k.Key() == tcell.KeyRune && (k.Rune() == 's' || k.Rune() == 'S') && modifiers == tcell.ModCtrl|tcell.ModShift
}

func (u *UI) moveTab(direction int) {
	if count := len(u.tabs); count > 1 {
		u.current = (u.current + direction + count) % count
		u.showTab()
	}
}

func tabKeyDirection(k *tcell.EventKey) int {
	if k.Modifiers()&^tcell.ModCtrl != 0 {
		return 0
	}
	switch k.Key() {
	case tcell.KeyCtrlJ:
		return -1
	case tcell.KeyCtrlK:
		return 1
	}
	return 0
}

func (u *UI) key(k *tcell.EventKey) *tcell.EventKey {
	if k == u.updates.wake {
		u.updates.drain()
		return nil
	}
	if tabKeyDirection(k) == 0 && u.queueEditorKey(k) {
		return nil
	}
	return u.dispatchKey(k)
}

func (u *UI) dispatchKey(k *tcell.EventKey) *tcell.EventKey {
	if u.workspaceSaving {
		return nil
	}
	if u.leaderPanel != nil {
		if u.app.GetFocus() == u.leaderPanel.origin {
			switch k.Key() {
			case tcell.KeyCtrlC:
				u.leaderPanel = nil
				return nil
			case tcell.KeyF1, tcell.KeyF2, tcell.KeyF3, tcell.KeyF4:
			default:
				return u.leaderPanel.GetInputCapture()(k)
			}
		}
		u.leaderPanel = nil
	}
	if u.dialogContent != nil {
		if settings, ok := u.dialogContent.(*settingsPanel); ok {
			if k.Key() == tcell.KeyF2 {
				settings.openConnections()
				return nil
			}
			if k = settings.key(k); k == nil {
				return nil
			}
		}
		switch k.Key() {
		case tcell.KeyCtrlC, tcell.KeyEscape:
			if k.Key() == tcell.KeyEscape && u.clearSelectorSearch() {
				return nil
			}
			u.dismiss()
			return nil
		case tcell.KeyF1, tcell.KeyF2, tcell.KeyF3, tcell.KeyF4:
			u.dismiss()
		}
	}
	hadSuggestions := u.suggestions != nil
	if u.suggestionKey(k) {
		return nil
	}
	name, _ := u.pages.GetFrontPage()
	if name != "main" {
		if k.Key() == tcell.KeyCtrlC {
			u.dismiss()
			return nil
		}
		return k
	}
	if u.closing {
		return nil
	}
	if direction := tabKeyDirection(k); direction != 0 {
		u.moveTab(direction)
		return nil
	}
	if u.active().resultView != nil {
		return u.resultTabKey(k)
	}
	// Algunos terminales entregan Ctrl+. con Shift añadido; basta con que el
	// modificador Ctrl esté presente para reconocer el atajo de definición.
	if k.Key() == tcell.KeyRune && k.Rune() == '.' && k.Modifiers()&tcell.ModCtrl != 0 && u.app.GetFocus() == u.active().Editor.Area {
		u.goToDefinition()
		return nil
	}
	if saveAsShortcut(k) {
		u.saveFileAs()
		return nil
	}
	if u.customKey(k) {
		return nil
	}
	if u.catalogKey(k) {
		return nil
	}
	if e := u.active().Editor; k.Key() == tcell.KeyRune && k.Rune() == ':' && k.Modifiers()&^tcell.ModShift == 0 &&
		u.app.GetFocus() == e.Area && e.IsNeovim() && (e.Mode == "NORMAL" || e.Mode == "VISUAL") && e.Err() == nil {
		u.message(u.tr("Ex commands are disabled. F1: help · Space b d: close tab · Space q: quit"))
		return nil
	}
	if k.Key() == tcell.KeyRune && k.Modifiers()&tcell.ModAlt != 0 && (k.Rune() == 'z' || k.Rune() == 'Z') {
		u.toggleEditorOption(true)
		return nil
	}
	if k.Key() == tcell.KeyRune && k.Rune() == ' ' && k.Modifiers() == 0 {
		if u.app.GetFocus() == u.table {
			u.openLeader(u.table, 'r')
			return nil
		}
		if e := u.active().Editor; u.app.GetFocus() == e.Area && (e.IsNeovim() && e.Mode == "NORMAL" || u.canRecoverEditor()) {
			u.leaderMenu()
			return nil
		}
	}
	switch k.Key() {
	case tcell.KeyCtrlC:
		if u.app.GetFocus() == u.active().Editor.Area {
			u.copySQLSelection()
			return nil
		}
		if u.active().Busy && u.currentStore() != nil {
			u.message(u.tr("Wait for results or use Space x in Results to stop receiving rows"))
			return nil
		}
		if u.table.HasFocus() {
			u.copyGridSelection()
		}
		return nil
	case tcell.KeyF1:
		u.showHelp()
		return nil
	case tcell.KeyF2:
		u.chooseConnection()
		return nil
	case tcell.KeyF3:
		u.switchDatabase()
		return nil
	case tcell.KeyF4:
		u.openCatalog(u.objects)
		return nil
	case tcell.KeyF5:
		u.execute()
		return nil
	case tcell.KeyCtrlN:
		if u.table.HasFocus() {
			return k
		}
		u.newTab(u.active())
		return nil
	case tcell.KeyCtrlS:
		u.saveFile()
		return nil
	case tcell.KeyCtrlO:
		u.openFile()
		return nil
	case tcell.KeyCtrlSpace:
		u.complete()
		return nil
	case tcell.KeyTab, tcell.KeyBacktab:
		if !hadSuggestions && u.cycleWorkspaceFocus(k) {
			return nil
		}
	}
	return k
}

// Version identifica la versión mostrada por la interfaz y el comando --version.
const Version = "0.2.2"

func (u *UI) filterObjects() {
	u.rebuildCatalog()
}
func fuzzy(needle, haystack string) bool {
	r := []rune(needle)
	i := 0
	for _, c := range haystack {
		if i < len(r) && r[i] == c {
			i++
		}
	}
	return i == len(r)
}
func (u *UI) selectedObject() (db.Object, bool) {
	if u.active().SelectingDatabase {
		return db.Object{}, false
	}
	n := u.objects.GetCurrentItem()
	if n < 0 || n >= u.objects.GetItemCount() {
		return db.Object{}, false
	}
	o, ok := u.catalogRows[n]
	return o, ok
}
func (u *UI) historyPath() string { return filepath.Join(filepath.Dir(u.configPath), "history.json") }
