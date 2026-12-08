package ui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rivo/tview"
)

func (u *UI) saveSQLFile(as bool) {
	t := u.active()
	if t.savingSQL {
		u.message(u.tr("SQL save in progress"))
		return
	}
	save := func(path string) {
		if path != "" {
			u.saveSQLSnapshot(t, path, path == t.Path)
		}
	}
	if t.Path != "" && !as {
		save(t.Path)
		return
	}
	u.pickSQLFileFrom(t.Path, u.lastSavedSQLDir, true, save)
}

func (t *Tab) replaceDocument(text string) error {
	if err := t.Editor.SetText(text); err != nil {
		return err
	}
	t.documentGeneration++
	return nil
}

func (u *UI) saveSQLSnapshot(t *Tab, path string, overwrite bool) {
	if u.closing || t.savingSQL {
		return
	}
	if u.afterEditorInput(t, func() { u.saveSQLSnapshot(t, path, overwrite) }) || !u.editorReady(t) {
		return
	}
	text := t.Editor.Area.GetText()
	crlf := t.Path != "" && t.fileCRLF
	document, dialog := t.documentGeneration, u.dialogRevision
	t.savingSQL = true
	u.sqlSaves++
	previous, done := u.sqlSaveTail, make(chan struct{})
	u.sqlSaveTail = done
	u.refreshBars()
	u.wg.Add(1)
	go func() {
		defer u.wg.Done()
		data := text
		if crlf {
			data = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
		}
		// Conserva el orden de guardado aunque dos pestañas apunten al mismo archivo.
		if previous != nil {
			<-previous
		}
		err := writeSQLAtomic(path, data, overwrite)
		close(done)
		u.post(func() {
			t.savingSQL = false
			u.sqlSaves--
			if err != nil {
				u.quitAfterSQLSaves = false
			}
			if u.closing {
				return
			}
			if err == nil {
				u.lastSavedSQLDir = filepath.Dir(path)
			}
			if slices.Contains(u.tabs, t) && t.documentGeneration == document {
				switch {
				case err == nil:
					t.Path, t.Saved, t.fileCRLF = path, text, crlf
					u.scheduleWorkspaceCheckpoint()
					t.Status = u.tr("Saved ") + path
				case !overwrite && errors.Is(err, os.ErrExist):
					if u.canPresent(t, dialog) {
						u.confirm(u.tr("Overwrite ")+tview.Escape(path)+"?", func() {
							if t.documentGeneration == document {
								u.saveSQLSnapshot(t, path, true)
							}
						})
					} else {
						t.Status = u.tr("SQL destination already exists; use Save As again")
					}
				default:
					t.Status = err.Error()
				}
			}
			u.refreshBars()
			if u.sqlSaves == 0 && u.quitAfterSQLSaves {
				u.quitAfterSQLSaves = false
				u.quit()
			}
		})
	}()
}

func writeSQLAtomic(path, text string, overwrite bool) error {
	mode := os.FileMode(0o600)
	if overwrite {
		info, err := os.Lstat(path)
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			path, err = filepath.EvalSymlinks(path)
			if err != nil {
				return err
			}
			info, err = os.Stat(path)
		}
		if err == nil {
			if !info.Mode().IsRegular() {
				return &os.PathError{Op: "save", Path: path, Err: errors.New("destination is not a regular file")}
			}
			original, err := os.OpenFile(path, os.O_WRONLY, 0)
			if err != nil {
				return err
			}
			if err := original.Close(); err != nil {
				return err
			}
			mode = info.Mode().Perm()
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".esquema-save-*")
	if err != nil {
		return err
	}
	temp := file.Name()
	defer os.Remove(temp)
	_, err = file.WriteString(text)
	if err == nil {
		err = file.Chmod(mode)
	}
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	if overwrite {
		return os.Rename(temp, path)
	}
	return publishNewSQLFile(temp, path)
}
