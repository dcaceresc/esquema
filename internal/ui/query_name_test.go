package ui

import (
	"testing"

	"github.com/dcaceresc/esquema/internal/db"
)

// La pestaña de una definición muestra solo esquema.nombre.sql: la firma con
// parámetros y la marca de definición no caben ni aportan en la barra.
func TestQueryNameUsesSchemaNameForDefinitions(t *testing.T) {
	u := &UI{}
	for _, tc := range []struct {
		name   string
		object *db.Object
		path   string
		want   string
	}{
		{"routine with signature", &db.Object{Kind: "procedure", Schema: "sales", Name: "refresh orders", Signature: "@since date, @until date"}, "", "sales.refresh orders.sql"},
		{"table without signature", &db.Object{Kind: "table", Schema: "dbo", Name: "orders"}, "", "dbo.orders.sql"},
		{"object without schema", &db.Object{Kind: "view", Schema: "", Name: "recent"}, "", "recent.sql"},
		{"saved path wins", &db.Object{Kind: "table", Schema: "dbo", Name: "orders"}, "queries/orders.sql", "orders.sql"},
	} {
		tab := &Tab{Object: tc.object, Path: tc.path}
		u.tabs = []*Tab{tab}
		if got := u.queryName(tab); got != tc.want {
			t.Errorf("%s: queryName=%q, want %q", tc.name, got, tc.want)
		}
	}
	empty := &Tab{}
	u.tabs = []*Tab{empty}
	if got := u.queryName(empty); got != "Query 1" {
		t.Errorf("plain tab queryName=%q", got)
	}
}
