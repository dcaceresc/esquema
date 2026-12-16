package ui

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// settingsFields conserva el foco y los eventos nativos del formulario.
type settingsFields struct {
	*tview.Form
	ui *UI
}

func (f *settingsFields) Draw(screen tcell.Screen) {
	x, y, width, height := f.GetRect()
	palette := f.ui.palette
	var focused tview.FormItem
	for index := 0; index < f.GetFormItemCount(); index++ {
		field := f.GetFormItem(index)
		row := 2 * index
		if width <= 0 || row+1 >= height {
			field.SetRect(x, y, 0, 0)
			continue
		}
		settingsRule(screen, x, y+row, width, palette.Border)
		fieldWidth := max(5, field.GetFieldWidth()+3)
		labelWidth := min(max(tview.TaggedStringWidth(field.GetLabel())+1, width-fieldWidth), max(0, width-5))
		field.SetFormAttributes(labelWidth, palette.Foreground, palette.Background, palette.Foreground, palette.Surface)
		field.SetRect(x, y+row+1, width, 1)
		if field.HasFocus() {
			focused = field
		} else {
			field.Draw(screen)
		}
	}
	if focused != nil {
		focused.Draw(screen)
	}
}

func (f *settingsFields) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	return func(action tview.MouseAction, event *tcell.EventMouse, setFocus func(tview.Primitive)) (bool, tview.Primitive) {
		if action == tview.MouseLeftDown && f.InRect(event.Position()) && !f.HasFocus() {
			setFocus(f.Form)
		}
		return f.Form.MouseHandler()(action, event, setFocus)
	}
}

func (p *settingsPanel) Draw(screen tcell.Screen) {
	_, _, width, height := p.GetInnerRect()
	navWidth := max(p.menuWidth, min(30, width/4))
	compact := width < p.menuWidth+57
	detailWidth := width - navWidth
	if compact {
		detailWidth = width
		p.body.ResizeItem(p.nav, 0, 0)
		p.body.ResizeItem(p.detail, 0, 0)
		if p.form.HasFocus() {
			p.body.ResizeItem(p.detail, 0, 1)
		} else {
			p.body.ResizeItem(p.nav, 0, 1)
		}
	} else {
		p.body.ResizeItem(p.nav, navWidth, 0)
		p.body.ResizeItem(p.detail, 0, 1)
	}

	bodyHeight := max(0, height-3)
	p.layoutSection(detailWidth, max(0, bodyHeight-2))
	p.updatePanelBorders()
	p.layoutFooter(width)
	p.Flex.Draw(screen)
	for index := 0; index < p.form.GetFormItemCount(); index++ {
		if field, ok := p.form.GetFormItem(index).(*tview.DropDown); ok && field.IsOpen() && field.HasFocus() {
			field.Draw(screen)
		}
	}
}

func (p *settingsPanel) layoutSection(width, height int) {
	xPad := min(2, max(0, width/18))
	p.detail.SetBorderPadding(0, 0, xPad, xPad)
	if p.section == settingsSession {
		restore, recover := "Restore tabs and drafts at startup", "Recover drafts after a crash"
		if width < 49 {
			restore, recover = "Restore tabs and drafts", "Recover after a crash"
		}
		p.form.GetFormItem(0).(*tview.Checkbox).SetLabel(p.ui.tr(restore))
		p.form.GetFormItem(1).(*tview.Checkbox).SetLabel(p.ui.tr(recover))
	}
	descriptionRows := min(2, max(0, height-7))
	p.detail.ResizeItem(p.description, descriptionRows, 0)
	formRows := min(max(0, height-descriptionRows), p.form.GetFormItemCount()*2)
	p.detail.ResizeItem(p.form, formRows, 0)
	noteRows := max(0, height-formRows-descriptionRows)
	captionRows := 0
	if p.hasPreview() && noteRows > 1 {
		captionRows = 1
	}
	p.detail.ResizeItem(p.caption, captionRows, 0)
	noteRows = min(6, noteRows-captionRows)
	p.note.SetBorder(p.hasPreview() && noteRows == 6)
	p.detail.ResizeItem(p.note, noteRows, 0)
}

func (p *settingsPanel) styleLayout() {
	palette := p.ui.palette
	p.header.SetText(fmt.Sprintf("[%s:%s] Esquema · %s [-:-]", colorTag(palette.Background), colorTag(palette.Accent), tview.Escape(p.ui.tr("Settings"))))
	p.description.SetTextColor(palette.Muted)
	p.caption.SetTextColor(palette.Muted)
	p.feedback.SetBackgroundColor(palette.Chrome).SetBorderPadding(0, 0, 1, 0)
	p.feedback.SetTextColor(palette.Foreground)
	p.ui.style(p.footer)
	if p.hasPreview() {
		p.previewTheme()
	}
}

func (p *settingsPanel) updatePanelBorders() {
	palette := p.ui.palette
	for _, panel := range []struct {
		view    *tview.Flex
		label   string
		focused bool
	}{
		{p.nav, p.ui.tr("Categories"), p.menu.HasFocus()},
		{p.detail, p.ui.tr(settingsSections[p.section]), p.form.HasFocus()},
	} {
		border, title, prefix := palette.Border, palette.Muted, ""
		if panel.focused {
			border, title, prefix = palette.Accent, palette.Accent, "> "
		}
		panel.view.SetBorderColor(border).SetTitleColor(title).SetTitle(" " + prefix + panel.label + " ")
	}
	selected := tcell.StyleDefault.Foreground(palette.Muted).Background(palette.Surface)
	if p.menu.HasFocus() {
		selected = selected.Foreground(palette.SelectedText).Background(palette.Selection)
	}
	p.menu.SetSelectedStyle(selected)
}

func (p *settingsPanel) layoutFooter(width int) {
	palette := p.ui.palette
	back := "Esc close"
	if p.form.HasFocus() {
		back = "Esc back"
	}
	p.back.SetLabel(p.ui.tr(back))
	remaining := width
	for index := 0; index < p.footer.GetItemCount(); index++ {
		button := p.footer.GetItem(index).(*footerShortcut)
		button.SetActivatedStyle(tcell.StyleDefault.Foreground(palette.SelectedText).Background(palette.Selection))
		buttonWidth := min(tview.TaggedStringWidth(button.GetLabel())+2, remaining)
		p.footer.ResizeItem(button, buttonWidth, 0)
		remaining -= buttonWidth
	}
}

func (p *settingsPanel) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	return p.WrapMouseHandler(func(action tview.MouseAction, event *tcell.EventMouse, setFocus func(tview.Primitive)) (bool, tview.Primitive) {
		if p.footer.InRect(event.Position()) {
			if consumed, capture := p.form.MouseHandler()(action, event, setFocus); consumed {
				return consumed, capture
			}
		}
		return p.Flex.MouseHandler()(action, event, setFocus)
	})
}

func settingsRule(screen tcell.Screen, x, y, width int, color tcell.Color) {
	if width > 0 {
		tview.Print(screen, strings.Repeat("─", width), x, y, width, tview.AlignLeft, color)
	}
}

func (p *settingsPanel) hasPreview() bool {
	return p.section == settingsAppearance || p.section == settingsEditor
}

func (p *settingsPanel) previewTheme() {
	palette := resolveTheme(p.draft.theme)
	keyword := colorTag(palette.Syntax.Keyword)
	str := colorTag(palette.Syntax.String)
	lines := []string{
		fmt.Sprintf("[%s]SELECT[-] id, name, created_at, status", keyword),
		fmt.Sprintf("[%s]FROM[-] projects", keyword),
		fmt.Sprintf("[%s]WHERE[-] status = [%s]'active'[-]", keyword, str),
		fmt.Sprintf("[%s]ORDER BY[-] created_at;", keyword),
	}
	for i, line := range lines {
		lines[i] = " " + line
		if p.draft.numbers {
			lines[i] = fmt.Sprintf(" [%s]%d[-]  %s", colorTag(palette.Muted), i+1, line)
		}
	}
	p.note.SetDynamicColors(true).SetWrap(p.draft.wrap).SetWordWrap(p.draft.wrap).SetTextColor(palette.Foreground)
	p.note.SetBackgroundColor(palette.Background).SetBorderColor(palette.Border)
	p.note.SetText(strings.Join(lines, "\n"))
}
