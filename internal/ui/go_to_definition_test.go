package ui

import (
	"context"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/db"
)

func TestGoToDefinitionOpensIndependentTab(t *testing.T) {
	for _, tc := range []struct{ kind, query, ddl string }{
		{"table", "SELECT * FROM [sales].[order items]", "CREATE TABLE [sales].[order items] (id int);"},
		{"procedure", "EXEC [sales].[order items]", "CREATE PROCEDURE [sales].[order items] AS SELECT 1;"},
		{"function", "SELECT [sales].[order items]()", "CREATE FUNCTION [sales].[order items]() RETURNS int AS BEGIN RETURN 1 END;"},
		{"view", "SELECT * FROM [sales].[order items]", "CREATE VIEW [sales].[order items] AS SELECT 1 AS id;"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			u := runningNeovimUI(t)
			profile := config.Profile{Name: "dev", Engine: "sqlserver", Database: "orders"}
			o := db.Object{Kind: tc.kind, Schema: "sales", Name: "order items"}
			adapter := db.NewAdapter("sqlserver")
			session := &db.Session{Adapter: objectDefinitionAdapter{Adapter: adapter, text: tc.ddl + "\r\n"}, Profile: profile}
			var source *Tab
			u.app.QueueUpdateDraw(func() {
				source = u.active()
				source.Session = &db.Session{Adapter: adapter, Profile: profile}
				source.Profile, source.Password = profile, "test"
				source.Catalog = []db.Object{o, {Kind: tc.kind, Schema: "other", Name: o.Name}}
				u.openSession = func(_ context.Context, p config.Profile, password string) (*db.Session, error) {
					if p != profile || password != "test" {
						t.Error("definition used the wrong connection information")
					}
					return session, nil
				}
				if err := source.Editor.SetText(tc.query); err != nil {
					t.Error(err)
					return
				}
				pos := len(tc.query) - 7
				source.Editor.Area.Select(pos, pos)
				dispatchModified(u, tcell.KeyRune, '.', tcell.ModCtrl)
				if len(u.tabs) != 2 || u.active() == source {
					t.Error("shortcut did not open another tab")
				}
			})
			if t.Failed() {
				return
			}
			waitUI(t, u, func() bool { return !u.active().Busy })
			u.app.QueueUpdateDraw(func() {
				target, want := u.active(), tc.ddl+"\n"
				if target.Session != session || target.Profile != profile || target.Editor.Area.GetText() != want || target.Saved != want || target.Original != want || u.app.GetFocus() != target.Editor.Area {
					t.Errorf("definition tab was not initialized: SQL=%q, status=%q", target.Editor.Area.GetText(), target.Status)
				}
				if tc.kind == "table" && target.Object != nil || tc.kind != "table" && (target.Object == nil || *target.Object != o) {
					t.Errorf("unexpected editable object: %v", target.Object)
				}
				if source.Editor.Area.GetText() != tc.query || source.Saved != "" || source.Session == target.Session || source.Busy {
					t.Error("source tab changed")
				}
			})
		})
	}
}

func TestGoToDefinitionProtectsEditsWhileLoading(t *testing.T) {
	u := runningUI(t, config.Config{})
	ready := make(chan struct{})
	profile := config.Profile{Name: "dev", Engine: "sqlserver", Database: "orders"}
	var target *Tab
	u.app.QueueUpdateDraw(func() {
		source := u.active()
		adapter := db.NewAdapter("sqlserver")
		source.Session = &db.Session{Adapter: adapter, Profile: profile}
		source.Catalog = []db.Object{{Kind: "table", Schema: "dbo", Name: "orders"}}
		u.openSession = func(ctx context.Context, p config.Profile, _ string) (*db.Session, error) {
			select {
			case <-ready:
				return &db.Session{Adapter: objectDefinitionAdapter{Adapter: adapter, text: "CREATE TABLE dbo.orders (id int);"}, Profile: p}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if err := source.Editor.SetText("orders"); err != nil {
			t.Error(err)
			return
		}
		for _, cmd := range u.leaderGroups()['s'] {
			if cmd.Key == 'j' {
				cmd.Run()
				break
			}
		}
		if len(u.tabs) != 2 {
			t.Error("Space s j did not open another tab")
			return
		}
		target = u.active()
		if err := target.Editor.SetText("SELECT 42;"); err != nil {
			t.Error(err)
		}
		u.current = 0
		u.showTab()
	})
	close(ready)
	if t.Failed() {
		return
	}
	waitUI(t, u, func() bool { return !target.Busy })
	u.app.QueueUpdateDraw(func() {
		if u.active() == target || target.Editor.Area.GetText() != "SELECT 42;" || target.Saved != "" || target.Session != nil || target.Status != "Definition not opened because the new tab was edited" {
			t.Errorf("late definition changed an edited tab or took focus: %q", target.Status)
		}
	})
}

func TestGoToDefinitionDoesNotGuessOrInterceptPlainPeriod(t *testing.T) {
	u := New("", config.Config{})
	source := u.active()
	source.Session = &db.Session{Adapter: db.NewAdapter("postgres")}
	source.Catalog = []db.Object{{Kind: "table", Schema: "one", Name: "orders"}, {Kind: "view", Schema: "two", Name: "orders"}}
	if err := source.Editor.SetText("orders"); err != nil {
		t.Fatal(err)
	}
	source.Editor.Area.Select(2, 2)
	plain := tcell.NewEventKey(tcell.KeyRune, '.', 0)
	chord := tcell.NewEventKey(tcell.KeyRune, '.', tcell.ModCtrl)
	u.app.SetFocus(u.search)
	if u.key(chord) != chord {
		t.Fatal("shortcut intercepted outside editor")
	}
	u.app.SetFocus(source.Editor.Area)
	if u.key(plain) != plain {
		t.Fatal("plain period was intercepted")
	}
	if u.key(chord) != nil || len(u.tabs) != 1 || source.Status != "Multiple definitions match; use a schema-qualified name" || source.Editor.Area.GetText() != "orders" {
		t.Errorf("ambiguous reference should not open a tab: %q", source.Status)
	}
}
