package ui

import (
	"context"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/dcaceresc/esquema/internal/completion"
	"github.com/dcaceresc/esquema/internal/db"
	"time"
	"unicode/utf8"
)

const suggestionDelay = 85 * time.Millisecond

type suggestionRequest struct {
	tab                             *Tab
	session                         *db.Session
	document, catalog, editor, view uint64
	cursor                          int
	explicit                        bool
	analysis                        *completion.Context
}

type suggestionState struct {
	Request *suggestionRequest
	Context completion.Context
	Items   []completion.Candidate
	List    *tview.List
	Popup   *suggestionPopup
}
type suggestionPopup struct {
	*tview.Box
	ui   *UI
	list *tview.List
}

func (p *suggestionPopup) Draw(screen tcell.Screen) {
	e := p.ui.active().Editor.Area
	x, y, _, h := e.GetInnerRect()
	_, _, row, col := e.GetCursor()
	offRow, offCol := e.GetOffset()
	screenW, screenH := screen.Size()
	width := min(62, max(10, screenW-2))
	height := min(10, p.list.GetItemCount()*2+2)
	left := max(0, min(x+col-offCol, screenW-width))
	top := y + row - offRow + 1
	if top+height > min(y+h, screenH-2) {
		top = max(0, y+row-offRow-height)
	}
	p.list.SetRect(left, top, width, height)
	p.list.Draw(screen)
}
func (p *suggestionPopup) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	return p.list.MouseHandler()
}
func (u *UI) hideSuggestions() {
	u.suggestions = nil
	u.suggestionRequest = nil
	if u.suggestionTimer != nil {
		u.suggestionTimer.Stop()
		u.suggestionTimer = nil
	}
}

func (u *UI) invalidateColumnCache(t *Tab) {
	t.catalogGeneration++
	clear(t.Columns)
	if u.active() == t {
		u.hideSuggestions()
	}
}

func (u *UI) canShowSuggestions(t *Tab, explicit bool) bool {
	front, _ := u.pages.GetFrontPage()
	return !u.closing && !u.workspaceSaving && u.leaderPanel == nil && u.active() == t &&
		t.Editor != nil && !t.SelectingDatabase && t.Editor.Area.HasFocus() && front == "main" &&
		(explicit || t.Editor.Mode == "INSERT")
}

func (u *UI) acceptsSuggestionRequest(req *suggestionRequest) bool {
	t := req.tab
	return u.suggestionRequest == req && !t.editorInputBusy && u.canShowSuggestions(t, req.explicit) &&
		t.Session == req.session && t.documentRevision == req.document && t.catalogGeneration == req.catalog &&
		t.editorGeneration == req.editor && u.viewRevision == req.view && t.Editor.Cursor() == req.cursor
}
func (u *UI) acceptSuggestion(index int) {
	state := u.suggestions
	if state == nil || index < 0 || index >= len(state.Items) {
		return
	}
	t := state.Request.tab
	if u.afterEditorInput(t, func() {
		if u.suggestions == state {
			u.acceptSuggestion(index)
		}
	}) {
		return
	}
	if !u.acceptsSuggestionRequest(state.Request) {
		u.hideSuggestions()
		return
	}
	text := state.Items[index].Text
	start, end := state.Context.Start, state.Context.End
	sql := t.Editor.Area.GetText()
	if start < 0 || end > len(sql) {
		u.hideSuggestions()
		return
	}
	u.suppressSuggestions = true
	u.hideSuggestions()
	t.Editor.Complete(start, end, text)
	u.suppressSuggestions = false
	u.app.SetFocus(t.Editor.Area)
}
func (u *UI) suggestionKey(k *tcell.EventKey) bool {
	state := u.suggestions
	if state == nil {
		switch k.Key() {
		case tcell.KeyRune, tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyDelete, tcell.KeyCtrlSpace:
		default:
			u.hideSuggestions()
		}
		return false
	}
	if !u.acceptsSuggestionRequest(state.Request) {
		u.hideSuggestions()
		return false
	}
	index := state.List.GetCurrentItem()
	switch k.Key() {
	case tcell.KeyDown, tcell.KeyCtrlN:
		state.List.SetCurrentItem((index + 1) % len(state.Items))
		return true
	case tcell.KeyUp, tcell.KeyCtrlP:
		state.List.SetCurrentItem((index - 1 + len(state.Items)) % len(state.Items))
		return true
	case tcell.KeyTab, tcell.KeyEnter:
		u.acceptSuggestion(index)
		return true
	case tcell.KeyEscape:
		u.hideSuggestions()
		return false
	case tcell.KeyLeft, tcell.KeyRight, tcell.KeyHome, tcell.KeyEnd:
		u.hideSuggestions()
		u.skipSuggestionMove = true
		return false
	case tcell.KeyRune, tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyDelete:
		return false
	case tcell.KeyCtrlSpace:
		return false
	default:
		u.hideSuggestions()
		return false
	}
}
func (u *UI) updateSuggestions(explicit bool) {
	if u.suppressSuggestions || u.closing || len(u.tabs) == 0 {
		return
	}
	if u.skipSuggestionMove {
		u.skipSuggestionMove = false
		if !explicit {
			return
		}
	}
	t := u.active()
	if !u.canShowSuggestions(t, explicit) {
		u.hideSuggestions()
		if explicit && t.SelectingDatabase {
			u.message(u.tr("Choose a database first (F3)"))
		}
		return
	}
	req := &suggestionRequest{
		tab: t, session: t.Session, document: t.documentRevision, catalog: t.catalogGeneration,
		editor: t.editorGeneration, view: u.viewRevision, cursor: t.Editor.Cursor(), explicit: explicit,
	}
	u.hideSuggestions()
	u.suggestionRequest = req
	if explicit || !u.running {
		u.analyzeSuggestions(req)
		return
	}
	u.suggestionTimer = time.AfterFunc(suggestionDelay, func() {
		if u.ctx.Err() != nil {
			return
		}
		u.updates.enqueue(uiUpdate{apply: func() {
			if u.suggestionRequest == req {
				u.suggestionTimer = nil
				u.analyzeSuggestions(req)
			}
		}})
	})
}

func (u *UI) analyzeSuggestions(req *suggestionRequest) {
	if u.suggestionAnalysisBusy || !u.acceptsSuggestionRequest(req) {
		return
	}
	t := req.tab
	sql, engine, database := t.Editor.Area.GetText(), t.Profile.Engine, t.currentDatabase()
	if engine == "" {
		engine = "sqlserver"
	}
	finish := func(parsed completion.Context) {
		if !u.acceptsSuggestionRequest(req) {
			return
		}
		req.analysis = &parsed
		u.renderSuggestions(req, true)
	}
	if !u.running {
		finish(completion.AnalyzeInDatabase(sql, req.cursor, engine, database))
		return
	}
	u.suggestionAnalysisBusy = true
	u.wg.Add(1)
	go func() {
		defer u.wg.Done()
		parsed := completion.AnalyzeInDatabase(sql, req.cursor, engine, database)
		u.post(func() {
			u.suggestionAnalysisBusy = false
			finish(parsed)
			current := u.suggestionRequest
			if current != nil && current != req && current.analysis == nil && u.suggestionTimer == nil {
				u.analyzeSuggestions(current)
			}
		})
	}()
}

func (u *UI) renderSuggestions(req *suggestionRequest, allowLoad bool) {
	if req.analysis == nil || !u.acceptsSuggestionRequest(req) {
		return
	}
	t := req.tab
	engine := t.Profile.Engine
	if engine == "" {
		engine = "sqlserver"
	}
	adapter := db.NewAdapter(engine)
	if req.session != nil {
		adapter = req.session.Adapter
	}
	ctx := *req.analysis
	if !ctx.InCode || (!req.explicit && utf8.RuneCountInString(ctx.Prefix) < 2 && len(ctx.Qualifier) == 0 && ctx.Want != "parameter") {
		u.hideSuggestions()
		return
	}
	items := completion.Suggestions(ctx, adapter, t.Catalog, t.Columns)
	items = items[:min(len(items), 80)]
	missing := u.missingSuggestionColumns(req, ctx)
	u.suggestions = nil
	if len(items) > 0 {
		list := tview.NewList().ShowSecondaryText(true).SetUseStyleTags(false, false)
		list.SetBorder(true).SetTitle(u.tr(" IntelliSense · Tab/Enter accept · Esc close "))
		state := &suggestionState{Request: req, Context: ctx, Items: items, List: list}
		for i, c := range items {
			index := i
			list.AddItem(c.Label, c.Detail, 0, func() { u.acceptSuggestion(index) })
		}
		state.Popup = &suggestionPopup{Box: tview.NewBox(), ui: u, list: list}
		u.suggestions = state
		u.style(list)
	} else if req.explicit && len(missing) == 0 {
		u.message(u.tr("No completions for this SQL context"))
	}
	if allowLoad && !t.Busy && len(missing) > 0 {
		u.loadSuggestionColumns(req, missing)
	}
}

func (u *UI) missingSuggestionColumns(req *suggestionRequest, ctx completion.Context) []db.Object {
	if req.session == nil {
		return nil
	}
	var missing []db.Object
	for _, o := range completion.ColumnSources(ctx, req.tab.Catalog) {
		if _, ok := req.tab.Columns[o]; !ok {
			missing = append(missing, o)
		}
	}
	return missing
}

func (u *UI) loadSuggestionColumns(req *suggestionRequest, missing []db.Object) {
	t, session := req.tab, req.session
	u.task(t, "IntelliSense metadata", func(operation context.Context) (func(), error) {
		ctx, cancel := context.WithTimeout(operation, 15*time.Second)
		defer cancel()
		loaded := make(map[db.Object][]string)
		var failure error
		for _, o := range missing {
			if err := ctx.Err(); err != nil {
				if failure == nil {
					failure = err
				}
				break
			}
			columns, err := session.Adapter.Columns(ctx, session.Conn, o)
			if err == nil {
				loaded[o] = columns
			} else if failure == nil {
				failure = err
			}
		}
		return func() {
			if operation.Err() != nil || t.Session != session || t.catalogGeneration != req.catalog {
				return
			}
			// El catálogo sigue siendo válido aunque se haya movido el cursor.
			for object, columns := range loaded {
				t.Columns[object] = columns
			}
			current := u.suggestionRequest
			if current == nil || current.tab != t {
				return
			}
			if current != req {
				u.renderSuggestions(current, true)
			} else if len(loaded) > 0 {
				// Una carga fallida solo se reintenta tras una nueva solicitud.
				u.renderSuggestions(req, false)
			}
		}, failure
	})
}
