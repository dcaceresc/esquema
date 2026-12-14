package ui

import (
	"fmt"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rivo/uniseg"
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
	*tview.Box
	origin    tview.Primitive
	hints     []leaderHint
	help      string
	offset    int
	maxOffset int
}

type leaderHint struct {
	key         rune
	label       string
	group       bool
	unavailable bool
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
	panel := &leaderOverlay{
		Box:    tview.NewBox().SetBorder(true).SetTitleAlign(tview.AlignLeft),
		origin: origin,
	}
	current := initialGroup
	var entries []command
	rebuild := func() {
		entries = nil
		panel.hints = panel.hints[:0]
		panel.offset = 0
		panel.maxOffset = 0
		path := u.tr("Space")
		if initialGroup == 'r' {
			path += " › " + u.tr("Results")
		}
		for _, group := range rootGroups {
			label := u.tr(group.label)
			if current == 0 || initialGroup == 'r' && current == initialGroup && group.key == 'b' {
				panel.hints = append(panel.hints, leaderHint{key: group.key, label: "+" + label, group: true})
			}
			if current == group.key && current != initialGroup {
				path += fmt.Sprintf(" › %c %s", group.key, label)
			}
		}
		panel.SetTitle(" " + path + " ")
		panel.help = u.tr("Esc close")
		if current != initialGroup {
			panel.help += " · " + u.tr("Backspace back")
		} else if initialGroup == 'r' {
			panel.help = u.tr("Esc or Backspace to close")
		}
		if current != 0 {
			entries = groups[current]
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
			panel.hints = append(panel.hints, leaderHint{
				key: c.Key, label: u.tr(c.Name), unavailable: c.Available != nil && !c.Available(),
			})
		}
	}
	rebuild()
	panel.SetInputCapture(func(k *tcell.EventKey) *tcell.EventKey {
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
		case tcell.KeyUp:
			panel.offset = max(0, panel.offset-1)
			return nil
		case tcell.KeyDown:
			panel.offset = min(panel.maxOffset, panel.offset+1)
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
	u.leaderPanel = panel
}

// drawLeader muestra las próximas teclas en una lista a la derecha.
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
	if width < 9 || height < 5 {
		return
	}
	const inset, labelOffset = 2, 3
	helpWidth := uniseg.StringWidth(panel.help)
	preferredWidth := max(20, helpWidth, uniseg.StringWidth(panel.GetTitle()))
	for _, hint := range panel.hints {
		preferredWidth = max(preferredWidth, labelOffset+uniseg.StringWidth(hint.label))
	}
	panelWidth := min(width-2, preferredWidth+2*inset)
	contentWidth := panelWidth - 2*inset
	count := len(panel.hints)
	rows := min(count, height-4)
	panel.maxOffset = count - rows
	panel.offset = min(panel.offset, panel.maxOffset)
	panelHeight := rows + 2
	showHelp := count < height-4 && helpWidth <= contentWidth
	if showHelp {
		panelHeight++
	}
	x, y := width-panelWidth-1, height-panelHeight-2
	panel.SetRect(x, y, panelWidth, panelHeight)
	palette := u.palette
	panel.SetBackgroundColor(palette.Surface).SetBorderColor(palette.Border).SetTitleColor(palette.Accent)
	panel.Draw(screen)

	left := x + inset
	for i, hint := range panel.hints[panel.offset : panel.offset+rows] {
		top := y + 1 + i
		keyColor, labelColor := palette.Accent, palette.Foreground
		if hint.group {
			labelColor = palette.Accent
		}
		if hint.unavailable {
			keyColor, labelColor = palette.Muted, palette.Muted
		}
		tview.Print(screen, "[::b]"+string(hint.key), left, top, 1, tview.AlignLeft, keyColor)
		labelWidth := contentWidth - labelOffset
		label := clipColumns(hint.label, labelWidth)
		tview.Print(screen, tview.Escape(label), left+labelOffset, top, labelWidth, tview.AlignLeft, labelColor)
	}
	if showHelp {
		tview.Print(screen, panel.help, left, y+1+rows, contentWidth, tview.AlignRight, palette.Muted)
	}
	var scroll string
	if panel.offset > 0 {
		scroll = "↑"
	}
	if panel.offset < panel.maxOffset {
		scroll += "↓"
	}
	if scroll != "" {
		tview.Print(screen, " "+scroll+" ", left, y+panelHeight-1, contentWidth, tview.AlignRight, palette.Accent)
	}
}
