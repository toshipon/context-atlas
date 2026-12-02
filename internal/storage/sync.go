package storage

import (
	"errors"
	"os"
	"path/filepath"
)

// SyncFileName is the file that holds, for each remote source, when it was last read to the end
// and where its listing ended (ADR 0078). It is next to the index and is never part of it.
const SyncFileName = "atlas-sync.json"

// SyncLockName is the file a run of `atlas sync` holds while it runs.
const SyncLockName = "sync.lock"

// MaxSyncBytes is the size above which the sync state is not read: it lists what the sources
// listed, which is about as large as what was remembered.
const MaxSyncBytes = 256 * 1024 * 1024

// SaveSync writes the sync state, in one step and for its owner only.
func SaveSync(directory, text string) error {
	return replaceFile(directory, SyncFileName, text)
}

// LoadSync returns the sync state as text; false when there is none to read.
func LoadSync(directory string) (string, bool) {
	file := filepath.Join(directory, SyncFileName)
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxSyncBytes {
		return "", false
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", false
	}
	return string(data), true
}

// ErrLocked is returned by Lock when another run holds the lock.
var ErrLocked = errors.New("the lock is held")

// Lock takes the lock of a run: a file made only if there is none, holding what says who holds
// it. held is called with what an existing lock holds; when it says the holder is gone, the lock
// is taken over. The function returned gives the lock back.
func Lock(directory, holder string, held func(string) bool) (func(), error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, err
	}
	file := filepath.Join(directory, SyncLockName)
	for attempt := 0; attempt < 2; attempt++ {
		created, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			_, err = created.WriteString(holder)
			created.Close()
			if err != nil {
				os.Remove(file)
				return nil, err
			}
			return func() { os.Remove(file) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		info, statErr := os.Lstat(file)
		if statErr != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
			return nil, ErrLocked
		}
		data, readErr := os.ReadFile(file)
		if readErr != nil || held(string(data)) {
			return nil, ErrLocked
		}
		// The run that held it is gone.
		os.Remove(file)
	}
	return nil, ErrLocked
}
