package db

import (
	"context"
	"testing"
	"time"

	"github.com/dcaceresc/esquema/internal/result"
)

func TestIntegrationEffectiveSessionContext(t *testing.T) {
	for _, engine := range []string{"sqlserver", "mysql", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			profile, password := integrationProfile(t, engine)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			session, err := Connect(ctx, profile, password)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			initial := session.InitialContext
			if !initial.Known || initial.Database == "" || session.Profile.Database != profile.Database {
				t.Fatalf("initial context=%+v, configured database=%q", initial, session.Profile.Database)
			}

			run := func(sql string, wantError bool) {
				t.Helper()
				statements, err := SplitScript(engine, sql)
				if err != nil {
					t.Fatal(err)
				}
				bound := make([]Bound, len(statements))
				for i, statement := range statements {
					bound[i] = Bound{SQL: statement}
				}
				var stores []*result.Store
				err = session.Run(ctx, bound, func(event Event) {
					if event.Store != nil {
						stores = append(stores, event.Store)
					}
				})
				for _, store := range stores {
					store.Close()
				}
				if (err != nil) != wantError {
					t.Fatalf("run %q: err=%v, want error=%v", sql, err, wantError)
				}
			}
			read := func() SessionContext {
				t.Helper()
				state, err := session.ReadSessionContext(ctx)
				if err != nil {
					t.Fatal(err)
				}
				return state
			}

			switch engine {
			case "postgres":
				run("SET search_path TO pg_catalog; SELECT 1 / 0;", true)
				if actual := read(); !actual.Known || actual.Schema != "pg_catalog" || actual.SearchPath == initial.SearchPath {
					t.Fatalf("search path did not change after a partial failure: %+v", actual)
				}
				run("BEGIN; SET LOCAL search_path TO public; SELECT 1 / 0;", true)
				if actual := read(); actual.Known || actual.Database != initial.Database || actual.Transaction != TransactionFailed {
					t.Fatalf("failed transaction has inconsistent context: %+v", actual)
				}
				run("ROLLBACK;", false)
				if actual := read(); !actual.Known || actual.Schema != "pg_catalog" || actual.Transaction != TransactionIdle {
					t.Fatalf("rollback did not restore context: %+v", actual)
				}
			case "mysql":
				run("USE information_schema; SELECT * FROM esquema_missing_fixture_table;", true)
				if actual := read(); !actual.Known || actual.Database != "information_schema" || actual.Transaction != TransactionUnknown {
					t.Fatalf("incorrect MySQL context after partial failure: %+v", actual)
				}
			case "sqlserver":
				run("USE tempdb; THROW 51000, 'test fixture error', 1;", true)
				if actual := read(); !actual.Known || actual.Database != "tempdb" {
					t.Fatalf("incorrect SQL Server context after partial failure: %+v", actual)
				}
				run("BEGIN TRANSACTION;", false)
				if actual := read(); actual.Transaction != TransactionActive {
					t.Fatalf("SQL Server did not report an open transaction: %+v", actual)
				}
				run("ROLLBACK TRANSACTION;", false)
				if actual := read(); actual.Transaction != TransactionIdle {
					t.Fatalf("SQL Server did not report rollback: %+v", actual)
				}
			}
		})
	}
}
