package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestExecutionErrorClassifiesDriverOutcome(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tt := range []struct {
		name          string
		ctx           context.Context
		cause         error
		dispatched    bool
		cancellation  Cancellation
		unknown, lost bool
	}{
		{"cancelled before sending", cancelled, context.Canceled, false, CancelledBeforeSend, false, false},
		{"driver returned after request", cancelled, sqlmock.ErrCancelled, true, CancellationRequested, true, false},
		{"postgres server confirmed", context.Background(), &pgconn.PgError{Code: "57014"}, true, CancellationReportedByServer, false, false},
		{"mysql server confirmed", context.Background(), &mysql.MySQLError{Number: 1317}, true, CancellationReportedByServer, false, false},
		{"normal server error races cancellation", cancelled, &pgconn.PgError{Code: "42501"}, true, NoCancellation, false, false},
		{"outcome explicitly unknown", context.Background(), &pgconn.PgError{Code: "40003"}, true, NoCancellation, true, false},
		{"already closed", context.Background(), sql.ErrConnDone, true, NoCancellation, false, true},
		{"lost during write", context.Background(), driver.ErrBadConn, true, NoCancellation, true, true},
		{"read interrupted", context.Background(), io.ErrUnexpectedEOF, true, NoCancellation, true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var session Session
			err := session.executionError(tt.ctx, tt.cause, tt.dispatched)
			var failure *ExecutionError
			if !errors.As(err, &failure) || !errors.Is(err, tt.cause) || failure.Cancellation != tt.cancellation || failure.OutcomeUnknown != tt.unknown || failure.SessionLost != tt.lost {
				t.Fatalf("unexpected outcome: %+v", err)
			}
		})
	}
}

func TestRunStopsAfterReservedConnectionIsInvalidated(t *testing.T) {
	database, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	conn, err := database.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	session := &Session{Conn: conn, Adapter: NewAdapter("postgres")}
	mock.ExpectExec("INSERT").WillReturnError(driver.ErrBadConn)
	plan := []Bound{{SQL: "INSERT INTO test VALUES (1)"}, {SQL: "INSERT INTO test VALUES (2)"}}
	var failure *ExecutionError
	if err = session.Run(context.Background(), plan, func(Event) {}); !errors.As(err, &failure) || !failure.SessionLost || !failure.OutcomeUnknown {
		t.Fatalf("first write did not report session loss: %v", err)
	}
	if err = session.Run(context.Background(), plan, func(Event) {}); !errors.Is(err, sql.ErrConnDone) {
		t.Fatalf("execution reused an invalid session: %v", err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
