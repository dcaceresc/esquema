package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestLeaderHelpDescribesHierarchy(t *testing.T) {
	u, _ := modeTestUI(t)
	for _, language := range []string{"en", "es"} {
		u.cfg.Language = language
		text := u.legacyHelp()
		if language == "es" {
			text = u.spanishHelp()["All shortcuts"]
		}
		if strings.Contains(text, "Action keys in the palette:") || strings.Contains(text, "Dentro de la paleta,") {
			t.Errorf("%s help advertises retired flat mappings", language)
		}
	}
}

func TestLeaderSpanishLabels(t *testing.T) {
	u, screen := modeTestUI(t)
	u.cfg.Language = "es"
	screen.SetSize(80, 24)
	u.leaderMenu()
	u.app.ForceDraw()
	expected := []string{"c  +Editor", "r  +Resultados", "d  +Conexiones", "s  +Catálogo", "f  +Archivos", "b  +Pestañas", "u  +Configuración", "q  Salir"}
	for _, label := range expected {
		if !strings.Contains(screenText(screen), label) {
			t.Errorf("missing translated group %q", label)
		}
	}
	capture := u.leaderPanel.GetInputCapture()
	capture(tcell.NewEventKey(tcell.KeyRune, 'c', 0))
	u.app.ForceDraw()
	for _, label := range []string{"Espacio › c Editor", "Alternar editor a pantalla completa", "Esc cerrar · Retroceso volver"} {
		if !strings.Contains(screenText(screen), label) {
			t.Errorf("missing translated submenu label %q", label)
		}
	}
}
