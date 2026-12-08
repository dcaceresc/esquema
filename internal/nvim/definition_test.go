package nvim

import (
	"testing"
	"time"
)

// TestGoDefinitionMappingNotifiesGo comprueba que pulsar gd en modo Normal
// avisa a Go por su propio manejador sin mover el cursor ni el buffer.
func TestGoDefinitionMappingNotifiesGo(t *testing.T) {
	s := newIsolatedSession(t)
	events := make(chan struct{}, 4)
	if err := s.OnGoDefinition(func() { events <- struct{}{} }); err != nil {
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
	must(s.Input("gd"))
	select {
	case <-events:
	case <-time.After(5 * time.Second):
		t.Fatal("gd did not notify Go")
	}
	p, err := s.Snapshot()
	must(err)
	if p.Text != original || p.Cursor != 0 {
		t.Fatalf("gd changed the buffer: text=%q cursor=%d", p.Text, p.Cursor)
	}
}
