package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/dcaceresc/esquema/internal/clipboardtext"
	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/nvim"
)

// NewWithNeovim conserva la interfaz Esquema y usa un hijo aislado por pestaña SQL.
func NewWithNeovim(path string, cfg config.Config) (*UI, error) {
	u := New(path, cfg)
	u.nativeEditors = true
	for _, profile := range cfg.Profiles {
		if profile.PasswordEnv != "" {
			u.editorCredentialEnv = append(u.editorCredentialEnv, profile.PasswordEnv)
		}
	}
	for _, tab := range u.tabs {
		if err := u.activateNeovim(tab); err != nil {
			u.updates.stop()
			u.cancel()
			for _, open := range u.tabs {
				u.dispose(open)
			}
			u.nativeWG.Wait()
			return nil, err
		}
	}
	return u, nil
}

func (u *UI) activateNeovim(t *Tab) error {
	u.bindNeovimCallbacks(t)
	theme := u.palette.neovimTheme()
	start := t.Editor.PrepareNeovim(nvim.Options{Width: 80, Height: 20, ExcludeEnv: u.editorCredentialEnv}, &theme)
	install, _, err := start()
	if err != nil {
		return err
	}
	u.closeEditor(t)
	install()
	u.seedEditor(t)
	return nil
}

func (u *UI) bindNeovimCallbacks(t *Tab) {
	t.editorGeneration++
	t.editorInputBusy = false
	t.editorInputQueue = nil
	if u.running {
		u.bindEditorInput(t)
	}
	generation := t.editorGeneration
	t.Editor.OnError = func(err error) {
		t.Status = fmt.Sprintf("Neovim: %v", err)
		u.refreshBars()
	}
	t.Editor.OnRedraw = func() {
		select {
		case <-u.ctx.Done():
			return
		default:
		}
		u.updates.enqueue(uiUpdate{})
	}
	// El puente de copia captura el escritor aquí, en el hilo de la interfaz,
	// para que el aviso de Neovim nunca lea campos de la interfaz en carrera.
	writer := u.writeClipboard
	t.Editor.OnYank = func(text string, regtype string) {
		select {
		case <-u.ctx.Done():
			return
		default:
		}
		// El aviso RPC encola el trabajo sin esperar al bucle de la interfaz.
		u.updates.enqueue(uiUpdate{apply: func() {
			if u.closing || t.editorGeneration != generation || !slices.Contains(u.tabs, t) {
				return
			}
			u.wg.Add(1)
			go func() {
				defer u.wg.Done()
				_, err := clipboardtext.Write(writer, text)
				u.post(func() {
					if u.closing || err == nil || t.editorGeneration != generation || !slices.Contains(u.tabs, t) {
						return
					}
					t.Status = fmt.Sprintf(u.tr("Could not copy SQL: %s"), err.Error())
					u.refreshBars()
				})
			}()
		}})
	}
	// gd en modo Normal abre la definición sin depender de que el terminal
	// distinga Ctrl+.; el aviso llega del hilo RPC y se reencola en la interfaz.
	t.Editor.OnGoDefinition = func() {
		u.updates.enqueue(uiUpdate{apply: func() {
			if u.closing || u.active() != t || t.editorGeneration != generation || u.dialogContent != nil {
				return
			}
			if t.editorInputBusy {
				view, dialog, session := u.viewRevision, u.dialogRevision, t.Session
				open := func() {
					if u.viewRevision == view && u.canPresent(t, dialog) && t.Session == session {
						u.goToDefinition()
					}
				}
				t.editorInputQueue = slices.Insert(t.editorInputQueue, 0, open)
				return
			}
			u.goToDefinition()
		}})
	}
}

func (u *UI) bindEditorInput(t *Tab) {
	if t.Editor != nil {
		t.Editor.ScheduleInput = func(work func() func()) { u.scheduleEditorInput(t, work) }
	}
}

func (u *UI) seedEditor(t *Tab) {
	// Cada pestaña es un hijo aislado sin registros compartidos: siembra el
	// registro sin nombre desde el portapapeles sin bloquear la activación.
	reader, seed := u.readClipboard, t.Editor.ClipboardSeeder()
	if seed == nil {
		return
	}
	select {
	case <-u.ctx.Done():
		return
	default:
	}
	u.wg.Add(1)
	go func() {
		defer u.wg.Done()
		text, err := reader()
		if err != nil || text == "" {
			return
		}
		_ = seed(text)
	}()
}

func (u *UI) canRecoverEditor() bool {
	t := u.active()
	if t.Editor == nil {
		return false
	}
	err := t.Editor.Err()
	return u.nativeEditors && !u.closing && !t.editorStarting && !t.editorInputBusy &&
		(!t.Editor.IsNeovim() || err != nil && !errors.Is(err, nvim.ErrInputPending))
}

func (u *UI) recoverEditor() {
	if u.canRecoverEditor() {
		u.startEditor(u.active())
	}
}

func (u *UI) startEditor(t *Tab) {
	if t.editorStarting || u.closing {
		return
	}
	u.bindNeovimCallbacks(t)
	t.editorStarting = true
	revision, options, theme := t.documentRevision, u.cfg.Editor, u.palette.neovimTheme()
	cursor, previousStatus := t.Editor.Cursor(), t.Status
	recovering := t.Editor.IsNeovim() || strings.HasPrefix(previousStatus, "Neovim: ")
	start := t.Editor.PrepareNeovim(nvim.Options{Width: 80, Height: 20, ExcludeEnv: u.editorCredentialEnv}, &theme)
	u.refreshBars()
	u.wg.Add(1)
	go func() {
		defer u.wg.Done()
		install, discard, err := start()
		accepted := false
		u.post(func() {
			if u.closing || !slices.Contains(u.tabs, t) {
				return
			}
			t.editorStarting = false
			if err != nil {
				t.Status = fmt.Sprintf("Neovim: %v", err)
				u.refreshBars()
				return
			}
			if t.documentRevision != revision || t.Editor.Cursor() != cursor ||
				u.cfg.Editor != options || u.palette.neovimTheme() != theme {
				u.startEditor(t)
				return
			}
			u.closeEditor(t)
			install()
			accepted = true
			u.seedEditor(t)
			if recovering && t.Status == previousStatus {
				t.Status = u.tr("Neovim recovered from the last synchronized SQL")
			}
			u.refreshBars()
		})
		if !accepted && discard != nil {
			_ = discard()
		}
	}()
}

func (p Palette) neovimTheme() nvim.Theme {
	return nvim.Theme{
		Foreground: p.Foreground.Hex(), Background: p.Background.Hex(), Surface: p.Surface.Hex(),
		Muted: p.Muted.Hex(), Comment: p.Comment.Hex(), Accent: p.Accent.Hex(), Selection: p.Selection.Hex(), SelectedText: p.SelectedText.Hex(),
		Keyword: p.Syntax.Keyword.Hex(), String: p.Syntax.String.Hex(), Number: p.Syntax.Number.Hex(),
	}
}

func (u *UI) editorReady(t *Tab) bool {
	if t.editorStarting || u.nativeEditors && !t.Editor.IsNeovim() {
		return false
	}
	err := t.Editor.Err()
	if t.Editor.ScheduleInput == nil {
		err = t.Editor.Refresh()
	}
	if err != nil {
		t.Status = fmt.Sprintf("Neovim: %v", err)
		u.refreshBars()
		return false
	}
	if err := t.Editor.SelectionError(); err != nil {
		u.message(u.selectionWarning(err))
		return false
	}
	return true
}

// selectionWarning explica por qué una selección no se puede usar, sin tratarla
// como un fallo de Neovim.
func (u *UI) selectionWarning(err error) string {
	if errors.Is(err, nvim.ErrBlockSelection) {
		return u.tr("Blockwise selection is not supported for execution; use v or V")
	}
	return u.tr("Selection is not a contiguous text range; use v or V")
}
