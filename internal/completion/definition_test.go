package completion

import (
	"slices"
	"strings"
	"testing"

	"github.com/dcaceresc/esquema/internal/db"
)

func TestDefinitionsAtCatalogReference(t *testing.T) {
	orders := db.Object{Kind: "table", Schema: "dbo", Name: "orders"}
	view := db.Object{Kind: "view", Schema: "public", Name: "Daily.Orders"}
	for _, tc := range []struct {
		engine, query string
		insert        bool
		want          []db.Object
	}{
		{"sqlserver", "SELECT * FROM shop..|orders;", false, []db.Object{orders}},
		{"sqlserver", "SELECT * FROM other.dbo.|orders;", false, nil},
		{"sqlserver", "SELECT * FROM dbo.orders|;", true, []db.Object{orders}},
		{"postgres", `SELECT * FROM public."Daily.|Orders";`, false, []db.Object{view}},
		{"postgres", "WITH orders AS (SELECT 1 AS id) SELECT * FROM |orders;", false, nil},
		{"postgres", "WITH orders /* description */ AS (SELECT 1) SELECT * FROM |orders;", false, nil},
		{"postgres", "WITH orders AS (SELECT * FROM |orders) SELECT * FROM orders;", false, []db.Object{orders}},
		{"postgres", "WITH RECURSIVE orders AS (SELECT * FROM |orders) SELECT * FROM orders;", false, nil},
		{"postgres", "WITH one AS (SELECT 1), orders(id) AS (SELECT 2) SELECT * FROM |orders;", false, nil},
		{"postgres", "WITH orders AS (SELECT 1) SELECT * FROM dbo.|orders;", false, []db.Object{orders}},
		{"postgres", "WITH orders AS (SELECT 1) SELECT * FROM orders; SELECT * FROM |orders;", false, []db.Object{orders}},
		{"postgres", "SELECT '|orders'; -- orders", false, nil},
		{"postgres", "SELECT 1; -- |orders", false, nil},
	} {
		t.Run(tc.query, func(t *testing.T) {
			before, after, _ := strings.Cut(tc.query, "|")
			if got := DefinitionsAt(before+after, len(before), tc.insert, tc.engine, "shop", []db.Object{orders, view}); !slices.Equal(got, tc.want) {
				t.Errorf("matches = %v, want %v", got, tc.want)
			}
		})
	}
}
