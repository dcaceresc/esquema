package ui

import (
	"github.com/rivo/tview"
	"github.com/dcaceresc/esquema/internal/config"
)

func (u *UI) workspaceSettings() {
	restore := tview.NewCheckbox().SetLabel(u.tr("Restore tabs and drafts at startup")).SetChecked(u.cfg.WorkspaceEnabled())
	recover := tview.NewCheckbox().SetLabel(u.tr("Recover drafts after a crash")).SetChecked(u.cfg.DraftRecoveryEnabled())
	note := tview.NewTextView().SetWordWrap(true)
	feedback := tview.NewTextView().SetWordWrap(true)
	updateRecovery := func(enabled bool) {
		recover.SetDisabled(!enabled)
		text := u.tr("Local copies may contain sensitive SQL.")
		if !enabled {
			recover.SetChecked(false)
			text = u.tr("Restore tabs and drafts to enable recovery.")
		}
		note.SetText(text)
	}
	updateRecovery(restore.IsChecked())
	form := tview.NewForm().SetItemPadding(0).AddFormItem(restore).AddFormItem(recover)
	restore.SetChangedFunc(func(enabled bool) {
		updateRecovery(enabled)
		// Cambiar la disponibilidad de una casilla puede mover el foco del formulario.
		u.app.SetFocus(form.SetFocus(0))
	})
	form.AddButton(u.tr("Save"), func() {
		next := u.cfg
		enabled := restore.IsChecked()
		if enabled != next.WorkspaceEnabled() {
			next.SaveWorkspace = &enabled
		}
		next.RecoverDrafts = enabled && recover.IsChecked()
		if err := config.Save(u.configPath, next); err != nil {
			feedback.SetText(u.tr("Could not save settings") + " · " + err.Error())
			return
		}
		wasRecovering := u.cfg.DraftRecoveryEnabled()
		u.cfg = next
		if !next.DraftRecoveryEnabled() {
			u.stopWorkspaceCheckpoint()
			u.workspaceCheckpoint.changed = false
			u.workspaceCheckpoint.failed = false
		} else if !wasRecovering {
			u.scheduleWorkspaceCheckpoint()
		}
		u.dismiss()
	}).AddButton(u.tr("Cancel"), u.dismiss)
	form.SetCancelFunc(u.dismiss)

	panel := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(form, 6, 0, true).
		AddItem(note, 2, 0, false).
		AddItem(feedback, 0, 1, false)
	panel.SetBorder(true).SetTitle(" " + u.tr("Settings") + " · " + u.tr("Session and drafts") + " ")
	u.popup(panel, 68, 13)
}
