package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/db"
	"github.com/dcaceresc/esquema/internal/history"
	"github.com/rivo/tview"
)

func (u *UI) connect(t *Tab, p config.Profile, password string) {
	if t.Busy {

		u.message(u.tr("Session busy"))
		return
	}
	dialogRevision := u.dialogRevision
	u.taskWithDiscard(t, "Connect", func(operation context.Context) (func() bool, func(), error) {
		ctx, cancel := context.WithTimeout(operation, 30*time.Second)
		defer cancel()
		s, e := u.openSession(ctx, p, password)
		if e != nil {
			return func() bool {
				if operation.Err() == nil && u.canPresent(t, dialogRevision) {
					u.connectionFailure(p, e)
				}
				return true
			}, nil, e
		}
		selectDatabase := strings.TrimSpace(p.Database) == ""
		var databases []string
		if selectDatabase {
			var err error
			databases, err = s.Adapter.Databases(ctx, s.Conn)
			if err != nil {
				s.Close()
				return nil, nil, err
			}
		}
		if err := ctx.Err(); err != nil {
			s.Close()
			return nil, nil, err
		}
		return func() bool {
			if err := operation.Err(); err != nil {
				t.Status = err.Error()
				return false
			}
			if t.Session != nil {
				t.Session.Close()
			}
			recovering := t.SessionLost && t.Profile.DisplayName() == p.DisplayName() &&
				sameCredentialEndpoint(t.Profile, p) && t.Profile.Database == p.Database
			t.Session = s
			t.SessionLost = false
			if recovering && t.Execution != nil {
				t.Execution.PreviousSession = true
			} else {
				u.releaseResults(t)
				t.Order = nil
				t.Execution = nil
				t.SortDescription = ""
				t.Messages = nil
				t.SelectedSet = 0
				t.clearGridSelection()
				t.ColumnWidths = nil
			}
			t.Profile = s.Profile
			t.SessionContext = s.InitialContext
			t.definitionMoved = t.definitionMoved || t.Object != nil
			u.recordRecent(p)
			t.Password = password
			t.Object = nil
			t.Catalog = nil
			t.CatalogStatus = ""
			u.invalidateColumnCache(t)
			t.SelectingDatabase = selectDatabase
			t.Databases = databases
			t.Original = ""
			if u.active() == t {
				u.hideSuggestions()
				u.search.SetText(u.tr(""))
				u.kind.SetCurrentOption(0)
				u.filterObjects()
				u.showResults()
			}
			if selectDatabase {
				t.Status = "Choose a database in the Catalog (F4) or press F3"
			} else {
				u.refreshCatalogTab(t)
			}
			return true
		}, s.Close, nil
	})
}
func (u *UI) disconnect() {
	u.hideSuggestions()
	t := u.active()
	var detach func()
	detach = func() {
		if t.Busy {

			u.message(u.tr("Cancel execution before disconnecting"))
			return
		}
		if t.Session != nil {
			t.Session.Close()
			t.Session = nil
		}
		t.SessionLost = false
		t.SessionContext = db.SessionContext{}
		t.Password = ""
		t.Catalog = nil
		t.CatalogStatus = ""
		u.invalidateColumnCache(t)
		t.Databases = nil
		t.SelectingDatabase = false
		t.Status = "Disconnected"
		u.filterObjects()
		u.refreshBars()
	}
	detach()
}
func (u *UI) detachLostSession(t *Tab) {
	t.Session = nil
	t.SessionLost = true
	t.SessionContext = db.SessionContext{}
	t.Password = ""
	t.Catalog = nil
	u.invalidateColumnCache(t)
	t.Databases = nil
	t.SelectingDatabase = false
	t.CatalogStatus = ""
	t.Status = u.tr("Session lost · reconnect with F2")
	if u.active() == t {
		u.hideSuggestions()
		u.filterObjects()
	}
}
func (u *UI) refreshCatalog() { u.refreshCatalogTab(u.active()) }
func (u *UI) refreshCatalogTab(t *Tab) {
	if t.Busy {
		u.message(u.tr("Session busy"))
		return
	}
	if t.SessionLost {
		u.message(u.tr("Session lost · reconnect with F2"))
		return
	}
	if t.Session == nil {
		u.message(u.tr("Connect first"))
		return
	}
	t.CatalogStatus = "Loading catalog…"
	if u.active() == t {
		u.filterObjects()
	}
	session, selecting := t.Session, t.SelectingDatabase
	u.task(t, "Refresh catalog", func(ctx context.Context) (func(), error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if selecting {
			names, err := session.Adapter.Databases(ctx, session.Conn)
			if err != nil {
				return nil, err
			}
			return func() {
				t.Databases = names
				if u.active() == t {
					u.filterObjects()
				}
			}, nil
		}
		objects, e := session.Adapter.Catalog(ctx, session.Conn)
		if e != nil {
			return func() {
				t.CatalogStatus = "Could not load catalog · Space s r Refresh catalog"
				if u.active() == t {
					u.filterObjects()
				}
			}, e
		}
		return func() {
			t.CatalogStatus = ""
			t.Catalog = objects
			u.invalidateColumnCache(t)
			if u.active() == t {
				u.filterObjects()
			}
		}, nil
	})
}
func (u *UI) openObject(o db.Object) {
	t := u.active()
	if u.afterEditorInput(t, func() { u.openObject(o) }) || t.Session == nil {
		return
	}
	session := t.Session
	revision, path, saved := t.documentRevision, t.Path, t.Saved
	open := func() {
		unchanged := func() bool {
			return !t.editorInputBusy && t.Session == session && t.documentRevision == revision && t.Path == path && t.Saved == saved
		}
		if !unchanged() {
			return
		}
		u.task(t, "Read definition", func(operation context.Context) (func(), error) {
			ctx, cancel := context.WithTimeout(operation, 20*time.Second)
			defer cancel()
			text, e := session.Adapter.Definition(ctx, session.Conn, o)
			if e != nil {
				return nil, e
			}
			text = strings.ReplaceAll(text, "\r\n", "\n")
			var cols []string
			var loadedColumns bool
			if o.Kind == "table" || o.Kind == "view" {
				var columnsErr error
				cols, columnsErr = session.Adapter.Columns(ctx, session.Conn, o)
				loadedColumns = columnsErr == nil
			}
			return func() {
				if err := operation.Err(); err != nil {
					t.Status = err.Error()
					return
				}
				if !unchanged() {
					t.Status = u.tr("Definition not opened because the tab was edited")
					return
				}
				if err := t.replaceDocument(text); err != nil {
					t.Status = err.Error()
					return
				}
				t.Saved = text
				t.Original = text
				t.definitionMoved = false
				t.Path = ""
				u.scheduleWorkspaceCheckpoint()
				if o.Kind != "table" {
					t.Object = &o
				} else {
					t.Object = nil
				}
				if loadedColumns {
					t.Columns[o] = cols
				}
				if u.active() == t && u.dialogContent == nil {
					u.app.SetFocus(t.Editor.Area)
				}
			}, nil
		})
	}
	if t.Editor.Area.GetText() != t.Saved {
		u.confirm(u.tr("Replace unsaved editor contents with ")+o.Label()+"?", open)
	} else {
		open()
	}
}
func (u *UI) switchDatabase() {
	t := u.active()
	if t.Session == nil {
		u.message(u.tr("Connect first"))
		return
	}
	var list func()
	list = func() {
		if t.Busy {

			u.message(u.tr("Session busy; cancel or wait"))
			return
		}
		session, dialogRevision := t.Session, u.dialogRevision
		u.task(t, "List databases", func(operation context.Context) (func(), error) {
			ctx, cancel := context.WithTimeout(operation, 20*time.Second)
			defer cancel()
			names, e := session.Adapter.Databases(ctx, session.Conn)
			if e != nil {
				return nil, e
			}
			return func() {
				if t.Session == session && operation.Err() == nil {
					t.Databases = names
					if u.canPresent(t, dialogRevision) {
						u.databaseSelector(t, names)
					}
				}
			}, nil
		})
	}
	list()
}
func (u *UI) execute() {
	t := u.active()
	if u.afterEditorInput(t, u.execute) || !u.editorReady(t) {
		return
	}
	if t.Busy {
		u.message(u.tr("Session busy"))
		return
	}
	if t.SessionLost {
		u.message(u.tr("Session lost · reconnect with F2"))
		return
	}
	if t.Session == nil {
		u.message(u.tr("Connect first"))
		return
	}
	if t.SelectingDatabase {
		u.message(u.tr("Choose a database first (F3)"))
		return
	}
	text, err := t.Editor.ConfirmedExecutionText()
	if err != nil {
		u.message(err.Error())
		return
	}
	statements, e := db.SplitScript(t.Profile.Engine, text)
	if e != nil {
		u.message(e.Error())
		return
	}
	if len(statements) == 0 {
		u.message(u.tr("No SQL to execute"))
		return
	}
	bound := make([]db.Bound, len(statements))
	for i, s := range statements {
		bound[i] = db.Bound{SQL: s}
	}
	session, revision := t.Session, t.documentRevision
	run := func() {
		if u.active() != t || t.Session != session || t.documentRevision != revision {
			u.message(u.tr("Destination changed; review SQL and execute again"))
			return
		}
		u.run(t, text, func(ctx context.Context, emit func(db.Event)) error { return session.Run(ctx, bound, emit) })
	}
	if confirmExecution(u.cfg.ConfirmExecution, t.executionEnvironment(), statements) {
		u.confirm(fmt.Sprintf(u.tr("Execute SQL? Initial destination: %s. The script can change the session context."), tview.Escape(t.Profile.DisplayName()+" / "+u.executionDestination(t))), run)
	} else {
		run()
	}
}

func (u *UI) run(t *Tab, sqlText string, work func(context.Context, func(db.Event)) error, after ...func()) {
	if t.Busy || u.closing {
		u.message(u.tr("Session busy"))
		return
	}
	u.nextExecution++
	scope := "Execute script"
	if selected, _, _ := t.Editor.Area.GetSelection(); selected != "" {
		scope = "Execute selection"
	}
	e := &execution{ID: u.nextExecution, SQL: sqlText, EditorSQL: t.Editor.Area.GetText(), Source: u.queryName(t), Profile: t.Profile.DisplayName(), Database: t.currentDatabase(), Scope: scope, Phase: "Running"}
	begin := func() {
		u.releaseResults(t)
		t.Messages = nil
		t.Order = nil
		t.SelectedSet = 0
		t.clearGridSelection()
		t.ColumnWidths = nil
		t.SortDescription = ""
		e.Started = time.Now()
		t.Execution = e
		if u.active() == t {
			u.showResults()
		}
	}
	session, dialog := t.Session, u.dialogRevision
	var historyTurn func(context.Context, func() error) error
	var entry history.Entry
	var historyPath string
	if u.cfg.History {
		historyTurn = u.reserveHistory()
		entry = history.Entry{At: time.Now(), Profile: e.Profile, Database: e.Database, SQL: sqlText}
		historyPath = u.historyPath()
	} else {
		begin()
	}
	u.task(t, "Execute", func(ctx context.Context) (func(), error) {
		if historyTurn != nil {
			err := historyTurn(ctx, func() error { return history.AddContext(ctx, historyPath, entry) })
			if err != nil || ctx.Err() != nil {
				return func() {
					if ctx.Err() != nil {
						t.Status = u.tr("Cancelled before sending the next statement")
					} else {
						t.Status = err.Error()
						if !u.workspaceSaving && u.canPresent(t, dialog) {
							u.notice(u.tr("History error"), tview.Escape(err.Error()))
						}
					}
				}, nil
			}
			accepted := false
			u.post(func() {
				if !u.closing && t.Session == session && ctx.Err() == nil {
					t.Status = u.tr("Execute")
					begin()
					accepted = true
				}
			})
			if !accepted {
				return func() { t.Status = u.tr("Cancelled before sending the next statement") }, nil
			}
		}
		started := time.Now()
		stopPulse := u.executionPulse(t, e)
		defer stopPulse()
		err := work(ctx, func(ev db.Event) {
			adopted := false
			u.post(func() {
				if u.closing || t.Execution != e || t.Session != session {
					return
				}
				switch ev.Kind {
				case "columns":
					t.Results = append(t.Results, ev.Store)
					adopted = true
					if u.active() == t {
						if len(t.Results) == 1 {
							u.showResults()
						} else {
							u.refreshResultInfo()
						}
					}
				case "rows":
					if e.Phase != "Cancelling" {
						e.Phase = "Receiving rows"
					}
					if u.active() == t {
						u.refreshResultInfo()
					}
				case "message":
					if len(t.Messages) < 2000 {
						t.Messages = append(t.Messages, ev.Message)
					}
					t.Status = ev.Message
					u.refreshBars()
				}
			})
			if !adopted && ev.Store != nil {
				ev.Store.Close()
			}
		})
		elapsed := time.Since(started)
		var failure *db.ExecutionError
		if errors.As(err, &failure) && failure.SessionLost && session != nil {
			session.Close()
		}
		var current db.SessionContext
		var lostDuringProbe bool
		inspect := session != nil && session.InitialContext.Known && (failure == nil || !failure.SessionLost) && u.ctx.Err() == nil
		if inspect {
			// Una cancelación del usuario puede dejar la sesión utilizable.
			probe, cancel := context.WithTimeout(u.ctx, 2*time.Second)
			current, _ = session.ReadSessionContext(probe)
			cancel()
			lostDuringProbe = session.Lost()
			if lostDuringProbe {
				session.Close()
			}
		}
		return func() {
			if t.Execution != e || t.Session != session {
				return
			}
			e.Duration = elapsed
			e.Phase = "Completed"
			if err != nil {
				e.Phase = "Error"
				e.Error = err.Error()
				if failure == nil && errors.Is(err, context.Canceled) {
					e.Phase = "Cancelled"
				}
				t.Messages = append(t.Messages, err.Error())
				if failure != nil {
					u.showExecutionFailure(t, e, failure)
				}
			}
			if inspect && lostDuringProbe {
				u.detachLostSession(t)
			} else if inspect {
				u.updateSessionContext(t, current)
			}
			if err == nil && !lostDuringProbe {
				t.Status = "Completed"
				for _, f := range after {
					f()
				}
			}
			if u.active() == t {
				u.showResults()
			}
		}, err
	})
	if historyTurn != nil {
		t.Status = u.tr("Writing SQL history…")
		u.refreshBars()
	}
}

func (u *UI) showExecutionFailure(t *Tab, e *execution, failure *db.ExecutionError) {
	e.OutcomeUnknown = failure.OutcomeUnknown
	var status string
	switch failure.Cancellation {
	case db.CancelledBeforeSend:
		e.Phase = "Cancelled"
		status = "Cancelled before sending the next statement"
	case db.CancellationRequested:
		e.Phase = "Cancelled"
		status = "Cancellation requested · server outcome unconfirmed"
	case db.CancellationReportedByServer:
		e.Phase = "Cancelled"
		status = "Server reported cancellation"
	}
	if status != "" {
		t.Status = u.tr(status)
		t.Messages = append(t.Messages, t.Status)
	}
	if failure.OutcomeUnknown {
		t.Status = u.tr("Statement outcome unknown · verify before retrying")
		t.Messages = append(t.Messages, t.Status)
	}
	if failure.SessionLost {
		u.detachLostSession(t)
		t.Messages = append(t.Messages, t.Status)
		return
	}
	var transaction string
	switch failure.Transaction {
	case db.TransactionIdle:
		transaction = "No active transaction"
	case db.TransactionActive:
		transaction = "Transaction is still open"
	case db.TransactionFailed:
		transaction = "Transaction failed · roll back before continuing"
	default:
		if failure.OutcomeUnknown || failure.Cancellation == db.CancellationReportedByServer {
			transaction = "Transaction state unknown"
		}
	}
	if transaction != "" {
		t.Messages = append(t.Messages, u.tr(transaction))
	}
}
func (u *UI) complete() {
	if !u.afterEditorInput(u.active(), u.complete) {
		u.updateSuggestions(true)
	}
}
