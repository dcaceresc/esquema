//go:build !windows

package ui

import "os"

func publishNewSQLFile(temp, path string) error {
	return os.Link(temp, path)
}
