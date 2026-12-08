package diagnostic

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const errorLogName = "sqlterm-errors.log"

type LogMode string

const (
	LogSummary LogMode = "summary"
	LogFull    LogMode = "full"
	LogOff     LogMode = "off"
)

var errorLogMu sync.Mutex

// LogError registra metadatos junto a la configuración. Solo el modo completo
// persiste el texto del error, después de ocultar los secretos conocidos.
func LogError(configPath, operation string, mode LogMode, err error, secrets ...string) error {
	if err == nil || mode == LogOff {
		return nil
	}
	detail := fmt.Sprintf("error_type=%T", err)
	if mode == LogFull {
		detail = Redact(err, secrets...).Error()
	}
	record := fmt.Sprintf("timestamp=%s operation=%s\n%s\n\n", time.Now().UTC().Format(time.RFC3339Nano), operation, detail)
	logPath := filepath.Join(filepath.Dir(configPath), errorLogName)

	errorLogMu.Lock()
	defer errorLogMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(logPath), 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.WriteString(record)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}
