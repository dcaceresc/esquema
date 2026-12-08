package editor

import (
	"errors"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/dcaceresc/esquema/internal/nvim"
)

type nativeEditor struct {
	session       *nvim.Session
	snapshot      nvim.Snapshot
	err           error
	resize        chan [2]int
	width, height int
	dragging      bool
}

// EnableNeovim sustituye la autoridad de edición sin recrear el panel ni sus callbacks.
func (e *Editor) EnableNeovim(options nvim.Options) error {
	if e.native != nil {
		return errors.New("Neovim editor is already configured")
	}
	start := e.PrepareNeovim(options, nil)
	install, _, err := start()
	if err != nil {
		e.native = &nativeEditor{snapshot: nvim.Snapshot{Text: e.Area.GetText(), Mode: "n"}, err: err}
		return err
	}
	install()
	return nil
}

// PrepareNeovim captura el estado del documento en la interfaz. La función
// devuelta puede arrancar el hijo fuera del bucle. Instalarlo actualiza la UI.
func (e *Editor) PrepareNeovim(options nvim.Options, theme *nvim.Theme) func() (install func(), discard func() error, err error) {
	text, cursor := e.Area.GetText(), e.Cursor()
	numbers, wrap := e.View.numbers, e.View.wrap
	onYank, onDefinition, onRedraw := e.OnYank, e.OnGoDefinition, e.OnRedraw
	return func() (func(), func() error, error) {
		s, err := nvim.Start(options)
		if err != nil {
			return nil, nil, err
		}
		if err = s.SetText(text); err == nil && cursor != 0 {
			err = s.SetCursor(cursor)
		}
		if err == nil {
			err = s.Configure(numbers, wrap)
		}
		if err == nil && onYank != nil {
			err = s.OnYank(onYank)
		}
		if err == nil && onDefinition != nil {
			err = s.OnGoDefinition(onDefinition)
		}
		if err == nil && theme != nil {
			err = s.SetTheme(*theme)
		}
		if err != nil {
			_ = s.Close()
			return nil, nil, err
		}
		snapshot, err := s.Snapshot()
		if err != nil {
			_ = s.Close()
			return nil, nil, err
		}
		n := &nativeEditor{session: s, resize: make(chan [2]int, 1)}
		return func() {
			e.native = n
			e.applySnapshot(snapshot)
			n.watch(onRedraw)
		}, s.Close, nil
	}
}

func (n *nativeEditor) watch(redraw func()) {
	go func() {
		for {
			select {
			case <-n.session.Done():
				if redraw != nil {
					redraw()
				}
				return
			case <-n.session.Changed():
				if redraw != nil {
					redraw()
				}
			case size := <-n.resize:
				_ = n.session.Resize(size[0], size[1])
			}
		}
	}()
}

func (e *Editor) IsNeovim() bool { return e.native != nil }

func (e *Editor) SetNeovimTheme(theme nvim.Theme) error {
	if e.native == nil || e.native.session == nil {
		return nil
	}
	if e.ScheduleInput != nil {
		e.inputEdit(func(session *nvim.Session) error { return session.SetTheme(theme) })
		return nil
	}
	return e.native.session.SetTheme(theme)
}

// ClipboardSeeder captura el registro de la sesión actual para poblarlo desde un worker.
func (e *Editor) ClipboardSeeder() func(string) error {
	if n := e.native; n != nil && n.session != nil {
		return n.session.SeedRegister
	}
	return nil
}

// Err informa fallos del editor: sesión muerta, RPC roto o texto no válido.
// Una selección no ejecutable se consulta aparte en SelectionError.
func (e *Editor) Err() error {
	if n := e.native; n != nil {
		if n.session == nil {
			return nvim.ErrClosed
		}
		// El error definitivo del hijo prevalece sobre errores locales de entrada.
		if err := n.session.Err(); err != nil {
			return err
		}
		return n.err
	}
	return nil
}

// SelectionError explica por qué la selección actual no se puede ejecutar ni guardar.
// No es un error del editor: si Refresh lo devolviera, la barra de estado lo repetiría
// en cada tecla mientras el usuario solo está seleccionando.
func (e *Editor) SelectionError() error {
	if n := e.native; n != nil && n.session != nil && n.err == nil {
		_, _, err := n.snapshot.SelectedText()
		return err
	}
	return nil
}

// Refresh se llama en la ruta de entrada/acciones, nunca desde Draw.
func (e *Editor) Refresh() error {
	n := e.native
	if n == nil {
		return nil
	}
	if n.session == nil {
		return n.err
	}
	if n.err != nil && !errors.Is(n.err, nvim.ErrInputPending) {
		return n.err
	}
	snapshot, err := n.session.Snapshot()
	if err != nil {
		n.err = err
		return err
	}
	e.applySnapshot(snapshot)
	return n.session.Err()
}

func (e *Editor) applySnapshot(snapshot nvim.Snapshot) {
	n := e.native
	n.err = nil
	n.snapshot = snapshot
	oldMode := e.Mode
	e.Mode = nativeMode(snapshot.Mode)
	if e.Area.TextArea.GetText() != snapshot.Text {
		e.Area.TextArea.SetText(snapshot.Text, false)
	}
	_, from, to := e.Area.GetSelection()
	e.Area.TextArea.Select(from, to)
	if oldMode != e.Mode && e.OnMode != nil {
		e.OnMode(e.Mode)
	}
}

func nativeMode(mode string) string {
	if mode == "" {
		return "NORMAL"
	}
	switch mode[0] {
	case 'i':
		return "INSERT"
	case 'R':
		return "REPLACE"
	case 'v', 'V', 's', 'S':
		return "VISUAL"
	case 22, 19:
		return "VISUAL BLOCK"
	case 'c', 'r', '!':
		return "COMMAND"
	default:
		return "NORMAL"
	}
}

// inputEdit separa el RPC de entrada de la adopción de su instantánea.
func (e *Editor) inputEdit(work func(*nvim.Session) error) {
	n := e.native
	if e.ScheduleInput == nil {
		e.nativeEdit(func() error { return work(n.session) })
		return
	}
	e.ScheduleInput(func() func() {
		var snapshot nvim.Snapshot
		err := nvim.ErrClosed
		if n.session != nil {
			err = work(n.session)
			if err == nil {
				snapshot, err = n.session.Snapshot()
			}
		}
		return func() {
			if e.native != n {
				return
			}
			if err == nil {
				e.applySnapshot(snapshot)
			} else {
				e.reportInputError(err)
			}
		}
	})
}

func (e *Editor) reportInputError(err error) {
	e.native.err = err
	if e.OnError != nil && !errors.Is(err, nvim.ErrInputPending) {
		e.OnError(err)
	}
}

func (e *Editor) nativeEdit(work func() error) {
	n := e.native
	if n.session == nil || n.session.Err() != nil {
		if e.OnError != nil {
			e.OnError(e.Err())
		}
		return
	}
	err := work()
	if err == nil {
		n.err = nil
		err = e.Refresh()
	}
	if err != nil {
		e.reportInputError(err)
	}
}

func (e *Editor) Close() error {
	if close := e.NeovimCloser(); close != nil {
		return close()
	}
	return nil
}

// NeovimCloser captura el proceso actual. El cierre puede ejecutarse en un worker.
func (e *Editor) NeovimCloser() func() error {
	if n := e.native; n != nil && n.session != nil {
		return n.session.Close
	}
	return nil
}

// Complete aplica una sugerencia sin reiniciar la sesión de inserción.
func (e *Editor) Complete(start, end int, text string) {
	if n := e.native; n != nil && e.Mode == "INSERT" {
		e.inputEdit(func(session *nvim.Session) error { return session.CompleteInsert(start, end, text) })
		return
	}
	e.Area.Replace(start, end, text)
}

func (e *Editor) nativeKey(k *tcell.EventKey) {
	if key := nativeKeyName(k); key != "" {
		e.inputEdit(func(session *nvim.Session) error { return session.Input(key) })
	}
}

func nativeKeyName(k *tcell.EventKey) string {
	prefix := ""
	mods := k.Modifiers()
	if mods&tcell.ModCtrl != 0 {
		prefix += "C-"
	}
	if mods&tcell.ModAlt != 0 {
		prefix += "M-"
	}
	if k.Key() == tcell.KeyRune {
		text := string(k.Rune())
		if prefix == "" {
			if text == "<" {
				return "<LT>"
			}
			return text
		}
		return "<" + prefix + text + ">"
	}
	keys := map[tcell.Key]string{
		tcell.KeyEscape: "Esc", tcell.KeyEnter: "CR", tcell.KeyTab: "Tab", tcell.KeyBacktab: "S-Tab",
		tcell.KeyBackspace: "BS", tcell.KeyBackspace2: "BS", tcell.KeyDelete: "Del", tcell.KeyInsert: "Insert",
		tcell.KeyUp: "Up", tcell.KeyDown: "Down", tcell.KeyLeft: "Left", tcell.KeyRight: "Right",
		tcell.KeyHome: "Home", tcell.KeyEnd: "End", tcell.KeyPgUp: "PageUp", tcell.KeyPgDn: "PageDown",
		tcell.KeyCtrlSpace: "Space", tcell.KeyCtrlRightSq: "]", tcell.KeyCtrlBackslash: "\\",
	}
	name := keys[k.Key()]
	if name == "" && k.Key() >= tcell.KeyCtrlA && k.Key() <= tcell.KeyCtrlZ {
		name = string(rune('a' + k.Key() - tcell.KeyCtrlA))
		if !strings.Contains(prefix, "C-") {
			prefix = "C-" + prefix
		}
	}
	if name == "" && k.Key() >= tcell.KeyF1 && k.Key() <= tcell.KeyF64 {
		name = tcell.KeyNames[k.Key()]
	}
	if k.Key() == tcell.KeyCtrlSpace || k.Key() == tcell.KeyCtrlRightSq || k.Key() == tcell.KeyCtrlBackslash {
		if !strings.Contains(prefix, "C-") {
			prefix = "C-" + prefix
		}
	}
	if mods&tcell.ModShift != 0 && k.Key() != tcell.KeyBacktab {
		prefix += "S-"
	}
	if name == "" {
		return ""
	}
	return "<" + prefix + name + ">"
}
