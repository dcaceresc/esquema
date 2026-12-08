package nvim

import (
	"os/exec"
	"testing"
	"time"
)

type yankEvent struct {
	text    string
	regtype string
}

func waitYankEvent(t *testing.T, events chan yankEvent, want yankEvent) {
	t.Helper()
	select {
	case got := <-events:
		if got != want {
			t.Fatalf("yank = %+v; want %+v", got, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("yank did not notify Go; want %+v", want)
	}
}

func newIsolatedSession(t *testing.T) *Session {
	t.Helper()
	if testing.Short() {
		t.Skip("requires installed Neovim")
	}
	binary, err := exec.LookPath("nvim")
	if err != nil {
		t.Skip("Neovim is not installed")
	}
	s, err := Start(Options{Binary: binary, Width: 44, Height: 10, Timeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

// TestYankNotifiesGo comprueba que copiar con y en la sesión aislada notifica a
// Go el texto y el tipo de registro, y que un registro con nombre no notifica.
func TestYankNotifiesGo(t *testing.T) {
	s := newIsolatedSession(t)
	events := make(chan yankEvent, 4)
	if err := s.OnYank(func(text string, regtype string) { events <- yankEvent{text, regtype} }); err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const original = "select 1;\nselect 2;\n"
	must(s.SetText(original))
	must(s.Input("yy"))
	waitYankEvent(t, events, yankEvent{"select 1;\n", "V"})
	must(s.Input("<Esc>ggvly"))
	waitYankEvent(t, events, yankEvent{"se", "v"})
	must(s.Input("<Esc>gg\"ayy"))
	select {
	case got := <-events:
		t.Fatalf("named register yank notified Go: %+v", got)
	case <-time.After(500 * time.Millisecond):
	}
}

// TestSeedRegisterPastesYankedText comprueba que p pega el texto sembrado en el
// registro sin nombre: cada pestaña aislada no comparte registros con otra.
func TestSeedRegisterPastesYankedText(t *testing.T) {
	s := newIsolatedSession(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.SetText(""))
	must(s.SeedRegister("seeded\n"))
	must(s.Input("p"))
	p, err := s.Snapshot()
	must(err)
	if p.Text != "seeded\n" {
		t.Fatalf("paste = %q; want %q", p.Text, "seeded\n")
	}
}
