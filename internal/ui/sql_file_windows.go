package ui

import (
	"os"

	"golang.org/x/sys/windows"
)

func publishNewSQLFile(temp, path string) error {
	from, err := windows.UTF16PtrFromString(temp)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	if err := windows.MoveFile(from, to); err != nil {
		return &os.LinkError{Op: "move", Old: temp, New: path, Err: err}
	}
	return nil
}
