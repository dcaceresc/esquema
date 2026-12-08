package ui

import (
	"fmt"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dcaceresc/esquema/internal/db"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type execution struct {
	ID                                               int
	SQL, EditorSQL, Source, Profile, Database, Scope string
	Started                                          time.Time
	Duration                                         time.Duration
	Phase, Error                                     string
	OutcomeUnknown                                   bool
	PreviousSession                                  bool
}

func (e *execution) elapsedText() string {
	if e == nil {
		return ""
	}
	elapsed := e.Duration
	switch e.Phase {
	case "Running", "Receiving rows", "Cancelling":
		elapsed = time.Since(e.Started)
	}
	return elapsed.Round(time.Millisecond).String()
}

func (u *UI) queryName(t *Tab) string {
	if t.resultView != nil {
		return fmt.Sprintf(u.tr("Results · %s"), t.resultView.source)
	}
	if t.Path != "" {
		return filepath.Base(t.Path)
	}
	if t.Object != nil {
		// Una definición se nombra como su archivo: solo esquema.nombre.sql, sin
		// la firma con parámetros ni la marca de definición.
		name := t.Object.Name + ".sql"
		if t.Object.Schema != "" {
			name = t.Object.Schema + "." + name
		}
		return name
	}
	for i, tab := range u.tabs {
		if tab == t {
			return fmt.Sprintf(u.tr("Query %d"), i+1)
		}
	}
	return u.tr("Query")
}

func (u *UI) connectionContext() (environment, details string, color tcell.Color) {
	t := u.active()
	if t.resultView != nil {
		details := ""
		if t.Execution != nil {
			for _, source := range []string{t.Execution.Profile, t.Execution.Database} {
				if source != "" {
					details += " │ " + source
				}
			}
		}
		return u.tr("Results"), details, u.palette.Accent
	}
	environment = t.executionEnvironment()
	state, database := "Disconnected", u.databaseLabel(t)
	if t.Session != nil {
		state = "Connected"
	}
	if t.SessionLost {
		state = "Session lost"
	}
	if t.SelectingDatabase {
		database = u.tr("Choose database · F3")
	}
	color = u.palette.Accent
	if strings.EqualFold(environment, "PROD") {
		color = tcell.ColorOrangeRed
	}
	for path := t.Profile.Folder; path != ""; {
		if explicit, ok := folderColor(u.cfg.FolderColors[path]); ok {
			color = explicit
			break
		}
		i := strings.LastIndex(path, "/")
		if i < 0 {
			break
		}
		path = path[:i]
	}
	profile := t.Profile.Name
	if profile == "" {
		profile = u.tr("No connection")
	}
	details = fmt.Sprintf(" │ %s │ %s │ %s", profile, database, u.tr(state))
	if endpoint := t.endpoint(); endpoint != "" {
		details += " │ " + endpoint
	}
	switch t.SessionContext.Transaction {
	case db.TransactionActive:
		details += " │ " + u.tr("Transaction open")
	case db.TransactionFailed:
		details += " │ " + u.tr("Transaction failed")
	}
	return environment, details, color
}

func (t *Tab) currentDatabase() string {
	if t.Session != nil && t.Session.InitialContext.Known {
		return t.SessionContext.Database
	}
	return t.Profile.Database
}

func (t *Tab) endpoint() string {
	if t.Profile.Host == "" {
		return ""
	}
	return net.JoinHostPort(t.Profile.Host, strconv.Itoa(t.Profile.EffectivePort()))
}

func (t *Tab) executionEnvironment() string {
	if t.Session != nil && t.Session.Profile.Name != "" {
		return t.Session.Profile.EffectiveEnvironment()
	}
	return t.Profile.EffectiveEnvironment()
}

func (u *UI) databaseLabel(t *Tab) string {
	if name := t.currentDatabase(); name != "" {
		return name
	}
	if t.Session != nil && t.Session.InitialContext.Known && !t.SessionContext.Known {
		return u.tr("Database unknown")
	}
	return u.tr("No database selected")
}

func (u *UI) executionDestination(t *Tab) string {
	database := u.databaseLabel(t)
	if endpoint := t.endpoint(); endpoint != "" {
		return endpoint + " / " + database
	}
	return database
}

func (u *UI) updateSessionContext(t *Tab, current db.SessionContext) {
	previous := t.SessionContext
	t.SessionContext = current
	if previous.Known == current.Known && previous.Database == current.Database &&
		previous.Schema == current.Schema && previous.SearchPath == current.SearchPath {
		return
	}
	t.Catalog = nil
	u.invalidateColumnCache(t)
	t.CatalogSelection = ""
	t.CatalogStatus = "Session context changed · Space s r Refresh catalog"
	t.definitionMoved = t.definitionMoved || t.Object != nil
	if u.active() == t {
		u.hideSuggestions()
		u.filterObjects()
	}
}

type footerShortcut struct{ *tview.Button }

func (u *UI) footerButton(key tcell.Key) *footerShortcut {
	button := &footerShortcut{Button: tview.NewButton("")}
	button.SetMouseCapture(func(action tview.MouseAction, event *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		if u.closing || u.workspaceSaving || button.IsDisabled() || !button.InRect(event.Position()) {
			return action, event
		}
		switch action {
		case tview.MouseLeftDown:
			// El foco queda en el panel de trabajo al pulsar un botón del pie.
			return tview.MouseConsumed, nil
		case tview.MouseLeftClick:
			u.key(tcell.NewEventKey(key, 0, 0))
			return tview.MouseConsumed, nil
		}
		return action, event
	})
	return button
}

func (u *UI) refreshWorkspace() {
	u.refreshResultInfo()
	u.footerHint.SetText("")
	if u.picker != pickerNone {
		return
	}
	if t := u.active(); t.resultView != nil {
		if t.Busy {
			u.footerHint.SetText(u.tr(" Space x Cancel operation "))
		} else {
			u.footerHint.SetText(u.tr(" Space d Close tab  / Find  e Export "))
		}
		return
	}
	if o, ok := u.selectedObject(); ok {
		u.objectDetail.SetText(o.Label())
	}
	if u.active().Cancel != nil {
		if u.table.HasFocus() {
			u.footerHint.SetText(u.tr(" Space x Cancel operation "))
		} else {
			u.footerHint.SetText(u.tr(" Space x in Results to cancel "))
		}
	} else if u.table.HasFocus() {
		u.footerHint.SetText(u.tr(" Space Results menu  Ctrl+C Copy  e Export "))
	} else if u.catalogHasFocus() {
		u.footerHint.SetText(u.tr(" / Search  t Type  Esc Close catalog "))
	}
}

func (u *UI) refreshResultInfo() {
	if len(u.tabs) == 0 {
		return
	}
	t := u.active()
	title := u.tr("Results")
	if u.table.HasFocus() {
		title = "> " + title
	}
	if e := t.Execution; e != nil {
		if e.PreviousSession {
			title += " · " + u.tr("Previous session")
		}
		if e.OutcomeUnknown {
			title += " · " + u.tr("Outcome unknown")
		}
		switch e.Phase {
		case "Cancelled", "Error":
			for _, store := range t.Results {
				if store.Count() > 0 {
					title += " · " + u.tr("Partial results")
					break
				}
			}
		}
		if t.Editor != nil && e.EditorSQL != t.Editor.Area.GetText() {
			title += " · " + u.tr("Results of previous SQL")
		}
	}
	s := u.currentStore()
	if s != nil {
		title += " · " + fmt.Sprintf(u.tr("set %d/%d · %d received rows"), t.SelectedSet+1, len(t.Results), s.Count())
		if t.CopyAnchor > 0 {
			row, _ := u.table.GetSelection()
			first, last := min(t.CopyAnchor, row), max(t.CopyAnchor, row)
			title += " · " + fmt.Sprintf(u.tr("Selected %d rows (%d–%d) · Y copy with headers · v clear"), last-first+1, first, last)
		} else if t.SortDescription != "" {
			title += " · " + t.SortDescription
		}
	}
	u.table.SetTitle(" " + title + " ")
}

func (u *UI) cancelOperation() {
	t := u.active()
	if t.Cancel != nil {
		if t.Execution != nil && (t.Execution.Phase == "Running" || t.Execution.Phase == "Receiving rows") {
			t.Execution.Phase = "Cancelling"
		}
		t.Status = u.tr("Cancelling · waiting for driver")
		t.Cancel()
		u.refreshBars()
	}
}

func (u *UI) executionPulse(t *Tab, e *execution) func() {
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				u.post(func() {
					if u.active() == t && t.Execution == e {
						u.refreshBars()
					}
				})
			}
		}
	}()
	return func() { close(stop); <-done }
}

// Called during drawing: only widget focus flags are safe under tview's lock.
func (u *UI) adaptLayout(width, height int) {
	if len(u.tabs) == 0 {
		return
	}
	focusedPane := u.editorHost
	switch {
	case u.table.HasFocus() || u.dialogReturn == u.table:
		focusedPane = u.resultsHost
	case u.catalogOpen && (u.catalogHasFocus() || u.dialogReturn == u.objects || u.dialogReturn == u.search || u.dialogReturn == u.kind):
		focusedPane = u.sidebar
	}
	if u.dialogContent != nil && u.lastLayout != "" && width == u.lastWidth && height == u.lastHeight {
		return
	}
	resultsOnly := u.active().resultView != nil
	key := fmt.Sprintf("%dx%d/%t/%t/%t/%p", width, height, resultsOnly, u.catalogOpen, u.editorFullscreen, focusedPane)
	if key == u.lastLayout {
		return
	}
	u.lastLayout, u.lastWidth, u.lastHeight = key, width, height
	u.body.Clear()
	u.center.Clear()
	// La captura global del ratón también consulta el rectángulo de la grilla oculta.
	u.table.SetRect(0, 0, 0, 0)
	switch {
	case resultsOnly:
		u.body.AddItem(u.resultsHost, 0, 1, false)
	case u.editorFullscreen:
		u.body.AddItem(u.editorHost, 0, 1, false)
	case width < 95 || height < 27:
		u.body.AddItem(focusedPane, 0, 1, false)
	default:
		if u.catalogOpen {
			u.body.AddItem(u.sidebar, 30, 0, false)
		}
		u.center.AddItem(u.editorHost, 0, 2, false).AddItem(u.resultsHost, 0, 1, false)
		u.body.AddItem(u.center, 0, 1, false)
	}
}
