package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	mssql "github.com/microsoft/go-mssqldb"
)

type Cancellation uint8

const (
	NoCancellation Cancellation = iota
	CancelledBeforeSend
	CancellationRequested
	CancellationReportedByServer
)

type TransactionState uint8

const (
	TransactionUnknown TransactionState = iota
	TransactionIdle
	TransactionActive
	TransactionFailed
)

type ExecutionError struct {
	Cause          error
	Cancellation   Cancellation
	OutcomeUnknown bool
	SessionLost    bool
	Transaction    TransactionState
}

func (e *ExecutionError) Error() string { return e.Cause.Error() }
func (e *ExecutionError) Unwrap() error { return e.Cause }

type sessionState struct {
	lost        bool
	transaction TransactionState
	sqlServer   bool
}

// Lost consulta el estado local de la conexión reservada. No abre una conexión nueva.
func (s *Session) Lost() bool { return s.inspectConnection().lost }

func (s *Session) inspectConnection() sessionState {
	var state sessionState
	if s.Conn == nil {
		return state
	}
	err := s.Conn.Raw(func(raw any) error {
		if wire := s.sqlServerWire; wire != nil && wire.failed.Err() != nil {
			return driver.ErrBadConn
		}
		if validator, ok := raw.(driver.Validator); ok && !validator.IsValid() {
			return driver.ErrBadConn
		}
		switch conn := raw.(type) {
		case *stdlib.Conn:
			pg := conn.Conn().PgConn()
			if pg.IsClosed() {
				return driver.ErrBadConn
			}
			switch pg.TxStatus() {
			case 'I':
				state.transaction = TransactionIdle
			case 'T':
				state.transaction = TransactionActive
			case 'E':
				state.transaction = TransactionFailed
			}
		case *mssql.Conn:
			state.sqlServer = true
		}
		return nil
	})
	state.lost = errors.Is(err, sql.ErrConnDone) || errors.Is(err, driver.ErrBadConn)
	return state
}

func (s *Session) executionError(ctx context.Context, cause error, dispatched bool) error {
	failure := &ExecutionError{Cause: cause}
	serverError, serverCancelled, serverDisconnected := serverFailure(cause)
	switch {
	case serverCancelled:
		failure.Cancellation = CancellationReportedByServer
	case ctx.Err() != nil && !dispatched:
		failure.Cancellation = CancelledBeforeSend
	case errors.Is(cause, context.Canceled), errors.Is(cause, context.DeadlineExceeded), ctx.Err() != nil && !serverError:
		failure.Cancellation = CancellationRequested
	}
	state := s.inspectConnection()
	failure.SessionLost = state.lost || serverDisconnected || errors.Is(cause, mysql.ErrInvalidConn) ||
		errors.Is(cause, sql.ErrConnDone) || errors.Is(cause, driver.ErrBadConn)
	// Una respuesta SQL identifica un error del servidor. Ante un corte o un
	// fallo local de lectura pueden haber ocurrido efectos antes del error.
	var pg *pgconn.PgError
	reportedUnknown := errors.As(cause, &pg) && pg.Code == "40003"
	failure.OutcomeUnknown = dispatched && !errors.Is(cause, sql.ErrConnDone) && (!serverError || serverDisconnected || reportedUnknown)
	if failure.SessionLost {
		if !state.lost && s.Conn != nil {
			_ = s.Conn.Raw(func(any) error { return driver.ErrBadConn })
		}
		return failure
	}
	failure.Transaction = state.transaction
	if state.sqlServer && dispatched && (serverError || failure.Cancellation == CancellationRequested) {
		// SELECT sin FROM no inicia una transacción implícita en SQL Server.
		// Usa la misma conexión después de que el driver haya cerrado las filas.
		probe, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		var status int
		if err := s.Conn.QueryRowContext(probe, "SELECT "+sqlServerTransactionState).Scan(&status); err != nil {
			failure.SessionLost = s.Lost()
		} else {
			switch status {
			case 0:
				failure.Transaction = TransactionIdle
			case 1:
				failure.Transaction = TransactionActive
			case -1:
				failure.Transaction = TransactionFailed
			}
		}
	}
	return failure
}

func serverFailure(err error) (reported, cancelled, disconnected bool) {
	var pg *pgconn.PgError
	var my *mysql.MySQLError
	var fatalSQLServer mssql.ServerError
	var sqlServer mssql.Error
	switch {
	case errors.As(err, &pg):
		return true, pg.Code == "57014", strings.HasPrefix(pg.Code, "08") || pg.SeverityUnlocalized == "FATAL" || pg.Severity == "FATAL"
	case errors.As(err, &my):
		return true, my.Number == 1317 || my.Number == 3024, false
	case errors.As(err, &fatalSQLServer):
		return true, false, true
	case errors.As(err, &sqlServer):
		return true, false, sqlServer.Class >= 20
	}
	return false, false, false
}
