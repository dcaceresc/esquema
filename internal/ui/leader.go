package ui

import (
	"fmt"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func (u *UI) leaderGroups() map[rune][]command {
	byName := make(map[string]command)
	for _, c := range u.commands() {
		byName[c.Name] = c
	}
	group := func(keys string, names ...string) []command {
		var out []command
		for i, key := range keys {
			c := byName[names[i]]
			c.Key = key
			out = append(out, c)
		}
		return out
	}
	results := group("eyYhvm", "Export results", "Copy results", "Copy with Headers", "Copy Headers", "Toggle row range", "Technical messages")
	if u.active().resultView != nil {
		results = append(group("d", "Close tab"), results...)
	} else {
		results = append(group("o", "Open results tab"), results...)
	}
	return map[rune][]command{
		'c': group("mhArtT", "Toggle full editor", "History", "Apply definition", "Recover editor", "New routine template", "New table template"),
		'r': results,
		'd': group("cbd", "Connections", "Change database", "Disconnect"),
		's': group("ordjiqg", "Search objects", "Refresh catalog", "View definition", "Go to definition", "Insert object name", "Generate SELECT", "Grouped / flat catalog"),
		'f': group("esS", "Open SQL", "Save SQL", "Save SQL as"),
		'b': group("jknd", "Previous tab", "Next tab", "New session", "Close tab"),
		'u': group("Ciwlse", "Themes", "Language / Idioma", "Word wrap", "Line numbers", "Settings", "Execution confirmations"),
	}
}

type leaderOverlay struct {
	*tview.TextView
	origin tview.Primitive
}

func (u *UI) leaderMenu() {
	u.openLeader(u.active().Editor.Area, 0)
}

func (u *UI) openLeader(origin tview.Primitive, initialGroup rune) {
	groups := u.leaderGroups()
	byName := make(map[string]command)
	for _, c := range u.commands() {
		byName[c.Name] = c
	}
	rootGroups := []struct {
		key   rune
		label string
	}{
		{'c', "Editor"}, {'r', "Results"}, {'d', "Connections"}, {'s', "Catalog"},
		{'f', "Files"}, {'b', "Tabs"}, {'u', "Settings"},
	}
	text := tview.NewTextView()
	text.SetBorder(true)
	current := initialGroup
	title := " Space · Esc cancel · Backspace parent "
	if initialGroup == 'r' {
		title = " Results · Esc or Backspace cancel "
	}
	var entries []command
	rebuild := func() {
		entries = nil
		text.Clear()
		if current == initialGroup {
			text.SetTitle(u.tr(title))
		} else {
			text.SetTitle(u.tr(" Space · Esc cancel · Backspace parent "))
		}
		if current == 0 {
			for _, group := range rootGroups {
				fmt.Fprintf(text, "%c  %s\n", group.key, u.tr(group.label))
			}
		} else {
			entries = groups[current]
		}
		if initialGroup == 'r' && current == initialGroup {
			fmt.Fprintf(text, "b  %s\n", u.tr("Tabs"))
		}
		if current == initialGroup {
			if cancel := byName["Cancel operation"]; cancel.Available() {
				cancel.Key = 'x'
				entries = append(entries, cancel)
			}
			quit := byName["Quit"]
			quit.Key = 'q'
			entries = append(entries, quit)
		}
		for _, c := range entries {
			detail := ""
			if c.Available != nil && !c.Available() {
				detail = " · " + u.tr("Unavailable in this context")
			}
			fmt.Fprintf(text, "%c  %s%s\n", c.Key, u.tr(c.Name), detail)
		}
	}
	rebuild()
	text.SetInputCapture(func(k *tcell.EventKey) *tcell.EventKey {
		switch k.Key() {
		case tcell.KeyEscape:
			u.leaderPanel = nil
			return nil
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if initialGroup != 0 && current == initialGroup {
				u.leaderPanel = nil
				return nil
			}
			current = initialGroup
			rebuild()
			return nil
		}
		shiftedResultsCopy := current == 'r' && k.Rune() == 'Y' && k.Modifiers() == tcell.ModShift
		if k.Key() != tcell.KeyRune || (k.Modifiers() != 0 && !shiftedResultsCopy) {
			return nil
		}
		if current == 0 || initialGroup == 'r' && current == initialGroup && k.Rune() == 'b' {
			if _, ok := groups[k.Rune()]; ok {
				current = k.Rune()
				rebuild()
				return nil
			}
		}
		for _, c := range entries {
			if c.Key == k.Rune() {
				u.leaderPanel = nil
				if c.Available != nil && !c.Available() {
					u.message(u.tr("Unavailable in this context: ") + c.Name)
					return nil
				}
				c.Run()
				return nil
			}
		}
		return nil
	})
	u.style(text)
	text.SetWrap(false)
	u.leaderPanel = &leaderOverlay{TextView: text, origin: origin}
}

// drawLeader muestra las próximas teclas a la derecha sin cambiar el foco ni cubrir toda la sesión.
func (u *UI) drawLeader(screen tcell.Screen) {
	panel := u.leaderPanel
	if panel == nil {
		return
	}
	if !panel.origin.HasFocus() {
		u.leaderPanel = nil
		return
	}
	width, height := screen.Size()
	if width < 4 || height < 5 {
		return
	}
	panelWidth := min(46, width/2)
	panelHeight := min(14, height-4)
	panel.SetRect(width-panelWidth, height-panelHeight-2, panelWidth, panelHeight)
	panel.Draw(screen)
}
