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

	barRows := min(3, max(1, height/5))
	p.ResizeItem(p.header, barRows, 0)
	p.ResizeItem(p.footer, barRows, 0)
	bodyHeight := max(0, height-2*barRows)
	p.menu.ShowSecondaryText(bodyHeight >= len(settingsSections)*2+3)
	p.layoutSection(detailWidth, bodyHeight)
	p.Flex.Draw(screen)
	if !compact {
		x, y, w, h := p.nav.GetRect()
		for row := y; w > 0 && row < y+h; row++ {
			screen.SetContent(x+w-1, row, '│', nil, tcell.StyleDefault.Foreground(p.ui.palette.Border).Background(p.ui.palette.Chrome))
		}
	}
	p.drawHeader(screen)
	p.drawFooter(screen)
	for index := 0; index < p.form.GetFormItemCount(); index++ {
		if field, ok := p.form.GetFormItem(index).(*tview.DropDown); ok && field.IsOpen() && field.HasFocus() {
			field.Draw(screen)
		}
	}
}

func (p *settingsPanel) layoutSection(width, height int) {
	xPad := min(2, max(0, width/18))
	p.detail.SetBorderPadding(1, 0, xPad, xPad)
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
	formRows := min(max(0, height-descriptionRows-2), p.form.GetFormItemCount()*2)
	p.detail.ResizeItem(p.form, formRows, 0)
	noteRows := max(0, height-formRows-descriptionRows-2)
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
	p.header.SetBackgroundColor(palette.Chrome)
	p.footer.SetBackgroundColor(palette.Chrome)
	p.nav.SetBackgroundColor(palette.Chrome)
	p.menu.SetBackgroundColor(palette.Chrome)
	p.menu.SetMainTextStyle(tcell.StyleDefault.Foreground(palette.Foreground).Background(palette.Chrome))
	for index, name := range settingsSections {
		marker := "  "
		if settingsSection(index) == p.section {
			marker = "[" + colorTag(palette.Accent) + "]▎[-] "
		}
		p.menu.SetItemText(index, marker+tview.Escape(p.ui.tr(name)), "")
	}
	p.menuTitle.SetBackgroundColor(palette.Chrome).SetBorderPadding(1, 0, 0, 0)
	p.menuTitle.SetTextColor(palette.Muted)
	p.description.SetTextColor(palette.Muted)
	p.caption.SetTextColor(palette.Muted)
	p.feedback.SetBackgroundColor(palette.Chrome)
	p.feedback.SetTextColor(palette.Foreground)
	if p.hasPreview() {
		p.previewTheme()
	}
}

func (p *settingsPanel) drawHeader(screen tcell.Screen) {
	x, y, width, height := p.header.GetRect()
	if width <= 2 || height < 1 {
		return
	}
	palette := p.ui.palette
	if height > 1 {
		settingsRule(screen, x, y+height-1, width, palette.Border)
	}
	row := y + (height-1)/2
	label := "[" + colorTag(palette.Accent) + "::b]>_[-]  esquema  /  " + p.ui.tr("Settings")
	tview.Print(screen, label, x+2, row, width-2, tview.AlignLeft, palette.Foreground)
}

func (p *settingsPanel) drawFooter(screen tcell.Screen) {
	x, y, width, height := p.footer.GetRect()
	if width <= 2 || height < 1 {
		return
	}
	palette := p.ui.palette
	if height > 1 {
		settingsRule(screen, x, y, width, palette.Border)
	}
	row, right := y+height/2, x+width-2
	last := p.form.GetButtonCount() - 1
	for _, index := range []int{last - 1, last} {
		button := p.form.GetButton(index)
		buttonWidth := min(tview.TaggedStringWidth(button.GetLabel())+4, max(0, right-x))
		right -= buttonWidth
		button.SetRect(right, row, buttonWidth, 1)
		if index == last-1 {
			button.SetStyle(tcell.StyleDefault.Foreground(palette.Background).Background(palette.Accent))
			button.SetActivatedStyle(tcell.StyleDefault.Foreground(palette.Background).Background(palette.Accent).Bold(true).Underline(true))
		}
		button.Draw(screen)
		right = max(x, right-1)
	}

	hint, shortHint := "↑↓ Categories · Enter Open · Esc Close", "Esc close"
	if p.form.HasFocus() {
		hint, shortHint = "Tab Fields · Ctrl+S Save · Esc Categories", "Esc back"
	}
	label := p.ui.tr(hint)
	available := max(0, right-x-2)
	if feedback := p.feedback.GetText(false); feedback != "" {
		feedbackWidth := tview.TaggedStringWidth(feedback)
		if hintWidth := tview.TaggedStringWidth(label); hintWidth+3+feedbackWidth <= available {
			tview.Print(screen, label, x+2, row, hintWidth, tview.AlignLeft, palette.Muted)
			p.feedback.SetRect(right-feedbackWidth, row, feedbackWidth, 1)
		} else {
			p.feedback.SetRect(x+2, row, available, 1)
		}
		p.feedback.Draw(screen)
		return
	}
	if tview.TaggedStringWidth(label) > available {
		label = p.ui.tr(shortHint)
	}
	tview.Print(screen, label, x+2, row, available, tview.AlignLeft, palette.Muted)
}

func (p *settingsPanel) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	return p.WrapMouseHandler(func(action tview.MouseAction, event *tcell.EventMouse, setFocus func(tview.Primitive)) (bool, tview.Primitive) {
		if p.footer.InRect(event.Position()) {
			return p.form.MouseHandler()(action, event, setFocus)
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
