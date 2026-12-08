package history

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const maxEntries = 200

// Replacement retry budget. Windows reports a momentary external hold of the
// destination as ERROR_ACCESS_DENIED from MoveFileEx, so the atomic replacement
// is retried a small bounded number of times with short backoffs. The whole
// budget stays well under a tenth of a second and is spent inside the exclusive
// history lock, so a failure that never clears is still reported honestly
// instead of stalling other writers.
const (
	replaceAttempts  = 6
	replaceBaseDelay = 2 * time.Millisecond
	replaceMaxDelay  = 32 * time.Millisecond
)

type Entry struct {
	At       time.Time `json:"at"`
	Profile  string    `json:"profile"`
	Database string    `json:"database"`
	SQL      string    `json:"sql"`
}

var (
	pathLocksMu sync.Mutex
	pathLocks   = make(map[string]chan struct{})

	// replaceHistoryFile is a variable so failure cleanup can be tested without
	// making platform-specific filesystem assumptions.
	replaceHistoryFile = replaceFile
)

func Load(path string) ([]Entry, error) {
	return LoadContext(context.Background(), path)
}

func LoadContext(ctx context.Context, path string) ([]Entry, error) {
	var entries []Entry
	err := withPathLock(ctx, path, func() error {
		var err error
		entries, err = loadUnprotected(path)
		return err
	})
	return entries, err
}

func Add(path string, entry Entry) error {
	return AddContext(context.Background(), path, entry)
}

func AddContext(ctx context.Context, path string, entry Entry) error {
	return withPathLock(ctx, path, func() error {
		entries, err := loadUnprotected(path)
		if err != nil {
			return err
		}
		entries = append(entries, entry)
		if len(entries) > maxEntries {
			entries = entries[len(entries)-maxEntries:]
		}
		return writeAtomic(ctx, path, entries)
	})
}

func Clear(path string) error {
	return ClearContext(context.Background(), path)
}

func ClearContext(ctx context.Context, path string) error {
	return withPathLock(ctx, path, func() error {
		err := os.Remove(path)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		return syncHistoryDir(filepath.Dir(path))
	})
}

func loadUnprotected(path string) ([]Entry, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []Entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func writeAtomic(ctx context.Context, path string, entries []Entry) (err error) {
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer func() {
		if temp != nil {
			err = errors.Join(err, temp.Close())
		}
		if removeErr := os.Remove(tempPath); removeErr != nil && !os.IsNotExist(removeErr) {
			err = errors.Join(err, removeErr)
		}
	}()

	if err = temp.Chmod(0600); err != nil {
		return err
	}
	if _, err = temp.Write(data); err != nil {
		return err
	}
	if err = temp.Sync(); err != nil {
		return err
	}
	if err = temp.Close(); err != nil {
		temp = nil
		return err
	}
	temp = nil

	if err = replaceWithRetry(ctx, tempPath, path); err != nil {
		return err
	}
	return syncHistoryDir(dir)
}

// replaceWithRetry performs the atomic replacement, retrying only the transient
// error class reported by isTransientReplaceError. The same temporary file is
// reused across attempts, so every attempt is still a single atomic rename, and
// the last error is returned unchanged once the budget is exhausted.
func replaceWithRetry(ctx context.Context, from, to string) error {
	delay := replaceBaseDelay
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := replaceHistoryFile(from, to)
		if err == nil || attempt >= replaceAttempts || !isTransientReplaceError(err) {
			return err
		}
		if err := waitForRetry(ctx, delay); err != nil {
			return err
		}
		if delay *= 2; delay > replaceMaxDelay {
			delay = replaceMaxDelay
		}
	}
}

func withPathLock(ctx context.Context, path string, fn func() error) error {
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	dir := filepath.Dir(absolutePath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	lockPath := filepath.Join(dir, "."+filepath.Base(absolutePath)+".lock")
	gate := gateForPath(lockPath)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case gate <- struct{}{}:
	}
	defer func() { <-gate }()

	unlock, err := lockHistoryFile(ctx, lockPath)
	if err != nil {
		return err
	}
	operationErr := ctx.Err()
	if operationErr == nil {
		operationErr = fn()
	}
	return errors.Join(operationErr, unlock())
}

func gateForPath(path string) chan struct{} {
	pathLocksMu.Lock()
	defer pathLocksMu.Unlock()
	gate := pathLocks[path]
	if gate == nil {
		gate = make(chan struct{}, 1)
		pathLocks[path] = gate
	}
	return gate
}

func waitForRetry(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
