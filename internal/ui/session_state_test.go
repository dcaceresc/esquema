package ui

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/db"
	"github.com/dcaceresc/esquema/internal/result"
)

func TestLostSessionKeepsResultsAndRequiresExplicitConnection(t *testing.T) {
	u := runningUI(t, config.Config{})
	database, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	conn, err := database.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	store, err := result.New([]string{"value"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if err := store.Append([]result.Cell{{Text: "partial"}}); err != nil {
		t.Fatal(err)
	}
	var opening int
	u.app.QueueUpdate(func() {
		tab := u.active()
		tab.Profile = config.Profile{Name: "fixture", Engine: "mysql"}
		tab.Session = &db.Session{Conn: conn, Adapter: db.NewAdapter("mysql")}
		tab.Password = "fixture"
		tab.Catalog = []db.Object{{Name: "old catalog"}}
		u.openSession = func(context.Context, config.Profile, string) (*db.Session, error) {
			opening++
			return nil, errors.New("unexpected automatic connection")
		}
		u.run(tab, "SELECT 1", func(_ context.Context, emit func(db.Event)) error {
			emit(db.Event{Kind: "columns", Store: store})
			return &db.ExecutionError{Cause: context.Canceled, Cancellation: db.CancellationRequested, OutcomeUnknown: true, SessionLost: true}
		})
	})
	waitUI(t, u, func() bool { return !u.active().Busy })
	u.app.QueueUpdate(func() {
		tab := u.active()
		if tab.Session != nil || !tab.SessionLost || tab.Password != "" || len(tab.Catalog) != 0 {
			t.Error("lost session remained attached to the tab")
		}
		if !tab.Execution.OutcomeUnknown || tab.Execution.Phase != "Cancelled" || len(tab.Results) != 1 || tab.Results[0] != store {
			t.Error("cancellation discarded partial results or lost the uncertainty status")
		}
		_, details, _ := u.connectionContext()
		if !strings.Contains(details, "Session lost") || !strings.Contains(u.table.GetTitle(), "Outcome unknown") {
			t.Error("session or result status omitted the loss")
		}
		u.execute()
		if tab.Status != "Session lost · reconnect with F2" || tab.Execution.ID != 1 {
			t.Error("execute attempted to reuse a lost session")
		}
		u.newTab(tab)
		if u.active().Busy || opening != 0 {
			t.Error("cloning the tab attempted an automatic connection after session loss")
		}
	})
	if err := conn.PingContext(context.Background()); !errors.Is(err, sql.ErrConnDone) {
		t.Fatalf("closed session still accepts work: %v", err)
	}
}

type recoveryCatalogAdapter struct{ db.Adapter }

func (recoveryCatalogAdapter) Catalog(context.Context, *sql.Conn) ([]db.Object, error) {
	return []db.Object{{Kind: "table", Name: "new_catalog"}}, nil
}

func TestReconnectAfterStreamingSessionLoss(t *testing.T) {
	for _, sameDestination := range []bool{true, false} {
		name := "another destination"
		if sameDestination {
			name = "same destination"
		}
		t.Run(name, func(t *testing.T) {
			const query = "SELECT 1"
			failedProfile := config.Profile{Name: "fixture", Engine: "postgres", Host: "original.invalid", Database: "test"}
			profile := failedProfile
			if !sameDestination {
				profile.Host = "other.invalid"
			}
			openFixture := func() (*sql.Conn, sqlmock.Sqlmock) {
				t.Helper()
				database, mock, err := sqlmock.New()
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = database.Close() })
				conn, err := database.Conn(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				return conn, mock
			}
			oldConn, failedMock := openFixture()
			newConn, replacementMock := openFixture()
			failedMock.ExpectQuery(regexp.QuoteMeta(query)).WillReturnRows(
				sqlmock.NewRows([]string{"value"}).AddRow(1).AddRow(2).RowError(1, driver.ErrBadConn))
			u := runningUI(t, config.Config{})
			var oldExecution *execution
			var oldStore *result.Store
			u.app.QueueUpdate(func() {
				tab := u.active()
				tab.Profile = failedProfile
				tab.Session = &db.Session{Conn: oldConn, Adapter: db.NewAdapter("postgres"), Profile: failedProfile}
				if err := tab.Editor.SetText(query); err != nil {
					t.Error(err)
				}
				u.execute()
			})
			waitUI(t, u, func() bool { return !u.active().Busy })
			u.app.QueueUpdate(func() {
				tab := u.active()
				oldExecution = tab.Execution
				if !tab.SessionLost || oldExecution == nil || !oldExecution.OutcomeUnknown || len(tab.Results) != 1 || tab.Results[0].Count() != 1 {
					t.Error("streaming disconnect did not preserve its row and uncertain outcome")
					return
				}
				oldStore = tab.Results[0]
				u.openSession = func(context.Context, config.Profile, string) (*db.Session, error) {
					return &db.Session{Conn: newConn, Adapter: recoveryCatalogAdapter{db.NewAdapter("postgres")}, Profile: profile}, nil
				}
				u.connect(tab, profile, "fixture")
			})
			if oldStore == nil {
				t.FailNow()
			}
			waitUI(t, u, func() bool { return !u.active().Busy && len(u.active().Catalog) == 1 })
			u.app.QueueUpdate(func() {
				tab := u.active()
				if tab.SessionLost || tab.Session == nil || tab.Session.Conn != newConn || tab.Editor.Area.GetText() != query || u.nextExecution != 1 {
					t.Error("reconnect replaced the SQL, reused the failed session, or replayed the query")
				}
				if sameDestination {
					if tab.Execution != oldExecution || len(tab.Results) != 1 || tab.Results[0] != oldStore ||
						!strings.Contains(u.table.GetTitle(), "Previous session") || !strings.Contains(u.table.GetTitle(), "Outcome unknown") {
						t.Error("reconnect lost the previous execution or its provenance")
					}
				} else if tab.Execution != nil || len(tab.Results) != 0 {
					t.Error("reconnect carried results to another destination")
				}
			})
			if err := failedMock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
			replacementMock.ExpectQuery(regexp.QuoteMeta(query)).WillReturnRows(sqlmock.NewRows([]string{"value"}).AddRow(3))
			u.app.QueueUpdate(u.execute)
			waitUI(t, u, func() bool { return !u.active().Busy })
			u.app.QueueUpdate(func() {
				tab := u.active()
				if tab.Execution == nil || tab.Execution.ID != 2 || tab.Execution.PreviousSession || tab.Execution.Phase != "Completed" ||
					len(tab.Results) != 1 || tab.Results[0] == oldStore {
					t.Error("explicit execution did not replace the previous result")
				}
			})
			if err := replacementMock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
