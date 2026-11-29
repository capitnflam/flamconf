package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// LockFileName is the file in the config folder that flamconf commands
// lock while they change the machine config or the install state.
const LockFileName = "lock"

// inProcess keeps two commands run by one process (tests, or watch with a
// command run beside it) from holding the lock together: the OS lock alone
// doesn't always exclude a second lock taken by the same process.
var inProcess sync.Mutex

// Lock takes flamconf's lock, so that two flamconf commands don't change
// the machine config and the install state at the same time: one would save
// over what the other recorded, and flamconf would forget files it
// installed. If another command holds it, waiting is called once, then Lock
// waits for it. The returned function releases it.
//
// The lock is held by an open file, so a command that is killed releases
// it too.
func Lock(waiting func()) (unlock func(), err error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if !inProcess.TryLock() {
		waiting()
		waiting = func() {}
		inProcess.Lock()
	}
	path := filepath.Join(dir, LockFileName)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		inProcess.Unlock()
		return nil, fmt.Errorf("opening the lock file: %w", err)
	}
	ok, err := tryLockFile(f)
	if err == nil && !ok {
		waiting()
		err = lockFile(f)
	}
	if err != nil {
		f.Close()
		inProcess.Unlock()
		return nil, fmt.Errorf("locking %s: %w", path, err)
	}
	return func() {
		_ = unlockFile(f)
		f.Close()
		inProcess.Unlock()
	}, nil
}
