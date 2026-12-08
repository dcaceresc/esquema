package ui

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/dcaceresc/esquema/internal/completion"
)

func (u *UI) goToDefinition() {
	source := u.active()
	if u.afterEditorInput(source, u.goToDefinition) {
		return
	}
	if source.Session == nil || source.SelectingDatabase {
		u.message(u.tr("Connect first"))
		return
	}
	if !u.editorReady(source) {
		return
	}
	profile, password := source.Session.Profile, source.Password
	if source.Session.InitialContext.Known {
		profile.Database = source.currentDatabase()
	}
	matches := completion.DefinitionsAt(source.Editor.Area.GetText(), source.Editor.Cursor(), source.Editor.Mode == "INSERT", source.Session.Adapter.Engine(), profile.Database, source.Catalog)
	switch len(matches) {
	case 0:
		u.message(u.tr("No catalog definition at the cursor"))
		return
	case 1:
	default:
		u.message(u.tr("Multiple definitions match; use a schema-qualified name"))
		return
	}

	o := matches[0]
	catalog := slices.Clone(source.Catalog)
	u.newTab(nil)
	target := u.active()
	revision := target.documentRevision
	target.Profile, target.Password = profile, password
	u.taskWithDiscard(target, "Read definition", func(operation context.Context) (func() bool, func(), error) {
		ctx, cancel := context.WithTimeout(operation, 30*time.Second)
		defer cancel()
		session, err := u.openSession(ctx, profile, password)
		if err != nil {
			return nil, nil, err
		}
		text, err := session.Adapter.Definition(ctx, session.Conn, o)
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			session.Close()
			return nil, nil, err
		}
		text = strings.ReplaceAll(text, "\r\n", "\n")
		return func() bool {
			if err := operation.Err(); err != nil {
				target.Status = err.Error()
				return false
			}
			if err := target.Editor.Err(); err != nil {
				target.Status = err.Error()
				return false
			}
			if target.editorInputBusy || target.documentRevision != revision || target.Path != "" {
				target.Status = u.tr("Definition not opened because the new tab was edited")
				return false
			}
			if err := target.Editor.SetText(text); err != nil {
				target.Status = err.Error()
				return false
			}
			target.Session = session
			target.Profile = session.Profile
			target.SessionContext = session.InitialContext
			target.Catalog = catalog
			target.Saved, target.Original = text, text
			u.scheduleWorkspaceCheckpoint()
			if o.Kind != "table" {
				target.Object = &o
			}
			target.Status += " · " + o.Label()
			if u.active() == target {
				u.filterObjects()
			}
			return true
		}, session.Close, nil
	})
}
