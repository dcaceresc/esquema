package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/db"
)

func TestEffectiveSessionContextUpdatesDestinationAndInvalidatesCatalog(t *testing.T) {
	u, _ := modeTestUI(t)
	tab := u.active()
	tab.Profile = config.Profile{Name: "Primary", Host: "db.example", Engine: "mysql", Database: "initial", Folder: "DEV"}
	tab.SessionContext = db.SessionContext{Known: true, Database: "initial"}
	profile := tab.Profile
	profile.Environment = "PROD"
	tab.Session = &db.Session{Profile: profile, InitialContext: tab.SessionContext, Adapter: db.NewAdapter("mysql")}
	tab.Object = &db.Object{Name: "orders", Kind: "view"}
	tab.Catalog = []db.Object{*tab.Object}
	tab.Columns[*tab.Object] = []string{"id"}
	tab.CatalogSelection = "orders"
	tab.CatalogStatus = "Loading catalog…"
	u.updateSessionContext(tab, db.SessionContext{Known: true, Database: "changed"})
	if len(tab.Catalog) != 0 || len(tab.Columns) != 0 || tab.CatalogSelection != "" || tab.CatalogStatus != "Session context changed · Space s r Refresh catalog" || !tab.definitionMoved {
		t.Error("context change retained stale metadata or definition eligibility")
	}
	environment, details, _ := u.connectionContext()
	if environment != "PROD" || !strings.Contains(details, "db.example:3306") || !strings.Contains(details, "changed") || strings.Contains(details, "initial") {
		t.Errorf("effective destination missing: %q %q", environment, details)
	}
	if !confirmExecution("production", environment, []string{"DELETE FROM orders"}) || tab.Profile.Database != "initial" {
		t.Error("effective destination replaced the profile or lost production protection")
	}
	u.applyDefinition()
	if tab.Status != "Definition destination changed; reopen the definition before applying" {
		t.Errorf("stale definition remained eligible: %q", tab.Status)
	}
}

func TestExecutionProbesContextAfterPartialFailure(t *testing.T) {
	u := runningUI(t, config.Config{})
	database, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	conn, err := database.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(); _ = database.Close() })
	mock.ExpectExec("USE changed").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT missing").WillReturnError(&mysql.MySQLError{Number: 1054, Message: "Unknown column"})
	mock.ExpectQuery("SELECT DATABASE").WillReturnRows(sqlmock.NewRows([]string{"database"}).AddRow("changed"))
	u.app.QueueUpdate(func() {
		tab := u.active()
		tab.Profile = config.Profile{Name: "fixture", Engine: "mysql", Database: "initial"}
		tab.SessionContext = db.SessionContext{Known: true, Database: "initial"}
		tab.Session = &db.Session{Conn: conn, Adapter: db.NewAdapter("mysql"), Profile: tab.Profile, InitialContext: tab.SessionContext}
		tab.Catalog = []db.Object{{Name: "previous"}}
		if err := tab.Editor.SetText("USE changed; SELECT missing;"); err != nil {
			t.Error(err)
		}
		u.execute()
	})
	waitUI(t, u, func() bool { return !u.active().Busy })
	u.app.QueueUpdate(func() {
		tab := u.active()
		if tab.Session == nil || tab.Execution == nil || tab.Execution.Phase != "Error" || tab.Execution.Database != "initial" {
			t.Errorf("incorrect execution state: %+v", tab.Execution)
		}
		if tab.currentDatabase() != "changed" || len(tab.Catalog) != 0 {
			t.Errorf("completion did not adopt updated context: %+v", tab.SessionContext)
		}
	})
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
