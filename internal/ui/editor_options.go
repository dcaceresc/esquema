package ui

import "github.com/dcaceresc/esquema/internal/config"

func (u *UI) configureEditor(t *Tab) {
	t.Editor.SetWordWrap(u.cfg.Editor.WordWrap)
	t.Editor.SetLineNumbers(lineNumbersEnabled(u.cfg.Editor))
}

func lineNumbersEnabled(options config.EditorOptions) bool {
	return options.LineNumbers == nil || *options.LineNumbers
}

func (u *UI) applyEditorOptions() {
	u.hideSuggestions()
	for _, t := range u.tabs {
		if t.Editor != nil {
			u.configureEditor(t)
		}
	}
}

func (u *UI) toggleEditorOption(wrap bool) {
	next := u.cfg
	if wrap {
		next.Editor.WordWrap = !next.Editor.WordWrap
	} else {
		enabled := !lineNumbersEnabled(next.Editor)
		next.Editor.LineNumbers = &enabled
	}
	if err := config.Save(u.configPath, next); err != nil {
		u.message(err.Error())
		return
	}
	u.cfg = next
	u.applyEditorOptions()
	label, state := "Line numbers", "Off"
	if wrap {
		label = "Word wrap"
		if next.Editor.WordWrap {
			state = "On"
		}
	} else if lineNumbersEnabled(next.Editor) {
		state = "On"
	}
	u.message(u.tr(label) + ": " + u.tr(state))
}
