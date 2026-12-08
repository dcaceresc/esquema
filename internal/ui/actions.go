package ui

import (
	"context"
	"fmt"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"os"
	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/db"
	"github.com/dcaceresc/esquema/internal/history"
	"strings"
)

func (u *UI) saveFile() {
	u.saveSQLFile(false)
}

func (u *UI) saveFileAs() {
	u.saveSQLFile(true)
}

func (u *UI) openFile() {
	t := u.active()
	if u.afterEditorInput(t, u.openFile) {
		return
	}
	u.pickSQLFile(t.Path, false, func(path string) {
		open := func() {
			info, e := os.Stat(path)
			if e != nil {
				u.message(e.Error())
				return
			}
			if info.Size() > 8*1024*1024 {
				u.message(u.tr("Editor file limit is 8 MiB"))
				return
			}
			b, e := os.ReadFile(path)
			if e != nil {
				u.message(e.Error())
				return
			}
			raw := string(b)
			text := strings.ReplaceAll(raw, "\r\n", "\n")
			if err := t.replaceDocument(text); err != nil {
				u.message(err.Error())
				return
			}
			t.Path, t.Saved, t.fileCRLF = path, text, usesCRLF(raw)
			u.scheduleWorkspaceCheckpoint()
			t.Object = nil
			t.definitionMoved = false
			u.refreshBars()
		}
		if t.Editor.Area.GetText() != t.Saved {
			u.confirm(u.tr("Replace unsaved SQL?"), open)
		} else {
			open()
		}
	})
}
func usesCRLF(text string) bool {
	pairs := strings.Count(text, "\r\n")
	return pairs > 0 && pairs == strings.Count(text, "\n")
}

func (u *UI) showHistory() {
	if !u.cfg.History {
		u.confirm(u.tr("Enable local SQL history? Statements may contain sensitive literals."), func() {
			next := u.cfg
			next.History = true
			if e := config.Save(u.configPath, next); e != nil {
				u.message(e.Error())
				return
			}
			u.cfg = next
			u.showHistory()
		})
		return
	}
	t, dialog := u.active(), u.dialogRevision
	path, turn := u.historyPath(), u.reserveHistory()
	u.wg.Add(1)
	go func() {
		defer u.wg.Done()
		var entries []history.Entry
		err := turn(u.ctx, func() error {
			var err error
			entries, err = history.LoadContext(u.ctx, path)
			return err
		})
		u.post(func() {
			if u.closing || u.workspaceSaving || !u.cfg.History || !u.canPresent(t, dialog) {
				return
			}
			if err != nil {
				u.message(err.Error())
				return
			}
			u.showHistoryEntries(entries)
		})
	}()
}

func (u *UI) showHistoryEntries(entries []history.Entry) {
	l := tview.NewList()
	l.SetBorder(true).SetTitle(u.tr(" History · Enter loads SQL into current tab "))
	l.AddItem("Clear history", "", 'd', func() {
		u.confirm(u.tr("Delete all local SQL history?"), func() {
			t, path, turn := u.active(), u.historyPath(), u.reserveHistory()
			u.wg.Add(1)
			go func() {
				defer u.wg.Done()
				err := turn(u.ctx, func() error { return history.ClearContext(u.ctx, path) })
				u.post(func() {
					if !u.closing && err != nil && u.active() == t {
						u.message(err.Error())
					}
				})
			}()
		})
	})
	l.AddItem("Disable history", "", 'x', func() {
		next := u.cfg
		next.History = false
		if e := config.Save(u.configPath, next); e != nil {
			u.message(e.Error())
			return
		}
		u.cfg = next
		u.dismiss()
	})
	for i := len(entries) - 1; i >= 0; i-- {
		entry := entries[i]
		summary := strings.ReplaceAll(entry.SQL, "\n", " ")
		if len(summary) > 100 {
			summary = summary[:100] + "…"
		}
		l.AddItem(entry.At.Format("01-02 15:04")+" · "+entry.Profile+" / "+entry.Database, summary, 0, func() {
			u.dismiss()
			t := u.active()
			load := func() {
				if err := t.replaceDocument(entry.SQL); err != nil {
					u.message(err.Error())
					return
				}
				t.Path = ""
				u.scheduleWorkspaceCheckpoint()
				t.Object = nil
				t.definitionMoved = false
				u.refreshBars()
			}
			if t.Editor.Area.GetText() != t.Saved {
				u.confirm(u.tr("Replace unsaved SQL with history entry?"), load)
			} else {
				load()
			}
		})
	}
	u.popup(l, 110, 28)
}
func (u *UI) template() {
	t := u.active()
	if u.afterEditorInput(t, u.template) {
		return
	}
	if t.SelectingDatabase {
		u.message(u.tr("Choose a database first (F3)"))
		return
	}
	if t.Session == nil {
		u.message(u.tr("Connect first"))
		return
	}
	if t.Profile.Engine == "mysql" && t.currentDatabase() == "" {
		u.message(u.tr("Choose a database with F3 first"))
		return
	}
	u.prompt(u.tr("New procedure name (unqualified)"), "new_procedure", false, func(name string) {
		if name == "" {
			return
		}
		a := t.Session.Adapter
		schema := "public"
		if a.Engine() == "sqlserver" {
			schema = "dbo"
		}
		if a.Engine() == "mysql" {
			schema = t.currentDatabase()
		}
		q := a.Quote(schema) + "." + a.Quote(name)
		text := ""
		switch a.Engine() {
		case "sqlserver":
			text = "CREATE PROCEDURE " + q + "\n    @value int\nAS\nBEGIN\n    SET NOCOUNT ON;\n    SELECT @value AS value;\nEND;"
		case "mysql":
			text = "CREATE PROCEDURE " + q + "(IN p_value INT)\nBEGIN\n    SELECT p_value AS value;\nEND"
		default:
			text = "CREATE OR REPLACE PROCEDURE " + q + "(IN p_value integer)\nLANGUAGE plpgsql\nAS $body$\nBEGIN\n    RAISE NOTICE 'value: %', p_value;\nEND;\n$body$;"
		}
		load := func() {
			if err := t.replaceDocument(text); err != nil {
				u.message(err.Error())
				return
			}
			t.Path = ""
			t.Saved = ""
			u.scheduleWorkspaceCheckpoint()
			t.Object = nil
			t.definitionMoved = false
			u.refreshBars()
		}
		if t.Editor.Area.GetText() != t.Saved {
			u.confirm(u.tr("Replace unsaved SQL with template?"), load)
		} else {
			load()
		}
	})
}
func (u *UI) applyDefinition() {
	t := u.active()
	if u.afterEditorInput(t, u.applyDefinition) || !u.editorReady(t) {
		return
	}
	if t.SelectingDatabase {
		u.message(u.tr("Choose a database first (F3)"))
		return
	}
	if t.Session == nil {
		u.message(u.tr("Connect first"))
		return
	}
	if t.Busy {
		u.message(u.tr("Session busy"))
		return
	}
	text := t.Editor.Area.GetText()
	session, revision := t.Session, t.documentRevision
	if t.definitionMoved || (session.InitialContext.Known && !t.SessionContext.Known) {
		u.message(u.tr("Definition destination changed; reopen the definition before applying"))
		return
	}
	plan, e := db.PrepareDefinition(session.Adapter, t.Object, text)
	if e != nil {
		u.message(e.Error())
		return
	}
	preview := u.tr("Destination") + ": " + tview.Escape(u.executionDestination(t)) + "\n\nCHANGES\n" + changeBlock(t.Original, text) + "\n\nSQL TO EXECUTE\n"
	for _, st := range plan {
		preview += st.SQL + "\n\n"
	}
	if t.Profile.Engine == "mysql" && len(plan) > 1 {
		preview = "MYSQL: DROP + CREATE is not atomic. If CREATE fails, the routine remains absent. Grants may need to be restored.\n\n" + preview
	}
	if t.Profile.Engine == "postgres" && t.Object != nil && t.Object.Kind != "view" {
		preview = "POSTGRESQL: changing input argument types creates another overload; the original remains.\n\n" + preview
	}
	v := tview.NewTextView().SetText(preview).SetScrollable(true).SetWrap(false)
	v.SetBorder(true).SetTitle(u.tr(" Review definition · scroll / Tab to buttons "))
	buttons := tview.NewForm().AddButton(u.tr("Cancel"), u.dismiss).AddButton(u.tr("Apply to server"), func() {
		u.dismiss()
		if u.active() != t || t.Session != session || t.documentRevision != revision {
			u.message(u.tr("Destination changed; review SQL and execute again"))
			return
		}
		u.run(t, text, func(ctx context.Context, emit func(db.Event)) error {
			return session.RunDefinition(ctx, plan, emit)
		}, func() {
			if t.documentRevision == revision {
				t.Original = text
			}
			u.refreshCatalogTab(t)
		})
	})
	panel := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(v, 0, 1, true).AddItem(buttons, 3, 0, false)
	panel.SetInputCapture(func(k *tcell.EventKey) *tcell.EventKey {
		if k.Key() == tcell.KeyTab {
			if u.app.GetFocus() == v {
				u.app.SetFocus(buttons)
				return nil
			} else if _, button := buttons.GetFocusedItemIndex(); button == 1 {
				u.app.SetFocus(v)
				return nil
			}
		}
		if k.Key() == tcell.KeyBacktab {
			if _, button := buttons.GetFocusedItemIndex(); button == 0 {
				u.app.SetFocus(v)
				return nil
			}
		}
		return k
	})
	u.popup(panel, 115, 32)
}

// Display a compact, exact contiguous replacement, preserving surrounding lines.
func changeBlock(old, new string) string {
	a, b := strings.Split(old, "\n"), strings.Split(new, "\n")
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	endA, endB := len(a), len(b)
	for endA > start && endB > start && a[endA-1] == b[endB-1] {
		endA--
		endB--
	}
	if start == endA && start == endB {
		return "(no textual changes)"
	}
	var s strings.Builder
	fmt.Fprintf(&s, "@@ old line %d, new line %d @@\n", start+1, start+1)
	for _, line := range a[start:endA] {
		s.WriteString("- " + line + "\n")
	}
	for _, line := range b[start:endB] {
		s.WriteString("+ " + line + "\n")
	}
	return s.String()
}
