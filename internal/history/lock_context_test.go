package history

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestHistoryFileLockWaitCanBeCancelled(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.json")
	unlock, err := lockHistoryFile(context.Background(), filepath.Join(dir, ".history.json.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	if err := AddContext(ctx, path, Entry{SQL: "SELECT 1"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("blocked lock wait: %v", err)
	}
}
