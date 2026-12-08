package completion

import (
	"slices"
	"strings"
	"testing"

	"github.com/dcaceresc/esquema/internal/db"
)

func TestScopedColumnSuggestions(t *testing.T) {
	customers := db.Object{Schema: "public", Name: "customers", Kind: "table", ID: "1"}
	orders := db.Object{Schema: "public", Name: "orders", Kind: "table", ID: "2"}
	catalog := []db.Object{customers, orders}
	columns := map[db.Object][]string{
		customers: {"customer_id", "customer_name"},
		orders:    {"order_id", "total"},
	}
	for _, tc := range []struct {
		name, engine, sql string
		want              []string
	}{
		{"cte", "postgres", "WITH active AS (SELECT customer_id FROM customers) SELECT a.| FROM active a", []string{"customer_id"}},
		{"cte column list", "sqlserver", "WITH active([ID Nuevo]) AS (SELECT customer_id FROM customers) SELECT a.| FROM active a", []string{"ID Nuevo"}},
		{"chained cte", "postgres", "WITH a AS (SELECT customer_id FROM customers), b AS (SELECT x.* FROM a x) SELECT b.| FROM b", []string{"customer_id"}},
		{"recursive column list", "postgres", "WITH RECURSIVE n(id) AS (SELECT 1 UNION ALL SELECT n.| FROM n) SELECT * FROM n", []string{"id"}},
		{"cte shadows a catalog table", "postgres", "WITH orders AS (SELECT customer_id AS only_here FROM customers) SELECT orders.| FROM orders", []string{"only_here"}},
		{"qualified table bypasses cte", "postgres", "WITH orders AS (SELECT 1 AS id) SELECT o.| FROM public.orders o", []string{"order_id", "total"}},
		{"nonrecursive body sees real table", "postgres", "WITH orders AS (SELECT o.| FROM orders o) SELECT * FROM orders", []string{"order_id", "total"}},
		{"derived projection", "mysql", "SELECT d.| FROM (SELECT customer_id, COUNT(*) AS n FROM customers GROUP BY customer_id) AS d", []string{"customer_id", "n"}},
		{"derived column list", "postgres", "SELECT d.| FROM (SELECT 1, 2) AS d(first, second)", []string{"first", "second"}},
		{"unclosed outer parenthesis", "postgres", "SELECT * FROM (SELECT q.| FROM orders q", []string{"order_id", "total"}},
		{"inner alias shadows outer", "postgres", "SELECT * FROM customers x WHERE EXISTS (SELECT x.| FROM orders x)", []string{"order_id", "total"}},
		{"inner alias not visible outside", "sqlserver", "SELECT x.| FROM customers x WHERE EXISTS (SELECT 1 FROM orders x)", []string{"customer_id", "customer_name"}},
		{"correlated reference", "postgres", "SELECT * FROM customers c WHERE EXISTS (SELECT c.| FROM orders o)", []string{"customer_id", "customer_name"}},
		{"nonlateral from is isolated", "postgres", "SELECT * FROM customers c JOIN (SELECT c.|) d ON true", nil},
		{"lateral from can correlate", "postgres", "SELECT * FROM customers c CROSS JOIN LATERAL (SELECT c.|) d", []string{"customer_id", "customer_name"}},
		{"alias in another statement", "postgres", "SELECT * FROM customers x; SELECT x.| FROM orders x", []string{"order_id", "total"}},
		{"alias in another batch", "sqlserver", "SELECT * FROM customers x\nGO 2 -- next batch\nSELECT x.| FROM orders x", []string{"order_id", "total"}},
		{"alias in another union branch", "postgres", "SELECT * FROM customers x UNION SELECT x.| FROM orders x", []string{"order_id", "total"}},
		{"quoted postgres alias", "postgres", `SELECT "A".| FROM customers AS "A" JOIN orders AS a ON true`, []string{"customer_id", "customer_name"}},
		{"postgres unquoted alias folds", "postgres", `SELECT A.| FROM customers AS "A" JOIN orders AS a ON true`, []string{"order_id", "total"}},
		{"unqualified columns from comma join", "mysql", "SELECT | FROM customers c, orders o", []string{"customer_id", "customer_name", "order_id", "total"}},
		{"outer derived star", "postgres", "SELECT d.| FROM (SELECT o.* FROM orders o JOIN customers c ON true) d", []string{"order_id", "total"}},
		{"nested cte shadows outer cte", "postgres", "WITH t AS (SELECT 1 AS outer_id) SELECT * FROM (WITH t AS (SELECT 1 AS inner_id) SELECT t.| FROM t) d", []string{"inner_id"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := analyzeMarker(tc.sql, tc.engine)
			var got []string
			for _, item := range Suggestions(ctx, db.NewAdapter(tc.engine), catalog, columns) {
				if strings.HasPrefix(item.Detail, "column ·") {
					got = append(got, item.Name)
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Errorf("column suggestions = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestScopedSourcesOnlyLoadRequiredCatalogColumns(t *testing.T) {
	orders := db.Object{Schema: "public", Name: "orders", Kind: "table"}
	customers := db.Object{Schema: "public", Name: "customers", Kind: "table"}
	catalog := []db.Object{orders, customers}
	for _, tc := range []struct {
		sql  string
		want []db.Object
	}{
		{"WITH a AS (SELECT id FROM customers) SELECT a.| FROM a", nil},
		{"WITH a AS (SELECT o.* FROM orders o JOIN customers c ON true) SELECT a.| FROM a", []db.Object{orders}},
		{"SELECT x.| FROM customers x WHERE EXISTS (SELECT 1 FROM orders x)", []db.Object{customers}},
	} {
		ctx := analyzeMarker(tc.sql, "postgres")
		if got := ColumnSources(ctx, catalog); !slices.Equal(got, tc.want) {
			t.Errorf("%s: metadata dependencies = %v, want %v", tc.sql, got, tc.want)
		}
	}
}

func TestCTEIsSuggestedInFromClause(t *testing.T) {
	ctx := analyzeMarker("WITH current_orders AS (SELECT 1 AS id) SELECT * FROM curr|", "postgres")
	items := Suggestions(ctx, db.NewAdapter("postgres"), nil, nil)
	if len(items) != 1 || items[0].Text != `"current_orders"` {
		t.Fatalf("expected a local CTE name, got %+v", items)
	}
}

func TestProjectionDoesNotInventNamesForExpressions(t *testing.T) {
	ctx := analyzeMarker("SELECT d.| FROM (SELECT NOT enabled, price + tax, $1, NULL, CAST(1 AS integer) AS known FROM t) d", "postgres")
	items := Suggestions(ctx, db.NewAdapter("postgres"), nil, nil)
	if len(items) != 1 || items[0].Name != "known" {
		t.Fatalf("inferred names for unaliased expressions: %+v", items)
	}
}

func TestScopeIgnoresDistinctFromOperator(t *testing.T) {
	ctx := analyzeMarker("SELECT | FROM customers c WHERE c.id IS DISTINCT FROM orders", "postgres")
	customers := db.Object{Kind: "table", Schema: "public", Name: "customers"}
	orders := db.Object{Kind: "table", Schema: "public", Name: "orders"}
	if got := ColumnSources(ctx, []db.Object{customers, orders}); !slices.Equal(got, []db.Object{customers}) {
		t.Fatalf("predicate FROM became a source: %+v", got)
	}
}

func FuzzScopedCompletion(f *testing.F) {
	for _, sql := range []string{
		"WITH a(id) AS (SELECT 1) SELECT a. FROM a",
		"SELECT d. FROM (SELECT t.*, CAST(1 AS int) AS n FROM public.t t) d",
		"SELECT * FROM t WHERE EXISTS (SELECT (COALESCE((SELECT",
		"SELECT x. FROM [my.schema].[t] x\nGO 2\nSELECT x. FROM #local x",
		"WITH RECURSIVE a AS (SELECT * FROM a), b AS (SELECT * FROM a) SELECT b. FROM b",
		"SELECT \"quoted\", '$tag$', `my.col` FROM t",
	} {
		f.Add(sql, len(sql)/2, uint8(0))
		f.Add(sql, len(sql), uint8(1))
	}
	f.Fuzz(func(t *testing.T, sql string, cursor int, choice uint8) {
		if len(sql) > 32*1024 {
			t.Skip("fuzz input exceeds the test budget")
		}
		engines := []string{"postgres", "mysql", "sqlserver"}
		engine := engines[int(choice)%len(engines)]
		table := db.Object{Kind: "table", Schema: "public", Name: "t"}
		ctx := Analyze(sql, cursor, engine)
		if ctx.Start < 0 || ctx.Start > ctx.End || ctx.End > len(sql) {
			t.Fatalf("invalid replacement range [%d,%d) for input of length %d", ctx.Start, ctx.End, len(sql))
		}
		catalog := []db.Object{table}
		_ = ColumnSources(ctx, catalog)
		_ = Suggestions(ctx, db.NewAdapter(engine), catalog, map[db.Object][]string{table: {"id"}})
	})
}

func TestCatalogResolutionForQualifiedDatabase(t *testing.T) {
	orders := db.Object{Schema: "public", Name: "orders", Kind: "table"}
	columns := map[db.Object][]string{orders: {"id"}}
	for _, tc := range []struct {
		sql  string
		want int
	}{
		{"SELECT o.| FROM app.public.orders o", 1},
		{"SELECT o.| FROM app..orders o", 1},
		{"SELECT o.| FROM foreign_db.public.orders o", 0},
	} {
		before, after, _ := strings.Cut(tc.sql, "|")
		ctx := AnalyzeInDatabase(before+after, len(before), "sqlserver", "app")
		if got := Suggestions(ctx, db.NewAdapter("sqlserver"), []db.Object{orders}, columns); len(got) != tc.want {
			t.Errorf("%s: got %+v, want %d suggestions", tc.sql, got, tc.want)
		}
	}
}
