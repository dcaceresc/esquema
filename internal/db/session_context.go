package db

import (
	"context"
	"database/sql"
)

// SessionContext describe el destino y la transacción observados en la conexión reservada.
type SessionContext struct {
	Database, Schema, SearchPath string
	Known                        bool
	Transaction                  TransactionState
}

// Combina el estado con el contador para distinguir una transacción del usuario.
const sqlServerTransactionState = "CASE WHEN @@TRANCOUNT = 0 THEN 0 ELSE XACT_STATE() END"

func (s *Session) ReadSessionContext(ctx context.Context) (SessionContext, error) {
	var state SessionContext
	var database, schema, path sql.NullString
	var err error
	switch s.Adapter.Engine() {
	case "postgres":
		// El driver conoce el estado incluso si PostgreSQL rechaza SQL hasta ROLLBACK.
		state.Transaction = s.inspectConnection().transaction
		if state.Transaction == TransactionFailed {
			state.Database = s.InitialContext.Database
			return state, nil
		}
		err = s.Conn.QueryRowContext(ctx, "SELECT pg_catalog.current_database(), pg_catalog.current_schema(), pg_catalog.current_schemas(true)::text").Scan(&database, &schema, &path)
	case "mysql":
		err = s.Conn.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database)
	case "sqlserver":
		var transaction int
		err = s.Conn.QueryRowContext(ctx, "SELECT DB_NAME(), SCHEMA_NAME(), "+sqlServerTransactionState).Scan(&database, &schema, &transaction)
		if err == nil {
			switch transaction {
			case 0:
				state.Transaction = TransactionIdle
			case 1:
				state.Transaction = TransactionActive
			case -1:
				state.Transaction = TransactionFailed
			}
		}
	}
	if err != nil {
		return state, err
	}
	state.Known = true
	state.Database, state.Schema, state.SearchPath = database.String, schema.String, path.String
	return state, nil
}
