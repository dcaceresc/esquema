package db

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/result"
	"strings"
	"testing"
	"time"
)

// Las pruebas de integración requieren bases desechables configuradas explícitamente.
func integrationProfile(t *testing.T, engine string) (config.Profile, string) {
	t.Helper()
	prefix := "ESQUEMA_TEST_" + strings.ToUpper(engine)
	raw := os.Getenv(prefix + "_PROFILE")
	if raw == "" {
		t.Skip("set " + prefix + "_PROFILE and " + prefix + "_PASSWORD for a disposable test database")
	}
	var p config.Profile
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	p.Engine = engine
	if p.Name == "" {
		p.Name = "integration"
	}
	return p, os.Getenv(prefix + "_PASSWORD")
}

func TestIntegration(t *testing.T) {
	for _, engine := range []string{"sqlserver", "mysql", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			p, password := integrationProfile(t, engine)
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			s, e := Connect(ctx, p, password)
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			name := fmt.Sprintf("esquema_test_%d", time.Now().UnixNano())
			schema := "public"
			if engine == "sqlserver" {
				schema = "dbo"
			}
			if engine == "mysql" {
				schema = p.Database
			}
			o := Object{Schema: schema, Name: name, Kind: "procedure"}
			a := s.Adapter
			target := a.Quote(schema) + "." + a.Quote(name)
			t.Run("table-definition", func(t *testing.T) {
				table := Object{Schema: schema, Name: name + "_table", Kind: "table"}
				tableTarget := a.Quote(schema) + "." + a.Quote(table.Name)
				ddl := "CREATE TABLE " + tableTarget + " (id int NOT NULL PRIMARY KEY, amount decimal(10,2) DEFAULT 7, CHECK (amount >= 0))"
				if _, err := s.Conn.ExecContext(ctx, ddl); err != nil {
					t.Fatal(err)
				}
				defer func() {
					cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					if _, err := s.Conn.ExecContext(cleanup, "DROP TABLE "+tableTarget); err != nil {
						t.Error(err)
					}
				}()
				objects, err := a.Catalog(ctx, s.Conn)
				if err != nil {
					t.Fatal(err)
				}
				for _, item := range objects {
					if item.Name == table.Name && item.Schema == schema {
						table = item
						break
					}
				}
				definition, err := a.Definition(ctx, s.Conn, table)
				if err != nil {
					t.Fatal(err)
				}
				for _, fragment := range []string{"CREATE TABLE", table.Name, "id", "amount", "PRIMARY KEY", "DEFAULT", "CHECK"} {
					if !strings.Contains(definition, fragment) {
						t.Errorf("missing %q in table definition: %s", fragment, definition)
					}
				}
				columns, err := a.Columns(ctx, s.Conn, table)
				if err != nil || len(columns) != 2 {
					t.Fatalf("table changed while reading definition: %v, %v", columns, err)
				}
			})
			var create string
			// FIRST_VALUE is reserved in MySQL 8. Quote result aliases using the
			// engine's identifier rules, just like schema and procedure names.
			firstAlias, secondAlias := a.Quote("first_value"), a.Quote("second_value")
			switch engine {
			case "sqlserver":
				create = "CREATE PROCEDURE " + target + " @input int, @output int OUTPUT, @optional int=7 AS BEGIN SET NOCOUNT ON; SET @output=@input+1; SELECT @input AS " + firstAlias + "; SELECT @optional AS " + secondAlias + "; RETURN 9; END;"
			case "mysql":
				create = "CREATE PROCEDURE " + target + "(IN p_input INT, INOUT p_output INT) BEGIN SET p_output=p_input+1; SELECT p_input AS " + firstAlias + "; SELECT p_output AS " + secondAlias + "; END"
			default:
				create = "CREATE PROCEDURE " + target + "(IN p_input integer, INOUT p_output integer) LANGUAGE plpgsql AS $body$ BEGIN p_output:=p_input+1; END; $body$;"
			}
			if _, e = s.Conn.ExecContext(ctx, create); e != nil {
				t.Fatal(e)
			}
			defer func() {
				cleanup, c := context.WithTimeout(context.Background(), 10*time.Second)
				defer c()
				drop := "DROP PROCEDURE " + target
				if engine == "postgres" {
					drop += "(integer,integer)"
				}
				cleanupSession, err := Connect(cleanup, p, password)
				if err != nil {
					t.Error("cleanup connect:", err)
					return
				}
				defer cleanupSession.Close()
				if _, e := cleanupSession.Conn.ExecContext(cleanup, drop); e != nil {
					t.Error("cleanup:", e)
				}
			}()
			objects, e := a.Catalog(ctx, s.Conn)
			if e != nil {
				t.Fatal(e)
			}
			found := false
			for _, item := range objects {
				if item.Name == name {
					o = item
					found = true
					break
				}
			}
			if !found {
				t.Fatal("new procedure missing from catalog")
			}
			definition, e := a.Definition(ctx, s.Conn, o)
			if e != nil || !strings.Contains(definition, name) {
				t.Fatal("definition:", definition, e)
			}
			var script string
			switch engine {
			case "sqlserver":
				script = "DECLARE @out int, @status int; EXEC @status = " + target + " @input = 41, @output = @out OUTPUT; SELECT @out AS output_value, @status AS RETURN_STATUS;"
			case "mysql":
				script = "SET @output = NULL; CALL " + target + "(41, @output); SELECT @output AS output_value;"
			default:
				script = "CALL " + target + "(41::integer, NULL::integer);"
			}
			statements, e := SplitScript(engine, script)
			if e != nil {
				t.Fatal(e)
			}
			bound := make([]Bound, len(statements))
			for i, statement := range statements {
				bound[i] = Bound{SQL: statement}
			}
			var sets []*result.Store
			defer func() {
				for _, set := range sets {
					set.Close()
				}
			}()
			emit := func(ev Event) {
				if ev.Store != nil {
					sets = append(sets, ev.Store)
				}
			}
			if e = s.Run(ctx, bound, emit); e != nil {
				t.Fatal(e)
			}
			if len(sets) == 0 {
				t.Fatal("no procedure results")
			}
			last := sets[len(sets)-1]
			row, e := last.Row(0)
			if e != nil {
				t.Fatal(e)
			}
			outputOK := false
			for _, v := range row {
				if v.Text == "42" {
					outputOK = true
				}
			}
			if !outputOK {
				t.Fatalf("missing output 42: %#v", row)
			}
			if engine == "sqlserver" {
				if len(sets) != 3 || row[len(row)-1].Text != "9" {
					t.Fatalf("result/return status mismatch: %d %#v", len(sets), row)
				}
			}
			if engine == "mysql" && len(sets) != 3 {
				t.Fatalf("missing mysql result sets: %d", len(sets))
			}
			if engine == "mysql" || engine == "sqlserver" {
				secondValue := "42"
				if engine == "sqlserver" {
					secondValue = "7"
				}
				for i, expected := range []struct{ column, value string }{{"first_value", "41"}, {"second_value", secondValue}} {
					set := sets[i]
					if len(set.Columns) != 1 || set.Columns[0] != expected.column {
						t.Fatalf("result set %d aliases: got %v, want %s", i+1, set.Columns, expected.column)
					}
					values, err := set.Row(0)
					if err != nil || len(values) != 1 || values[0].Null || values[0].Text != expected.value {
						t.Fatalf("result set %d values: got %#v (%v), want %s", i+1, values, err, expected.value)
					}
				}
			}
			// Read and reapply the existing routine using its engine's replacement strategy.
			plan, e := PrepareDefinition(a, &o, definition)
			if e != nil {
				t.Fatal(e)
			}
			for _, st := range plan {
				if _, e = s.Conn.ExecContext(ctx, st.SQL); e != nil {
					t.Fatal("reapply:", e)
				}
			}
			// Ordinary scripts and affected-row reporting must remain usable afterward.
			setsBefore := len(sets)
			if e = s.Run(ctx, []Bound{{SQL: "SELECT 1 AS value"}, {SQL: "SELECT NULL AS empty_value"}}, emit); e != nil {
				t.Fatal(e)
			}
			if len(sets) != setsBefore+2 {
				t.Fatal("script result sets missing")
			}
			slow := "SELECT pg_sleep(10)"
			if engine == "mysql" {
				slow = "SELECT SLEEP(10)"
			}
			if engine == "sqlserver" {
				slow = "WAITFOR DELAY '00:00:10'; SELECT 1"
			}
			short, stop := context.WithTimeout(ctx, 100*time.Millisecond)
			defer stop()
			if e = s.Run(short, []Bound{{SQL: slow}}, emit); e == nil {
				t.Fatal("server query cancellation ignored")
			}
		})
	}
}
