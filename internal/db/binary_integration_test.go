package db

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/dcaceresc/esquema/internal/result"
)

func TestIntegrationBinaryResults(t *testing.T) {
	for _, tc := range []struct{ engine, sql string }{
		{"sqlserver", `SELECT CAST(0xdeadbeef AS varbinary(10)), CAST(0x616263 AS binary(3)), CAST(0x AS varbinary(10)), CAST(NULL AS varbinary(10)), CAST(N'café' AS nvarchar(12)), CAST(42.50 AS decimal(10,2))`},
		{"mysql", `SELECT UNHEX('deadbeef'), CAST('abc' AS BINARY), UNHEX(''), CAST(NULL AS BINARY), CAST('café' AS CHAR CHARACTER SET utf8mb4), CAST(42.50 AS decimal(10,2))`},
		{"postgres", `SELECT decode('deadbeef','hex'), decode('616263','hex'), decode('','hex'), NULL::bytea, 'café'::text, 42.50::numeric(10,2)`},
	} {
		t.Run(tc.engine, func(t *testing.T) {
			profile, password := integrationProfile(t, tc.engine)
			ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
			defer stop()
			session, err := Connect(ctx, profile, password)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			var stores []*result.Store
			defer func() {
				for _, store := range stores {
					store.Close()
				}
			}()
			err = session.Run(ctx, []Bound{{SQL: tc.sql}}, func(event Event) {
				if event.Store != nil {
					stores = append(stores, event.Store)
				}
			})
			if err != nil || len(stores) != 1 {
				t.Fatalf("query returned %d sets: %v", len(stores), err)
			}
			row, err := stores[0].Row(0)
			if err != nil || len(row) != 6 {
				t.Fatalf("query returned %d columns: %v", len(row), err)
			}
			for col, want := range [][]byte{{0xde, 0xad, 0xbe, 0xef}, []byte("abc"), {}} {
				if got := row[col]; got.Null || got.Binary == nil || !bytes.Equal(*got.Binary, want) {
					t.Errorf("column %d = %+v, want binary %x", col, got, want)
				}
			}
			if !row[3].Null || row[3].Binary != nil || row[4].Text != "café" || row[4].Binary != nil || row[5].Text != "42.50" || row[5].Binary != nil {
				t.Errorf("NULL, Unicode or decimal changed: %+v", row[3:])
			}
		})
	}
}
