package ui

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/db"
)

type completionLookupAdapter struct {
	db.Adapter
	lookup func(context.Context, db.Object) ([]string, error)
}

func (a completionLookupAdapter) Columns(ctx context.Context, _ *sql.Conn, object db.Object) ([]string, error) {
	return a.lookup(ctx, object)
}

func setCompletionQuery(u *UI, tab *Tab, prefix, suffix string) {
	u.app.SetFocus(tab.Editor.Area)
	_ = tab.Editor.SetText(prefix + suffix)
	tab.Editor.Area.Select(len(prefix), len(prefix))
	u.complete()
}

func TestIntelliSenseColumnLookupRetriesAfterFailure(t *testing.T) {
	u := runningUI(t, config.Config{})
	object := db.Object{Schema: "public", Name: "customers", Kind: "table"}
	calls := make(chan db.Object, 4)
	results := make(chan error, 2)
	results <- errors.New("temporary failure")
	results <- nil
	var tab *Tab
	u.app.QueueUpdate(func() {
		tab = u.active()
		tab.Catalog = []db.Object{object}
		tab.Profile.Engine = "postgres"
		tab.Session = &db.Session{Adapter: completionLookupAdapter{
			Adapter: db.NewAdapter("postgres"),
			lookup: func(ctx context.Context, o db.Object) ([]string, error) {
				calls <- o
				select {
				case err := <-results:
					return []string{"name"}, err
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			},
		}}
		setCompletionQuery(u, tab, "SELECT c.na", " FROM public.customers c")
	})
	waitUI(t, u, func() bool { return !tab.Busy })
	u.app.QueueUpdate(func() {
		if _, ok := tab.Columns[object]; ok || u.suggestions != nil || len(calls) != 1 {
			t.Error("failed lookup was cached, displayed, or immediately retried")
		}
		u.complete()
	})
	waitUI(t, u, func() bool { return !tab.Busy })
	u.app.QueueUpdate(func() {
		if len(calls) != 2 || len(tab.Columns[object]) != 1 || u.suggestions == nil || u.suggestions.Items[0].Text != `"name"` {
			t.Error("explicit retry did not recover the column completion")
		}
	})
}

func TestIntelliSenseLateLookupUsesLatestRequest(t *testing.T) {
	u := runningUI(t, config.Config{})
	first := db.Object{Schema: "public", Name: "customers", Kind: "table"}
	second := db.Object{Schema: "public", Name: "orders", Kind: "table"}
	started := make(chan db.Object, 4)
	release := make(chan struct{})
	var tab *Tab
	u.app.QueueUpdate(func() {
		tab = u.active()
		tab.Catalog = []db.Object{first, second}
		tab.Profile.Engine = "postgres"
		tab.Session = &db.Session{Adapter: completionLookupAdapter{
			Adapter: db.NewAdapter("postgres"),
			lookup: func(ctx context.Context, o db.Object) ([]string, error) {
				started <- o
				if o == first {
					select {
					case <-release:
						return []string{"customer_id"}, nil
					case <-ctx.Done():
						return nil, ctx.Err()
					}
				}
				return []string{"order_id"}, nil
			},
		}}
		setCompletionQuery(u, tab, "SELECT c.", " FROM public.customers c JOIN public.orders o ON true")
	})
	select {
	case got := <-started:
		if got != first {
			t.Fatalf("qualified lookup requested %v, want %v", got, first)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("column lookup did not start")
	}
	u.app.QueueUpdate(func() {
		setCompletionQuery(u, tab, "SELECT o.", " FROM public.customers c JOIN public.orders o ON true")
		close(release)
	})
	waitUI(t, u, func() bool { return !tab.Busy && u.suggestions != nil })
	u.app.QueueUpdate(func() {
		if state := u.suggestions; len(state.Items) != 1 || state.Items[0].Name != "order_id" || state.Context.Qualifier[0] != "o" {
			t.Errorf("previous request replaced the current popup: %+v", state.Items)
		}
	})
}

func TestIntelliSenseDiscardsColumnsAfterCatalogInvalidation(t *testing.T) {
	u := runningUI(t, config.Config{})
	object := db.Object{Schema: "public", Name: "customers", Kind: "table"}
	release := make(chan struct{})
	var tab *Tab
	u.app.QueueUpdate(func() {
		tab = u.active()
		tab.Catalog = []db.Object{object}
		tab.Session = &db.Session{Adapter: completionLookupAdapter{
			Adapter: db.NewAdapter("postgres"),
			lookup: func(ctx context.Context, _ db.Object) ([]string, error) {
				select {
				case <-release:
					return []string{"previous_column"}, nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			},
		}}
		setCompletionQuery(u, tab, "SELECT c.", " FROM public.customers c")
		u.invalidateColumnCache(tab)
		close(release)
	})
	waitUI(t, u, func() bool { return !tab.Busy })
	u.app.QueueUpdate(func() {
		if len(tab.Columns) != 0 || u.suggestions != nil {
			t.Error("obsolete catalog metadata was applied")
		}
	})
}

func TestAutomaticSuggestionsWaitForLatestEdit(t *testing.T) {
	u := runningUI(t, config.Config{})
	u.app.QueueUpdate(func() {
		u.running = true
		tab := u.active()
		u.app.SetFocus(tab.Editor.Area)
		_ = tab.Editor.SetText("SE")
		tab.Editor.Mode = "INSERT"
		tab.Editor.Area.Select(2, 2)
		u.updateSuggestions(false)
		original := u.suggestionRequest
		_ = tab.Editor.SetText("WHER")
		tab.Editor.Mode = "INSERT"
		tab.Editor.Area.Select(4, 4)
		u.updateSuggestions(false)
		if original == nil || u.suggestionRequest == original || u.suggestionTimer == nil || u.suggestions != nil {
			t.Error("automatic completion did not defer and replace the earlier request")
		}
	})
	waitUI(t, u, func() bool { return u.suggestions != nil })
	u.app.QueueUpdate(func() {
		if state := u.suggestions; state.Context.Prefix != "WHER" || state.Items[0].Text != "WHERE" {
			t.Errorf("automatic popup rendered the earlier document: %q %+v", state.Context.Prefix, state.Items)
		}
	})
}

func TestManualSuggestionsBypassAndCancelAutomaticDelay(t *testing.T) {
	u := runningUI(t, config.Config{})
	u.app.QueueUpdate(func() {
		u.running = true
		tab := u.active()
		u.app.SetFocus(tab.Editor.Area)
		_ = tab.Editor.SetText("SE")
		tab.Editor.Mode = "INSERT"
		tab.Editor.Area.Select(2, 2)
		u.updateSuggestions(false)
		if u.suggestionTimer == nil {
			t.Error("automatic completion did not schedule a delay")
		}
		u.complete()
		if u.suggestionTimer != nil || u.suggestionRequest == nil || !u.suggestionRequest.explicit {
			t.Error("manual completion did not bypass the automatic delay")
		}
	})
	waitUI(t, u, func() bool { return u.suggestions != nil })
	u.app.QueueUpdate(func() {
		u.updateSuggestions(false)
		u.suggestionKey(tcell.NewEventKey(tcell.KeyEscape, 0, 0))
		if u.suggestionTimer != nil || u.suggestionRequest != nil {
			t.Error("Escape left an automatic completion pending")
		}
	})
}

func TestIntelliSenseLoadsOnlyTheCatalogDependencyOfADerivedWildcard(t *testing.T) {
	u := runningUI(t, config.Config{})
	customers := db.Object{Schema: "public", Name: "customers", Kind: "table"}
	orders := db.Object{Schema: "public", Name: "orders", Kind: "table"}
	requests := make(chan db.Object, 4)
	var tab *Tab
	u.app.QueueUpdate(func() {
		tab = u.active()
		tab.Profile.Engine = "postgres"
		tab.Catalog = []db.Object{customers, orders}
		tab.Session = &db.Session{Adapter: completionLookupAdapter{
			Adapter: db.NewAdapter("postgres"),
			lookup: func(_ context.Context, object db.Object) ([]string, error) {
				requests <- object
				return []string{"order_id"}, nil
			},
		}}
		setCompletionQuery(u, tab, "SELECT d.", " FROM (SELECT o.* FROM public.orders o JOIN public.customers c ON true) d")
	})
	waitUI(t, u, func() bool { return !tab.Busy && u.suggestions != nil })
	u.app.QueueUpdate(func() {
		if items := u.suggestions.Items; len(items) != 1 || items[0].Text != `"order_id"` {
			t.Errorf("unexpected completion for derived wildcard: %+v", items)
		}
	})
	if len(requests) != 1 || <-requests != orders {
		t.Fatal("metadata load did not target the projected table")
	}
}
