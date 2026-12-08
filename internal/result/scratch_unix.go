//go:build !windows

package result

import "os"

func openResultScratch(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	// El descriptor sigue disponible hasta Close, incluso sin un nombre en disco.
	if err := os.Remove(path); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}
