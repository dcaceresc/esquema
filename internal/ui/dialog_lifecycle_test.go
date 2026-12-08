package ui

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/db"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestSelectorDialogsDismissAndReopen(t *testing.T) {
	for _, selector := range []struct {
		name string
		open func(*UI)
	}{
		{"connections", func(u *UI) { dispatch(u, tcell.KeyF2, 0) }},
		{"themes", (*UI).chooseTheme},
		{"databases", func(u *UI) { dispatch(u, tcell.KeyF3, 0) }},
	} {
		for _, exit := range []string{"editor click", "objects click", "F4", "Escape", "Ctrl+C", "same selector"} {
			t.Run(selector.name+"/"+exit, func(t *testing.T) {
				u := runningUI(t, config.Config{})
				var mock sqlmock.Sqlmock
				if selector.name == "databases" {
					connDB, m, err := sqlmock.New()
					if err != nil {
						t.Fatal(err)
					}
					mock = m
					conn, err := connDB.Conn(context.Background())
					if err != nil {
						t.Fatal(err)
					}
					for range 2 {
						mock.ExpectQuery("SELECT name FROM sys.databases").WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("DEV"))
					}
					u.app.QueueUpdateDraw(func() {
						u.active().Session = &db.Session{DB: connDB, Conn: conn, Adapter: db.NewAdapter("sqlserver")}
					})
				}
				if exit == "objects click" {
					u.app.QueueUpdateDraw(func() { dispatch(u, tcell.KeyF4, 0) })
				}
				original := u.palette.ID
				u.app.QueueUpdateDraw(func() { selector.open(u) })
				waitUI(t, u, func() bool { return u.dialogContent != nil && !u.active().Busy })
				var previous tview.Primitive
				u.app.QueueUpdateDraw(func() {
					previous = u.dialogContent
					if selector.name == "themes" {
						currentThemeList(u).SetCurrentItem(1)
						if u.palette.ID == original {
							t.Error("theme preview fixture did not change theme")
						}
					}
					if exit == "editor click" || exit == "objects click" {
						target := tview.Primitive(u.active().Editor.Area)
						if exit == "objects click" {
							target = u.objects
						}
						x, y, _, _ := target.GetRect()
						event := tcell.NewEventMouse(x+2, y+2, tcell.Button1, 0)
						if u.dialogContains(x+2, y+2) {
							t.Error("fixture click is inside dialog")
						}
						for _, action := range []tview.MouseAction{tview.MouseLeftDown, tview.MouseLeftUp, tview.MouseLeftClick} {
							forward, forwardedAction := u.app.GetMouseCapture()(event, action)
							if forward != nil {
								u.pages.MouseHandler()(forwardedAction, forward, func(p tview.Primitive) { u.app.SetFocus(p) })
							}
						}
						if !target.HasFocus() {
							t.Error("clicked panel did not receive focus")
						}
					} else if exit == "same selector" {
						selector.open(u)
					} else {
						key := map[string]tcell.Key{"F4": tcell.KeyF4, "Escape": tcell.KeyEscape, "Ctrl+C": tcell.KeyCtrlC}[exit]
						dispatch(u, key, 0)
					}
					if exit != "same selector" {
						if name, _ := u.pages.GetFrontPage(); name != "main" || u.dialogContent != nil || u.closing {
							t.Error("dialog remained visible after cancellation")
						}
						if selector.name == "themes" && u.palette.ID != original {
							t.Error("theme preview not reverted")
						}
						selector.open(u)
					}
				})
				waitUI(t, u, func() bool { return u.dialogContent != nil && u.dialogContent != previous && !u.active().Busy })
				if mock != nil {
					if err := mock.ExpectationsWereMet(); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}
