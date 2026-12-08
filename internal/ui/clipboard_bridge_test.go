package ui

import (
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/dcaceresc/esquema/internal/config"
)

// TestNeovimYankBridgesClipboardAcrossTabs comprueba el puente de portapapeles
// entre pestañas: copiar con y en una pestaña SQL llega al escritor inyectado y
// pegar con p en una pestaña nueva siembra el registro desde el lector inyectado.
func TestNeovimYankBridgesClipboardAcrossTabs(t *testing.T) {
	if testing.Short() {
		t.Skip("requires installed Neovim")
	}
	if _, err := exec.LookPath("nvim"); err != nil {
		t.Skip("Neovim is not installed")
	}
	u := runningUI(t, config.Config{})
	var mu sync.Mutex
	bridged := ""
	copied := make(chan string, 1)
	u.app.QueueUpdateDraw(func() {
		u.nativeEditors = true
		u.writeClipboard = func(text string) error {
			mu.Lock()
			bridged = text
			mu.Unlock()
			copied <- text
			return nil
		}
		u.readClipboard = func() (string, error) {
			mu.Lock()
			defer mu.Unlock()
			return bridged, nil
		}
		tab := u.active()
		if err := u.activateNeovim(tab); err != nil {
			t.Error(err)
			return
		}
		if err := tab.Editor.SetText("select 1;\nselect 2;\n"); err != nil {
			t.Error(err)
			return
		}
		u.app.SetFocus(tab.Editor.Area)
		dispatchModified(u, tcell.KeyRune, 'y', 0)
		dispatchModified(u, tcell.KeyRune, 'y', 0)
	})
	select {
	case got := <-copied:
		if got != "select 1;\n" {
			t.Fatalf("yank copied %q; want %q", got, "select 1;\n")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("yank did not reach the clipboard writer")
	}
	u.app.QueueUpdateDraw(func() {
		u.newTab(nil)
	})
	waitUI(t, u, func() bool {
		dispatchModified(u, tcell.KeyRune, 'p', 0)
		return strings.Contains(u.active().Editor.Area.GetText(), "select 1;")
	})
}
