package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/dcaceresc/esquema/internal/result"
)

func TestIntegrationSessionAfterCancellation(t *testing.T) {
	for _, engine := range []struct {
		name, sessionID, activeQuery, connectedQuery, begin, slow string
	}{
		{"postgres", "SELECT pg_backend_pid()", "SELECT COUNT(*) FROM pg_stat_activity WHERE pid=$1 AND state='active'", "SELECT COUNT(*) FROM pg_stat_activity WHERE pid=$1", "BEGIN", "SELECT pg_sleep(6)"},
		{"mysql", "SELECT CONNECTION_ID()", "SELECT COUNT(*) FROM information_schema.PROCESSLIST WHERE ID=? AND COMMAND <> 'Sleep'", "SELECT COUNT(*) FROM information_schema.PROCESSLIST WHERE ID=?", "START TRANSACTION", "SELECT SLEEP(6)"},
		{"sqlserver", "SELECT @@SPID", "SELECT COUNT(*) FROM sys.dm_exec_requests WHERE session_id=@p1", "", "BEGIN TRANSACTION", "WAITFOR DELAY '00:00:06'; SELECT 1"},
	} {
		t.Run(engine.name, func(t *testing.T) {
			profile, password := integrationProfile(t, engine.name)
			ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
			defer stop()
			observer, err := Connect(ctx, profile, password)
			if err != nil {
				t.Fatal(err)
			}
			defer observer.Close()
			worker, err := Connect(ctx, profile, password)
			if err != nil {
				t.Fatal(err)
			}
			defer worker.Close()
			var id int
			if err := worker.Conn.QueryRowContext(ctx, engine.sessionID).Scan(&id); err != nil {
				t.Fatal(err)
			}
			name := observer.Adapter.Quote(fmt.Sprintf("esquema_cancel_%d", time.Now().UnixNano()))
			if _, err := observer.Conn.ExecContext(ctx, "CREATE TABLE "+name+" (id int NOT NULL PRIMARY KEY)"); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				session, err := Connect(cleanup, profile, password)
				if err != nil {
					t.Error(err)
					return
				}
				defer session.Close()
				if _, err := session.Conn.ExecContext(cleanup, "DROP TABLE "+name); err != nil {
					t.Error(err)
				}
			})
			for _, statement := range []string{engine.begin, "INSERT INTO " + name + " (id) VALUES (1)"} {
				if _, err := worker.Conn.ExecContext(ctx, statement); err != nil {
					t.Fatal(err)
				}
			}
			var ownRows int
			if err := worker.Conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+name).Scan(&ownRows); err != nil || ownRows != 1 {
				t.Fatalf("transaction did not retain its write: rows=%d err=%v", ownRows, err)
			}
			query, cancel := context.WithCancel(ctx)
			defer cancel()
			done := integrationRun(worker, query, engine.slow)
			waitForRequest(t, ctx, observer.Conn, engine.activeQuery, id, true)
			cancel()
			var failure *ExecutionError
			if err := integrationResult(t, ctx, done); !errors.As(err, &failure) {
				t.Fatalf("missing cancellation outcome: %v", err)
			}
			wantLost := engine.connectedQuery != ""
			if failure.Cancellation != CancellationRequested || !failure.OutcomeUnknown || failure.SessionLost != wantLost {
				t.Fatalf("unexpected cancellation outcome: %+v", *failure)
			}
			waitForRequest(t, ctx, observer.Conn, engine.activeQuery, id, false)
			if wantLost {
				if err := worker.Conn.PingContext(ctx); !errors.Is(err, sql.ErrConnDone) {
					t.Fatalf("the cancelled connection remained usable: %v", err)
				}
				waitForRequest(t, ctx, observer.Conn, engine.connectedQuery, id, false)
			} else {
				var sameID, transaction int
				if err := worker.Conn.QueryRowContext(ctx, "SELECT @@SPID, XACT_STATE()").Scan(&sameID, &transaction); err != nil {
					t.Fatal(err)
				}
				if sameID != id || transaction != 1 || failure.Transaction != TransactionActive {
					t.Fatalf("session after cancellation: id=%d (want %d) transaction=%d, reported=%v", sameID, id, transaction, failure.Transaction)
				}
				if err := worker.Run(ctx, []Bound{{SQL: "ROLLBACK TRANSACTION"}}, func(Event) {}); err != nil {
					t.Fatal(err)
				}
			}
			var committed int
			if err := observer.Conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+name).Scan(&committed); err != nil || committed != 0 {
				t.Fatalf("rollback was not visible from another connection: rows=%d err=%v", committed, err)
			}
		})
	}
}

func TestIntegrationSessionAfterServerDisconnect(t *testing.T) {
	for _, engine := range []struct {
		name, sessionID, connectedQuery string
	}{
		{"postgres", "SELECT pg_backend_pid()", "SELECT COUNT(*) FROM pg_stat_activity WHERE pid=$1"},
		{"mysql", "SELECT CONNECTION_ID()", "SELECT COUNT(*) FROM information_schema.PROCESSLIST WHERE ID=?"},
		{"sqlserver", "SELECT @@SPID", "SELECT COUNT(*) FROM sys.dm_exec_sessions WHERE session_id=@p1"},
	} {
		t.Run(engine.name, func(t *testing.T) {
			profile, password := integrationProfile(t, engine.name)
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			observer, err := Connect(ctx, profile, password)
			if err != nil {
				t.Fatal(err)
			}
			defer observer.Close()
			worker, err := Connect(ctx, profile, password)
			if err != nil {
				t.Fatal(err)
			}
			defer worker.Close()
			var id int
			if err := worker.Conn.QueryRowContext(ctx, engine.sessionID).Scan(&id); err != nil || id <= 0 {
				t.Fatalf("could not identify the test session: id=%d err=%v", id, err)
			}
			switch engine.name {
			case "postgres":
				_, err = observer.Conn.ExecContext(ctx, "SELECT pg_terminate_backend($1)", id)
			case "mysql":
				_, err = observer.Conn.ExecContext(ctx, fmt.Sprintf("KILL CONNECTION %d", id))
			case "sqlserver":
				_, err = observer.Conn.ExecContext(ctx, fmt.Sprintf("KILL %d", id))
			}
			if err != nil {
				t.Fatal(err)
			}
			waitForRequest(t, ctx, observer.Conn, engine.connectedQuery, id, false)
			var failure *ExecutionError
			if err := integrationResult(t, ctx, integrationRun(worker, ctx, "SELECT 1")); !errors.As(err, &failure) || !failure.SessionLost || failure.Cancellation != NoCancellation {
				t.Fatalf("server disconnect was not reported as session loss: %+v, err=%v", failure, err)
			}
			if err := worker.Conn.PingContext(ctx); !errors.Is(err, sql.ErrConnDone) {
				t.Fatalf("a query could still reuse the disconnected session: %v", err)
			}
		})
	}
}

func TestIntegrationPostgresServerReportsCancellation(t *testing.T) {
	profile, password := integrationProfile(t, "postgres")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	observer, err := Connect(ctx, profile, password)
	if err != nil {
		t.Fatal(err)
	}
	defer observer.Close()
	worker, err := Connect(ctx, profile, password)
	if err != nil {
		t.Fatal(err)
	}
	defer worker.Close()
	var pid int
	if err := worker.Conn.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if err := worker.Run(ctx, []Bound{{SQL: "BEGIN"}}, func(Event) {}); err != nil {
		t.Fatal(err)
	}
	done := integrationRun(worker, ctx, "SELECT pg_sleep(6)")
	waitForRequest(t, ctx, observer.Conn, "SELECT COUNT(*) FROM pg_stat_activity WHERE pid=$1 AND state='active'", pid, true)
	var sent bool
	if err := observer.Conn.QueryRowContext(ctx, "SELECT pg_cancel_backend($1)", pid).Scan(&sent); err != nil || !sent {
		t.Fatalf("observer could not cancel the test session: sent=%v err=%v", sent, err)
	}
	var failure *ExecutionError
	if err := integrationResult(t, ctx, done); !errors.As(err, &failure) || failure.Cancellation != CancellationReportedByServer || failure.OutcomeUnknown || failure.SessionLost || failure.Transaction != TransactionFailed {
		t.Fatalf("unexpected server cancellation: %+v, err=%v", failure, err)
	}
	if err := worker.Run(ctx, []Bound{{SQL: "ROLLBACK"}}, func(Event) {}); err != nil {
		t.Fatal(err)
	}
	var samePID int
	if err := worker.Conn.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&samePID); err != nil || samePID != pid {
		t.Fatalf("rollback did not retain the same session: id=%d want=%d err=%v", samePID, pid, err)
	}
}

func integrationRun(session *Session, ctx context.Context, statement string) <-chan error {
	done := make(chan error, 1)
	go func() {
		var stores []*result.Store
		err := session.Run(ctx, []Bound{{SQL: statement}}, func(event Event) {
			if event.Store != nil {
				stores = append(stores, event.Store)
			}
		})
		for _, store := range stores {
			store.Close()
		}
		done <- err
	}()
	return done
}

func integrationResult(t *testing.T, ctx context.Context, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		t.Fatal("the database worker did not return before the test deadline")
		return ctx.Err()
	}
}

func waitForRequest(t *testing.T, ctx context.Context, observer *sql.Conn, query string, sessionID int, running bool) {
	t.Helper()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		var count int
		if err := observer.QueryRowContext(ctx, query, sessionID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if (count != 0) == running {
			return
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			t.Fatalf("session %d did not reach running=%v: %v", sessionID, running, ctx.Err())
		}
	}
}
